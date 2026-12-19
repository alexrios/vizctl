package tokens_test

import (
	"bytes"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vizctl/internal/tokens"
)

func TestDefaultTokensValidJSONAndScopes(t *testing.T) {
	t.Setenv("VIZCTL_TOKENS_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	for _, scope := range []string{"all", "chart", "table"} {
		var out, errBuf bytes.Buffer
		code := tokens.Run([]string{"--scope", scope, "--format", "json"}, &out, &errBuf)
		if code != 0 {
			t.Fatalf("scope %s exit %d: %s", scope, code, errBuf.String())
		}
		var doc map[string]any
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("scope %s invalid json: %v", scope, err)
		}
		if doc["scope"] != scope {
			t.Fatalf("expected scope %q, got %v", scope, doc["scope"])
		}
	}
}

func TestExternalProfileOverridesDefault(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "tokens.json")
	payload := `{"profile":"acme","typography":{"sans":"Inter"},"semantic_light":{"primary":"#123456"},"custom_brand":{"100":"#ABCDEF"}}`
	if err := os.WriteFile(custom, []byte(payload), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := tokens.Run([]string{"--profile", custom, "--format", "json"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"#123456"`) || !strings.Contains(out.String(), `"custom_brand"`) {
		t.Fatalf("expected custom profile passthrough, got: %s", out.String())
	}

	// Table format smoke test.
	out.Reset()
	code = tokens.Run([]string{"--profile", custom, "--format", "table"}, &out, &errBuf)
	if code != 0 || !strings.Contains(out.String(), "semantic_light.primary") {
		t.Fatalf("table output unexpected (exit %d): %s %s", code, out.String(), errBuf.String())
	}
}

func TestEnvAndInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	custom := filepath.Join(dir, "tokens.json")
	if err := os.WriteFile(custom, []byte(`{"profile":"envtest","semantic_light":{"primary":"#654321"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VIZCTL_TOKENS_FILE", custom)
	if got := tokens.ActiveProfilePath(); got != custom {
		t.Fatalf("expected ActiveProfilePath=%q, got %q", custom, got)
	}

	var out, errBuf bytes.Buffer
	if code := tokens.Run([]string{"--scope", "bogus"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 for bad scope, got %d", code)
	}
}

func TestNamedProfilesAndList(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	t.Setenv("VIZCTL_TOKENS_FILE", "")
	t.Setenv("VIZCTL_THEME_FILE", "")
	t.Setenv("VIZCTL_PROFILE", "")

	rootDir := filepath.Join(xdg, "vizctl")
	if err := os.MkdirAll(rootDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rootDir, "tokens.json"), []byte(`{"profile":"root"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"zeta", "alpha"} {
		pdir := filepath.Join(rootDir, "profiles", name)
		if err := os.MkdirAll(pdir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pdir, "tokens.json"), []byte(`{"profile":"`+name+`"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(pdir, "theme.json"), []byte(`{"background":"#FFFFFF"}`), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	got := tokens.ListProfiles()
	if len(got) != 2 || got[0] != "alpha" || got[1] != "zeta" {
		t.Fatalf("ListProfiles() = %v, want [alpha zeta]", got)
	}

	// --profile <name> resolves profiles/<name>/tokens.json
	var out, errBuf bytes.Buffer
	if code := tokens.Run([]string{"--profile", "alpha", "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("named profile exit %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"alpha"`) {
		t.Fatalf("expected alpha profile, got: %s", out.String())
	}

	// --profile default forces embedded neutral even when root tokens.json exists
	out.Reset()
	errBuf.Reset()
	if code := tokens.Run([]string{"--profile", "default", "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("default profile exit %d: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), `"default"`) {
		t.Fatalf("expected embedded default profile, got: %s", out.String())
	}

	// VIZCTL_PROFILE works for both tokens and theme resolution
	t.Setenv("VIZCTL_PROFILE", "zeta")
	wantTheme := filepath.Join(rootDir, "profiles", "zeta", "theme.json")
	if p := tokens.ResolveConfigFile("theme.json", "VIZCTL_THEME_FILE", ""); p != wantTheme {
		t.Fatalf("ResolveConfigFile(theme) = %q, want %q", p, wantTheme)
	}
	out.Reset()
	errBuf.Reset()
	if code := tokens.Run([]string{"--format", "json"}, &out, &errBuf); code != 0 || !strings.Contains(out.String(), `"zeta"`) {
		t.Fatalf("VIZCTL_PROFILE=zeta exit=%d out=%s err=%s", code, out.String(), errBuf.String())
	}

	// Explicit missing or traversal profile name returns exit 2
	for _, bad := range []string{"missing", "../evil"} {
		out.Reset()
		errBuf.Reset()
		if code := tokens.Run([]string{"--profile", bad}, &out, &errBuf); code != 2 {
			t.Fatalf("profile %q exit = %d, want 2", bad, code)
		}
	}
}
