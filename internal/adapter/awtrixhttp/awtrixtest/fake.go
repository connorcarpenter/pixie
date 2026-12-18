// Package awtrixtest is a fake AWTRIX 3 clock for tests (spec §5.8).
package awtrixtest

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

// Awtrix is a fake AWTRIX 3 clock. It keeps files, settings, custom apps
// and notifications, and records every request.
type Awtrix struct {
	*httptest.Server
	mu       sync.Mutex
	Files    map[string][]byte
	Settings map[string]any
	Apps     map[string]map[string]any
	Loop     []string // custom apps in rotation, in order
	App      string
	Stats    map[string]any
	Calls    []string
	Bodies   map[string][]byte // last body per "METHOD path"
	Notes    []map[string]any
	Songs    []string
	Reboots  int
	// RebootCut makes /api/reboot close the connection after the
	// response headers and one byte of the body, as the real clock does.
	RebootCut bool
	// Delay is added to every request.
	Delay time.Duration
	// NotifyLimit makes /api/notify answer 500 for bodies longer than it
	// (0: no limit), like an overflowing ArduinoJson pool.
	NotifyLimit int
	// Fail answers 500 to requests whose "METHOD path" is in it.
	Fail map[string]bool
	// Gate, if set, holds every request until it can receive from Gate
	// (or the client gives up). Set it under Lock.
	Gate chan struct{}
}

// NewAwtrix starts a fake AWTRIX 3 clock with default settings and no
// /dev.json.
func NewAwtrix() *Awtrix {
	f := &Awtrix{
		Files: map[string][]byte{
			"/DoNotTouch.json": []byte(`{"NTP Server":"de.pool.ntp.org","Timezone":"CET-1CEST,M3.5.0,M10.5.0/3","Broker":""}`),
		},
		Settings: map[string]any{"TMODE": 1.0, "TFORMAT": "%H %M", "DFORMAT": "%d.%m.%y", "SOM": true, "CEL": true, "ATRANS": true, "BLOCKN": false},
		Apps:     map[string]map[string]any{},
		App:      "Time",
		Stats:    map[string]any{"bat": 92, "wifi_signal": -55, "uptime": 3725, "ram": 120000, "lux": 12.0},
		Bodies:   map[string][]byte{},
		Fail:     map[string]bool{},
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	return f
}

// Host returns the host:port of the fake clock.
func (f *Awtrix) Host() string { return strings.TrimPrefix(f.URL, "http://") }

// Lock locks the state for a test to read or change it.
func (f *Awtrix) Lock() { f.mu.Lock() }

// Unlock unlocks the state.
func (f *Awtrix) Unlock() { f.mu.Unlock() }

// CallList returns a copy of the request log.
func (f *Awtrix) CallList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.Calls...)
}

// Icons returns the sorted file names in /ICONS.
func (f *Awtrix) Icons() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for p := range f.Files {
		if dir, name := path.Split(p); dir == "/ICONS/" {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func (f *Awtrix) serve(w http.ResponseWriter, r *http.Request) {
	// Read the body first: the server notices a client hanging up (and
	// cancels r.Context) only once the body is consumed.
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.Calls = append(f.Calls, r.Method+" "+r.URL.RequestURI()) // on arrival
	gate := f.Gate
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-r.Context().Done():
			return
		}
	}
	if f.Delay > 0 {
		time.Sleep(f.Delay)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	key := r.Method + " " + r.URL.Path
	f.Bodies[key] = body
	if f.Fail[key] {
		http.Error(w, "fake failure", http.StatusInternalServerError)
		return
	}
	switch {
	case r.URL.Path == "/api/stats":
		stats := map[string]any{"version": "0.98", "app": f.App, "ip_address": "127.0.0.1", "uid": "awtrix_test"}
		for k, v := range f.Stats {
			stats[k] = v
		}
		json.NewEncoder(w).Encode(stats)
	case r.URL.Path == "/api/settings" && r.Method == http.MethodGet:
		json.NewEncoder(w).Encode(f.Settings)
	case r.URL.Path == "/api/settings":
		var v map[string]any
		if err := json.Unmarshal(body, &v); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		for k, val := range v {
			f.Settings[k] = val
		}
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/loop":
		loop := map[string]int{}
		for i, n := range f.Loop {
			loop[n] = i
		}
		json.NewEncoder(w).Encode(loop)
	case r.URL.Path == "/api/custom":
		name := r.URL.Query().Get("name")
		if len(body) == 0 || string(body) == "{}" {
			delete(f.Apps, name)
			f.removeLoop(name)
			fmt.Fprint(w, "OK")
			return
		}
		var v map[string]any
		if err := json.Unmarshal(body, &v); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if _, ok := f.Apps[name]; !ok {
			f.Loop = append(f.Loop, name)
		}
		f.Apps[name] = v
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/notify/dismiss":
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/notify":
		if f.NotifyLimit > 0 && len(body) > f.NotifyLimit {
			http.Error(w, "ErrorParsingJson", http.StatusInternalServerError)
			return
		}
		var v map[string]any
		if err := json.Unmarshal(body, &v); err != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		f.Notes = append(f.Notes, v)
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/rtttl":
		f.Songs = append(f.Songs, string(body))
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/switch":
		var v map[string]string
		json.Unmarshal(body, &v)
		if _, ok := f.Apps[v["name"]]; !ok {
			http.Error(w, "no such app", http.StatusNotFound)
			return
		}
		f.App = v["name"]
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/api/reboot":
		f.Reboots++
		if !f.RebootCut {
			fmt.Fprint(w, "OK")
			return
		}
		conn, buf, err := w.(http.Hijacker).Hijack()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		buf.WriteString("HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 2\r\n\r\nO")
		buf.Flush()
		conn.Close()
	case r.URL.Path == "/list":
		dir := strings.TrimSuffix(r.URL.Query().Get("dir"), "/") + "/"
		type entry struct {
			Type string `json:"type"`
			Size int    `json:"size"`
			Name string `json:"name"`
		}
		out := []entry{}
		for p, d := range f.Files {
			if pd, name := path.Split(p); pd == dir {
				out = append(out, entry{"file", len(d), name})
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		json.NewEncoder(w).Encode(out)
	case r.URL.Path == "/edit" && r.Method == http.MethodDelete:
		p := r.URL.Query().Get("path")
		if _, ok := f.Files[p]; !ok {
			http.NotFound(w, r)
			return
		}
		delete(f.Files, p)
		fmt.Fprint(w, "OK")
	case r.URL.Path == "/edit" && r.Method == http.MethodPost:
		ct, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil || !strings.HasPrefix(ct, "multipart/") {
			http.Error(w, "not multipart", http.StatusBadRequest)
			return
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		r.Header.Set("Content-Type", mime.FormatMediaType(ct, params))
		mr, err := r.MultipartReader()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		part, err := mr.NextPart()
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		_, dp, _ := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		name := dp["filename"]
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		data, _ := io.ReadAll(part)
		f.Files[name] = data
	default:
		data, ok := f.Files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(data)
	}
}

func (f *Awtrix) removeLoop(name string) {
	for i, n := range f.Loop {
		if n == name {
			f.Loop = append(f.Loop[:i], f.Loop[i+1:]...)
			return
		}
	}
}
