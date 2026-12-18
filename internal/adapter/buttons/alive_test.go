package buttons

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAlive(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/b/t/alive" {
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	l := NewLiveCheck()
	ctx := context.Background()
	if !l.Alive(ctx, s.URL+"/b/t/alive") {
		t.Error("live run reported dead")
	}
	if l.Alive(ctx, s.URL+"/b/other/alive") || l.Alive(ctx, "http://127.0.0.1:1/b/t/alive") || l.Alive(ctx, "::") {
		t.Error("dead run reported live")
	}
}
