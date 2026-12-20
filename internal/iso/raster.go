package iso

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"strconv"
	"strings"

	"github.com/d2lang/d2/d2renderers/d2fonts"
	"github.com/d2lang/d2/d2renderers/d2raster"
	"github.com/d2lang/d2/d2renderers/d2scene"
)

const previewMaxWidth = 700

// RenderPreviewPNG rasterizes the VectorCanvas directly via d2scene + d2raster
// in pure Go and downscales to <= 700 px width for true 1x visual verification.
func (vc *VectorCanvas) RenderPreviewPNG(ctx context.Context) ([]byte, int, int, error) {
	doc, err := vc.toD2SceneDocument()
	if err != nil {
		return nil, 0, 0, err
	}

	frameOpts := d2raster.FrameOptions{
		Scale:                 1.5,
		Background:            parseHexColor(vc.Bg, 1.0),
		MaxWidth:              8192,
		MaxHeight:             8192,
		MaxPixels:             32 * 1024 * 1024,
		MaxNodes:              100_000,
		MaxDepth:              256,
		MaxPathCommands:       1_000_000,
		MaxTextRunesPerRun:    10_000,
		MaxFontFacesPerText:   16,
		MaxTextCoverageChecks: 1_000_000,
		MaxTextShapingRuns:    10_000,
		MaxAnimationTracks:    1_000,
		MaxAnimationKeyframes: 10_000,
		MaxAssets:             256,
		MaxAssetBytes:         32 * 1024 * 1024,
		MaxDecodedAssetBytes:  32 * 1024 * 1024,
		MaxImportDepth:        256,
		MaxOffscreenBytes:     128 * 1024 * 1024,
		MaxEvenOddClipWork:    50_000_000,
		MaxScanlineWork:       500_000_000,
	}

	img, err := d2raster.Render(ctx, doc, frameOpts)
	if err != nil {
		return nil, 0, 0, fmt.Errorf("d2raster render failed: %w", err)
	}

	var finalImg image.Image = img
	if img.Bounds().Dx() > previewMaxWidth {
		finalImg = downscaleWidth(img, previewMaxWidth)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, finalImg); err != nil {
		return nil, 0, 0, fmt.Errorf("png encode failed: %w", err)
	}
	b := finalImg.Bounds()
	return buf.Bytes(), b.Dx(), b.Dy(), nil
}

