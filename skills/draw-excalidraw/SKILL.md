---
name: draw-excalidraw
description: Draw editable native Excalidraw (JSON v2) diagrams and lint, leak-check, and render PNG/SVG outputs locally in a single command using `vizctl render-excalidraw` (embedded `godraw` Go library). Use for Excalidraw diagram requests, given subject, audience, facts, and destination.
---

# Drawing with Excalidraw

Draw an editable Excalidraw scene in the language of the user's request. Before drawing, read `viz-arch` (`../viz-arch/SKILL.md`, or installed copy under `~/.agents/skills/viz-arch/SKILL.md`, `~/.claude/skills/viz-arch/SKILL.md`, or `~/.gemini/config/skills/viz-arch/SKILL.md`) plus `viz-arch/references/notacao.md` and `viz-arch/references/regras.md` for semantic and legibility rules.

One diagram answers one question: state that question or the claim answering it as the title (never a bare topic label). When working from a brief (claim/thesis, reader + destination, one question, concrete facts/code paths, delta `+`/`~`/`-`, output directory), ask all missing clarifying questions in one batch rather than guessing. If inspected code or system facts contradict the brief, draw what is true and flag the discrepancy so the prose is fixed.

## When to Draw and Spatial Micro-Forms

- **Architectural views** (`viz-arch`): C4 (context, container, component), sequence, deployment, state machines, and async integration/messaging flows (queues, webhooks, retries, outbox, ownership/boundary shifts).
- **Spatial micro-diagrams** (where geometric alignment *is* the explanation):
  - **Before / After**: draw identical element coordinates twice so spatial invariance isolates only the delta.
  - **String / URI / payload field anatomy**: monospace literal (`fontFamily: 3`) segmented into aligned, labeled parts.
  - **Record / schema mutation card**: concrete row/key deltas and explicit invariants (for example, fields never persisted).
  - **UI wireframe with isolated delta**: neutral/achromatic chrome so only the changed control or region stands out.
- **When NOT to draw (entropy & routing gate)**:
  - Do **not** draw trivial linear flows (`<= 3` steps with no branching), size-only diffs, or file/directory maps. Write prose instead.
  - Route non-topological option comparison matrices to `viz-table`.
  - Route quantitative series, metric timelines, and proportions to `viz-chart` (never draw fake metric axes).

## Delta Semiotics, Labels, and Scene Accessibility

- **Preserve architectural shapes**: keep `viz-arch` shapes for *what an element is* (actors, systems, containers, cylinders/databases, queues/channels, boundaries) instead of flattening everything into uniform rectangles.
- **Orthogonal diachronic delta (triple redundancy)**: keep unchanged **baseline** elements neutral/achromatic (pinned dark text/stroke on light neutral fill) and encode change with three simultaneous cues:
  - **Prefix glyph**: `+` added, `~` modified (strictly for changed items, never overloaded for cached/optional), `-` removed (keep visible with muted text and an overlaid horizontal `line` strikethrough rather than deleting silently).
  - **`strokeStyle`**: `"solid"` (`+`), `"dashed"` (`~`), `"dashed"` or `"dotted"` neutral border (`-`).
  - **WCAG & CVD-safe colors**: Web Content Accessibility Guidelines (WCAG) normal text contrast `>= 4.5:1` against its fill (never use medium-luminance border hues for small text on light fills); border and arrow contrast `>= 3.0:1` against both canvas and fill; color-vision deficiency (CVD) safe hues distinct across protanopia, deuteranopia, and tritanopia (never pair red against green).
