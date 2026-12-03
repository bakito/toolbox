package github

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-resty/resty/v2"
)

type route struct {
	status int
	body   string
}

// withServer points the github api url patterns to a local test server serving the given routes.
func withServer(t *testing.T, routes map[string]route) (*[]*http.Request, *resty.Client) {
	t.Helper()
	var requests []*http.Request
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r)
		key := r.URL.Path
		if r.URL.RawQuery != "" {
			key += "?" + r.URL.RawQuery
		}
		rt, ok := routes[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if rt.status != 0 {
			w.WriteHeader(rt.status)
		}
		_, _ = w.Write([]byte(rt.body))
	}))
	t.Cleanup(ts.Close)

	orig := []string{releaseURLPattern, latestReleaseURLPattern, latestTagURLPattern, releasesURLPattern}
	t.Cleanup(func() {
		releaseURLPattern, latestReleaseURLPattern, latestTagURLPattern, releasesURLPattern = orig[0], orig[1], orig[2], orig[3]
	})
	releaseURLPattern = ts.URL + "/repos/%s/releases/tags/%s"
	latestReleaseURLPattern = ts.URL + "/repos/%s/releases/latest"
	latestTagURLPattern = ts.URL + "/repos/%s/tags"
	releasesURLPattern = ts.URL + "/repos/%s/releases?per_page=100"

	t.Setenv(EnvGithubToken, "")
	return &requests, resty.New()
}

