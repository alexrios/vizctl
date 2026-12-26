// Package fileutil provides shared atomic file staging/writing and fast
// pure-Go PNG area-averaging downscaling helpers.
package fileutil

import (
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// StageFile writes data to a temporary file in targetDir using pattern.
// Call CommitFile to atomically move it into place, or call the returned cleanup
// function to remove it (cleanup is a safe no-op after CommitFile succeeds).
func StageFile(path string, data []byte) (tmpPath string, cleanup func(), err error) {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, err
	}
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		mode = info.Mode().Perm()
	}
	ext := filepath.Ext(filepath.Base(path))
	if ext == "" || strings.ContainsRune(ext, '*') {
		ext = ".tmp"
	}
	tmp, err := os.CreateTemp(dir, ".vizctl-*"+ext)
	if err != nil {
		return "", nil, err
	}
	tmpPath = tmp.Name()
	active := true
	cleanup = func() {
		if active {
			_ = os.Remove(tmpPath)
		}
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		cleanup()
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return "", nil, err
	}
	return tmpPath, func() {
		if active {
			active = false
			_ = os.Remove(tmpPath)
		}
	}, nil
}

// CommitFile atomically renames a staged temp file onto path.
func CommitFile(tmpPath, path string) error {
	return os.Rename(tmpPath, path)
}

