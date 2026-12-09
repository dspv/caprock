//go:build windows

package userenv

import (
	"errors"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// readRegistryPath is the system Path followed by the user's, each expanded
// (they are usually REG_EXPAND_SZ: %SystemRoot%, %USERPROFILE%), joined the
// way Windows builds a new process's PATH. Read only.
func readRegistryPath() (string, error) {
	sys, errSys := regValue(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`)
	usr, errUsr := regValue(registry.CURRENT_USER, `Environment`)
	if errSys != nil && errUsr != nil {
		return "", errors.Join(errSys, errUsr)
	}
	var parts []string
	for _, p := range []string{sys, usr} {
		if p = strings.Trim(p, "; "); p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, ";"), nil
}

func regValue(root registry.Key, path string) (string, error) {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "", err
	}
	defer k.Close()
	v, typ, err := k.GetStringValue("Path")
	if err != nil {
		return "", err
	}
	if typ == registry.EXPAND_SZ {
		if x, err := registry.ExpandString(v); err == nil {
			v = x
		}
	}
	return v, nil
}

// writeUserPath rewrites the user's Path in HKCU\Environment through next,
// which gets the value as written (a %VAR% kept as it is) and answers the new
// one and whether it changed. A changed value is written back with its type
// (REG_EXPAND_SZ for one that did not exist), and Windows is told the
// environment changed — what System Properties does — so Explorer, and
// terminals started from it from now on, read it again.
func writeUserPath(next func(string) (string, bool)) (bool, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Environment`, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer k.Close()
	cur, typ, err := k.GetStringValue("Path")
	switch {
	case errors.Is(err, registry.ErrNotExist):
		cur, typ = "", registry.EXPAND_SZ
	case err != nil:
		return false, err
	}
	v, changed := next(cur)
	if !changed {
		return false, nil
	}
	if typ == registry.SZ {
		err = k.SetStringValue("Path", v)
	} else {
		err = k.SetExpandStringValue("Path", v)
	}
	if err != nil {
		return false, err
	}
	broadcastEnvironment()
	return true, nil
}

var procSendMessageTimeout = windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")

// broadcastEnvironment sends WM_SETTINGCHANGE "Environment" to every
// top-level window, giving each up to five seconds and skipping a hung one;
// best effort.
func broadcastEnvironment() {
	const (
		hwndBroadcast   = 0xffff
		wmSettingChange = 0x001A
		smtoAbortIfHung = 0x0002
	)
	env, err := windows.UTF16PtrFromString("Environment")
	if err != nil || procSendMessageTimeout.Find() != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(env)), smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}