func TestLatestRelease(t *testing.T) {
	t.Run("latest release", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases/latest": {body: `{"tag_name":"v1.2.3","assets":[{"name":"r-linux-amd64"}]}`},
		})
		ghr, err := LatestRelease(client, "o/r", "", true, "")
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v1.2.3" || len(ghr.Assets) != 1 {
			t.Errorf("unexpected release %+v", ghr)
		}
	})

	t.Run("fallback to tags without release", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/tags": {body: `[{"name":"v1.0.0"},{"name":"v1.10.0"},{"name":"v2.0.0-rc1"},{"name":"v1.9.0"}]`},
		})
		ghr, err := LatestRelease(client, "o/r", "", true, "")
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v1.10.0" {
			t.Errorf("tag = %q, want v1.10.0", ghr.TagName)
		}
	})

	t.Run("fallback to tags for non semver release", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases/latest": {body: `{"tag_name":"nightly"}`},
			"/repos/o/r/tags":            {body: `[{"name":"v0.1.0"}]`},
		})
		ghr, err := LatestRelease(client, "o/r", "", true, "")
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v0.1.0" {
			t.Errorf("tag = %q, want v0.1.0", ghr.TagName)
		}
	})

	t.Run("release pattern", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases?per_page=100": {body: `[
				{"tag_name":"v2.0.0"},
				{"tag_name":"v1.5.0","prerelease":true},
				{"tag_name":"v1.4.0"},
				{"tag_name":"v1.3.0"}
			]`},
		})
		ghr, err := LatestRelease(client, "o/r", "", true, `^v1\.`)
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v1.4.0" {
			t.Errorf("tag = %q, want v1.4.0", ghr.TagName)
		}
	})

	t.Run("toolbox uses default pattern", func(t *testing.T) {
		requests, client := withServer(t, map[string]route{
			"/repos/bakito/toolbox/releases?per_page=100": {body: `[{"tag_name":"v1.0.0"}]`},
		})
		ghr, err := LatestRelease(client, "bakito/toolbox", "", true, "")
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v1.0.0" || !strings.Contains((*requests)[0].URL.String(), "per_page") {
			t.Errorf("unexpected release %q / request %v", ghr.TagName, (*requests)[0].URL)
		}
	})

	t.Run("invalid pattern", func(t *testing.T) {
		_, client := withServer(t, nil)
		if _, err := LatestRelease(client, "o/r", "", true, "("); err == nil {
			t.Fatal("expected error for invalid pattern")
		}
	})

	t.Run("api error", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases/latest": {status: http.StatusForbidden, body: `{"message":"API rate limit exceeded"}`},
		})
		_, err := LatestRelease(client, "o/r", "", true, "")
		if err == nil || !strings.Contains(err.Error(), "rate limit") {
			t.Fatalf("expected rate limit error, got %v", err)
		}
	})

	t.Run("tag api error names the tag url", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/tags": {status: http.StatusInternalServerError, body: `{"message":"boom"}`},
		})
		_, err := LatestRelease(client, "o/r", "", true, "")
		if err == nil || !strings.Contains(err.Error(), "/repos/o/r/tags") {
			t.Fatalf("expected error naming the tags url, got %v", err)
		}
	})

	t.Run("token from config", func(t *testing.T) {
		requests, client := withServer(t, map[string]route{
			"/repos/o/r/releases/latest": {body: `{"tag_name":"v1.0.0"}`},
		})
		if _, err := LatestRelease(client, "o/r", "cfg-token", true, ""); err != nil {
			t.Fatal(err)
		}
		if got := (*requests)[0].Header.Get("Authorization"); got != "Bearer cfg-token" {
			t.Errorf("Authorization = %q", got)
		}
	})

	t.Run("token from env", func(t *testing.T) {
		requests, client := withServer(t, map[string]route{
			"/repos/o/r/releases/latest": {body: `{"tag_name":"v1.0.0"}`},
		})
		t.Setenv(EnvGithubToken, "env-token")
		if _, err := LatestRelease(client, "o/r", "", false, ""); err != nil {
			t.Fatal(err)
		}
		if got := (*requests)[0].Header.Get("Authorization"); got != "Bearer env-token" {
			t.Errorf("Authorization = %q", got)
		}
	})
}

func TestRelease(t *testing.T) {
	t.Run("release by tag", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases/tags/v1.0.0": {body: `{"tag_name":"v1.0.0"}`},
		})
		ghr, err := Release(client, "o/r", "v1.0.0", "", true)
		if err != nil {
			t.Fatal(err)
		}
		if ghr.TagName != "v1.0.0" {
			t.Errorf("tag = %q", ghr.TagName)
		}
	})

	t.Run("missing release", func(t *testing.T) {
		_, client := withServer(t, nil)
		_, err := Release(client, "o/r", "v9.9.9", "", true)
		if err == nil || !strings.Contains(err.Error(), "404") {
			t.Fatalf("expected 404 error, got %v", err)
		}
	})

	t.Run("tag api error", func(t *testing.T) {
		_, client := withServer(t, map[string]route{
			"/repos/o/r/releases/tags/v1.0.0": {body: `{}`},
			"/repos/o/r/tags":                 {status: http.StatusForbidden, body: `{"message":"API rate limit exceeded"}`},
		})
		if _, err := Release(client, "o/r", "v1.0.0", "", true); err == nil {
			t.Fatal("expected error when tags can not be read")
		}
	})
}

func TestTokenSet(t *testing.T) {
	t.Setenv(EnvGithubToken, "")
	if TokenSet("") {
		t.Error("no token expected")
	}
	if !TokenSet("x") {
		t.Error("config token expected")
	}
	t.Setenv(EnvGithubToken, "  ")
	if TokenSet("") {
		t.Error("blank env token must not count")
	}
	t.Setenv(EnvGithubToken, "y")
	if !TokenSet("") {
		t.Error("env token expected")
	}
}

func TestURLs(t *testing.T) {
	for name, got := range map[string]string{
		"latestReleaseURL": latestReleaseURL(""),
		"releasesURL":      releasesURL(""),
		"releaseURL":       releaseURL("", "v1"),
		"latestTagURL":     latestTagURL(""),
	} {
		if got != "" {
			t.Errorf("%s with empty repo = %q, want empty", name, got)
		}
	}
}
