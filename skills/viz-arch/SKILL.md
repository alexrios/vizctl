---
name: viz-arch
description: Design, review, and explain software architecture and spatial micro-diagrams, including C4 views, sequence diagrams, deployment views, integration flows, invariant Before/After comparisons, and payload or schema anatomy. Covers when not to draw (routing matrices to viz-table and quantitative series to viz-chart), audience, abstraction level, orthogonal delta notation, clean-context delegation, 1x visual verification, leak scanning, and delivery. Respects existing project tooling; delegates D2 syntax and rendering to d2-diagrams, uses the existing host for Mermaid, and routes interactive 2.5D isometric HTML to vizctl render-iso / lint-iso.
---

# Architecture diagrams

This skill owns architectural meaning, spatial explanation, and visual verification. Follow project conventions and the user's or project's format preference across Mermaid, D2, SVG, or canvas tools without introducing any organization-specific palette, font, repository path, or publishing workflow.

## When not to draw (entropy and routing gate)

A diagram earns its space only when spatial indexing, topology, or geometric alignment reduces search and inference steps compared to text:

- **Write prose** for trivial linear flows (`<= 3` sequential steps with no branching, fan-out, or spatial comparison).
- **Route to `viz-table`** for non-topological option comparison matrices, trade-off grids, and small row-level input/output transformations.
- **Route to `viz-chart`** for quantitative series, proportions, distributions, and metric timelines. Never draw unscaled or fake metric axes that distort quantities (Lie Factors — visual distortion relative to the underlying data).

## Workflow

1. **Identify the audience and the single question.** State that question or the claim answering it as the diagram title rather than a bare topic. Infer from context; ask clarifying questions in a single batch only when uncertainty changes the view.
2. **Choose a viewpoint and abstraction level:**
   - *Architectural views*: C4 (Context, Container, Component, Code) context (external actors and neighbors), containers (deployable units), or components (internal code structure); sequence (interaction order for one scenario); deployment (runtime placement); or integration flow (messaging channels and delivery semantics).
   - *Spatial micro-views* (when geometric alignment carries the inference): invariant *Before/After* comparison (identical layout coordinates drawn twice so only the delta moves), structured string/URI/payload anatomy, record or schema mutation card, or UI wireframe delta. See [Notation](references/notacao.md).
3. **Establish facts and apply adversarial falsification.** Ground elements and relationships in code or runtime evidence, distinguishing observed structure, proposed design, and unknowns (`?`). Use concrete domain example values (`3 retries on 1 checkout order`) instead of placeholders (`N items`, `foo`). If inspected code contradicts the brief or draft text, draw verified reality, report the mismatch, and **fix the prose, not the diagram**.
4. **Apply orthogonal, accessible notation.** Keep architectural shape/class (what an element *is*) separate from diachronic change (`+` added, `~` modified, `-` removed with struck label) and outcome/epistemic valence (`✓` verified/chosen, `✗` fault/rejected, `?` unknown/proposed), encoding overlays on neutral baseline elements via triple redundancy (prefix glyph + border style + WCAG contrast-safe and CVD-safe fill and stroke, where WCAG = Web Content Accessibility Guidelines and CVD = color-vision deficiency). Gloss terse or opaque code symbols on first use (`Directories (case "D")`), forbid invented short-codes (`K01`, `S1`) and unexplained acronyms, anchor every arrow to bounded elements, label relationships with purpose and protocol, and include a sign-indexed legend that explicitly names baseline elements without color-only labels (never `"blue = added"` or `"plain gray"`). In D2 legends, render real edges between compact/invisible anchors for `sync`/`async`/redrive flows and `shape: person` for human actors (never rounded rectangles), keep legend text readable at `1x`, and leave generous padding inside dashed boundaries so edge labels never cross boundary borders. See [Notation](references/notacao.md).
5. **Select the format and enforce the 2-render stop rule.** Use the project's or user's existing format preference (`d2-diagrams` — an external optional skill not bundled in `vizctl` — for D2 syntax and TALA layout-engine rendering; the existing host for Mermaid; `pele` — also an external optional skill — only when that Mermaid-to-SVG library is requested for application integration; `vizctl render-iso` for 2.5D isometric interactive single-file HTML when live animated traffic dynamics such as proportional packet rate and bounce, multi-step evolution, on-click component inspection, or embeddable HTML delivery add inference beyond a static diagram; hand-authored SVG, fixed-coordinate canvas, or a small generator script when exact alignment is the message). If an automatic layout engine cannot place or align what the question requires within **two renders**, do not fight the engine for a third render—edit the generated SVG or canvas coordinates directly.
6. **Verify at true `1x` reader width and pin theme safety.** Judge the rendered bitmap, not the source text, and re-inspect after every layout fix:
   - *True `1x` inspection*: design near target display width (for example, `640–700 px` for PR/MR and document columns) so labels render at `>= 12–13 px` without downsampling, and inspect the rasterized PNG via `read_file` at **true `1x` reader width**. Do not review at `2x` Retina width (`1400 px`), which masks illegible `< 11 px` downsampled text during multimodal inspection.
   - *Dark-mode and contrast safety*: when viewer light/dark themes vary, paint an explicit opaque canvas background and pin text and stroke colors meeting WCAG contrast (`>= 4.5:1` normal text, `>= 3.0:1` borders and arrows) and colorblind distinguishability across protanopia, deuteranopia, and tritanopia.
   - *Cold-reader check*: verify every label reads cleanly without the source code open, with zero clipped or colliding text and zero dangling arrows. See [Review criteria](references/regras.md).
