package iso

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/vizctl/internal/tokens"
)

func TestRenderProfile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("VIZCTL_ISO_FILE", "")
	t.Setenv("VIZCTL_PROFILE", "brand")
	profile := filepath.Join(dir, "vizctl", "profiles", "brand")
	if err := os.MkdirAll(profile, 0755); err != nil {
		t.Fatal(err)
	}
	spec := filepath.Join(dir, "scene.json")
	html := filepath.Join(dir, "scene.html")
	png := filepath.Join(dir, "scene.png")
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write(spec, strings.Replace(sampleEvolutionV2JSON, "monólito", "Checkout #F6F1E9", 1))
	write(filepath.Join(profile, "iso.json"), `{"#f6f1e9":"#112233","#11161D":"#334455","#DDF1FC":"#123456"}`)
	if names := tokens.ListProfiles(); len(names) != 1 || names[0] != "brand" {
		t.Fatalf("profiles: %v", names)
	}
	render := func(flags ...string) (string, string) {
		t.Helper()
		var errout bytes.Buffer
		if code := Run(append([]string{spec, "-o", html, "--preview-1x", png, "--step", "1"}, flags...), io.Discard, &errout); code != 0 {
			t.Fatal(errout.String())
		}
		return read(html), read(png)
	}
	h, p := render()
	for _, part := range []string{"Checkout #F6F1E9", "--bg: #112233", "--bg: #334455", `fill="#123456"`} {
		if !strings.Contains(h, part) {
			t.Errorf("missing %s", part)
		}
	}
	d, q := render("--profile", "default")
	if strings.Contains(d, "--bg: #112233") || q == p {
		t.Fatal("default did not restore HTML and PNG")
	}
	t.Setenv("VIZCTL_PROFILE", "default")
	if a, b := render("--profile=brand"); a != h || b != p {
		t.Fatal("named profile differs from environment")
	}
}

func TestInvalidProfile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "iso.json")
	t.Setenv("VIZCTL_ISO_FILE", path)
	for _, data := range []string{`null`, `{"#112233":"red"}`, `{"bad":"#123456"}`, `{"#aaaAAA":"#123456","#AAAAAA":"#654321"}`, `{`} {
		if err := os.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
		if _, err := loadProfile("brand"); err == nil {
			t.Errorf("accepted %s", data)
		}
	}
	for _, flag := range []string{"--profile", "--profile="} {
		if Run([]string{flag}, io.Discard, io.Discard) != 2 {
			t.Errorf("accepted %s", flag)
		}
	}
}
