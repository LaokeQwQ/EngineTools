package update

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIsNewer(t *testing.T) {
	cases := []struct {
		name   string
		remote string
		local  string
		want   bool
	}{
		{"newer patch", "v1.9.1", "1.9.0", true},
		{"same version", "v1.9.0", "1.9.0", false},
		{"older remote", "v1.8.0", "1.9.0", false},
		{"stable after preview", "v1.9.0", "1.9.0 Preview", true},
		{"preview after stable", "v1.9.0-preview", "1.9.0", false},
		{"same preview", "v1.9.0-preview", "1.9.0 Preview", false},
		{"newer preview", "v1.10.0-preview", "1.9.0 Preview", true},
		{"uppercase V prefix", "V1.9.1", "v1.9.0", true},
		{"surrounding whitespace", "  v1.9.2  ", " 1.9.1 ", true},
		{"4-part version newer than 3-part", "v1.9.2.1", "1.9.2", true},
		{"4-part version equal to 3-part with zero", "v1.9.2.0", "1.9.2", false},
		{"4-part version comparison", "1.9.2.10", "1.9.2.2", true},
		{"build metadata ignored on equal release", "v1.9.0+build.123", "1.9.0", false},
		{"build metadata stripped before prerelease", "v1.9.0-preview.2+sha.abc", "1.9.0-preview.1+sha.def", true},
		{"prerelease numeric increment", "v1.9.0-preview.2", "1.9.0-preview.1", true},
		{"prerelease numeric double digit", "v1.9.0-preview.10", "1.9.0-preview.2", true},
		{"prerelease downgrade", "v1.9.0-preview.1", "1.9.0-preview.2", false},
		{"prerelease lexical rc > beta", "v1.9.0-rc.1", "1.9.0-beta.9", true},
		{"prerelease extra field higher precedence", "v1.9.0-preview.1", "1.9.0-preview", true},
		{"stable with build metadata beats preview", "v1.9.0+20261206", "1.9.0-preview.1", true},
	}
	for _, c := range cases {
		if got := isNewer(c.remote, c.local); got != c.want {
			t.Errorf("%s: isNewer(%q, %q) = %v, want %v", c.name, c.remote, c.local, got, c.want)
		}
	}
}

func TestValidateReleaseURL(t *testing.T) {
	allowed := []string{
		"https://github.com/LaokeQwQ/EngineTools/releases/tag/v1.9.1",
		"https://git.laoker.cc/Laoke/EngineTools/releases/tag/v1.9.1",
		"https://GITHUB.COM/LaokeQwQ/EngineTools/releases/latest",
		"  https://git.laoker.cc/Laoke/EngineTools/releases/tag/v2.0.0  ",
	}
	for _, raw := range allowed {
		if !ValidateReleaseURL(raw) {
			t.Errorf("ValidateReleaseURL(%q) = false, want true", raw)
		}
	}

	disallowed := []string{
		"",
		"http://github.com/LaokeQwQ/EngineTools/releases/tag/v1.9.1",
		"http://git.laoker.cc/Laoke/EngineTools/releases/tag/v1.9.1",
		"javascript:alert(1)",
		"file:///C:/Windows/System32/cmd.exe",
		"https://evil.example/LaokeQwQ/EngineTools/releases",
		"https://github.com/LaokeQwQ/EngineToolsEvil/releases",
		"https://github.com/OtherUser/EngineTools/releases",
		"https://github.com/LaokeQwQ/EngineTools/../../OtherUser/Evil",
		"https://user:pass@github.com/LaokeQwQ/EngineTools/releases",
		"https://github.com:8443/LaokeQwQ/EngineTools/releases",
		`https://github.com/LaokeQwQ/EngineTools\..\..\evil`,
		`https://github.com/LaokeQwQ/EngineTools/%5c..%5cevil`,
		`https://github.com/LaokeQwQ/EngineTools/%5Cevil`,
	}
	for _, raw := range disallowed {
		if ValidateReleaseURL(raw) {
			t.Errorf("ValidateReleaseURL(%q) = true, want false", raw)
		}
	}
}

func TestCheckUpdateFallbacksAndLimits(t *testing.T) {
	validGHJSON := `{"tag_name":"v1.9.1","name":"1.9.1","html_url":"https://github.com/LaokeQwQ/EngineTools/releases/tag/v1.9.1"}`

	t.Run("empty tag_name triggers fallback to GitHub", func(t *testing.T) {
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"tag_name":"","html_url":"https://git.laoker.cc/Laoke/EngineTools/releases/tag/v1.9.1"}`)
		}))
		defer primary.Close()

		fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, validGHJSON)
		}))
		defer fallback.Close()

		rel, hasUpdate, err := checkUpdateFromEndpoints(primary.Client(), "1.9.0", primary.URL, fallback.URL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !hasUpdate || rel.TagName != "v1.9.1" {
			t.Fatalf("got rel=%+v hasUpdate=%v, want v1.9.1 update", rel, hasUpdate)
		}
	})

	t.Run("malicious javascript html_url triggers fallback to GitHub", func(t *testing.T) {
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, `{"tag_name":"v9.9.9","html_url":"javascript:alert(1)"}`)
		}))
		defer primary.Close()

		fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, validGHJSON)
		}))
		defer fallback.Close()

		rel, hasUpdate, err := checkUpdateFromEndpoints(primary.Client(), "1.9.0", primary.URL, fallback.URL)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !hasUpdate || rel.HTMLURL != "https://github.com/LaokeQwQ/EngineTools/releases/tag/v1.9.1" {
			t.Fatalf("expected fallback release, got %+v", rel)
		}
	})

	t.Run("oversized body rejected and dual errors joined", func(t *testing.T) {
		primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte(strings.Repeat("a", maxReleaseBodyBytes+10)))
		}))
		defer primary.Close()

		fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}))
		defer fallback.Close()

		_, _, err := checkUpdateFromEndpoints(primary.Client(), "1.9.0", primary.URL, fallback.URL)
		if err == nil {
			t.Fatal("expected error when both sources fail")
		}
		msg := err.Error()
		if !strings.Contains(msg, "forgejo:") || !strings.Contains(msg, "github:") || !strings.Contains(msg, "exceeded") {
			t.Fatalf("expected joined forgejo + github errors, got: %s", msg)
		}
	})
}
