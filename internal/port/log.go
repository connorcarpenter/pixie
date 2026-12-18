package port

// Level is the importance of a log line.
type Level int

const (
	Debug Level = iota
	Info
	Warn
)

// Log takes progress and diagnostic lines; the cli adapter prints them.
type Log interface {
	Logf(l Level, format string, args ...any)
}

// NopLog drops every line.
type NopLog struct{}

// Logf does nothing.
func (NopLog) Logf(Level, string, ...any) {}
