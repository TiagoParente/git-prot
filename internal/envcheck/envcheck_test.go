package envcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gitprot/internal/model"
)

func makeRepoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatalf("mkdir .git: %v", err)
	}
	return dir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestCheckRepoZeroSecretExposureAndMultiline(t *testing.T) {
	dir := makeRepoDir(t)
	writeFile(t, filepath.Join(dir, ".env.example"), strings.Join([]string{
		"# comentário",
		"DATABASE_URL=postgres://example",
		"export API_KEY=",
		"PRIVATE_CERT=",
		"SINGLE_QUOTED=",
		"BACKTICK_QUOTED=",
		"ONLY_IN_EXAMPLE=1",
		"PORT=3000",
	}, "\n"))
	writeFile(t, filepath.Join(dir, ".env"), strings.Join([]string{
		"\uFEFF# segredos reais",
		"DATABASE_URL=postgres://user:SUPER_SECRET_PASSWORD_999@prod/db",
		"export API_KEY=sk-ULTRA_PRIVATE_TOKEN_12345",
		`PRIVATE_CERT="-----BEGIN PRIVATE KEY-----`,
		"FAKE_LEAK_KEY=BASE64_CHUNK_VALUE==",
		`ESCAPED_QUOTE=\"INNER_KEY=SHOULD_NOT_APPEAR`,
		`-----END PRIVATE KEY-----"`,
		"SINGLE_QUOTED='line1",
		"SINGLE_LEAK=SHOULD_ALSO_NOT_APPEAR==",
		"line2'",
		"BACKTICK_QUOTED=`line1",
		"BACKTICK_LEAK=SHOULD_NOT_LEAK_EITHER==",
		"line2`",
		"PORT=8080",
		"PORT=9090",
		"EXTRA_FLAG=MY_SECRET_VALUE=with=equals",
		"NOT_A_PAIR_LINE",
		"123INVALID=bad",
	}, "\n"))

	rep := CheckRepo(model.Repository{
		ID:        "r1",
		Name:      "api",
		LocalPath: dir,
		RoleLabel: "API",
	})

	if rep.Status != "both" {
		t.Fatalf("expected status=both, got %q (err=%q)", rep.Status, rep.Error)
	}
	if !reflect.DeepEqual(rep.MissingKeys, []string{"ONLY_IN_EXAMPLE"}) {
		t.Fatalf("unexpected missing keys: %v", rep.MissingKeys)
	}
	if !reflect.DeepEqual(rep.ExtraKeys, []string{"EXTRA_FLAG"}) {
		t.Fatalf("unexpected extra keys: %v", rep.ExtraKeys)
	}
	if !reflect.DeepEqual(rep.DuplicateKeys, []string{"PORT"}) {
		t.Fatalf("unexpected duplicate keys: %v", rep.DuplicateKeys)
	}

	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatalf("marshal report: %v", err)
	}
	for _, secret := range []string{
		"SUPER_SECRET_PASSWORD_999",
		"sk-ULTRA_PRIVATE_TOKEN_12345",
		"MY_SECRET_VALUE",
		"with=equals",
		"FAKE_LEAK_KEY",
		"INNER_KEY",
		"SINGLE_LEAK",
		"BACKTICK_LEAK",
	} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("secret/continuation %q leaked into EnvRepoReport JSON!", secret)
		}
	}
}

