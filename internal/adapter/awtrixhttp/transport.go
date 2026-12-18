// Package awtrixhttp is the AWTRIX 3 clock adapter: port.Clock and
// port.AppHost over HTTP, built on the requests of core/awtrix.
package awtrixhttp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/connorcarpenter/pixie/internal/core/awtrix"
)

// StatusError is a non-2xx answer.
type StatusError struct {
	Method, Path string
	Code         int
	Status       string
	Body         string
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("%s %s: %s", e.Method, e.Path, e.Status)
	}
	return fmt.Sprintf("%s %s: %s: %s", e.Method, e.Path, e.Status, e.Body)
}

// IsNotFound reports whether err is a 404 answer (an absent file).
func IsNotFound(err error) bool {
	var se *StatusError
	return errors.As(err, &se) && se.Code == http.StatusNotFound
}

// Transport sends core/awtrix requests to one clock.
type Transport struct {
	Base string // http://host[:port]
	HTTP *http.Client
}

// newHTTPRequest turns r into an *http.Request.
func (t Transport) newHTTPRequest(ctx context.Context, r awtrix.Request) (*http.Request, error) {
	var body io.Reader
	ct := ""
	switch {
	case r.Upload != nil:
		var b bytes.Buffer
		mw := multipart.NewWriter(&b)
		fw, err := mw.CreateFormFile("file", r.Upload.Path)
		if err != nil {
			return nil, err
		}
		if _, err := fw.Write(r.Upload.Data); err != nil {
			return nil, err
		}
		if err := mw.Close(); err != nil {
			return nil, err
		}
		body, ct = &b, mw.FormDataContentType()
	case r.Body != nil:
		body = bytes.NewReader(r.Body)
		if r.JSON {
			ct = "application/json"
		} else {
			ct = "text/plain"
		}
	}
	req, err := http.NewRequestWithContext(ctx, r.Method, t.Base+r.Path, body)
	if err != nil {
		return nil, err
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	return req, nil
}

// Do sends r and returns the answer body, or a *StatusError for a
// non-2xx answer.
func (t Transport) Do(ctx context.Context, r awtrix.Request) ([]byte, error) {
	req, err := t.newHTTPRequest(ctx, r)
	if err != nil {
		return nil, err
	}
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		return nil, &StatusError{Method: r.Method, Path: r.Path, Code: resp.StatusCode, Status: resp.Status, Body: string(bytes.TrimSpace(data))}
	}
	return data, nil
}

// DoHeaders sends r and returns after the answer's headers, without
// reading the body (for /api/reboot, which restarts before the body).
func (t Transport) DoHeaders(ctx context.Context, r awtrix.Request) error {
	req, err := t.newHTTPRequest(ctx, r)
	if err != nil {
		return err
	}
	resp, err := t.HTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return &StatusError{Method: r.Method, Path: r.Path, Code: resp.StatusCode, Status: resp.Status}
	}
	return nil
}
