package overview

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// startWatch watches dir until the test ends, without rechecking, so that a change
// Watch misses is never seen. Each list goes to changed, on Watch's goroutine.
func startWatch(t *testing.T, dir string, changed func([]Entry)) {
	t.Helper()
	stop, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		(&Reader{Dir: dir}).watch(stop, time.Minute, changed)
	}()
	t.Cleanup(func() {
		close(stop)
		writeStatus(t, dir, session.Status{SessionID: "wake"}) // any change
		<-stopped
	})
}

// wants waits for a list whose only session has this state.
func wants(t *testing.T, lists <-chan []Entry, state session.State) {
	t.Helper()
	timeout := time.After(10 * time.Second)
	for {
		select {
		case got := <-lists:
			if len(got) == 1 && got[0].State == state {
				return
			}
		case <-timeout:
			t.Fatalf("no list came with the session %q", state)
		}
	}
}

func TestWatch(t *testing.T) {
	dir := t.TempDir()
	write := func(state session.State) {
		t.Helper()
		writeStatus(t, dir, session.Status{SessionID: "aaaa1111", State: state, Updated: time.Now()})
	}
	write(session.Working)
	lists := make(chan []Entry, 100)
	startWatch(t, dir, func(entries []Entry) {
		if len(entries) == 1 && entries[0].State == session.Done {
			// Another change, while Watch is busy with this one.
			if err := session.Write(dir, session.Status{SessionID: "aaaa1111", State: session.Stopped, Updated: time.Now()}); err != nil {
				t.Error(err)
			}
		}
		lists <- entries
	})
	wants(t, lists, session.Working) // at once, though nothing changed

	write(session.Needs)
	wants(t, lists, session.Needs)

	write(session.Done)
	wants(t, lists, session.Stopped)
}

// Windows reports 3 or 4 changes for each event, but Watch reads once.
func TestWatchReadsOncePerEvent(t *testing.T) {
	dir := t.TempDir()
	lists := make(chan []Entry, 100)
	startWatch(t, dir, func(entries []Entry) { lists <- entries })
	<-lists // at once
	const events = 8
	for range events {
		writeStatus(t, dir, session.Status{SessionID: "aaaa1111", State: session.Working, Updated: time.Now()})
		time.Sleep(4 * quiet)
	}
	time.Sleep(2 * quietLimit)
	// A busy PC may spread an event's changes out further than usual.
	if n := len(lists); n < 1 || n > events*3/2 {
		t.Errorf("%d reads for %d events", n, events)
	}
}

func TestSettle(t *testing.T) {
	broken := errors.New("made up")
	for _, tt := range []struct {
		name    string
		changes []time.Duration // when each comes, after the last; the first is already noticed
		took    time.Duration
	}{
		{"one change", nil, quiet},
		{"one event's", []time.Duration{time.Millisecond, 2 * time.Millisecond, 0}, 3*time.Millisecond + quiet},
		{"the next is later", []time.Duration{quiet + 1}, quiet},
		{"they never stop", slices.Repeat([]time.Duration{10 * time.Millisecond}, 1000), quietLimit},
	} {
		clock, listening := t0, false
		listen := func() error { listening = true; return nil }
		wait := func(d time.Duration) (bool, error) {
			if !listening {
				t.Errorf("%s: waited without listening", tt.name)
			}
			listening = false
			if len(tt.changes) == 0 || tt.changes[0] > d {
				clock = clock.Add(d)
				return false, nil
			}
			clock = clock.Add(tt.changes[0])
			tt.changes = tt.changes[1:]
			return true, nil
		}
		if err := settle(listen, wait, func() time.Time { return clock }); err != nil {
			t.Errorf("%s: %v", tt.name, err)
		}
		if got := clock.Sub(t0); got != tt.took {
			t.Errorf("%s: took %v, want %v", tt.name, got, tt.took)
		}
	}

	fine, fails := func() error { return nil }, func() error { return broken }
	waitFails := func(time.Duration) (bool, error) { return false, broken }
	if err := settle(fails, waitFails, time.Now); err != broken {
		t.Errorf("listening fails: %v", err)
	}
	if err := settle(fine, waitFails, time.Now); err != broken {
		t.Errorf("waiting fails: %v", err)
	}
}
