package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"time"
)

const (
	forgejoAPI          = "https://git.laoker.cc/api/v1/repos/Laoke/EngineTools/releases/latest"
	githubAPI           = "https://api.github.com/repos/LaokeQwQ/EngineTools/releases/latest"
	timeout             = 5 * time.Second
	maxReleaseBodyBytes = 1 << 20 // 1 MiB
)

type Release struct {
	TagName string `json:"tag_name"`
	Name    string `json:"name"`
	Body    string `json:"body"`
	HTMLURL string `json:"html_url"`
}

// ValidateReleaseURL verifies that raw is an HTTPS URL pointing strictly under
// one of the two official EngineTools repository prefixes.
func ValidateReleaseURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.Contains(trimmed, `\`) {
		return false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if !strings.EqualFold(u.Scheme, "https") || u.User != nil || u.Opaque != "" {
		return false
	}
	if strings.Contains(u.Path, `\`) || strings.Contains(u.RawPath, `\`) || strings.Contains(strings.ToLower(u.RawPath), "%5c") {
		return false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == ".." {
			return false
		}
	}
	cleanedPath := path.Clean(u.Path)
	if !strings.HasSuffix(cleanedPath, "/") {
		cleanedPath += "/"
	}

	host := strings.ToLower(u.Host)
	switch host {
	case "git.laoker.cc":
		return strings.HasPrefix(u.Path, "/Laoke/EngineTools/") &&
			strings.HasPrefix(cleanedPath, "/Laoke/EngineTools/")
	case "github.com":
		return strings.HasPrefix(u.Path, "/LaokeQwQ/EngineTools/") &&
			strings.HasPrefix(cleanedPath, "/LaokeQwQ/EngineTools/")
	default:
		return false
	}
}

func CheckUpdate(currentVersion string) (*Release, bool, error) {
	client := &http.Client{Timeout: timeout}
	return checkUpdateFromEndpoints(client, currentVersion, forgejoAPI, githubAPI)
}

func checkUpdateFromEndpoints(client *http.Client, currentVersion, primaryURL, fallbackURL string) (*Release, bool, error) {
	release, primaryErr := fetchReleaseWithClient(client, primaryURL)
	if primaryErr == nil {
		return release, isNewer(release.TagName, currentVersion), nil
	}

	release, fallbackErr := fetchReleaseWithClient(client, fallbackURL)
	if fallbackErr != nil {
		return nil, false, fmt.Errorf("both Forgejo and GitHub failed: %w", errors.Join(
			fmt.Errorf("forgejo: %w", primaryErr),
			fmt.Errorf("github: %w", fallbackErr),
		))
	}

	return release, isNewer(release.TagName, currentVersion), nil
}

func isNewer(remote, local string) bool {
	rv, remotePre := parseVersion(remote)
	lv, localPre := parseVersion(local)
	maxLen := len(rv)
	if len(lv) > maxLen {
		maxLen = len(lv)
	}
	for i := 0; i < maxLen; i++ {
		var rn, ln int
		if i < len(rv) {
			rn = rv[i]
		}
		if i < len(lv) {
			ln = lv[i]
		}
		if rn > ln {
			return true
		}
		if rn < ln {
			return false
		}
	}

	if remotePre == "" && localPre == "" {
		return false
	}
	// The same numeric version is an update when local is prerelease and remote is stable.
	if remotePre == "" {
		return true
	}
	if localPre == "" {
		return false
	}
	return comparePrerelease(remotePre, localPre) > 0
}

func parseVersion(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		v = strings.TrimSpace(v[1:])
	}
	// SemVer 2.0.0: strip +build metadata before extracting -prerelease.
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = strings.TrimSpace(v[:idx])
	}

	prerelease := ""
	if idx := strings.IndexAny(v, "- "); idx >= 0 {
		prerelease = strings.TrimSpace(v[idx+1:])
		v = strings.TrimSpace(v[:idx])
	}

	rawParts := strings.Split(v, ".")
	nums := make([]int, 0, len(rawParts))
	for _, part := range rawParts {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			n = 0
		}
		nums = append(nums, n)
	}
	return nums, prerelease
}

func splitPrerelease(pre string) []string {
	return strings.FieldsFunc(pre, func(r rune) bool {
		return r == '.' || r == '-' || r == ' ' || r == '_'
	})
}

func comparePrerelease(a, b string) int {
	pa := splitPrerelease(a)
	pb := splitPrerelease(b)

	minLen := len(pa)
	if len(pb) < minLen {
		minLen = len(pb)
	}
	for i := 0; i < minLen; i++ {
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil:
			if na > nb {
				return 1
			}
			if na < nb {
				return -1
			}
		case errA == nil && errB != nil:
			// Per SemVer 2.0.0, numeric identifiers have lower precedence than non-numeric.
			return -1
		case errA != nil && errB == nil:
			return 1
		default:
			la := strings.ToLower(pa[i])
			lb := strings.ToLower(pb[i])
			if la > lb {
				return 1
			}
			if la < lb {
				return -1
			}
		}
	}
	if len(pa) > len(pb) {
		return 1
	}
	if len(pa) < len(pb) {
		return -1
	}
	return 0
}

func fetchReleaseWithClient(client *http.Client, apiURL string) (*Release, error) {
	resp, err := client.Get(apiURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("API returned status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxReleaseBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxReleaseBodyBytes {
		return nil, fmt.Errorf("API response exceeded %d bytes", maxReleaseBodyBytes)
	}

	var release Release
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, err
	}

	release.TagName = strings.TrimSpace(release.TagName)
	if release.TagName == "" {
		return nil, fmt.Errorf("release response missing tag_name")
	}

	release.HTMLURL = strings.TrimSpace(release.HTMLURL)
	if !ValidateReleaseURL(release.HTMLURL) {
		return nil, fmt.Errorf("release html_url %q is not an allowed official URL", release.HTMLURL)
	}

	return &release, nil
}
