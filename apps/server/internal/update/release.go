package update

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"

	"e-drive/internal/domain"
)

// Release is the content of the release.json asset of a GitHub release.
type Release struct {
	Version string                   `json:"version"`
	Binary  map[string]BinaryRelease `json:"binary"`
	// MinImage is the oldest image that can run this binary; MinApp the oldest mobile app the server still serves.
	MinImage string `json:"min_image"`
	MinApp   string `json:"min_app"`
	// API is the version number of the HTTP API.
	API int `json:"api"`
}

// BinaryRelease describes the binary of one platform ("linux-arm64", "linux-amd64").
type BinaryRelease struct {
	SHA256 string `json:"sha256"`
}

// maxReleaseJSON bounds the size of release.json.
const maxReleaseJSON = 64 << 10

// ParseRelease decodes and validates a release.json.
func ParseRelease(data []byte) (Release, error) {
	var r Release
	if len(data) > maxReleaseJSON {
		return r, fmt.Errorf("release.json is too large: %w", domain.ErrInvalid)
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return Release{}, fmt.Errorf("release.json: %v: %w", err, domain.ErrInvalid)
	}
	v, err := ParseSemver(r.Version)
	if err != nil {
		return Release{}, fmt.Errorf("release.json version: %w", err)
	}
	r.Version = v.String()
	for _, f := range []struct {
		name string
		val  *string
	}{{"min_image", &r.MinImage}, {"min_app", &r.MinApp}} {
		if *f.val == "" {
			*f.val = "0.0.0"
		}
		m, err := ParseSemver(*f.val)
		if err != nil {
			return Release{}, fmt.Errorf("release.json %s: %w", f.name, err)
		}
		*f.val = m.String()
	}
	for platform, b := range r.Binary {
		sum := strings.ToLower(b.SHA256)
		if raw, err := hex.DecodeString(sum); err != nil || len(raw) != 32 {
			return Release{}, fmt.Errorf("release.json: bad sha256 for %s: %w", platform, domain.ErrInvalid)
		}
		r.Binary[platform] = BinaryRelease{SHA256: sum}
	}
	return r, nil
}

// githubRelease is the part of the GitHub API answer that is used.
type githubRelease struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
		Size int64  `json:"size"`
	} `json:"assets"`
}
