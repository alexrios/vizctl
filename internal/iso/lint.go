package iso

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"os"
	"strings"

	"github.com/alexrios/vizctl/internal/cli"
)

const lintUsageText = `Usage: vizctl lint-iso <spec.iso.json> [--strict] [--format text|json]

Lint a 2.5D isometric architecture specification against structural and
semiotic rules (I1..I4).

Rules:
  I1  Valid schema, version 1 or 2, valid lang/layout/badge tone, non-empty titles, unique IDs
  I2  Referential integrity per step (links, zones.members, flows.route contiguous)
  I3  No coordinate collisions between entities on the logical grid (after auto-layout)
  I4  Density budget per step (> 12 entities or > 18 links warns) and required legend
`

type Finding struct {
	Rule     string `json:"rule"`
	Severity string `json:"severity"` // error | warning
	Message  string `json:"message"`
}

// LintSpec validates a parsed Spec (Version 1 or 2) against rules I1..I4.
func LintSpec(spec *Spec) []Finding {
	var findings []Finding
	addErr := func(rule, msg string) {
		findings = append(findings, Finding{Rule: rule, Severity: "error", Message: msg})
	}
	addWarn := func(rule, msg string) {
		findings = append(findings, Finding{Rule: rule, Severity: "warning", Message: msg})
	}

	// I1: schema validity, version, lang, layout, title.
	if spec.Version != 1 && spec.Version != 2 {
		addErr("I1", fmt.Sprintf("unsupported version %d (expected 1 or 2)", spec.Version))
	}
	if !validLangs[spec.Lang] {
		addErr("I1", fmt.Sprintf("unsupported lang %q (expected \"en\" or \"pt-BR\")", spec.Lang))
	}
	if !validLayouts[spec.Layout] {
		addErr("I1", fmt.Sprintf("unsupported layout %q (expected \"manual\" or \"auto\")", spec.Layout))
	}
	if spec.Title == "" {
		addErr("I1", "title must be non-empty")
	}

	multi := spec.Version == 2 || len(spec.Steps) > 0
	if spec.Version == 2 && len(spec.Steps) == 0 {
		addErr("I1", "version 2 requires at least one entry in steps[]")
		if len(spec.Scene.Entities) > 0 || len(spec.Scene.Links) > 0 || len(spec.Scene.Zones) > 0 || len(spec.Scene.Flows) > 0 {
			resolvedScene := cloneScene(spec.Scene)
			if spec.Layout == "auto" || sceneNeedsAutoLayout(&resolvedScene) {
				ApplyAutoLayout(&resolvedScene)
			}
			lintScene(spec.Scene, resolvedScene, spec.Legend, "", addErr, addWarn)
		}
		return findings
	}
	if spec.Version == 1 && len(spec.Steps) > 0 {
		addErr("I1", "version 1 specs must use scene instead of steps[]")
	}

	if multi {
		stepIDs := make(map[string]bool, len(spec.Steps))
		for i, st := range spec.Steps {
			stepRef := fmt.Sprintf("steps[%d]", i)
			if st.ID == "" {
				addErr("I1", fmt.Sprintf("%s has empty id", stepRef))
			} else {
				stepRef = fmt.Sprintf("step %q", st.ID)
				if stepIDs[st.ID] {
					addErr("I1", fmt.Sprintf("duplicate step id %q", st.ID))
				}
				stepIDs[st.ID] = true
			}
			if st.Title == "" {
				addErr("I1", fmt.Sprintf("%s must have a non-empty title", stepRef))
			}
		}
	}

	resolved := spec.ResolveSteps()
	for i, rs := range resolved {
		prefix := ""
		if multi {
			prefix = fmt.Sprintf("step %q: ", rs.ID)
			// Lint raw scene IDs/attributes on the step (in case ResolveSteps normalized anything),
			// while running I3 on the auto-layout-resolved scene.
			lintScene(spec.Steps[i].Scene, rs.Scene, rs.Legend, prefix, addErr, addWarn)
		} else {
			lintScene(spec.Scene, rs.Scene, rs.Legend, prefix, addErr, addWarn)
		}
	}

	return findings
}

