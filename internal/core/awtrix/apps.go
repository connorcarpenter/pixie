package awtrix

// CustomApp is the body of POST /api/custom (F1). Nil pointers and empty
// strings are not sent.
type CustomApp struct {
	Text        string    `json:"text,omitempty"`
	Icon        string    `json:"icon,omitempty"`
	PushIcon    *int      `json:"pushIcon,omitempty"`
	Repeat      *int      `json:"repeat,omitempty"`
	ScrollSpeed *int      `json:"scrollSpeed,omitempty"`
	TextCase    *int      `json:"textCase,omitempty"`
	Color       string    `json:"color,omitempty"`
	Rainbow     bool      `json:"rainbow,omitempty"`
	Effect      string    `json:"effect,omitempty"`
	Overlay     string    `json:"overlay,omitempty"`
	Duration    *int      `json:"duration,omitempty"`
	Draw        []DrawCmd `json:"draw,omitempty"`
	Save        *bool     `json:"save,omitempty"`
}

// Notification is the body of POST /api/notify (F3, F19).
type Notification struct {
	Text        string    `json:"text,omitempty"`
	Icon        string    `json:"icon,omitempty"`
	Color       string    `json:"color,omitempty"`
	Rainbow     bool      `json:"rainbow,omitempty"`
	Effect      string    `json:"effect,omitempty"`
	Overlay     string    `json:"overlay,omitempty"`
	ScrollSpeed *int      `json:"scrollSpeed,omitempty"`
	TextCase    *int      `json:"textCase,omitempty"`
	PushIcon    *int      `json:"pushIcon,omitempty"`
	Repeat      *int      `json:"repeat,omitempty"`
	Draw        []DrawCmd `json:"draw,omitempty"`
	Duration    *int      `json:"duration,omitempty"`
	Hold        bool      `json:"hold,omitempty"`
	Stack       *bool     `json:"stack,omitempty"`
	Wakeup      bool      `json:"wakeup,omitempty"`
	RTTTL       string    `json:"rtttl,omitempty"`
	Sound       string    `json:"sound,omitempty"`
}

// Bool returns a pointer to v, for the optional fields.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v, for the optional fields.
func Int(v int) *int { return &v }
