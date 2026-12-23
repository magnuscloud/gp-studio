package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
)

type fakeUpdater struct {
	checks, applies int
	err             error
}

func (f *fakeUpdater) Check(context.Context) (*UpdateStatus, error) {
	f.checks++
	return &UpdateStatus{Latest: "9.9.9", Available: true, CanApply: true}, f.err
}
func (f *fakeUpdater) Apply(context.Context) error { f.applies++; return f.err }

func TestUpdateRunsOnlyWhenAsked(t *testing.T) {
	s, h := newTestServer(t, t.TempDir())
	if w := do(h, s, "POST", "/api/update/check", "{}", withToken(s.Token())); w.Code != http.StatusNotImplemented {
		t.Fatalf("no updater: %d", w.Code)
	}
	u := &fakeUpdater{}
	s.UseUpdater(u)
	if w := do(h, s, "GET", "/api/info", "", withToken(s.Token())); !strings.Contains(w.Body.String(), `"updates":true`) {
		t.Fatalf("info: %s", w.Body)
	}
	for _, p := range []string{"/api/update/check", "/api/update/apply"} {
		if w := do(h, s, "POST", p, "{}"); w.Code != http.StatusUnauthorized {
			t.Errorf("%s without token: %d", p, w.Code)
		}
		if w := do(h, s, "POST", p, "{}", withToken(s.Token()), withHeader("Origin", "http://evil.example")); w.Code != http.StatusForbidden {
			t.Errorf("%s cross-origin: %d", p, w.Code)
		}
	}
	if u.checks+u.applies != 0 {
		t.Fatal("the updater ran without a valid request")
	}
	if w := do(h, s, "POST", "/api/update/check", "{}", withToken(s.Token())); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "9.9.9") {
		t.Fatalf("check: %d %s", w.Code, w.Body)
	}
	if w := do(h, s, "POST", "/api/update/apply", "{}", withToken(s.Token())); w.Code != http.StatusOK || u.applies != 1 {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	u.err = errors.New("went back")
	if w := do(h, s, "POST", "/api/update/apply", "{}", withToken(s.Token())); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "went back") {
		t.Fatalf("failed apply: %d %s", w.Code, w.Body)
	}
}
