package engine

import (
	"slices"
	"strings"
	"testing"
)

// A run holds over a refreshed build of the same base image and names the
// tested one; any other difference makes it an older version.
func TestBaseImageRefreshKeepsRun(t *testing.T) {
	c := loadCat(t)
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	files := func(uv, node, scanner, run string) []File {
		return []File{
			{Path: "Dockerfile", Content: []byte("FROM ghcr.io/astral-sh/uv:" + uv + " AS build\nFROM mirror.example.com/hub/library/node:" + node + "\n")},
			{Path: "ci.yml", Content: []byte("image: docker.io/library/docker:" + scanner + "\nrun: " + run + "\n")},
			{Path: "NEXT_STEPS.md", Content: []byte("docker.io/library/python:3.12@sha256:" + a)},
		}
	}
	uv, node, docker := "0.13.13-python3.13-trixie-slim@sha256:", "24-trixie-slim@sha256:", "29.10.1-cli@sha256:"
	var v Verification
	c.SetOutput(&v, files(uv+a, node+a, docker+a, "build"))
	if want := []string{"ghcr.io/astral-sh/uv:" + uv + a, "mirror.example.com/hub/library/node:" + node + a}; !slices.Equal(v.BaseImages, want) {
		t.Fatalf("base images %q, want %q", v.BaseImages, want)
	}
	for _, tc := range []struct {
		name      string
		files     []File
		current   bool
		refreshed int
	}{
		{"same files", files(uv+a, node+a, docker+a, "build"), true, 0},
		{"new digest", files(uv+a, node+b, docker+a, "build"), true, 1},
		{"new patch version", files("0.13.14-python3.13-trixie-slim@sha256:"+b, node+b, docker+a, "build"), true, 2},
		{"new minor version", files("0.14.0-python3.13-trixie-slim@sha256:"+b, node+a, docker+a, "build"), false, 0},
		{"new major version", files(uv+a, "26-trixie-slim@sha256:"+b, docker+a, "build"), false, 0},
		{"another variant", files(uv+a, "24-bookworm-slim@sha256:"+b, docker+a, "build"), false, 0},
		{"another runtime version", files("0.13.13-python3.14-trixie-slim@sha256:"+b, node+a, docker+a, "build"), false, 0},
		{"tool image refreshed", files(uv+a, node+a, docker+b, "build"), false, 0},
		{"digest removed", files(uv+a, "24-trixie-slim", docker+a, "build"), false, 0},
		{"pipeline changed too", files(uv+a, node+b, docker+a, "build --strict"), false, 0},
	} {
		current, r := c.holds(&v, tc.files)
		if current != tc.current || len(r) != tc.refreshed {
			t.Errorf("%s: current %v with %d refreshed images, want %v with %d", tc.name, current, len(r), tc.current, tc.refreshed)
		}
	}
	_, r := c.holds(&v, files(uv+a, node+b, docker+a, "build"))
	if len(r) != 1 || !strings.HasSuffix(r[0].Tested, a) || !strings.HasSuffix(r[0].Now, b) {
		t.Errorf("the badge must name the tested image and the current one: %+v", r)
	}
	// A run recorded before base images were kept only holds on the same files.
	v.BaseFingerprint = ""
	if current, _ := c.holds(&v, files(uv+a, node+b, docker+a, "build")); current {
		t.Error("a run without its base images cannot be compared: it must read older version")
	}
}
