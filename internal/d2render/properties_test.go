package d2render

import (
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
