package scanner

import (
	"testing"

	"gitprot/internal/model"
)

func TestSuggestRole(t *testing.T) {
	cases := map[string]string{
		"consultapbm-api":       "API",
		"consultapbm-app":       "App",
		"consultapbm-admin-app": "App",
		"pharmus-cadadm":        "Admin",
		"rm_platform_agent":     "Agent",
		"meu-projeto-issues":    "Issues",
		"sem-papel":             "",
	}
	for name, want := range cases {
		if got := SuggestRole(name); got != want {
			t.Errorf("SuggestRole(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestApplyGroupSuggestions(t *testing.T) {
	repos := []model.ScannedRepo{
		{Name: "consultapbm-api"},
		{Name: "consultapbm-app"},
		{Name: "consultapbm-admin-app"},
		{Name: "rm_platform"},
		{Name: "rm_platform_api"},
		{Name: "rm_platform_agent"},
		{Name: "iERP"},
		{Name: "iERP-Central"},
		{Name: "standalone"},
	}

	applyGroupSuggestions(repos)

	want := map[string]string{
		"consultapbm-api":       "consultapbm",
		"consultapbm-app":       "consultapbm",
		"consultapbm-admin-app": "consultapbm",
		"rm_platform":           "rm_platform",
		"rm_platform_api":       "rm_platform",
		"rm_platform_agent":     "rm_platform",
		"iERP":                  "iERP",
		"iERP-Central":          "iERP",
		"standalone":            "standalone",
	}

	for _, r := range repos {
		if r.SuggestedGroup != want[r.Name] {
			t.Errorf("repo %q grouped as %q, want %q", r.Name, r.SuggestedGroup, want[r.Name])
		}
	}
}

func TestSanitizeRemoteURL(t *testing.T) {
	cases := map[string]string{
		"https://user:ghp_secret123@github.com/org/repo.git": "https://github.com/org/repo.git",
		"https://ghp_onlytoken@github.com/org/repo.git":      "https://github.com/org/repo.git",
		"ssh://git:pass@github.com/org/repo.git":             "ssh://git@github.com/org/repo.git",
		"git@github.com:org/repo.git":                        "git@github.com:org/repo.git",
		"https://github.com/org/repo.git":                    "https://github.com/org/repo.git",
	}
	for raw, want := range cases {
		if got := SanitizeRemoteURL(raw); got != want {
			t.Errorf("SanitizeRemoteURL(%q) = %q, want %q", raw, got, want)
		}
	}
}
