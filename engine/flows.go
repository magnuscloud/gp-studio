package engine

import "fmt"

// ModuleFlow is how one of the four modules works, step by step, for the top
// of its page in the UI (flows.yaml).
type ModuleFlow struct {
	Module string     `yaml:"module" json:"module"`
	Title  string     `yaml:"title" json:"title"`
	Reads  string     `yaml:"reads" json:"reads"`
	Writes string     `yaml:"writes" json:"writes"`
	Never  string     `yaml:"never" json:"never"`
	Steps  []FlowStep `yaml:"steps" json:"steps"`
	After  FlowTrack  `yaml:"after" json:"after"`
}

// FlowTrack is the second row of a flow: what follows from the first.
type FlowTrack struct {
	Title   string     `yaml:"title" json:"title"`
	Note    string     `yaml:"note" json:"note"`
	Ordered *bool      `yaml:"ordered" json:"ordered,omitempty"` // false: outcomes side by side, no arrows
	Steps   []FlowStep `yaml:"steps" json:"steps"`
}

// FlowStep is one box: who acts (Where) and what happens.
type FlowStep struct {
	Where string `yaml:"where" json:"where"` // you, tool, repo or ci
	Title string `yaml:"title" json:"title"`
	Short string `yaml:"short" json:"short"`
	Text  string `yaml:"text" json:"text"`
}

var flowModules = []string{"generate", "assess", "modernize", "migrate"}

// Flows lists the four modules' flows, in module order.
func (c *Catalog) Flows() ([]ModuleFlow, error) {
	var f struct {
		Flows []ModuleFlow `yaml:"flows"`
	}
	if err := readYAMLStrict(c.fsys, "flows.yaml", &f); err != nil {
		return nil, err
	}
	if len(f.Flows) != len(flowModules) {
		return nil, fmt.Errorf("flows.yaml: want one flow for each of %v, got %d", flowModules, len(f.Flows))
	}
	for i, fl := range f.Flows {
		if fl.Module != flowModules[i] {
			return nil, fmt.Errorf("flows.yaml: flow %d is for %q, want %q", i+1, fl.Module, flowModules[i])
		}
		if fl.Title == "" || fl.Reads == "" || fl.Writes == "" || fl.Never == "" || fl.After.Title == "" || fl.After.Note == "" || len(fl.Steps) == 0 || len(fl.After.Steps) == 0 {
			return nil, fmt.Errorf("flows.yaml: %s needs a title, reads, writes, never, steps and an after track", fl.Module)
		}
		for _, st := range append(append([]FlowStep(nil), fl.Steps...), fl.After.Steps...) {
			switch st.Where {
			case "you", "tool", "repo", "ci":
			default:
				return nil, fmt.Errorf("flows.yaml: %s step %q: unknown where %q", fl.Module, st.Title, st.Where)
			}
			if st.Title == "" || st.Short == "" || st.Text == "" {
				return nil, fmt.Errorf("flows.yaml: %s step %q needs a title, short and text", fl.Module, st.Title)
			}
		}
	}
	return f.Flows, nil
}