func lintScene(rawScene, resolvedScene Scene, legend []LegendItem, prefix string, addErr, addWarn func(rule, msg string)) {
	entityByID := make(map[string]Entity, len(rawScene.Entities))
	for i, e := range rawScene.Entities {
		if e.ID == "" {
			addErr("I1", fmt.Sprintf("%sentities[%d] has empty id", prefix, i))
			continue
		}
		if _, dup := entityByID[e.ID]; dup {
			addErr("I1", fmt.Sprintf("%sduplicate entity id %q", prefix, e.ID))
			continue
		}
		entityByID[e.ID] = e
		if !validEntityKinds[e.Kind] {
			addErr("I1", fmt.Sprintf("%sentity %q has unsupported kind %q", prefix, e.ID, e.Kind))
		}
		if !validDeltas[e.Delta] {
			addErr("I1", fmt.Sprintf("%sentity %q has unsupported delta %q", prefix, e.ID, e.Delta))
		}
		if strings.TrimSpace(e.Label) == "" {
			addErr("I1", fmt.Sprintf("%sentity %q must have a non-empty label", prefix, e.ID))
		}
		if e.Badge != nil {
			if e.Badge.Text == "" {
				addErr("I1", fmt.Sprintf("%sentity %q badge must have non-empty text", prefix, e.ID))
			}
			if !validTones[e.Badge.Tone] {
				addErr("I1", fmt.Sprintf("%sentity %q badge has unsupported tone %q", prefix, e.ID, e.Badge.Tone))
			}
		}
	}

	linkByID := make(map[string]Link, len(rawScene.Links))
	for i, l := range rawScene.Links {
		if l.ID == "" {
			addErr("I1", fmt.Sprintf("%slinks[%d] has empty id", prefix, i))
			continue
		}
		if _, dup := linkByID[l.ID]; dup {
			addErr("I1", fmt.Sprintf("%sduplicate link id %q", prefix, l.ID))
			continue
		}
		linkByID[l.ID] = l
		if !validLinkStyles[l.Style] {
			addErr("I1", fmt.Sprintf("%slink %q has unsupported style %q", prefix, l.ID, l.Style))
		}
		if !validBends[l.Bend] {
			addErr("I1", fmt.Sprintf("%slink %q has unsupported bend %q", prefix, l.ID, l.Bend))
		}
	}

	zoneIDs := make(map[string]bool, len(rawScene.Zones))
	for i, z := range rawScene.Zones {
		if z.ID == "" {
			addErr("I1", fmt.Sprintf("%szones[%d] has empty id", prefix, i))
			continue
		}
		if zoneIDs[z.ID] {
			addErr("I1", fmt.Sprintf("%sduplicate zone id %q", prefix, z.ID))
		}
		zoneIDs[z.ID] = true
		if strings.TrimSpace(z.Label) == "" {
			addErr("I1", fmt.Sprintf("%szone %q must have a non-empty label", prefix, z.ID))
		}
	}

	flowIDs := make(map[string]bool, len(rawScene.Flows))
	for i, f := range rawScene.Flows {
		if f.ID == "" {
			addErr("I1", fmt.Sprintf("%sflows[%d] has empty id", prefix, i))
			continue
		}
		if flowIDs[f.ID] {
			addErr("I1", fmt.Sprintf("%sduplicate flow id %q", prefix, f.ID))
		}
		flowIDs[f.ID] = true
		if !validTones[f.Tone] {
			addErr("I1", fmt.Sprintf("%sflow %q has unsupported tone %q", prefix, f.ID, f.Tone))
		}
		if strings.TrimSpace(f.Label) == "" {
			addErr("I1", fmt.Sprintf("%sflow %q must have a non-empty label", prefix, f.ID))
		}
	}

	// I2: referential integrity across links, zones, and flows.
	for _, l := range rawScene.Links {
		if _, ok := entityByID[l.From]; !ok {
			addErr("I2", fmt.Sprintf("%slink %q references unknown from entity %q", prefix, l.ID, l.From))
		}
		if _, ok := entityByID[l.To]; !ok {
			addErr("I2", fmt.Sprintf("%slink %q references unknown to entity %q", prefix, l.ID, l.To))
		}
		if l.From != "" && l.From == l.To {
			addErr("I2", fmt.Sprintf("%slink %q cannot connect entity %q to itself", prefix, l.ID, l.From))
		}
	}

	for _, z := range rawScene.Zones {
		if len(z.Members) == 0 {
			addErr("I2", fmt.Sprintf("%szone %q must list at least one member entity", prefix, z.ID))
			continue
		}
		for _, m := range z.Members {
			if _, ok := entityByID[m]; !ok {
				addErr("I2", fmt.Sprintf("%szone %q references unknown member entity %q", prefix, z.ID, m))
			}
		}
	}

	for _, f := range rawScene.Flows {
		if len(f.Route) == 0 {
			addErr("I2", fmt.Sprintf("%sflow %q must list at least one link in route", prefix, f.ID))
			continue
		}
		var prevTo string
		for idx, lid := range f.Route {
			l, ok := linkByID[lid]
			if !ok {
				addErr("I2", fmt.Sprintf("%sflow %q references unknown link %q", prefix, f.ID, lid))
				prevTo = ""
				continue
			}
			if idx > 0 && prevTo != "" && l.From != prevTo {
				addErr("I2", fmt.Sprintf("%sflow %q route is not contiguous between %q (to %q) and %q (from %q)",
					prefix, f.ID, f.Route[idx-1], prevTo, lid, l.From))
			}
			prevTo = l.To
		}
	}

	// I3: no coordinate collisions between entities on the logical grid (after auto-layout).
	for i := 0; i < len(resolvedScene.Entities); i++ {
		a := resolvedScene.Entities[i]
		ax, ay := entX(a), entY(a)
		for j := i + 1; j < len(resolvedScene.Entities); j++ {
			b := resolvedScene.Entities[j]
			bx, by := entX(b), entY(b)
			if math.Abs(ax-bx) < 0.75 && math.Abs(ay-by) < 0.75 {
				addErr("I3", fmt.Sprintf("%sentities %q (%.1f,%.1f) and %q (%.1f,%.1f) collide on the logical grid",
					prefix, a.ID, ax, ay, b.ID, bx, by))
			}
		}
	}

	// I4: density budget and required legend when > 1 link style or delta is used.
	if len(rawScene.Entities) == 0 {
		addErr("I4", fmt.Sprintf("%sscene must contain at least one entity", prefix))
	}
	if len(rawScene.Entities) > 12 {
		addWarn("I4", fmt.Sprintf("%sscene has %d entities (recommended <= 12 per state for readability)", prefix, len(rawScene.Entities)))
	}
	if len(rawScene.Links) > 18 {
		addWarn("I4", fmt.Sprintf("%sscene has %d links (recommended <= 18 per state for readability)", prefix, len(rawScene.Links)))
	}

	linkStyles := map[string]bool{}
	for _, l := range rawScene.Links {
		linkStyles[l.Style] = true
	}
	hasDelta := false
	for _, e := range rawScene.Entities {
		if e.Delta != "" && e.Delta != "none" {
			hasDelta = true
			break
		}
	}
	if (len(linkStyles) > 1 || hasDelta) && len(legend) == 0 {
		addWarn("I4", fmt.Sprintf("%sscene uses multiple link styles or delta markers; add a legend so signs are self-explanatory", prefix))
	}
}

