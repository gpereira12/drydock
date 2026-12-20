package updater

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestIsNewerSemVer(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    bool
	}{
		{"0.5.1", "0.6.0", true},
		{"0.9.0", "0.10.0", true},
		{"v0.5.1", "v1.0.0", true},
		{"0.5.1", "0.5.1", false},
		{"1.0.0", "0.9.9", false},
		{"1.4.0-rc1", "1.4.1", true},
	}
	for _, tc := range cases {
		if got := IsNewer(tc.current, tc.latest); got != tc.want {
			t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestCheckGitHubRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v2.0.0","html_url":"https://github.com/gpereira12/drydock/releases/tag/v2.0.0","body":"New features"}`))
	}))
	defer srv.Close()

	info := Check(context.Background(), srv.URL, "")
	if !info.Available || info.CurrentVersion != Version || info.LatestVersion != "2.0.0" || info.ReleaseURL == "" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}
}

func TestCheckHandlesErrorsSilently(t *testing.T) {
	errSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer errSrv.Close()

	if info := Check(context.Background(), errSrv.URL, "1.0.0"); info.Available {
		t.Fatalf("expected Available=false on HTTP 500, got %+v", info)
	}

	badJSON := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{invalid"))
	}))
	defer badJSON.Close()

	if info := Check(context.Background(), badJSON.URL, "1.0.0"); info.Available {
		t.Fatalf("expected Available=false on malformed JSON, got %+v", info)
	}
}
