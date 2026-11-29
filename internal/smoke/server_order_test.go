//go:build smoke

package smoke

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// ADR-114 end to end, short of Stripe and a provider: the computer the user
// works on orders a ready server from a stand-in for caprock.dev, which
// receives the order id, the size, the period and the setup script and nothing else, and
// answers a Stripe payment link for that order. The daemon then restarts —
// a laptop updated or rebooted while the buyer pays — and the new computer
// still joins with the key inside the script, as cloud-init would run it.
// The order's row reads joined, with the stop date the site says; the key is
// in no log or file on either side.
func TestAReadyServerJoinsAfterTheLaptopRestarts(t *testing.T) {
	root := t.TempDir()
	if r, err := filepath.EvalSymlinks(root); err == nil {
		root = r
	}
	bin := filepath.Join(root, "bin")
	nHome, nData := filepath.Join(root, "new-home"), filepath.Join(root, "new-data")
	mHome, mData := filepath.Join(root, "main-home"), filepath.Join(root, "main-data")
	for _, d := range []string{bin, nHome, nData, mHome, mData} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	const version = "0.0.0-smoke"
	caprock := filepath.Join(bin, "caprock"+exe)
	build := exec.Command("go", "build", "-ldflags", "-X github.com/dspv/caprock/internal/version.Version="+version, "-o", caprock, "./cmd/caprock")
	build.Dir = "../.."
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, b)
	}
	t.Cleanup(func() {
		killHolders(t, nData)
		killHolders(t, mData)
		if runtime.GOOS == "windows" {
			time.Sleep(2 * time.Second)
		}
	})

	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v"+version+"/checksums.txt" {
			_, _ = w.Write([]byte(strings.Repeat("a", 64) + "  caprock_" + version + "_linux_amd64.tar.gz\n" +
				strings.Repeat("b", 64) + "  caprock_" + version + "_linux_arm64.tar.gz\n"))
			return
		}
		http.NotFound(w, r)
	}))
	defer gh.Close()

	// caprock.dev, as far as the daemon talks to it.
	var mu sync.Mutex
	var reg map[string]string
	status := `{"status":"waiting_payment","size":"24"}`
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/server-order":
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &reg); err != nil {
				http.Error(w, `{"error":"bad"}`, 400)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"pay_url": "https://buy.stripe.com/test?client_reference_id=server-24-" + reg["order_id"]})
		case r.Method == "GET" && reg != nil && r.URL.Path == "/api/server-order/"+reg["order_id"]:
			_, _ = w.Write([]byte(status))
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()

	relay := startRelay(t, "127.0.0.1:0")
	relayURL := "ws://" + relay.addr
	nPort, mPort := freePort(t), freePort(t)
	mBase := "http://127.0.0.1:" + strconv.Itoa(mPort)
	nEnv := daemonEnv(bin, nHome, nData)
	mEnv := append(daemonEnv(bin, mHome, mData), "CAPROCK_TEST_RELEASE_BASE="+gh.URL, "CAPROCK_SERVER_ORDER_URL="+site.URL)
	newer := startBinary(t, caprock, nEnv, nPort, nData, "new")
	main := startBinary(t, caprock, mEnv, mPort, mData, "main")
	post(t, mBase+"/v1/pair/remote", `{"on":false,"relay":"`+relayURL+`"}`)

	var made struct {
		ID        string `json:"id"`
		Size      string `json:"size"`
		PayURL    string `json:"pay_url"`
		ExpiresAt int64  `json:"expires_at"`
	}
	if code := callJSON(t, "POST", mBase+"/v1/machines/server-order", `{"size":"24"}`, &made); code != 200 {
		t.Fatalf("order: %d %+v\nmain log:\n%s", code, made, main.log())
	}
	mu.Lock()
	sent := reg
	mu.Unlock()
	if len(sent) != 4 || sent["order_id"] != made.ID || sent["size"] != "24" || sent["period"] != "month" || !strings.HasPrefix(sent["setup"], "#!/bin/sh\n") {
		t.Fatalf("caprock.dev received %v keys: %v", len(sent), sent["order_id"])
	}
	script := sent["setup"]
	for _, want := range []string{"CAPROCK_SSH_KEY=0", "CAPROCK_JOIN_TRIES=2880", "bought from Caprock"} {
		if !strings.Contains(script, want) {
			t.Errorf("the ready script lacks %q", want)
		}
	}
	if !strings.HasSuffix(made.PayURL, "client_reference_id=server-24-"+made.ID) {
		t.Fatalf("pay url %s", made.PayURL)
	}
	if left := time.Until(time.UnixMilli(made.ExpiresAt)); left < 23*time.Hour {
		t.Fatalf("the order's key is open for %s", left)
	}
	m := regexp.MustCompile(`CAPROCK_JOIN_KEY='(cj1-[A-Za-z0-9_-]+)'`).FindStringSubmatch(script)
	if m == nil {
		t.Fatal("no key in the script")
	}
	key := m[1]

	// The buyer pays; meanwhile the laptop's Caprock restarts.
	main.stop(t, true)
	mu.Lock()
	status = `{"status":"running","size":"24"}`
	mu.Unlock()
	main = startBinary(t, caprock, mEnv, mPort, mData, "main again")

	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	join := exec.CommandContext(ctx, caprock, "join")
	join.Env = nEnv
	join.Stdin = strings.NewReader(key + "\n")
	b, err := join.CombinedOutput()
	cancel()
	if err != nil || !strings.Contains(string(b), "Joined.") {
		t.Fatalf("`caprock join` after the restart: %v\n%s\nnew log:\n%s\nmain log:\n%s", err, b, newer.log(), main.log())
	}

	mu.Lock()
	status = `{"status":"running","size":"24","stops_at":1900000000}`
	mu.Unlock()
	var list struct {
		Orders []struct {
			ID      string `json:"id"`
			Status  string `json:"status"`
			Machine string `json:"machine"`
			StopsAt int64  `json:"stops_at"`
		} `json:"orders"`
	}
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(500 * time.Millisecond) {
		getJSONAt(t, mBase+"/v1/machines/server-orders", &list)
		if len(list.Orders) == 1 && list.Orders[0].Status == "joined" && list.Orders[0].Machine != "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the order never read joined: %+v\nmain log:\n%s", list, main.log())
		}
	}
	if list.Orders[0].ID != made.ID {
		t.Fatalf("orders = %+v", list.Orders)
	}

	jk := strings.TrimPrefix(key, "cj1-")
	if strings.Contains(main.log(), jk) || strings.Contains(newer.log(), jk) {
		t.Fatal("a daemon logged the key")
	}
	for _, dir := range []string{mData, nData} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // a file that vanished mid-walk holds nothing
			}
			if raw, err := os.ReadFile(p); err == nil && strings.Contains(string(raw), jk) {
				t.Errorf("%s holds the key", p)
			}
			return nil
		})
	}
	if raw, err := os.ReadFile(filepath.Join(mData, "server-orders.json")); err != nil || strings.Contains(string(raw), `"key"`) {
		t.Fatalf("the orders file still keeps the spent key, or is gone: %v\n%s", err, raw)
	}
}
