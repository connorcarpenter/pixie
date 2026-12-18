// Package input holds the button types that apps see (spec §6.5).
package input

// Button is one of the clock's three buttons, as the user sees the screen.
type Button int

const (
	Left Button = iota
	Select
	Right
)

func (b Button) String() string {
	switch b {
	case Left:
		return "left"
	case Select:
		return "select"
	case Right:
		return "right"
	}
	return "button?"
}

// Edge is a raw press (Down) or release of a button.
type Edge struct {
	Button Button
	Down   bool
}

// Kind is the kind of an input event.
type Kind int

const (
	Press     Kind = iota // Left/Right went down
	Repeat                // Left/Right still held
	Release               // Left/Right went up
	Tap                   // Select released before the long-press time
	LongPress             // Select held for the long-press time (runtime only)
)

func (k Kind) String() string {
	return [...]string{"press", "repeat", "release", "tap", "long-press"}[k]
}

// Event is an input event. Player is 0 locally; T is the tick at which the
// runtime applies it. It carries no wall time, so lockstep peers agree.
type Event struct {
	Kind   Kind
	Button Button
	Player int
	T      int
}
