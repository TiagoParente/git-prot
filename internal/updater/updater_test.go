package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.1.0", 1},
		{"v0.2.0", "0.1.9", 1},
		{"0.1.0", "0.1.0", 0},
		{"0.1.0", "0.2.0", -1},
		{"1.0.0", "1.0.0-rc.1", 1},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0-beta.2", "1.0.0-beta.1", 1},
	}
	for _, tc := range tests {
		got, err := CompareVersions(tc.a, tc.b)
		if err != nil {
			t.Fatalf("CompareVersions(%q, %q) unexpected err: %v", tc.a, tc.b, err)
		}
		if got != tc.want {
			t.Fatalf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestParseChecksum(t *testing.T) {
	sum := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	payload := []byte(sum + "  dist/gitprot_0.2.0_amd64.deb\n")
	got, err := ParseChecksum(payload, "gitprot_0.2.0_amd64.deb")
	if err != nil {
		t.Fatalf("ParseChecksum: %v", err)
	}
	if got != sum {
		t.Fatalf("got %s, want %s", got, sum)
	}
	if _, err := ParseChecksum(payload, "missing.deb"); err == nil {
		t.Fatalf("expected error for missing file")
	}
}

func TestIsAllowedGitHubURL(t *testing.T) {
	if !isAllowedGitHubURL("https://github.com/TiagoParente/git-prot/releases/download/v0.2.0/gitprot_0.2.0_amd64.deb") {
		t.Fatalf("expected github.com https URL to be allowed")
	}
	if isAllowedGitHubURL("http://github.com/TiagoParente/git-prot") {
		t.Fatalf("expected http URL to be rejected")
	}
	if isAllowedGitHubURL("https://evil.example.com/gitprot.deb") {
		t.Fatalf("expected external host to be rejected")
	}
}

func TestCheckLatestFromMockServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(ghRelease{
			TagName: "v0.2.0",
			HTMLURL: "https://github.com/TiagoParente/git-prot/releases/tag/v0.2.0",
			Body:    "Novidades",
			Assets: []ghReleaseAsset{
				{
					Name:               "gitprot_0.2.0_amd64.deb",
					BrowserDownloadURL: "https://github.com/TiagoParente/git-prot/releases/download/v0.2.0/gitprot_0.2.0_amd64.deb",
				},
				{
					Name:               "SHA256SUMS.txt",
					BrowserDownloadURL: "https://github.com/TiagoParente/git-prot/releases/download/v0.2.0/SHA256SUMS.txt",
				},
			},
		})
	}))
	defer srv.Close()

	client := &Client{
		httpClient: srv.Client(),
		apiURL:     srv.URL,
		arch:       "amd64",
	}
	info, err := client.CheckLatest(context.Background(), "0.1.0")
	if err != nil {
		t.Fatalf("CheckLatest: %v", err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "0.2.0" {
		t.Fatalf("unexpected UpdateInfo: %+v", info)
	}
	if info.AssetName != "gitprot_0.2.0_amd64.deb" || info.ChecksumsURL == "" {
		t.Fatalf("expected deb asset and checksums URL, got %+v", info)
	}
}
