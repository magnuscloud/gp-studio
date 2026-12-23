package server

// The Update button. Nothing is looked up until the person presses it, and
// the browser sends no version, address or command: the updater decides what
// is newer, and applies only what its own last check reported.

import (
	"context"
	"net/http"
)

// UpdateStatus is what a check for a newer GP Studio found.
type UpdateStatus struct {
	Latest    string         `json:"latest"` // version of the newest one, "" if unknown
	Available bool           `json:"available"`
	CanApply  bool           `json:"can_apply"`        // Apply can install it from here
	Reason    string         `json:"reason,omitempty"` // when not: what to do instead
	URL       string         `json:"url,omitempty"`    // release page
	Changes   []UpdateChange `json:"changes,omitempty"`
	More      int            `json:"more,omitempty"` // changes not listed
}

// UpdateChange is one change the update brings.
type UpdateChange struct {
	ID   string `json:"id"`
	Date string `json:"date"`
	Text string `json:"text"`
}

// Updater looks for a newer GP Studio and installs it. After a successful
// Apply the UI restarts, and the open tab reloads itself (live.go).
type Updater interface {
	Check(context.Context) (*UpdateStatus, error)
	Apply(context.Context) error
}

// UseUpdater turns the Update button on. Call before serving.
func (s *Server) UseUpdater(u Updater) { s.updater = u }

func (s *Server) updateCheck(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil {
		writeErr(w, http.StatusNotImplemented, "this run cannot look for updates")
		return
	}
	st, err := s.updater.Check(r.Context())
	if err != nil {
		writeErr(w, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) updateApply(w http.ResponseWriter, r *http.Request) {
	if s.updater == nil {
		writeErr(w, http.StatusNotImplemented, "this run cannot update itself")
		return
	}
	// No Generate, Modernize or Migrate write may be under way at the restart.
	s.applyMu.Lock()
	defer s.applyMu.Unlock()
	if err := s.updater.Apply(r.Context()); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
