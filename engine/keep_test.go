package engine

import (
	"errors"
	"testing"

	"github.com/magnuscloud/assets-gp-studio/templates"
)

func TestKeepRemembersOnlySuccess(t *testing.T) {
	calls := 0
	load := keep(func() (int, error) {
		calls++
		if calls == 1 {
			return 0, errors.New("disk full")
		}
		return calls, nil
	})
	if _, err := load(); err == nil {
		t.Fatal("the first call should fail")
	}
	for range 2 {
		if v, err := load(); err != nil || v != 2 {
			t.Fatalf("got %d, %v; want the second load's result, kept", v, err)
		}
	}
}

// What the UI shows on every refresh is worked out once, not per request.
func TestCatalogueWorkIsShared(t *testing.T) {
	c, err := LoadCatalog(templates.FS)
	if err != nil {
		t.Fatal(err)
	}
	a, err := c.Module("ci", "github-actions")
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := c.Module("ci", "github-actions"); a != b {
		t.Error("the module was read again")
	}
	runs, err := c.GenerateRuns()
	if err != nil || len(runs) == 0 {
		t.Fatal(len(runs), err)
	}
	c.runs = func() ([]VerificationStatus, error) { return nil, errors.New("read again") }
	if _, err := c.Samples(); err == nil {
		t.Fatal("samples should take their runs from the shared ones")
	}
	// A caller that changes a schema it was given does not change the next one.
	s, _ := c.BaseSchema()
	delete(s, "properties")
	if s, _ := c.BaseSchema(); s["properties"] == nil {
		t.Error("the base schema is shared with callers")
	}
	cfg := map[string]any{"ci": map[string]any{"system": "github-actions"}}
	one, err := c.SchemaFor(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ci := one["properties"].(map[string]any)["ci"].(map[string]any)["properties"].(map[string]any)
	for _, v := range ci {
		if m, ok := v.(map[string]any); ok {
			m["title"] = "changed"
		}
	}
	two, _ := c.SchemaFor(cfg)
	for k, v := range two["properties"].(map[string]any)["ci"].(map[string]any)["properties"].(map[string]any) {
		if m, ok := v.(map[string]any); ok && m["title"] == "changed" {
			t.Errorf("ci.%s of a returned schema is shared with the module", k)
		}
	}
}