func (vc *VectorCanvas) toD2SceneDocument() (*d2scene.Document, error) {
	vb := d2scene.Box{
		X:      vc.ViewBox.MinX,
		Y:      vc.ViewBox.MinY,
		Width:  vc.ViewBox.MaxX - vc.ViewBox.MinX,
		Height: vc.ViewBox.MaxY - vc.ViewBox.MinY,
	}

	root := d2scene.NewNode(nil)
	assets := map[d2scene.AssetID]d2scene.Asset{}

	regAsset := d2scene.AssetID("font-sans-regular")
	boldAsset := d2scene.AssetID("font-sans-bold")
	monoAsset := d2scene.AssetID("font-mono-regular")

	if data := d2fonts.FontFaces.Get(d2fonts.SourceSansPro.Font(0, d2fonts.FONT_STYLE_REGULAR)); len(data) > 0 {
		assets[regAsset] = d2scene.FontAsset{MIMEType: "font/ttf", Data: data}
	}
	if data := d2fonts.FontFaces.Get(d2fonts.SourceSansPro.Font(0, d2fonts.FONT_STYLE_BOLD)); len(data) > 0 {
		assets[boldAsset] = d2scene.FontAsset{MIMEType: "font/ttf", Data: data}
	}
	if data := d2fonts.FontFaces.Get(d2fonts.SourceCodePro.Font(0, d2fonts.FONT_STYLE_REGULAR)); len(data) > 0 {
		assets[monoAsset] = d2scene.FontAsset{MIMEType: "font/ttf", Data: data}
	}

	// Background rect.
	root.Children = append(root.Children, d2scene.NewNode(roundedRectPath(vb.X, vb.Y, vb.Width, vb.Height, 0, d2scene.SolidPaint{Color: parseHexColor(vc.Bg, 1.0)}, nil)))

	for _, it := range vc.Items {
		var fill d2scene.Paint
		if it.Fill != "" && it.Fill != "none" {
			op := it.FillOp
			if op <= 0 {
				op = 1.0
			}
			fill = d2scene.SolidPaint{Color: parseHexColor(it.Fill, op)}
		}
		var stroke *d2scene.Stroke
		if it.Stroke != "" && it.StrokeW > 0 {
			op := it.StrokeOp
			if op <= 0 {
				op = 1.0
			}
			stroke = &d2scene.Stroke{
				Paint:  d2scene.SolidPaint{Color: parseHexColor(it.Stroke, op)},
				Width:  it.StrokeW,
				Cap:    d2scene.CapRound,
				Join:   d2scene.JoinRound,
				Dashes: it.Dash,
			}
		}

		var node *d2scene.Node
		switch it.Kind {
		case "polygon":
			if len(it.Points) < 2 {
				continue
			}
			node = d2scene.NewNode(d2scene.Path{
				Commands: buildRoundedPathCmds(it.Points, it.CornerRadius, true),
				Fill:     fill,
				Stroke:   stroke,
			})
		case "polyline":
			if len(it.Points) < 2 {
				continue
			}
			node = d2scene.NewNode(d2scene.Path{
				Commands: buildRoundedPathCmds(it.Points, it.CornerRadius, false),
				Fill:     nil,
				Stroke:   stroke,
			})
		case "ellipse":
			node = d2scene.NewNode(d2scene.Ellipse{
				Center:  d2scene.Point{X: it.CX, Y: it.CY},
				RadiusX: it.RX,
				RadiusY: it.RY,
				Fill:    fill,
				Stroke:  stroke,
			})
		case "rect":
			node = d2scene.NewNode(roundedRectPath(it.X, it.Y, it.W, it.H, it.Radius, fill, stroke))
		case "text":
			anchor := d2scene.AnchorStart
			switch it.Anchor {
			case "middle":
				anchor = d2scene.AnchorMiddle
			case "end":
				anchor = d2scene.AnchorEnd
			}
			font := d2scene.Font{
				Family: "SourceSansPro",
				Style:  "regular",
				Weight: 400,
				Size:   it.FontSize,
				Asset:  regAsset,
			}
			if it.Bold {
				font.Style = "bold"
				font.Weight = 700
				font.Asset = boldAsset
			} else if it.Mono {
				font.Family = "SourceCodePro"
				font.Asset = monoAsset
			}
			node = d2scene.NewNode(d2scene.TextRun{
				Text:   it.Text,
				Origin: d2scene.Point{X: it.X, Y: it.Y},
				Anchor: anchor,
				Font:   font,
				Fill:   fill,
				Strike: it.Strike,
			})
		}
		if node != nil {
			if it.HasMatrix {
				m := it.MatrixVals
				node.Transform = d2scene.Matrix{A: m[0], B: m[1], C: m[2], D: m[3], E: m[4], F: m[5]}
			}
			root.Children = append(root.Children, node)
		}
	}

	doc := d2scene.NewDocument(vb, root)
	doc.Assets = assets
	return doc, nil
}

func buildRoundedPathCmds(pts []pt, radius float64, closed bool) []d2scene.PathCommand {
	n := len(pts)
	if n < 2 {
		return nil
	}
	if radius <= 0 || n < 3 {
		cmds := make([]d2scene.PathCommand, 0, n+1)
		cmds = append(cmds, d2scene.MoveTo(pts[0].X, pts[0].Y))
		for _, q := range pts[1:] {
			cmds = append(cmds, d2scene.LineTo(q.X, q.Y))
		}
		if closed {
			cmds = append(cmds, d2scene.ClosePath())
		}
		return cmds
	}
	cmds := make([]d2scene.PathCommand, 0, n*2+2)
	for i := 0; i < n; i++ {
		if !closed && (i == 0 || i == n-1) {
			if i == 0 {
				cmds = append(cmds, d2scene.MoveTo(pts[i].X, pts[i].Y))
			} else {
				cmds = append(cmds, d2scene.LineTo(pts[i].X, pts[i].Y))
			}
			continue
		}
		prev := pts[(i-1+n)%n]
		curr := pts[i]
		next := pts[(i+1)%n]
		d1 := math.Hypot(curr.X-prev.X, curr.Y-prev.Y)
		d2 := math.Hypot(next.X-curr.X, next.Y-curr.Y)
		if d1 < 1e-4 || d2 < 1e-4 {
			if i == 0 {
				cmds = append(cmds, d2scene.MoveTo(curr.X, curr.Y))
			} else {
				cmds = append(cmds, d2scene.LineTo(curr.X, curr.Y))
			}
			continue
		}
		r := min(radius, min(d1*0.42, d2*0.42))
		pStart := pt{X: curr.X - (curr.X-prev.X)/d1*r, Y: curr.Y - (curr.Y-prev.Y)/d1*r}
		pEnd := pt{X: curr.X + (next.X-curr.X)/d2*r, Y: curr.Y + (next.Y-curr.Y)/d2*r}
		if i == 0 {
			cmds = append(cmds, d2scene.MoveTo(pStart.X, pStart.Y))
		} else {
			cmds = append(cmds, d2scene.LineTo(pStart.X, pStart.Y))
		}
		cmds = append(cmds, d2scene.QuadraticTo(curr.X, curr.Y, pEnd.X, pEnd.Y))
	}
	if closed {
		cmds = append(cmds, d2scene.ClosePath())
	}
	return cmds
}

