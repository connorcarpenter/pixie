package port

// UserFiles reads the user's own files.
type UserFiles interface {
	// Icons returns the user icons (*.pix, *.gif in the user icon folder),
	// keyed by file name.
	Icons() (map[string][]byte, error)
	// IconDir is the user icon folder, for messages.
	IconDir() string
	// ReadFile reads a file given on the command line.
	ReadFile(path string) ([]byte, error)
}