func TestCheckRepoStates(t *testing.T) {
	t.Run("ok_with_sample_fallback", func(t *testing.T) {
		dir := makeRepoDir(t)
		writeFile(t, filepath.Join(dir, ".env.sample"), "A=1\nB=2\n")
		writeFile(t, filepath.Join(dir, ".env"), "A=real1\nB=real2\n")
		rep := CheckRepo(model.Repository{ID: "r1", Name: "ok", LocalPath: dir})
		if rep.Status != "ok" || rep.ExampleFile != ".env.sample" {
			t.Fatalf("expected ok/.env.sample, got %s/%s", rep.Status, rep.ExampleFile)
		}
	})

	t.Run("no_env", func(t *testing.T) {
		dir := makeRepoDir(t)
		writeFile(t, filepath.Join(dir, ".env.example"), "FOO=\nBAR=\n")
		rep := CheckRepo(model.Repository{ID: "r2", Name: "noenv", LocalPath: dir})
		if rep.Status != "no_env" || !reflect.DeepEqual(rep.MissingKeys, []string{"BAR", "FOO"}) {
			t.Fatalf("unexpected no_env report: %+v", rep)
		}
	})

	t.Run("no_example", func(t *testing.T) {
		dir := makeRepoDir(t)
		writeFile(t, filepath.Join(dir, ".env"), "SECRET=123\n")
		rep := CheckRepo(model.Repository{ID: "r3", Name: "noex", LocalPath: dir})
		if rep.Status != "no_example" || rep.TotalEnv != 1 {
			t.Fatalf("unexpected no_example report: %+v", rep)
		}
	})

	t.Run("rejects_symlink_env_file", func(t *testing.T) {
		outside := t.TempDir()
		outsideFile := filepath.Join(outside, "secret.env")
		writeFile(t, outsideFile, "LEAK=YES\n")

		repoDir := makeRepoDir(t)
		writeFile(t, filepath.Join(repoDir, ".env.example"), "LEAK=\n")
		if err := os.Symlink(outsideFile, filepath.Join(repoDir, ".env")); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		rep := CheckRepo(model.Repository{ID: "r4", Name: "sym", LocalPath: repoDir})
		if rep.Status != "error" {
			t.Fatalf("expected error on symlink .env, got %+v", rep)
		}
	})

	t.Run("rejects_symlink_example_file", func(t *testing.T) {
		outside := t.TempDir()
		outsideFile := filepath.Join(outside, "evil.example")
		writeFile(t, outsideFile, "LEAK=YES\n")

		repoDir := makeRepoDir(t)
		writeFile(t, filepath.Join(repoDir, ".env.sample"), "SAFE=\n")
		if err := os.Symlink(outsideFile, filepath.Join(repoDir, ".env.example")); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		rep := CheckRepo(model.Repository{ID: "r4ex", Name: "symex", LocalPath: repoDir})
		if rep.Status != "error" {
			t.Fatalf("expected fail-closed error on symlink .env.example, got %+v", rep)
		}
	})

	t.Run("rejects_symlink_root", func(t *testing.T) {
		realRepo := makeRepoDir(t)
		linkParent := t.TempDir()
		linkPath := filepath.Join(linkParent, "symrepo")
		if err := os.Symlink(realRepo, linkPath); err != nil {
			t.Skipf("symlink unsupported: %v", err)
		}
		rep := CheckRepo(model.Repository{ID: "r4b", Name: "symroot", LocalPath: linkPath})
		if rep.Status != "error" {
			t.Fatalf("expected error on symlink repo root, got %+v", rep)
		}
	})

	t.Run("rejects_dir_without_git", func(t *testing.T) {
		dir := t.TempDir()
		rep := CheckRepo(model.Repository{ID: "r4c", Name: "nogit", LocalPath: dir})
		if rep.Status != "error" {
			t.Fatalf("expected error on dir without .git, got %+v", rep)
		}
	})

	t.Run("rejects_relative_path", func(t *testing.T) {
		rep := CheckRepo(model.Repository{ID: "r5", Name: "rel", LocalPath: "relative/path"})
		if rep.Status != "error" {
			t.Fatalf("expected error on relative path, got %+v", rep)
		}
	})
}

func TestCheckGroupAggregatesCounts(t *testing.T) {
	okDir := makeRepoDir(t)
	writeFile(t, filepath.Join(okDir, ".env.example"), "A=\n")
	writeFile(t, filepath.Join(okDir, ".env"), "A=1\n")

	missDir := makeRepoDir(t)
	writeFile(t, filepath.Join(missDir, ".env.example"), "A=\nB=\n")
	writeFile(t, filepath.Join(missDir, ".env"), "A=1\nC=3\n")

	report := CheckGroup("g1", []model.Repository{
		{ID: "r1", Name: "ok", LocalPath: okDir},
		{ID: "r2", Name: "miss", LocalPath: missDir},
	})
	if report.TotalRepos != 2 || report.OkCount != 1 || report.IssueCount != 1 {
		t.Fatalf("unexpected counts: %+v", report)
	}
	if report.MissingTotal != 1 || report.ExtraTotal != 1 {
		t.Fatalf("unexpected diff totals: %+v", report)
	}
}

