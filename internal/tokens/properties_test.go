package tokens_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vizctl/internal/tokens"
)

func TestProfileDefaultIgnoresCWDFileNamedDefault(t *testing.T) {
	dir := t.TempDir()
	// Place a decoy file literally named "default" in the current working directory.
	if err := os.WriteFile(filepath.Join(dir, "default"), []byte(`{"profile":"decoy"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	var out, errBuf bytes.Buffer
	if code := tokens.Run([]string{"--profile", "default", "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("exit=%d err=%s", code, errBuf.String())
	}
	if strings.Contains(out.String(), `"decoy"`) || !strings.Contains(out.String(), `"default"`) {
		t.Fatalf("expected embedded default profile, got: %s", out.String())
	}
}
