package fileutil

import (
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/quick"
)

func TestDownscaleWidthProperties(t *testing.T) {
	prop := func(w, h uint16, target uint16) bool {
		sw := int(w%256) + 1
		sh := int(h%256) + 1
		tw := int(target%300) + 1
		src := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for i := 0; i < len(src.Pix); i += 4 {
			src.Pix[i] = uint8(i % 256)
			src.Pix[i+1] = uint8((i * 3) % 256)
			src.Pix[i+2] = uint8((i * 7) % 256)
			src.Pix[i+3] = uint8(128 + (i % 128))
		}
		dst := DownscaleWidth(src, tw)
		b := dst.Bounds()
		if tw >= sw {
			return b.Dx() == sw && b.Dy() == sh
		}
		wantH := max(1, int(math.Round(float64(sh)*float64(tw)/float64(sw))))
		return b.Dx() == tw && b.Dy() == wantH
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 200}); err != nil {
		t.Fatal(err)
	}
}

func TestDownscaleWidthTransparentAndSolid(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 100, 50))
	// All zero-alpha pixels must stay zero-alpha (no NaN / div-by-zero).
	dst := DownscaleWidth(src, 20)
	for i := 3; i < len(dst.Pix); i += 4 {
		if dst.Pix[i] != 0 {
			t.Fatalf("expected alpha 0, got %d at %d", dst.Pix[i], i)
		}
	}

	// Solid color must round-trip identically.
	c := color.NRGBA{R: 12, G: 120, B: 220, A: 255}
	for y := range 50 {
		for x := range 100 {
			src.SetNRGBA(x, y, c)
		}
	}
	dst = DownscaleWidth(src, 33)
	got := dst.NRGBAAt(10, 5)
	if got != c {
		t.Fatalf("solid color drifted: got %+v want %+v", got, c)
	}
}

func TestStageCommitAndCleanupPreservesExistingOnAbort(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "out.svg")
	if err := os.WriteFile(target, []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, cleanup, err := StageFile(target, []byte("leaked"))
	if err != nil {
		t.Fatal(err)
	}
	cleanup()
	b, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "original" {
		t.Fatalf("aborted stage modified existing file: %q", string(b))
	}

	tmp, cleanup2, err := StageFile(target, []byte("committed"))
	if err != nil {
		t.Fatal(err)
	}
	if err := CommitFile(tmp, target); err != nil {
		cleanup2()
		t.Fatal(err)
	}
	cleanup2()
	b, err = os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "committed" {
		t.Fatalf("expected committed content, got %q", string(b))
	}
}

func TestStageFilePreservesExtension(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		target string
		want   string
	}{
		{"chart.svg", ".svg"},
		{"page.html", ".html"},
		{"noext", ".tmp"},
		{"foo.a*svg", ".tmp"},
	} {
		tmp, cleanup, err := StageFile(filepath.Join(dir, tc.target), []byte("ok"))
		if err != nil {
			t.Fatal(err)
		}
		defer cleanup()
		if !strings.HasSuffix(tmp, tc.want) {
			t.Fatalf("StageFile(%q) produced %q, want suffix %q", tc.target, tmp, tc.want)
		}
		if strings.ContainsRune(filepath.Base(tmp), '*') {
			t.Fatalf("StageFile(%q) left literal '*' in %q", tc.target, tmp)
		}
	}
}

func TestDownscaleWidthSubImageStride(t *testing.T) {
	orig := image.NewNRGBA(image.Rect(0, 0, 100, 20))
	for y := range 20 {
		for x := range 100 {
			orig.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y * 10), B: 99, A: 255})
		}
	}
	sub := orig.SubImage(image.Rect(0, 0, 10, 20))
	dst := DownscaleWidth(sub, 700)
	for y := range 20 {
		for x := range 10 {
			want := color.NRGBA{R: uint8(x), G: uint8(y * 10), B: 99, A: 255}
			if got := dst.NRGBAAt(x, y); got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v (stride shear)", x, y, got, want)
			}
		}
	}
}

func BenchmarkDownscaleWidth(b *testing.B) {
	src := image.NewNRGBA(image.Rect(0, 0, 1400, 900))
	for i := 0; i < len(src.Pix); i += 4 {
		src.Pix[i] = uint8(i)
		src.Pix[i+1] = uint8(i >> 3)
		src.Pix[i+2] = uint8(i >> 5)
		src.Pix[i+3] = 255
	}
	b.ResetTimer()
	for b.Loop() {
		_ = DownscaleWidth(src, 700)
	}
}
