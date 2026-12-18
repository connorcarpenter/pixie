package awtrix

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// Request is one HTTP request to the clock. When Upload is set, the
// transport sends it as the multipart form of the /edit file upload and
// Body is empty.
type Request struct {
	Method string
	Path   string // path and query
	JSON   bool   // Body is JSON
	Body   []byte
	Upload *Upload
}

// Upload is a file to write to the clock file system.
type Upload struct {
	Path string
	Data []byte
}

func get(path string) Request { return Request{Method: "GET", Path: path} }

func postJSON(path string, v any) (Request, error) {
	body, err := json.Marshal(v)
	if err != nil {
		return Request{}, err
	}
	return Request{Method: "POST", Path: path, JSON: true, Body: body}, nil
}

// GetStats reads /api/stats.
func GetStats() Request { return get("/api/stats") }

// GetSettings reads /api/settings.
func GetSettings() Request { return get("/api/settings") }

// PostSettings writes the set fields of s (F21: each write is a flash write).
func PostSettings(s Settings) (Request, error) { return postJSON("/api/settings", s) }

// GetLoop reads the apps in rotation.
func GetLoop() Request { return get("/api/loop") }

// PostApp creates or updates custom app name.
func PostApp(name string, app CustomApp) (Request, error) {
	if err := ValidAppName(name); err != nil {
		return Request{}, err
	}
	return postJSON("/api/custom?name="+url.QueryEscape(name), app)
}

// DeleteApp removes custom app name (an empty body, F1). Unlike PostApp it
// accepts any name, so apps made by other tools can be removed.
func DeleteApp(name string) Request {
	return Request{Method: "POST", Path: "/api/custom?name=" + url.QueryEscape(name), JSON: true, Body: []byte{}}
}

// Switch shows app name now.
func Switch(name string) (Request, error) {
	return postJSON("/api/switch", map[string]string{"name": name})
}

// Notify sends a notification after checking it fits the clock's pools.
func Notify(n Notification) (Request, error) {
	if err := CheckNotification(n); err != nil {
		return Request{}, err
	}
	return postJSON("/api/notify", n)
}

// Dismiss removes the notification showing (F18).
func Dismiss() Request { return Request{Method: "POST", Path: "/api/notify/dismiss"} }

// PlayRTTTL plays an RTTTL melody (F9).
func PlayRTTTL(song string) Request {
	return Request{Method: "POST", Path: "/api/rtttl", Body: []byte(song)}
}

// Reboot restarts the clock.
func Reboot() Request { return Request{Method: "POST", Path: "/api/reboot"} }

// ReadFile reads a file of the clock file system.
func ReadFile(path string) Request { return get(path) }

// WriteFile writes a file of the clock file system through /edit.
func WriteFile(path string, data []byte) Request {
	return Request{Method: "POST", Path: "/edit", Upload: &Upload{Path: path, Data: data}}
}

// DeleteFile deletes a file of the clock file system.
func DeleteFile(path string) Request {
	return Request{Method: "DELETE", Path: "/edit?path=" + url.QueryEscape(path)}
}

// ListDir lists a folder of the clock file system.
func ListDir(dir string) Request { return get("/list?dir=" + url.QueryEscape(dir)) }

// ParseList returns the file names of a /list answer.
func ParseList(data []byte) ([]string, error) {
	var entries []struct {
		Type string `json:"type"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &entries); err != nil {
		return nil, fmt.Errorf("read file list: %w", err)
	}
	var names []string
	for _, e := range entries {
		if e.Type == "file" {
			names = append(names, e.Name)
		}
	}
	return names, nil
}

// ParseLoop returns the app names of a /api/loop answer in rotation order.
func ParseLoop(data []byte) ([]string, error) {
	var loop map[string]int
	if err := json.Unmarshal(data, &loop); err != nil {
		return nil, fmt.Errorf("read /api/loop: %w", err)
	}
	names := make([]string, 0, len(loop))
	for n := range loop {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, b string) int {
		if loop[a] != loop[b] {
			return loop[a] - loop[b]
		}
		return strings.Compare(a, b)
	})
	return names, nil
}