- **Outcome vs. delta signs**: keep outcome/epistemic valence (`✓` verified/chosen, `✗` fault/rejected with `"dotted"` or thicker `strokeWidth`, `?` proposed/unknown) visually distinct from `+` added. In offline `vizctl render-excalidraw` renders (embedded `godraw`), verify `✓`/`✗` in the `1x` PNG (some embedded `fontFamily` faces omit `U+2713`/`U+2717` or combining `U+0336`; use a `line` element for strikethroughs and switch `fontFamily` or draw vector strokes if a glyph renders as a `.notdef` box).
- **Bottom legend**: whenever signs appear, place a bottom legend indexing only the signs used (including an explicit non-color entry/swatch for unchanged baseline) in this diagram's domain words (`+ Outbox Relay added`, `✗ Hold expired`). Never use bare color labels (`"blue = added"`, `"plain gray"`).
- **Cold-reader labels & concrete values**: use plain domain words understandable without opening source files; gloss terse or opaque code symbols on first use (`Directories (case "D")`, `group and other (0077)`); use concrete domain values (`3 holds on 1 drill`, never `foo`, `N`, `TODO`); forbid invented short-codes (`K01`, `S1`) and unexplained acronyms.
- **Arrow bindings & opaque canvas**: anchor every arrow with `startBinding` and `endBinding` to bounded elements (and register it in their `boundElements`), never floating on loose text. Pin an opaque light `appState.viewBackgroundColor` (for example, `"#FEFEFE"`) and explicit `strokeColor` values, avoiding `--transparent` unless explicitly requested for a controlled surface, so dark-mode viewers never swallow dark text or strokes.

## JSON v2 Format and Authoring

- **Native Excalidraw by default**, including sequence diagrams (participants, lifelines, messages, and `alt`/`else` fragments as editable elements) with explicit canvas coordinates (never fight an auto-layout engine past 2 renders). Use Mermaid only when explicitly requested.
- Keep external images, links, and remote resources out of the scene.
- Compact JSON v2 (`"type": "excalidraw"`, `"version": 2`, `"appState"`, `"elements"`):
  - Size scenes for reader width (`640–940 px`, ~`700 px` for PR/doc columns) with readable `fontSize` (`>= 14–16 px`) and ~5% horizontal slack inside containers.
  - Every element has a unique `id`, `type`, `x`, `y`, `width`, and `height` (non-negative).
  - Lines and arrows include `points` relative to origin; text elements include `text` and `fontSize`.
  - Include styling, alignment, and bindings (`boundElements`, `containerId`, `startBinding`/`endBinding`) when they affect the drawing; omit repeated defaults (`seed`, `versionNonce`, `updated`, `isDeleted`, `opacity`, empty arrays, and nulls).

### Sequence and Micro-Diagram Precision Rules

- **Sequence diagrams**:
  - **Arrow label-mask rectangles**: place masks **4–6 px ABOVE the arrow shaft** (or trim mask width at least `16 px` short of the arrowhead tip) so masks **never** clip arrowheads.
  - **`✓`/`✗` step icons**: anchor vector or text `✓`/`✗` icons tightly next to the step number (`x` computed from the actual label left edge, never colliding with activation bars).
  - **Line semantics & timeouts**: separate `alt`/`else` fragment divider lines from response arrows in the legend; use a local note or broken indicator for `timeout (no response)` instead of an arrow originating from an unresponsive peer; match async queue-consume line style (dashed, not solid sync).
- **Micro-diagrams**:
  - **Vector `~` glyph**: draw vector `~` with the **same optical height and stroke weight** as `+`, `-`, `✓`, and `✗`.
  - **Columnar & delimiter alignment**: align all right-hand annotation comments on a **single `x` column** in record/schema cards; give literal delimiters (`&`, `?`, `/`) horizontal breathing room from adjacent pills; offset horizontal strikethrough `line` elements cleanly from the `-` prefix.

## Single-Command Rendering (`vizctl render-excalidraw`), `E1..E7` Lint, `1x` Verification, and Leak Check

Render offline in **one command** with `vizctl render-excalidraw` (aliases: `excalidraw`, `draw`), which embeds `github.com/alexrios/godraw` directly as an in-process Go library (21 core fonts embedded, no Node/Chromium, no external `godraw` CLI requirement, and no command chaining):

