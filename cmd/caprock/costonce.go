package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/dspv/caprock/internal/config"
	"github.com/dspv/caprock/internal/onceread"
)

// asker is a GET of the daemon's API into v.
type asker func(path string, v any) error

// onceNote is said on stderr, so that --json and a pipe stay clean.
const onceNote = "Caprock is not running: reading your agents' session files once, and keeping nothing."

// costSource is where `caprock cost` gets its figures: the running daemon, or
// the agents' own files read once for this answer (`uvx caprock cost` on a
// computer that has never run Caprock). reading says the daemon has not
// finished its own first read; done is called when the answer is out.
func costSource(cmd *cobra.Command) (ask asker, reading bool, done func(), err error) {
	if rt, err := runningDaemon(); err == nil {
		// Asked before the figures: a read that ends in between would leave
		// short figures with nothing said about them.
		reading = readingHistory(rt.Port)
		return func(path string, v any) error { return askDaemon(rt.Port, path, v) }, reading, func() {}, nil
	}
	dir, err := config.DataDir()
	if err != nil {
		return nil, false, nil, err
	}
	fmt.Fprintln(cmd.ErrOrStderr(), onceNote)
	// Ctrl-C ends the read and still deletes what it had.
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
	a, err := onceread.Read(ctx, dir)
	if err != nil {
		stop()
		return nil, false, nil, err
	}
	return func(path string, v any) error {
			b, err := a.Get(ctx, path)
			if err != nil {
				return plainRefusal(err)
			}
			return json.Unmarshal(b, v)
		}, false, func() {
			_ = a.Close()
			stop()
		}, nil
}
