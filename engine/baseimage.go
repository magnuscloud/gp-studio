package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strings"
)

// ImageRefresh is a base image that was rebuilt since a run: the build the
// run tested, and the build the templates pin now.
type ImageRefresh struct {
	Tested string `json:"tested"`
	Now    string `json:"now"`
}

var (
	pinnedImage = regexp.MustCompile(`([a-z0-9][a-z0-9._:/-]*):([A-Za-z0-9_][A-Za-z0-9_.-]*)@sha256:[0-9a-f]{64}`)
	tagPatch    = regexp.MustCompile(`^(v?[0-9]+\.[0-9]+)\.[0-9]+`)
)

// baseImage reports whether repo is one of the catalogue's base images,
// also when it is pulled through a company mirror (another host and prefix).
func (c *Catalog) baseImage(repo string) bool {
	for _, p := range c.Tools.BaseImages {
		if _, path, ok := strings.Cut(p.Image, "/"); repo == p.Image || (ok && strings.HasSuffix(repo, "/"+path)) {
			return true
		}
	}
	return false
}

// sameImage is a pinned base image without what a refresh changes: the
// digest and the patch version. The repository, the major and minor version
// and the variant (such as -trixie-slim) stay.
func sameImage(ref string) string {
	m := pinnedImage.FindStringSubmatch(ref)
	if m == nil {
		return ref
	}
	return m[1] + ":" + tagPatch.ReplaceAllString(m[2], "$1")
}

// BaseFingerprint is OutputFingerprint with every base image reduced to
// sameImage, and the exact base images the files use. Two outputs with the
// same BaseFingerprint differ at most in refreshed base images. Images of
// tools the pipeline runs (scanners, Docker) are not base images: a change
// to one of those changes this fingerprint too.
func (c *Catalog) BaseFingerprint(files []File) (string, []string) {
	var images []string
	masked := make([]File, 0, len(files))
	for _, f := range files {
		if !fingerprinted(f.Path) {
			continue
		}
		f.Content = pinnedImage.ReplaceAllFunc(f.Content, func(b []byte) []byte {
			ref := string(b)
			if !c.baseImage(pinnedImage.FindStringSubmatch(ref)[1]) {
				return b
			}
			if !slices.Contains(images, ref) {
				images = append(images, ref)
			}
			return []byte(sameImage(ref))
		})
		masked = append(masked, f)
	}
	slices.Sort(images)
	sum := sha256.Sum256([]byte("base images\x00" + OutputFingerprint(masked)))
	return hex.EncodeToString(sum[:]), images
}

// refreshed pairs each tested base image that is no longer pinned with the
// build of the same image that is.
func refreshed(tested, now []string) []ImageRefresh {
	var out []ImageRefresh
	for _, t := range tested {
		if slices.Contains(now, t) {
			continue
		}
		for _, n := range now {
			if sameImage(n) == sameImage(t) {
				out = append(out, ImageRefresh{Tested: t, Now: n})
				break
			}
		}
	}
	return out
}

// holds compares a run with the files its settings give today. The run is
// current when they are the files that were tested, or when only base images
// were refreshed since; those are returned, so that badges can name them.
func (c *Catalog) holds(v *Verification, files []File) (bool, []ImageRefresh) {
	if OutputFingerprint(files) == v.Fingerprint {
		return true, nil
	}
	if v.BaseFingerprint == "" {
		return false, nil
	}
	fp, now := c.BaseFingerprint(files)
	if fp != v.BaseFingerprint {
		return false, nil
	}
	r := refreshed(v.BaseImages, now)
	// Without the tested image to name, the badge could not say what ran.
	return len(r) > 0, r
}

// SetOutput records what a run tested: the fingerprints of its files and
// their base images.
func (c *Catalog) SetOutput(v *Verification, files []File) {
	v.Fingerprint = OutputFingerprint(files)
	v.BaseFingerprint, v.BaseImages = c.BaseFingerprint(files)
}
