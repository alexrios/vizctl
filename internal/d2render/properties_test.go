package d2render

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/quick"
)

func TestCleanD2ErrorPathsProperty(t *testing.T) {
	prop := func(name string) bool {
		safe := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				return r
			}
			return -1
		}, name)
		if safe == "" {
			safe = "arch"
		}
		base := safe + ".d2"
		inputPath := filepath.Join("/tmp", "deep", "dir", base)
		msg := "../../../../tmp/deep/dir/" + base + ": syntax error\n" + inputPath + ": bad node"
		cleaned := cleanD2ErrorPaths(msg, inputPath)
		return !strings.Contains(cleaned, "../../../../") && !strings.Contains(cleaned, inputPath) && strings.Contains(cleaned, base)
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 150}); err != nil {
		t.Fatal(err)
	}
}

func TestRenderD2PNGOnlyBlocksLeakedImport(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "secret.d2")
	if err := os.WriteFile(secretPath, []byte("svc: ghp_1234567890abcdefghijklmnopqrstuv\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mainPath := filepath.Join(dir, "main.d2")
	src := "title: Import Leak Test\ndirection: right\nlegend: { label: \"Legend\" }\npart: ...@secret.d2\n"
	if err := os.WriteFile(mainPath, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outPNG := filepath.Join(dir, "out.png")
	var out, errBuf bytes.Buffer
	if code := Run([]string{mainPath, "-o", outPNG, "--no-lint"}, &out, &errBuf); code == 0 {
		t.Fatalf("expected PNG-only render-d2 to block leaked import")
	}
	if _, err := os.Stat(outPNG); !os.IsNotExist(err) {
		t.Fatalf("expected %s not to exist after leak-check failure, err=%v", outPNG, err)
	}
}