func hasLintFailures(findings []Finding, strict bool) bool {
	for _, f := range findings {
		if f.Severity == "error" || (strict && f.Severity == "warning") {
			return true
		}
	}
	return false
}

// RunLint implements `vizctl lint-iso`.
func RunLint(args []string, stdout, stderr io.Writer) int {
	var inputPath string
	strict := false
	format := "text"

	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			if inputPath != "" {
				_, _ = fmt.Fprintln(stderr, "vizctl lint-iso: expected a single input file")
				return 2
			}
			inputPath = sc.Raw()
			continue
		}
		switch sc.Name() {
		case "-h", "--help":
			_, _ = io.WriteString(stdout, lintUsageText)
			return 0
		case "--strict":
			b, err := sc.Bool()
			if err != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl lint-iso: %v\n", err)
				return 2
			}
			strict = b
		case "--format":
			v, err := sc.Value()
			if err != nil {
				_, _ = fmt.Fprintln(stderr, "vizctl lint-iso: --format requires text or json")
				return 2
			}
			format = v
		default:
			_, _ = fmt.Fprintf(stderr, "vizctl lint-iso: unknown flag %q\n", sc.Raw())
			return 2
		}
	}

	if format != "text" && format != "json" {
		_, _ = fmt.Fprintf(stderr, "vizctl lint-iso: unsupported format %q (expected text or json)\n", format)
		return 2
	}
	if inputPath == "" {
		_, _ = fmt.Fprintln(stderr, "vizctl lint-iso: an input spec file is required")
		_, _ = io.WriteString(stderr, lintUsageText)
		return 2
	}

	data, err := os.ReadFile(inputPath)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl lint-iso: %v\n", err)
		return 2
	}
	spec, err := ParseSpec(data)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl lint-iso: %v\n", err)
		return 2
	}

	findings := LintSpec(spec)
	failed := hasLintFailures(findings, strict)

	if format == "json" {
		out := struct {
			File     string    `json:"file"`
			OK       bool      `json:"ok"`
			Findings []Finding `json:"findings"`
		}{
			File:     inputPath,
			OK:       !failed,
			Findings: findings,
		}
		if out.Findings == nil {
			out.Findings = []Finding{}
		}
		b, _ := json.Marshal(out)
		_, _ = fmt.Fprintf(stdout, "%s\n", b)
	} else {
		if len(findings) == 0 {
			_, _ = fmt.Fprintf(stdout, "OK %s (0 findings)\n", inputPath)
		} else {
			for _, f := range findings {
				_, _ = fmt.Fprintf(stdout, "[%s] %s: %s\n", strings.ToUpper(f.Severity), f.Rule, f.Message)
			}
		}
	}

	if failed {
		return 1
	}
	return 0
}
