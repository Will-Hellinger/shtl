package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoad_MissingFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Load(""); err == nil {
		t.Fatal("expected error when no shtl.toml is found")
	}
}

func TestLoad_ParseError(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shtl.toml"), "not valid [[[ toml")
	t.Chdir(dir)

	if _, err := Load(""); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestLoad_RequiredFields(t *testing.T) {
	cases := []struct {
		name string
		toml string
	}{
		{"missing host", "[remote]\npath = \"~/x\"\n"},
		{"missing path", "[remote]\nhost = \"u@h\"\n"},
		{"bad host format", "[remote]\nhost = \"nouser\"\npath = \"~/x\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "shtl.toml"), tc.toml)
			t.Chdir(dir)

			if _, err := Load(""); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestLoad_Defaults(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shtl.toml"), "[remote]\nhost = \"u@h\"\npath = \"~/x\"\n")
	t.Chdir(dir)

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Remote.Port != 22 {
		t.Errorf("Port = %d, want 22", cfg.Remote.Port)
	}
	if cfg.Remote.VerifyHostKey == nil || !*cfg.Remote.VerifyHostKey {
		t.Error("VerifyHostKey default should be true")
	}
	if cfg.User != "u" || cfg.Host != "h" {
		t.Errorf("User/Host = %q/%q, want u/h", cfg.User, cfg.Host)
	}
}

func TestLoad_EnvExpansion(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shtl.toml"), `
[remote]
host = "${TEST_USER}@${TEST_HOST}"
path = "~/x"

[build]
command = "make ${TEST_TARGET}"
artifacts = ["${TEST_TARGET}/bin"]

[env]
set = { FOO = "${TEST_TARGET}-foo" }
`)
	t.Chdir(dir)
	t.Setenv("TEST_USER", "alice")
	t.Setenv("TEST_HOST", "box")
	t.Setenv("TEST_TARGET", "release")

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Remote.Host != "alice@box" {
		t.Errorf("Host = %q", cfg.Remote.Host)
	}
	if cfg.Build.Command != "make release" {
		t.Errorf("Build.Command = %q", cfg.Build.Command)
	}
	if cfg.Build.Artifacts[0] != "release/bin" {
		t.Errorf("Artifacts[0] = %q", cfg.Build.Artifacts[0])
	}
	if cfg.Env.Set["FOO"] != "release-foo" {
		t.Errorf("Env.Set[FOO] = %q", cfg.Env.Set["FOO"])
	}
}

func TestLoad_EnvFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".env"), "export SHTL_TEST_A=\"hello world\"\nSHTL_TEST_B='single'\n# comment\n\nSHTL_TEST_C=raw\n")
	writeFile(t, filepath.Join(dir, "shtl.toml"), "env_file = \".env\"\n\n[remote]\nhost = \"u@h\"\npath = \"~/x\"\n")
	t.Chdir(dir)
	t.Cleanup(func() {
		os.Unsetenv("SHTL_TEST_A")
		os.Unsetenv("SHTL_TEST_B")
		os.Unsetenv("SHTL_TEST_C")
	})

	if _, err := Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := os.Getenv("SHTL_TEST_A"); got != "hello world" {
		t.Errorf("SHTL_TEST_A = %q", got)
	}
	if got := os.Getenv("SHTL_TEST_B"); got != "single" {
		t.Errorf("SHTL_TEST_B = %q", got)
	}
	if got := os.Getenv("SHTL_TEST_C"); got != "raw" {
		t.Errorf("SHTL_TEST_C = %q", got)
	}
}

func TestLoad_EnvFile_DoesNotOverrideExisting(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".env"), "SHTL_TEST_PRESET=fromfile\n")
	writeFile(t, filepath.Join(dir, "shtl.toml"), "env_file = \".env\"\n\n[remote]\nhost = \"u@h\"\npath = \"~/x\"\n")
	t.Chdir(dir)
	t.Setenv("SHTL_TEST_PRESET", "fromshell")

	if _, err := Load(""); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := os.Getenv("SHTL_TEST_PRESET"); got != "fromshell" {
		t.Errorf("SHTL_TEST_PRESET = %q, want existing shell value preserved", got)
	}
}

func TestLoad_GitIgnore(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, ".gitignore"), "# comment\n\n!kept\n/leading/\ntrailing/\nplain.txt\n")
	writeFile(t, filepath.Join(dir, "shtl.toml"), "[remote]\nhost = \"u@h\"\npath = \"~/x\"\n\n[sync]\ngitignore = true\n")
	t.Chdir(dir)

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"leading", "trailing", "plain.txt"}
	if len(cfg.Sync.Exclude) != len(want) {
		t.Fatalf("Exclude = %v, want %v", cfg.Sync.Exclude, want)
	}
	for i, w := range want {
		if cfg.Sync.Exclude[i] != w {
			t.Errorf("Exclude[%d] = %q, want %q", i, cfg.Sync.Exclude[i], w)
		}
	}
}

func TestLoad_Profile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shtl.toml"), `
[remote]
host = "base@base-host"
path = "~/base"

[build]
command = "make base"

[profiles.gpu.remote]
host = "gpu@gpu-host"

[profiles.gpu.build]
command = "make gpu"
`)
	t.Chdir(dir)

	cfg, err := Load("gpu")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Remote.Host != "gpu@gpu-host" {
		t.Errorf("Host = %q", cfg.Remote.Host)
	}
	if cfg.Build.Command != "make gpu" {
		t.Errorf("Build.Command = %q", cfg.Build.Command)
	}
	if cfg.Remote.Path != "~/base" {
		t.Errorf("Path should be untouched by the profile: %q", cfg.Remote.Path)
	}
}

func TestLoad_Profile_NotFound(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "shtl.toml"), "[remote]\nhost = \"u@h\"\npath = \"~/x\"\n")
	t.Chdir(dir)

	if _, err := Load("nope"); err == nil {
		t.Fatal("expected error for unknown profile")
	}
}

func TestRemoteKey(t *testing.T) {
	cfg := &Config{Remote: Remote{Host: "u@h", Path: "~/x"}}
	if got, want := cfg.RemoteKey(), "u@h:~/x"; got != want {
		t.Errorf("RemoteKey() = %q, want %q", got, want)
	}
}

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home dir available")
	}
	if got := ExpandPath("~/foo"); got != filepath.Join(home, "foo") {
		t.Errorf("ExpandPath(~/foo) = %q", got)
	}
	if got := ExpandPath("/abs/path"); got != "/abs/path" {
		t.Errorf("ExpandPath passthrough = %q", got)
	}
}

func TestParseGitIgnore(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, ".gitignore")
	writeFile(t, p, "# c\n\n!neg\n/lead\ntrail/\nplain\n")

	got, err := parseGitIgnore(p)
	if err != nil {
		t.Fatalf("parseGitIgnore: %v", err)
	}
	want := []string{"lead", "trail", "plain"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestMergeNonZero_OverridesAndLeavesRest(t *testing.T) {
	verifyOff := false
	base := Config{
		Remote: Remote{Host: "base@h", Port: 22, Path: "~/base"},
		Build:  Build{Command: "make", Artifacts: []string{"a"}},
		Tools:  Tools{Required: []string{"go"}},
	}
	profile := Profile{
		Remote: Remote{Host: "over@h", VerifyHostKey: &verifyOff}, // Port/Path left zero -> untouched
		Build:  Build{},                                           // fully zero -> untouched
	}

	base.applyProfile(profile)

	if base.Remote.Host != "over@h" {
		t.Errorf("Host = %q, want overridden", base.Remote.Host)
	}
	if base.Remote.Port != 22 {
		t.Errorf("Port = %d, want untouched 22", base.Remote.Port)
	}
	if base.Remote.Path != "~/base" {
		t.Errorf("Path = %q, want untouched", base.Remote.Path)
	}
	if base.Remote.VerifyHostKey == nil || *base.Remote.VerifyHostKey != false {
		t.Error("pointer field override didn't apply")
	}
	if base.Build.Command != "make" {
		t.Errorf("Build.Command = %q, want untouched (profile left it zero)", base.Build.Command)
	}
	if len(base.Tools.Required) != 1 || base.Tools.Required[0] != "go" {
		t.Errorf("Tools.Required should be untouched: %v", base.Tools.Required)
	}
}

func TestMergeNonZero_BoolCannotUnset(t *testing.T) {
	base := Config{Sync: Sync{GitIgnore: true}}
	base.applyProfile(Profile{Sync: Sync{GitIgnore: false}})
	if !base.Sync.GitIgnore {
		t.Error("a zero-valued bool in a profile should not turn GitIgnore off")
	}
}

func TestMergeNonZero_SliceAndMapReplaceWhole(t *testing.T) {
	base := Config{
		Tools: Tools{Required: []string{"go"}, Optional: []string{"time"}},
		Env:   Env{Set: map[string]string{"A": "1"}},
	}
	base.applyProfile(Profile{
		Tools: Tools{Required: []string{"nvcc", "go"}},
		Env:   Env{Set: map[string]string{"B": "2"}},
	})

	if len(base.Tools.Required) != 2 || base.Tools.Required[0] != "nvcc" {
		t.Errorf("Required = %v, want replaced by profile's list", base.Tools.Required)
	}
	if len(base.Tools.Optional) != 1 || base.Tools.Optional[0] != "time" {
		t.Errorf("Optional should be untouched: %v", base.Tools.Optional)
	}
	if base.Env.Set["A"] != "" || base.Env.Set["B"] != "2" {
		t.Errorf("Env.Set = %v, want wholly replaced by profile's map", base.Env.Set)
	}
}
