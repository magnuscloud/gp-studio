package engine_test

import (
	"strings"
	"testing"
)

// Every module page has a flow; its text goes through the UI's `code` and
// *emphasis* marks, so those must be balanced.
func TestFlows(t *testing.T) {
	flows, err := catalog(t).Flows()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range flows {
		texts := []string{f.Reads, f.Writes, f.Never, f.After.Note}
		for _, st := range append(f.Steps, f.After.Steps...) {
			texts = append(texts, st.Text)
			if strings.ContainsAny(st.Title+st.Short, "`*") {
				t.Errorf("%s step %q: title and short are plain text", f.Module, st.Title)
			}
			if len(st.Short) > 40 {
				t.Errorf("%s step %q: short text is over 40 characters: %q", f.Module, st.Title, st.Short)
			}
		}
		for _, s := range texts {
			if strings.Count(s, "`")%2 != 0 || strings.Count(s, "*")%2 != 0 {
				t.Errorf("%s: unbalanced marks in %q", f.Module, s)
			}
		}
	}
}
