package engine

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A Jenkinsfile keeps the indentation of a step's script, so inline Python of
// more than one line must open a block on its first line, or Python stops with
// "unexpected indent".
func TestJenkinsInlinePythonIndentation(t *testing.T) {
	files, err := filepath.Glob("../testdata/cases/*/golden/files/.jenkins/*.Jenkinsfile")
	if err != nil {
		t.Fatal(err)
	}
	inline := regexp.MustCompile(`python3? -c '([^'\n]*)\n( *)`)
	checked := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range inline.FindAllStringSubmatch(strings.ReplaceAll(string(b), "\r\n", "\n"), -1) {
			checked++
			if m[2] != "" && !strings.HasSuffix(m[1], ":") {
				t.Errorf("%s: the Python after %q is indented but no block opens", f, m[1])
			}
		}
	}
	if checked == 0 {
		t.Fatal("no inline Python found in the Jenkins cases; the pattern no longer matches")
	}
}