```bash
# Single call for PRs/MRs/docs: E1..E7 scene lint + leak-check + SVG + 1x PNG preview (<= 700 px) for vision-language model (VLM) review
vizctl render-excalidraw diagram.excalidraw -o diagram.svg --preview-1x diagram-1x.png

# Single call with all targets (SVG + 2x PNG for Google Docs/Slides/Slack + 1x PNG preview)
vizctl render-excalidraw diagram.excalidraw -o diagram.svg -o diagram.png --scale 2 --preview-1x diagram-1x.png

# Standalone structural and semiotic scene lint without rendering (optionally promoting E2..E7 warnings to exit 1 via --strict)
vizctl lint-excalidraw diagram.excalidraw [--strict] [--transparent] [--format text|json]
```

`vizctl render-excalidraw` parses the scene once in memory and runs **structural, semiotic, and accessibility scene lint (`E1`..`E7`)** (`E1` fails on empty scene, negative `width`/`height` on any element including deleted ones, or duplicate `id` on active non-deleted elements only; `E2` warns on missing/transparent `viewBackgroundColor` without `--transparent`; `E3` warns on arrows missing valid `startBinding`/`endBinding` to an active element, including self-bindings; `E4` warns on `#RRGGBB` WCAG contrast `< 4.5:1` for normal text against its container/enclosing fill or `viewBackgroundColor`, or `< 3.0:1` for shape borders against `viewBackgroundColor` only; `E5` warns on delta triple-redundancy gaps: tinted shapes missing prefix glyphs `+`/`~`/`-`/`✓`/`✗`/`?`, `strokeStyle` mismatches enforced for `~` (`"dashed"`), `-` (`"dashed"`/`"dotted"`), and `✗` (`"dotted"`/`"dashed"` or solid `strokeWidth >= 2.5`) only while skipping borderless `transparent` shapes, or missing legend; `E6` warns on cold-reader placeholders like `foo`/`bar`/`TODO`/`N items` or unglossed invented short-codes like `K01`/`S1`/`RL`; `E7` warns when estimated text width or height overflows its enclosing container shape) plus **in-process `leak-check`** across the `.excalidraw` input and every generated `.svg` automatically.

Verified `vizctl render-excalidraw <scene.excalidraw|->` flags: repeatable `-o`/`--out <file|-|dir/>` (infers `.svg` or `.png` from extension), `--preview-1x <file.png>` or `--preview` (writes `<stem>-1x.png` at `scale=1`, `max-width=700`), `--format <png|svg>`, `--scale <float>`, `--max-width <px>`, `--max-height <px>`, `--padding <px>`, `--theme <light|dark>`, `--transparent`, `--frame-id <id>`, `--all-frames` (with `-o <dir/>`), `--fonts-url <url|dir|none>`, `--timeout <ms>`, `--strict` (treats `E2`..`E7` warnings as `exit 1`), `--no-lint`, `--no-leak-check`, `--deny-list <FILE>` (keep outside scanned targets), and repeatable `--allow-host <HOST>`. If `vizctl` is missing from `PATH`, install it with `go install github.com/alexrios/vizctl/cmd/vizctl@latest` or `mise run install` in the cloned `vizctl` repository.

### Delivery Workflow

1. Save `.excalidraw` to the requested destination (keep outside the repo in session artifacts or PR attachments unless versioned docs are explicitly requested).
2. **Run `vizctl render-excalidraw` in a single invocation** producing target outputs (`-o diagram.svg` and/or `-o diagram.png --scale 2` for Google Docs, Slides, or Slack) together with `--preview-1x diagram-1x.png` (or `--preview`), passing `--deny-list FILE` (stored outside the target directory) or `--allow-host HOST` when applicable. Both `E1`..`E7` scene lint and `leak-check` run automatically in-process.
3. **Inspect `diagram-1x.png` at true `1x` reader width** (`<= 700 px`) via `read_file`. Never rely solely on `--scale 2` (`1400 px`) Retina previews, which mask cramped text. Check cold-reader labels, sign/border consistency, arrow bindings, clipping, and overlaps; after any JSON fix, re-run the single `vizctl render-excalidraw` command and re-inspect the `1x` PNG.
4. Return clickable (`file://`) links to the scene and exported files, paired with a **1-sentence caption** and **semantic `alt text`**. Keep problem framing and the searchable thesis in prose before the figure, note which redundant step-by-step topological narration can be cut, and state any material verification gaps.