func TestValidateEnvFileName(t *testing.T) {
	valid := []string{".env", ".env.local", ".env.example", ".env.prod-1", ".env.dev_local"}
	for _, name := range valid {
		got, err := ValidateEnvFileName(" " + name + " ")
		if err != nil || got != name {
			t.Fatalf("expected valid %q, got %q (err=%v)", name, got, err)
		}
	}

	invalid := []string{
		"",
		"env",
		".env.",
		".env..local",
		"../.env",
		"sub/.env",
		`sub\.env`,
		".env.local/foo",
		".env foo",
		"config.yml",
		".env." + strings.Repeat("a", 65),
	}
	for _, name := range invalid {
		if _, err := ValidateEnvFileName(name); err == nil {
			t.Fatalf("expected invalid filename %q to fail", name)
		}
	}
}

func TestCreateReadAndCloneEnvFile(t *testing.T) {
	srcDir := makeRepoDir(t)
	dstDir := makeRepoDir(t)
	srcRepo := model.Repository{ID: "r1", Name: "api", LocalPath: srcDir}
	dstRepo := model.Repository{ID: "r2", Name: "web", LocalPath: dstDir}

	// Create .env with restricted 0600 permissions.
	if err := CreateEnvFile(srcRepo, ".env", "API_KEY=secret123\nPORT=3000\n", false); err != nil {
		t.Fatalf("CreateEnvFile: %v", err)
	}
	info, err := os.Stat(filepath.Join(srcDir, ".env"))
	if err != nil {
		t.Fatalf("stat created .env: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}

	// Refuse overwrite by default.
	if err := CreateEnvFile(srcRepo, ".env", "OVERWRITTEN=1\n", false); err == nil {
		t.Fatalf("expected error when overwriting without flag")
	}

	// Read content back.
	got, err := ReadEnvContent(srcRepo, ".env")
	if err != nil {
		t.Fatalf("ReadEnvContent: %v", err)
	}
	if got != "API_KEY=secret123\nPORT=3000\n" {
		t.Fatalf("unexpected content: %q", got)
	}

	// Clone within same repo.
	if err := CloneEnvFile(srcRepo, ".env", srcRepo, ".env.local", false); err != nil {
		t.Fatalf("CloneEnvFile same repo: %v", err)
	}
	localContent, err := ReadEnvContent(srcRepo, ".env.local")
	if err != nil || localContent != got {
		t.Fatalf("unexpected cloned local content: %q (err=%v)", localContent, err)
	}

	// Clone to different repo.
	if err := CloneEnvFile(srcRepo, ".env", dstRepo, ".env", false); err != nil {
		t.Fatalf("CloneEnvFile cross repo: %v", err)
	}
	dstContent, err := ReadEnvContent(dstRepo, ".env")
	if err != nil || dstContent != got {
		t.Fatalf("unexpected cloned dst content: %q (err=%v)", dstContent, err)
	}
	dstInfo, err := os.Stat(filepath.Join(dstDir, ".env"))
	if err != nil || dstInfo.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 on cloned file, got %v (err=%v)", dstInfo, err)
	}

	// Reject identical source and destination.
	if err := CloneEnvFile(srcRepo, ".env", srcRepo, ".env", true); err == nil {
		t.Fatalf("expected error when cloning file onto itself")
	}

	// Allow explicit overwrite.
	if err := CreateEnvFile(dstRepo, ".env", "NEW=1\n", true); err != nil {
		t.Fatalf("CreateEnvFile overwrite: %v", err)
	}
	updated, err := ReadEnvContent(dstRepo, ".env")
	if err != nil || updated != "NEW=1\n" {
		t.Fatalf("unexpected overwritten content: %q (err=%v)", updated, err)
	}

	// Reject symlink on read and write.
	outside := t.TempDir()
	outsideFile := filepath.Join(outside, "ext.env")
	writeFile(t, outsideFile, "EXTERNAL=1\n")
	symRepo := makeRepoDir(t)
	if err := os.Symlink(outsideFile, filepath.Join(symRepo, ".env")); err == nil {
		r := model.Repository{ID: "rs", Name: "sym", LocalPath: symRepo}
		if _, err := ReadEnvContent(r, ".env"); err == nil {
			t.Fatalf("expected symlink read rejection")
		}
		if err := CreateEnvFile(r, ".env", "EVIL=1\n", true); err == nil {
			t.Fatalf("expected symlink overwrite rejection")
		}
	}

	// Reject oversized content.
	huge := strings.Repeat("A", maxEnvFileSize+1)
	if err := CreateEnvFile(dstRepo, ".env.huge", huge, false); err == nil {
		t.Fatalf("expected error on oversized content")
	}
}