func roundedRectPath(x, y, w, h, r float64, fill d2scene.Paint, stroke *d2scene.Stroke) d2scene.Path {
	if r <= 0 {
		return d2scene.Path{
			Commands: []d2scene.PathCommand{
				d2scene.MoveTo(x, y),
				d2scene.LineTo(x+w, y),
				d2scene.LineTo(x+w, y+h),
				d2scene.LineTo(x, y+h),
				d2scene.ClosePath(),
			},
			Fill:   fill,
			Stroke: stroke,
		}
	}
	r = min(r, min(w/2, h/2))
	return d2scene.Path{
		Commands: []d2scene.PathCommand{
			d2scene.MoveTo(x+r, y),
			d2scene.LineTo(x+w-r, y),
			d2scene.ArcTo(r, r, 0, false, true, x+w, y+r),
			d2scene.LineTo(x+w, y+h-r),
			d2scene.ArcTo(r, r, 0, false, true, x+w-r, y+h),
			d2scene.LineTo(x+r, y+h),
			d2scene.ArcTo(r, r, 0, false, true, x, y+h-r),
			d2scene.LineTo(x, y+r),
			d2scene.ArcTo(r, r, 0, false, true, x+r, y),
			d2scene.ClosePath(),
		},
		Fill:   fill,
		Stroke: stroke,
	}
}

func parseHexColor(hex string, alpha float64) color.NRGBA {
	raw := strings.TrimPrefix(strings.TrimSpace(hex), "#")
	if len(raw) != 6 {
		return color.NRGBA{R: 31, G: 41, B: 55, A: uint8(math.Round(alpha * 255))}
	}
	r, _ := strconv.ParseUint(raw[0:2], 16, 8)
	g, _ := strconv.ParseUint(raw[2:4], 16, 8)
	b, _ := strconv.ParseUint(raw[4:6], 16, 8)
	return color.NRGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: uint8(math.Round(min(1, max(0, alpha)) * 255))}
}

// downscaleWidth resamples an image to targetWidth using area averaging.
func downscaleWidth(src image.Image, targetWidth int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= targetWidth || targetWidth <= 0 {
		out := image.NewNRGBA(image.Rect(0, 0, sw, sh))
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				out.Set(x, y, src.At(sb.Min.X+x, sb.Min.Y+y))
			}
		}
		return out
	}
	scale := float64(sw) / float64(targetWidth)
	th := max(1, int(math.Round(float64(sh)/scale)))
	dst := image.NewNRGBA(image.Rect(0, 0, targetWidth, th))

	for y := 0; y < th; y++ {
		sy0 := float64(y) * scale
		sy1 := min(float64(sh), float64(y+1)*scale)
		iy0, iy1 := int(math.Floor(sy0)), int(math.Ceil(sy1))
		for x := 0; x < targetWidth; x++ {
			sx0 := float64(x) * scale
			sx1 := min(float64(sw), float64(x+1)*scale)
			ix0, ix1 := int(math.Floor(sx0)), int(math.Ceil(sx1))
			var rSum, gSum, bSum, aSum, wSum float64
			for iy := iy0; iy < iy1; iy++ {
				wy := min(float64(iy+1), sy1) - max(float64(iy), sy0)
				if wy <= 0 {
					continue
				}
				for ix := ix0; ix < ix1; ix++ {
					wx := min(float64(ix+1), sx1) - max(float64(ix), sx0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					c := color.NRGBAModel.Convert(src.At(sb.Min.X+ix, sb.Min.Y+iy)).(color.NRGBA)
					rSum += float64(c.R) * w
					gSum += float64(c.G) * w
					bSum += float64(c.B) * w
					aSum += float64(c.A) * w
					wSum += w
				}
			}
			if wSum > 0 {
				dst.SetNRGBA(x, y, color.NRGBA{
					R: uint8(min(255, max(0, math.Round(rSum/wSum)))),
					G: uint8(min(255, max(0, math.Round(gSum/wSum)))),
					B: uint8(min(255, max(0, math.Round(bSum/wSum)))),
					A: uint8(min(255, max(0, math.Round(aSum/wSum)))),
				})
			}
		}
	}
	return dst
}
