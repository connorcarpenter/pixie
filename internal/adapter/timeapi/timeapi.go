// Package timeapi checks the time service of the stock firmware:
// port.TimeAPI.
package timeapi

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/connorcarpenter/pixie/internal/port"
)

// URL is the service the stock firmware asks for the time.
const URL = "https://worldtimeapi.org/api/ip"

// Checker asks URL.
type Checker struct {
	URL     string
	Timeout time.Duration
}

var _ port.TimeAPI = Checker{}

// New returns the checker of the real service.
func New() Checker { return Checker{URL: URL, Timeout: 8 * time.Second} }

// Check reports whether the service answers 200.
func (c Checker) Check(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, c.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("status %s", resp.Status)
	}
	return nil
}
