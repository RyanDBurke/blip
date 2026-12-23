package art

// State is what a dot shows: one session's state, or the most urgent of several.
type State int

// The states, from least to most urgent.
const (
	Sleeping State = iota // no Claude Code sessions open
	Done                  // finished or ready
	Stopped               // interrupted with Esc
	Working               // a prompt is running
	Needs                 // waiting on the user
)

// States lists every state, in the order above.
var States = []State{Sleeping, Done, Stopped, Working, Needs}

// String is the state's name, for the log and tests.
func (s State) String() string {
	switch s {
	case Sleeping:
		return "sleeping"
	case Done:
		return "done"
	case Stopped:
		return "stopped"
	case Working:
		return "working"
	case Needs:
		return "needs you"
	}
	return "unknown"
}

// color is the state's dot color, as the picture files name it.
func (s State) color() string {
	switch s {
	case Done, Stopped:
		// Stopped (interrupted with Esc) shares done's green: in both, Claude is
		// free and nothing waits on the user. The hover text tells them apart.
		return "green"
	case Working:
		return "yellow"
	case Needs:
		return "red"
	}
	return "gray"
}
