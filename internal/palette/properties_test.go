package palette

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"math"
	"strings"
	"testing"
	"testing/quick"
)

func TestContrastRatioBounds(t *testing.T) {
	prop := func(r1, g1, b1, r2, g2, b2 uint8) bool {
		c1 := fmt.Sprintf("#%02X%02X%02X", r1, g1, b1)
		c2 := fmt.Sprintf("#%02X%02X%02X", r2, g2, b2)
		cr := contrastRatio(c1, c2)
		return !math.IsNaN(cr) && cr >= 1.0 && cr <= 21.0001
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 500}); err != nil {
		t.Fatal(err)
	}
}

func TestCircularHueSpreadBounds(t *testing.T) {
	prop := func(raw []uint16) bool {
		hues := make([]float64, 0, len(raw))
		for _, v := range raw {
			hues = append(hues, math.Mod(float64(v)/10.0, 360.0))
		}
		sp := circularHueSpread(hues)
		return !math.IsNaN(sp) && sp >= 0.0 && sp <= 360.0
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}
}

func TestOklchHueRangeAndSingleColorAndAchromaticOrdinal(t *testing.T) {
	prop := func(r, g, b uint8) bool {
		_, _, h := oklch(fmt.Sprintf("#%02X%02X%02X", r, g, b))
		return !math.IsNaN(h) && h >= 0.0 && h < 360.0
	}
	if err := quick.Check(prop, &quick.Config{MaxCount: 300}); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	if code := Run([]string{"#0072B2", "--format", "json"}, &out, &errBuf); code != 0 {
		t.Fatalf("single color exit=%d err=%s", code, errBuf.String())
	}
	if strings.Contains(out.String(), "dE 99.0") {
		t.Fatalf("single color emitted bogus sentinel dE 99.0: %s", out.String())
	}

	// Achromatic white must not poison ordinal hue spread with hue 0.
	out.Reset()
	errBuf.Reset()
	_ = Run([]string{"#1E3A8A,#3B82F6,#FFFFFF", "--ordinal", "--format", "json"}, &out, &errBuf)
	var rep struct {
		Checks []struct {
			Status string `json:"status"`
			Name   string `json:"name"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal palette json: %v (out=%s)", err, out.String())
	}
	foundHue := false
	for _, c := range rep.Checks {
		if c.Name == "Matiz único" {
			foundHue = true
			if c.Status != "PASS" {
				t.Fatalf("achromatic white poisoned ordinal hue spread: %+v", c)
			}
		}
	}
	if !foundHue {
		t.Fatalf("missing 'Matiz único' check in %s", out.String())
	}
}