// WriteFileAtomic writes data to path via a sibling temp file and rename.
// Falls back to direct WriteFile for non-regular targets (e.g. /dev/null).
func WriteFileAtomic(path string, data []byte) error {
	if info, err := os.Stat(path); err == nil && !info.Mode().IsRegular() {
		return os.WriteFile(path, data, 0o644)
	}
	tmpPath, cleanup, err := StageFile(path, data)
	if err != nil {
		return err
	}
	if err := CommitFile(tmpPath, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

// DownscaleWidth resamples src to targetWidth using a separable 2-pass
// area/box filter over premultiplied float32 rows.
// Guarantees no out-of-bounds reads, no divide-by-zero, and exact alpha
// un-premultiplication.
func DownscaleWidth(src image.Image, targetWidth int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, max(0, sw), max(0, sh)))
	}
	if targetWidth <= 0 || sw <= targetWidth {
		if nrgba, ok := src.(*image.NRGBA); ok && sb.Min.X == 0 && sb.Min.Y == 0 {
			out := image.NewNRGBA(image.Rect(0, 0, sw, sh))
			if nrgba.Stride == out.Stride {
				copy(out.Pix, nrgba.Pix)
			} else {
				for y := range sh {
					copy(out.Pix[y*out.Stride:(y+1)*out.Stride], nrgba.Pix[y*nrgba.Stride:y*nrgba.Stride+out.Stride])
				}
			}
			return out
		}
		out := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for y := range sh {
			for x := range sw {
				out.Set(x, y, src.At(sb.Min.X+x, sb.Min.Y+y))
			}
		}
		return out
	}

	th := max(1, int(math.Round(float64(sh)*float64(targetWidth)/float64(sw))))
	xScale := float64(sw) / float64(targetWidth)
	yScale := float64(sh) / float64(th)

	type spanWeight struct {
		i0, i1  int
		weights []float32
	}
	buildWeights := func(dstLen, srcLen int, scale float64) []spanWeight {
		out := make([]spanWeight, dstLen)
		for d := range dstLen {
			s0 := float64(d) * scale
			s1 := min(float64(srcLen), float64(d+1)*scale)
			i0 := max(0, int(math.Floor(s0)))
			i1 := min(srcLen, int(math.Ceil(s1)))
			if i1 <= i0 {
				out[d] = spanWeight{i0: i0, i1: i0}
				continue
			}
			ws := make([]float32, i1-i0)
			var sum float64
			for i := i0; i < i1; i++ {
				w := min(float64(i+1), s1) - max(float64(i), s0)
				if w > 0 {
					ws[i-i0] = float32(w)
					sum += w
				}
			}
			if sum > 0 {
				inv := float32(1.0 / sum)
				for k := range ws {
					ws[k] *= inv
				}
			}
			out[d] = spanWeight{i0: i0, i1: i1, weights: ws}
		}
		return out
	}

	xWeights := buildWeights(targetWidth, sw, xScale)
	yWeights := buildWeights(th, sh, yScale)

	// Pass 1: horizontal downsample into premultiplied RGBA float32 buffer [sh * targetWidth * 4].
	horiz := make([]float32, sh*targetWidth*4)
	const inv255 = float32(1.0 / 255.0)
	const inv65535 = float32(1.0 / 65535.0)

	if nrgba, ok := src.(*image.NRGBA); ok {
		stride := nrgba.Stride
		baseX := (sb.Min.X - nrgba.Rect.Min.X) * 4
		baseY := sb.Min.Y - nrgba.Rect.Min.Y
		pix := nrgba.Pix
		for sy := range sh {
			rowOff := (baseY+sy)*stride + baseX
			dstRowOff := sy * targetWidth * 4
			for dx := range targetWidth {
				swp := xWeights[dx]
				var sr, sg, sbv, sa float32
				for sx := swp.i0; sx < swp.i1; sx++ {
					w := swp.weights[sx-swp.i0]
					if w == 0 {
						continue
					}
					p := rowOff + sx*4
					a := float32(pix[p+3]) * inv255
					wa := w * a
					sr += float32(pix[p]) * wa
					sg += float32(pix[p+1]) * wa
					sbv += float32(pix[p+2]) * wa
					sa += wa
				}
				dp := dstRowOff + dx*4
				horiz[dp] = sr
				horiz[dp+1] = sg
				horiz[dp+2] = sbv
				horiz[dp+3] = sa
			}
		}
	} else if rgba, ok := src.(*image.RGBA); ok {
		stride := rgba.Stride
		baseX := (sb.Min.X - rgba.Rect.Min.X) * 4
		baseY := sb.Min.Y - rgba.Rect.Min.Y
		pix := rgba.Pix
		for sy := range sh {
			rowOff := (baseY+sy)*stride + baseX
			dstRowOff := sy * targetWidth * 4
			for dx := range targetWidth {
				swp := xWeights[dx]
				var sr, sg, sbv, sa float32
				for sx := swp.i0; sx < swp.i1; sx++ {
					w := swp.weights[sx-swp.i0]
					if w == 0 {
						continue
					}
					p := rowOff + sx*4
					sr += float32(pix[p]) * w
					sg += float32(pix[p+1]) * w
					sbv += float32(pix[p+2]) * w
					sa += float32(pix[p+3]) * inv255 * w
				}
				dp := dstRowOff + dx*4
				horiz[dp] = sr
				horiz[dp+1] = sg
				horiz[dp+2] = sbv
				horiz[dp+3] = sa
			}
		}
	} else {
		for sy := range sh {
			dstRowOff := sy * targetWidth * 4
			for dx := range targetWidth {
				swp := xWeights[dx]
				var sr, sg, sbv, sa float32
				for sx := swp.i0; sx < swp.i1; sx++ {
					w := swp.weights[sx-swp.i0]
					if w == 0 {
						continue
					}
					r, g, b, a := src.At(sb.Min.X+sx, sb.Min.Y+sy).RGBA()
					sr += float32(r) * inv65535 * 255.0 * w
					sg += float32(g) * inv65535 * 255.0 * w
					sbv += float32(b) * inv65535 * 255.0 * w
					sa += float32(a) * inv65535 * w
				}
				dp := dstRowOff + dx*4
				horiz[dp] = sr
				horiz[dp+1] = sg
				horiz[dp+2] = sbv
				horiz[dp+3] = sa
			}
		}
	}

	// Pass 2: vertical downsample + un-premultiply into dst NRGBA.
	dst := image.NewNRGBA(image.Rect(0, 0, targetWidth, th))
	for dy := range th {
		ywp := yWeights[dy]
		rowOut := dy * dst.Stride
		for dx := range targetWidth {
			var sr, sg, sbv, sa float32
			for sy := ywp.i0; sy < ywp.i1; sy++ {
				w := ywp.weights[sy-ywp.i0]
				if w == 0 {
					continue
				}
				p := (sy*targetWidth + dx) * 4
				sr += horiz[p] * w
				sg += horiz[p+1] * w
				sbv += horiz[p+2] * w
				sa += horiz[p+3] * w
			}
			dp := rowOut + dx*4
			if sa <= 1e-6 {
				continue
			}
			invA := 1.0 / sa
			dst.Pix[dp] = clampByte32(sr * invA)
			dst.Pix[dp+1] = clampByte32(sg * invA)
			dst.Pix[dp+2] = clampByte32(sbv * invA)
			dst.Pix[dp+3] = clampByte32(sa * 255.0)
		}
	}
	return dst
}

func clampByte32(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}
