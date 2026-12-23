package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ProofFile is the catalogue file with the evidence of the recorded runs.
const ProofFile = "proof.yaml"

// Proof is the evidence of one recorded run (Verification with the same ID),
// read from the CI system after it passed: what the UI's proof page shows.
type Proof struct {
	ID string `yaml:"id" json:"id"`
	// TemplateSet and Date are the run's: when a newer run is recorded under
	// the same ID, this evidence is of the old one and is left out.
	TemplateSet string          `yaml:"template_set" json:"-"`
	Date        string          `yaml:"date" json:"-"`
	Runs        []ProofRun      `yaml:"runs" json:"runs,omitempty"`
	Signature   *ProofSignature `yaml:"signature" json:"signature,omitempty"` // nil: the run signed nothing
	Deploys     []ProofDeploy   `yaml:"deploys" json:"deploys,omitempty"`
	Shots       []ProofShot     `yaml:"shots" json:"shots,omitempty"`
	Missing     []string        `yaml:"missing" json:"missing,omitempty"` // evidence that could not be kept, and why
}

// ProofRun is one CI or CD run and its jobs, in pipeline order.
type ProofRun struct {
	Title   string     `yaml:"title" json:"title"`
	Number  string     `yaml:"number" json:"number,omitempty"`
	Started string     `yaml:"started" json:"started,omitempty"` // RFC 3339, UTC
	Seconds int        `yaml:"seconds" json:"seconds,omitempty"`
	Attempt int        `yaml:"attempt" json:"attempt,omitempty"` // set when an earlier attempt of the same run failed
	Jobs    []ProofJob `yaml:"jobs" json:"jobs"`
}

// ProofJob is a job that passed, or that the run skipped on purpose.
type ProofJob struct {
	Name    string `yaml:"name" json:"name"`
	Seconds int    `yaml:"seconds" json:"seconds,omitempty"`
	Skipped bool   `yaml:"skipped" json:"skipped,omitempty"`
}

// ProofSignature is what was signed, with what, and where it was checked.
type ProofSignature struct {
	Kind       string `yaml:"kind" json:"kind"`               // image or package
	Digest     string `yaml:"digest" json:"digest,omitempty"` // empty: not kept (say so in Missing)
	SignedWith string `yaml:"signed_with" json:"signed_with"`
	Verified   string `yaml:"verified" json:"verified"`
}

// ProofDeploy is one environment. Answer is the HTTP status its smoke test
// got; 0 when the target has no address to test.
type ProofDeploy struct {
	Env    string `yaml:"env" json:"env"`
	Answer int    `yaml:"answer" json:"answer,omitempty"`
}

// ProofShot is a screenshot in web/public/proof.
type ProofShot struct {
	File    string `yaml:"file" json:"file"`
	Caption string `yaml:"caption" json:"caption"`
}

var (
	proofFile   = regexp.MustCompile(`^[a-z0-9-]+\.webp$`)
	proofDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Proofs returns the evidence of the runs in verification.yaml as they are
// recorded now. A run recorded again since its evidence was collected has none.
func (c *Catalog) Proofs() ([]Proof, error) {
	proofs, err := c.proofs()
	return slices.Clone(proofs), err
}

func (c *Catalog) loadProofs() ([]Proof, error) {
	var doc struct {
		Proofs []Proof `yaml:"proofs"`
	}
	if err := readYAMLStrict(c.fsys, ProofFile, &doc); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	runs, err := c.LoadVerifications()
	if err != nil {
		return nil, err
	}
	recorded := make(map[string]*Verification, len(runs))
	for i := range runs {
		recorded[runs[i].ID] = &runs[i]
	}
	seen := map[string]bool{}
	out := make([]Proof, 0, len(doc.Proofs))
	for _, p := range doc.Proofs {
		if err := p.check(); err != nil {
			return nil, fmt.Errorf("%s: %s: %w", ProofFile, p.ID, err)
		}
		v := recorded[p.ID]
		if v == nil {
			return nil, fmt.Errorf("%s: %s is not a run in %s", ProofFile, p.ID, VerificationFile)
		}
		if seen[p.ID] {
			return nil, fmt.Errorf("%s: %s is listed twice", ProofFile, p.ID)
		}
		seen[p.ID] = true
		if v.TemplateSet == p.TemplateSet && v.Date == p.Date {
			out = append(out, p)
		}
	}
	return out, nil
}

func (p *Proof) check() error {
	if len(p.Shots) == 0 && len(p.Missing) == 0 {
		return errors.New("has no screenshot: say why under missing")
	}
	for _, r := range p.Runs {
		if r.Title == "" || len(r.Jobs) == 0 {
			return errors.New("every run needs a title and its jobs")
		}
		if r.Started != "" {
			if t, err := time.Parse(time.RFC3339, r.Started); err != nil || !strings.HasSuffix(r.Started, "Z") || t.IsZero() {
				return fmt.Errorf("started %q is not a UTC time like 2026-12-23T01:59:57Z", r.Started)
			}
		}
	}
	if s := p.Signature; s != nil {
		if (s.Kind != "image" && s.Kind != "package") || s.SignedWith == "" || s.Verified == "" {
			return errors.New("signature needs a kind (image or package), signed_with and verified")
		}
		if s.Digest != "" && !proofDigest.MatchString(s.Digest) {
			return fmt.Errorf("digest %q is not sha256:<64 hex digits>", s.Digest)
		}
	}
	for _, s := range p.Shots {
		if !proofFile.MatchString(s.File) || s.Caption == "" {
			return fmt.Errorf("screenshot %q needs a caption and a name like github-actions-ecs-ci.webp", s.File)
		}
	}
	return nil
}
