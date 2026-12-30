package hook

import (
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RyanDBurke/blip/internal/session"
)

// event is a hook event's JSON, with the fields in Claude Code's order.
func event(name, response string) string {
	return `{"session_id":"` + testID + `","transcript_path":"C:\\t.jsonl","cwd":"C:\\work",` +
		`"hook_event_name":"` + name + `","tool_name":"Bash","tool_input":{"command":"ls"},` +
		`"tool_response":{"stdout":"` + response + `"},"tool_use_id":"toolu_03"}`
}

// startedAt is d for a hook that started at the given time.
func startedAt(d Deps, at time.Time) Deps {
	d.Started = func() time.Time { return at }
	return d
}

func readStatus(t *testing.T, d Deps) session.Status {
	t.Helper()
	s, err := session.Read(d.Dir, testID)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func readState(t *testing.T, d Deps) session.State {
	t.Helper()
	return readStatus(t, d).State
}

// Hooks running at the same time, while the tray reads, lose no updates, and
// the newest event wins whatever order they finish in.
func TestHooksAtOnce(t *testing.T) {
	const bursts, writers = 50, 8
	d, _ := testDeps(t)
	d.EnsureTray = func() error { return nil }
	start := testNow.Add(-time.Hour)
	if err := Handle(strings.NewReader(event("SessionStart", "")), startedAt(d, start)); err != nil {
		t.Fatal(err)
	}

	stop, stopped := make(chan bool), make(chan bool)
	reads, missed := 0, 0
	go func() {
		defer close(stopped)
		for {
			select {
			case <-stop:
				return
			case <-time.After(200 * time.Microsecond):
			}
			reads++
			if len(session.ReadAll(d.Dir)) != 1 {
				missed++
			}
		}
	}()

	for b := range bursts {
		var wg sync.WaitGroup
		var newest time.Time
		for w := range writers {
			at := start.Add(time.Duration(b*writers+w+1) * time.Millisecond)
			newest = at
			wg.Go(func() {
				if err := Handle(strings.NewReader(event("PostToolUse", "")), startedAt(d, at)); err != nil {
					t.Errorf("lost an update: %v", err)
				}
			})
		}
		wg.Wait()
		s, err := session.Read(d.Dir, testID)
		if err != nil {
			t.Fatal(err)
		}
		if !s.Updated.Equal(newest) {
			t.Errorf("burst %d: file is from the event at %v, want the newest, %v", b, s.Updated, newest)
		}
	}
	close(stop)
	<-stopped
	if missed > 0 {
		t.Errorf("the reader missed the session in %d of %d reads", missed, reads)
	}
}

// An event that started first but finishes last changes nothing.
func TestOlderEventFinishesLast(t *testing.T) {
	for _, older := range []string{"PostToolUse", "SessionEnd"} {
		t.Run(older, func(t *testing.T) {
			d, _ := testDeps(t)
			in, feed := io.Pipe()
			done := make(chan error)
			go func() { done <- Handle(in, startedAt(d, testNow.Add(-2*time.Second))) }()

			ev := event(older, "")
			send := func(text string) {
				t.Helper()
				if _, err := io.WriteString(feed, text); err != nil {
					t.Fatal(err)
				}
			}
			send(ev[:20])
			if err := Handle(strings.NewReader(event("PermissionRequest", "")), startedAt(d, testNow.Add(-time.Second))); err != nil {
				t.Fatal(err)
			}
			send(ev[20:])
			feed.Close()
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if got := readState(t, d); got != session.Needs {
				t.Errorf("state %q, want the newer event's %q", got, session.Needs)
			}
		})
	}
}

// After the PC's clock is set back, the saved time is in the future. It
// mustn't hold up events until the clock catches up.
func TestSavedTimeInFuture(t *testing.T) {
	d, _ := testDeps(t)
	if err := session.Write(d.Dir, session.Status{SessionID: testID, State: session.Needs, Updated: testNow.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := Handle(strings.NewReader(event("PostToolUse", "")), d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
}

// If another hook is stuck holding the lock, this one still does its work.
func TestLockStuck(t *testing.T) {
	d, _ := testDeps(t)
	locked, free, freed := make(chan error), make(chan bool), make(chan bool)
	go func() { // another goroutine: the lock belongs to a thread
		defer close(freed)
		unlock, err := session.Lock(testID, time.Second)
		locked <- err
		if err == nil {
			<-free
			unlock()
		}
	}()
	if err := <-locked; err != nil {
		t.Fatal(err)
	}
	defer func() { close(free); <-freed }()

	start := time.Now()
	if err := Handle(strings.NewReader(event("PostToolUse", "")), d); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("took %v", took)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
}

// A huge tool result doesn't matter, and all of it is read, so Claude Code
// doesn't get an error writing it.
func TestHugeToolResponse(t *testing.T) {
	d, _ := testDeps(t)
	in := strings.NewReader(event("PostToolUse", strings.Repeat("a", 17<<20)))
	if err := Handle(in, d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
	if in.Len() != 0 {
		t.Errorf("%d bytes left unread", in.Len())
	}
}

// Input that stays open after the tool result doesn't keep the hook running.
func TestInputNeverCloses(t *testing.T) {
	d, _ := testDeps(t)
	in, feed := io.Pipe()
	defer feed.Close()
	go io.WriteString(feed, strings.TrimSuffix(event("PostToolUse", ""), `"tool_use_id":"toolu_03"}`))
	done := make(chan error)
	go func() { done <- Handle(in, d) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("still waiting for input")
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
}

// The fields are found wherever they are, and broken input is still an error.
func TestToolResponseFirst(t *testing.T) {
	d, _ := testDeps(t)
	rest := `"tool_name":"Bash","hook_event_name":"PostToolUse","cwd":"C:\\work","transcript_path":"t","session_id":"` + testID + `"`
	if err := Handle(strings.NewReader(`{"tool_response":{"a":[1,{}]},`+rest+`}`), d); err != nil {
		t.Fatal(err)
	}
	if got := readState(t, d); got != session.Working {
		t.Errorf("state %q, want %q", got, session.Working)
	}
	if err := Handle(strings.NewReader(`{`+rest), d); err == nil {
		t.Error("cut-off input: want an error")
	}
}

// The prompt's hook runs in the background, so if the turn ends at once the
// two hooks can start and finish in any order. The turn is over in all of them.
func TestTurnEndsAtOnce(t *testing.T) {
	const early, late = 1 * time.Second, 2 * time.Second
	id := func(id string) string { return `,"prompt_id":"` + id + `"` }
	for _, end := range []struct {
		event string
		want  session.State
	}{{"Interrupt", session.Stopped}, {"StopFailure", session.Failed}} {
		tests := []struct {
			name             string
			promptAt, endAt  time.Duration // when each hook starts
			endFirst         bool          // it's the first to finish
			promptID, endsID string
			want             session.State
		}{
			{"in order", early, late, false, id("a"), id("a"), end.want},
			{"the prompt finishes last", early, late, true, id("a"), id("a"), end.want},
			{"the prompt starts last", late, early, false, id("a"), id("a"), end.want},
			{"the prompt starts and finishes last", late, early, true, id("a"), id("a"), end.want},
			{"the next prompt", late, early, true, id("b"), id("a"), session.Working},
			{"the next prompt, before the end's hook finishes", late, early, false, id("b"), id("a"), session.Working},
			{"no IDs", late, early, true, "", "", session.Working},
			{"no IDs, before the end's hook finishes", late, early, false, "", "", session.Working},
		}
		for _, tt := range tests {
			t.Run(end.event+" "+tt.name, func(t *testing.T) {
				d, _ := testDeps(t)
				start := testNow.Add(-time.Minute)
				prompt := func() error {
					return Handle(strings.NewReader(ev("UserPromptSubmit", "", tt.promptID)), startedAt(d, start.Add(tt.promptAt)))
				}
				ends := func() error {
					return Handle(strings.NewReader(ev(end.event, "", tt.endsID)), startedAt(d, start.Add(tt.endAt)))
				}
				hooks := []func() error{prompt, ends}
				if tt.endFirst {
					hooks = []func() error{ends, prompt}
				}
				for _, h := range hooks {
					if err := h(); err != nil {
						t.Fatal(err)
					}
				}
				s, err := session.Read(d.Dir, testID)
				if err != nil || s.State != tt.want {
					t.Errorf("state %q (%v), want %q", s.State, err, tt.want)
				}
				// Whichever way, the next prompt works as usual.
				next := ev("UserPromptSubmit", "", id("next"))
				if err := Handle(strings.NewReader(next), startedAt(d, start.Add(3*time.Second))); err != nil {
					t.Fatal(err)
				}
				if got := readState(t, d); got != session.Working {
					t.Errorf("after the next prompt: %q, want working", got)
				}
			})
		}
	}
}
