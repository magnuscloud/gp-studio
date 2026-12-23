package engine

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// GitLab's Docker-in-Docker service shares only the build folder with the job,
// so a temporary folder that a script mounts into a container must be in it.
func TestMountedTempFoldersAreInTheCheckout(t *testing.T) {
	made := regexp.MustCompile(`(?m)^\s*(\w+)=\$\(mktemp -d(.*)\)`)
	checked := 0
	root := os.DirFS("../templates")
	err := fs.WalkDir(root, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".sh.tmpl") {
			return err
		}
		b, err := fs.ReadFile(root, path)
		if err != nil {
			return err
		}
		for _, m := range made.FindAllStringSubmatch(string(b), -1) {
			if !strings.Contains(string(b), `-v "$`+m[1]+`:`) {
				continue
			}
			checked++
			if !strings.Contains(m[2], "$PWD/") {
				t.Errorf("%s mounts $%s into a container but makes it outside the checkout: mktemp -d%s", path, m[1], m[2])
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 8 {
		t.Fatalf("checked only %d scripts; the pattern no longer matches", checked)
	}
}