7. **Scan for leaks and deliver with prose-diagram *Relais* (complementary text-image pairing).** Retain the editable source or generator beside the rendered output, state material evidence gaps or rendering limits, run the pre-publish leak check before sharing externally or in PRs/MRs, and integrate with surrounding text using *Relais*:
   - Keep problem framing, motivation, and the searchable thesis in prose **before** the figure (advance organizer).
   - Supply a 1-sentence caption stating what to look at plus semantic `alt text`.
   - Cut only redundant step-by-step topological narration from the prose.

## Clean-context delegation brief

Because the author holding full implementation detail struggles to prune, callers may delegate drawing to a clean-context subagent with a compact 6-item brief (never raw code with "draw this"):

1. **Claim / thesis**: the exact sentence or passage the diagram explains.
2. **Reader and destination**: audience and surface (PR/MR column, Architecture Decision Record (ADR), slide, chat) defining target width and theme behavior.
3. **One question**: the single question the reader brings to the figure.
4. **Concrete facts**: plain domain names with glossed code symbols (`Directories (case "D")`), concrete example values, states, and ordering—or exact file paths to verify them.
5. **Change delta**: explicit `+` added, `~` modified, and `-` removed items against the unchanged baseline.
6. **Output directory**: where to write the editable source, vector output, and `1x` verification bitmap.

If essential facts are missing, the subagent asks all clarifying questions in **one batch** before drawing, and returns any falsified brief claims alongside the paragraph of redundant topological narration the caller can cut.

## Pre-publish checks

Run `vizctl help <command>` for the canonical flags, aliases, and lint rule text (and see the repository `README.md` for full contracts, exit codes, and `.iso.json` schema overview).

- **Excalidraw** (lint + `leak-check` + offline render + `<= 700 px` `1x` PNG):

```bash
vizctl render-excalidraw diagram.excalidraw -o diagram.svg --preview-1x diagram-1x.png
vizctl lint-excalidraw diagram.excalidraw [--strict] [--transparent] [--format text|json]
```

- **D2** (lint + `leak-check` + offline pure-Go `d2` render + `<= 700 px` `1x` PNG; see `D1`–`D9` including `D6` `legend:` requirement in [Review criteria](references/regras.md)):

```bash
vizctl render-d2 diagram.d2 -o diagram.svg --preview-1x diagram-1x.png
vizctl lint-d2 diagram.d2 [--format text|json]
```

- **2.5D isometric interactive HTML** (lint + `leak-check` + single-file offline HTML + optional `<= 700 px` `1x` PNG; alias: `iso`):

```bash
vizctl render-iso scene.iso.json -o diagram.html --preview-1x diagram-1x.png
vizctl lint-iso scene.iso.json [--strict] [--format text|json]
```

  - Defer schema keys, `I1..I4` rule text, `vizctl:resize` iframe auto-height contract, and CLI flags (`-o`/`--output`/`--out`, `--no-lint`/`--skip-lint`, `--no-leak-check`/`--skip-leak-check`) to `vizctl help render-iso`, `vizctl help lint-iso`, `README.md`, and `examples/iso/`.
  - **Coordinate warning:** omitting even a single entity `x` or `y` triggers full auto-layout and overwrites all entities' coordinates even when `layout: "manual"` is set.
  - **`1x` raster caveat:** `--preview-1x` (`d2raster`) checks geometry and label legibility only — it omits SVG gradients, `<filter>` blur/drop shadows, dark-mode CSS overrides, hover/selection glow, and animated packets.

- **Pre-publish leak scanner** for generated sources and outputs (`.svg`, `.d2`, `.excalidraw`, `.html`, `.json`, `.iso.json`, etc.) to catch local paths, emails, credentials/tokens, disallowed URL hosts, and optional deny-list terms (keep `--deny-list` outside the scanned target directory):

```bash
vizctl leak-check [PATHS...] [--deny-list FILE] [--allow-host HOST ...]
```

## References

- [Notation](references/notacao.md): element ontology vs. triple-encoded delta and valence, WCAG/CVD and dark-mode pinning, glossed labels and concrete examples, C4/sequence/deployment/messaging rules, and spatial micro-views.
- [Review criteria](references/regras.md): cold-reader checks, arrow anchoring, true `1x` reader-width verification, prose-diagram *Relais*, epistemic provenance, D2 lint checks, leak scanning, and `Do / Do not` rationales.
- [Background](references/bibliografia.md): foundational works on architecture viewpoints, graphic semiotics, diagrammatic reasoning, variation theory, cognitive load, text-image *Relais*, and accessible color design.

## Composition

- `viz-table` handles non-topological comparison matrices and tabular data transformations.
- `viz-chart` handles quantitative series, proportions, distributions, and metric timelines.
- `d2-diagrams` (external optional skill, not bundled in `vizctl`) implements D2 authoring and TALA positioning after D2 is selected; `vizctl render-d2` (`vizctl lint-d2`) combines lint, rendering, `1x` preview, and leak scanning in one call.
- `draw-excalidraw` authors native Excalidraw JSON v2 scenes rendered and verified via `vizctl render-excalidraw` (`vizctl lint-excalidraw`).
- `vizctl render-iso` (`vizctl lint-iso`) renders and validates 2.5D isometric interactive single-file HTML diagrams (see `README.md` and `examples/iso/`).
- `pele` (external optional skill, not bundled in `vizctl`) implements application lifecycle and theming after that Mermaid renderer is selected.
- Document, slide, canvas, or PR/MR workflows supply their own packaging and publishing steps.
