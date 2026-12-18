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
