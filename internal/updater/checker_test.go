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
	}
	for _, tc := range cases {
		if got := IsNewer(tc.current, tc.latest); got != tc.want {
			t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestCheckGitHubRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.6.0","html_url":"https://github.com/gpereira12/drydock/releases/tag/v0.6.0","body":"New features"}`))
	}))
	defer srv.Close()

	info := Check(context.Background(), srv.URL, "0.5.1")
	if !info.Available || info.LatestVersion != "0.6.0" || info.ReleaseURL == "" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}
}
