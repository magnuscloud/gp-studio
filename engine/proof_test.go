package engine

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/magnuscloud/assets-gp-studio/templates"
)

const proofDir = "../web/public/proof"

// Every proof belongs to a recorded run, and every screenshot is there, small
// and used. A run recorded after its proof (or without one) is only logged:
// its page shows the recorded facts until the proof is added.
func TestProofs(t *testing.T) {
	c := loadCat(t)
	proofs, err := c.Proofs()
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, p := range proofs {
		have[p.ID] = true
	}
	runs, err := c.LoadVerifications()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range runs {
		if !have[r.ID] {
			t.Logf("%s (template set %s, %s) has no proof in %s yet", r.ID, r.TemplateSet, r.Date, ProofFile)
		}
	}

	var doc struct {
		Proofs []Proof `yaml:"proofs"`
	}
	if err := readYAMLStrict(templates.FS, ProofFile, &doc); err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, p := range doc.Proofs {
		for _, s := range p.Shots {
			used[s.File] = true
			fi, err := os.Stat(filepath.Join(proofDir, s.File))
			if err != nil {
				t.Errorf("%s: %v", p.ID, err)
			} else if fi.Size() > 40<<10 {
				t.Errorf("%s: %s is %d KB, over 40 KB: this repository is cloned by everyone who uses it", p.ID, s.File, fi.Size()>>10)
			}
		}
	}
	files, err := os.ReadDir(proofDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !used[f.Name()] {
			t.Errorf("web/public/proof/%s is not used in %s", f.Name(), ProofFile)
		}
	}
}

// proof.yaml is public: no account or project IDs, emails, host names or links.
func TestProofHasNoPrivateDetails(t *testing.T) {
	b, err := templates.FS.ReadFile(ProofFile)
	if err != nil {
		t.Fatal(err)
	}
	digests := regexp.MustCompile(`sha256:[0-9a-f]{64}`)
	text := digests.ReplaceAllString(string(b), "")
	for what, re := range map[string]string{
		"a 12-digit account ID":   `\b\d{12}\b`,
		"a GUID":                  `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-`,
		"an email address":        `[\w.+-]+@[\w-]+\.\w+`,
		"a link":                  `https?://`,
		"a cloud host name":       `(?i)\b[\w-]+\.(amazonaws\.com|azurecr\.io|azurewebsites\.net|azurecontainerapps\.io|run\.app|pkg\.dev|on\.aws)`,
		"the owner's name or org": `(?i)magnus`,
	} {
		if m := regexp.MustCompile(re).FindString(text); m != "" {
			t.Errorf("%s contains %s: %q", ProofFile, what, m)
		}
	}
}

func TestProofCheck(t *testing.T) {
	ok := Proof{ID: "x", Missing: []string{"why"}}
	if err := ok.check(); err != nil {
		t.Error(err)
	}
	for name, p := range map[string]Proof{
		"no screenshot and no reason":   {ID: "x"},
		"screenshot outside the folder": {ID: "x", Shots: []ProofShot{{File: "../x.webp", Caption: "c"}}},
		"short digest":                  {ID: "x", Missing: []string{"why"}, Signature: &ProofSignature{Kind: "image", Digest: "sha256:abc", SignedWith: "k", Verified: "v"}},
		"local time":                    {ID: "x", Missing: []string{"why"}, Runs: []ProofRun{{Title: "CI", Started: "2026-12-23T01:59:57+05:30", Jobs: []ProofJob{{Name: "j"}}}}},
	} {
		if p.check() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
