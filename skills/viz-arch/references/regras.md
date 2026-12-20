# Architecture diagram review

These checks guide judgment across diagram formats. The optional D2 linter automates only the checks listed at the end; it is a heuristic scanner rather than a complete parser.

## Meaning, routing, and provenance

- **Question and format fit**: The diagram answers one clear question for an identifiable audience, and spatial structure earns its cost over prose (`<= 3` unbranched steps), `viz-table` (non-topological option matrices), or `viz-chart` (quantitative series and proportions).
- **Viewpoint and abstraction**: Viewpoint and abstraction level match the question. Include a detail only when it changes understanding or a decision; link separate views instead of mixing incompatible C4 levels or branching scenarios into one figure.
- **Epistemic and empirical provenance**: Clearly separate **observed** deployed structure, **proposed** changes (`+`, `~`, `-`), and **unknowns** (`?`); never present hypotheses or transient operational snapshots as established architecture. When a diagram cites empirical counts, rates, or latencies, state the **measurement source and cutoff date/window** (in a subtitle, note, or caption). If inspected code or system evidence contradicts the brief, fix the prose claim rather than drawing an untrue diagram.
- **Consistent semantics**: Relationship direction, purpose labels, relevant protocols, and ownership/deployment boundaries remain consistent throughout the view.

## Communication, labels, and accessibility

- **Prose-diagram *Relais* and advance organizer**: Prose *before* the figure frames the problem and states the searchable thesis (advance organizer). Pair every delivered figure with a **1-sentence caption** stating what to look at and **semantic `alt text`** summarizing the structural takeaway; cut only redundant step-by-step topological narration from surrounding prose.
- **Question- or claim-led title**: The title states the architectural question answered or claim established (or explicit C4 view and scope), not a vague topic noun.
- **Cold-reader label check**: Inspect every rendered label as a reader without the source file open. Terse or opaque code tokens are glossed on first use (`Directories (case "D")`, `group and other (0077)`), concrete domain values replace placeholders (`3 holds on 1 drill`, never `foo` or `N`), and no invented reference codes (`K01`, `S1`, `RL`) or unexplained acronyms appear.
- **Strict arrow anchoring**: Every connector starts and ends on a bounded element (box, actor, cylinder, queue, lifeline)—never on floating text or empty canvas—and targets the responsible inner element rather than a grouping boundary when appropriate.
- **Orthogonal channels, legend, and WCAG/CVD compliance**: Shapes preserve architectural ontology while deltas (`+`, `~`, `-` struck) and outcome/epistemic valence (`✓`, `✗`, `?`) use triple redundancy (prefix glyph + border style + accessible fill/stroke), keeping `+` visually distinct from `✓` and baseline elements neutral/achromatic. Legends index only present signs in domain words, giving baseline an explicit non-color structural label rather than `"plain gray"` or `"blue = added"`. In D2 legends, edges (`sync`/`async`/redrive) use real edges between compact/invisible anchors and human actors use `shape: person` (never rounded rectangles), with font readable at `1x`. Normal text meets `>= 4.5:1` contrast against fill (WCAG 1.4.3 AA), borders/arrows meet `>= 3.0:1` against both canvas and fill (WCAG 1.4.11), palettes remain distinct across protanopia, deuteranopia, and tritanopia, and the canvas uses an opaque background with pinned colors.
- **Layout and cognitive load**: Crossings, colliding or clipped labels, and lopsided whitespace prompt scope or layout adjustments. Leave generous padding inside dashed boundaries so edge labels do not cross boundary borders. Around 7 focal groups, ~20 total elements, or ~6 sequence participants serve as review prompts to split or abstract (heuristics, not hard caps). *Before/After* panels and multi-step sequences preserve identical coordinates so only the delta moves.

## Verification, `1x` sizing, and pre-publish security

- **True `1x` reader-width sizing and inspection**: Size canvas geometry near the target display width (typically `<= 640–700 px` for PR/MR and document columns, up to `~940 px` for wide pages) so body text stays `>= 12–13 px` (`13–15 px` preferred) **without downsampling**. Always rasterize and visually inspect the rendered PNG at **true `1x` reader width** (for example, `700 px`) after the final edit; inspecting only a `2x` Retina export (`1400 px`) masks `< 11 px` downsampled text that becomes illegible in the actual column.
- **Renderer discipline and source check**: Render the actual source—for D2, `vizctl render-d2 diagram.d2 -o diagram.svg --preview-1x diagram-1x.png` runs `lint-d2`, embedded pure-Go `d2` rendering (`tala` layout by default, plus `elk` and `dagre`; see `d2-diagrams` for authoring details), `leak-check`, and a `<= 700 px` `1x` PNG preview in one command; for Excalidraw, `vizctl render-excalidraw` runs `E1`..`E7` lint, `godraw` rendering, `1x` preview, and `leak-check` in one command; for 2.5D isometric interactive HTML, `vizctl render-iso spec.iso.json -o out.html --preview-1x out-1x.png` runs `lint-iso` (`I1`..`I4`), self-contained HTML generation, `leak-check`, and a `<= 700 px` `1x` PNG preview in one command. Verify in source that every tinted box has its prefix sign and matching border style and uses real `<text>`. Do not re-render routine diagrams in simulated CVD views unless the palette changes. If an auto-layout engine still collides or misaligns key comparisons after **2 renders**, edit the generated SVG/canvas coordinates directly rather than fighting layout constraints for a third pass.
- **Pre-publish leak check**: Before committing or publishing diagrams and sources (`.svg`, `.d2`, `.mmd`, `.puml`, `.excalidraw`, `.iso.json`, `.html`) to MRs/PRs, shared docs, or external threads, ensure the leak scanner runs (`vizctl render-d2`, `vizctl render-excalidraw`, and `vizctl render-iso` run it in-process by default; run `vizctl leak-check` directly for Mermaid, PlantUML, hand-authored SVG, or batch directories) to catch local machine paths, emails, secrets/tokens, disallowed URLs or userinfo bypasses, and secrets split across sibling `<text>`/`<tspan>` or JSON nodes:
  ```bash
  vizctl leak-check [PATHS...] [--deny-list FILE] [--allow-host HOST ...]
  ```

  Keep any `--deny-list` file **outside** the scanned target directory (the scanner exits `2` if the deny-list lies inside a scanned path so confidential watchlists never ship).
- **Reproducible delivery and ADR linkage**: Deliver editable source, imports, or generator scripts alongside rendered outputs according to destination conventions. Link consequential architectural decisions to their ADR or decision record when one exists; routine diagrams do not require a new ADR.

## Do / Do not

| Do | Do not | Why |
|---|---|---|
| Reserve diagrams for topology, concurrency, protocol order, or 2D spatial alignment; route matrices to `viz-table` and metrics to `viz-chart`. | Draw 3 unbranched steps as boxes or sketch uncalibrated metric charts by hand. | Prose reads faster for linear steps, tables align multi-attribute choices cleanly, and hand-drawn charts distort quantitative scale. |
| Keep C4 / Enterprise Integration Patterns (EIP) shapes (`person`, `database`, `queue`, `boundary`) and layer `+` / `~` / `-` via prefix sign + border pattern + tint. | Flatten queues, databases, and actors into plain rectangles or mark changes with fill color alone. | Shape encodes architectural ontology while triple-encoded delta survives grayscale printing and color-vision deficiency. |
| Restrict `~` + dashed border (`7 4`) strictly to *modified* elements, and strike through `-` removed labels. | Reuse dashed borders for "cached/optional/unchanged" or delete retired elements silently. | Overloading dashed strokes creates sign ambiguity; silent deletion hides what the change removes. |
| Separate `+` (added) from `✓` (verified/good), `✗` (dotted/thick fault), and `?` (unknown/proposed). | Share identical fill and solid border between `+` added and `✓` existing-good in the same view. | Glyph shape is associative, not pre-attentively selective (Bertin); shared fill merges new structure with existing invariants. |
| Index legend entries by swatch + sign/stroke + domain phrase, including an explicit structural label for baseline (`solid outline, no prefix: unchanged baseline`). In D2, render real edges between compact/invisible anchors for `sync`/`async`/redrive and `shape: person` for actors, readable at `1x`. | Write `"blue = added"`, `"plain gray"`, list unused signs, or represent edges/`person` actors as rounded rectangles in D2 legends. | Color-only keys fail CVD readers, zero-sign `"plain gray"` falls back to color naming, and rectangular edge/actor swatches mimic external nodes. |
| Leave generous padding inside dashed boundaries so edge labels never cross boundary borders. | Let edge labels sit across dashed container/boundary strokes. | Crossing strokes degrade readability and blur which boundary owns the relationship. |
| Write plain domain words, gloss terse code tokens on first use (`Directories (case "D")`), and use concrete values (`3 holds on 1 drill`). | Leave bare symbols (`case "D"`, `0077`), placeholders (`foo`, `N`), or invented codes (`K01`, `S1`, `RL`). | Opaque tokens and invented codes force cold readers to open source files or hunt a lookup key instead of reading the diagram. |
| Draw *Before* and *After* with identical coordinates and lane sizes across panels. | Let automatic layout shift unchanged elements between *Before* and *After*. | Spatial invariance isolates the structural delta for direct visual comparison (Marton; Gentner). |
| Anchor every arrow's start and end on a bounded element, targeting the responsible unit inside a boundary. | End arrows on floating text, empty canvas, or outer grouping frames when an inner unit owns the interaction. | Floating endpoints look like stray marks, and boundary-level arrows hide true runtime coupling. |
| Paint an opaque background (for example `#FEFEFE`), pin all strokes/text, and maintain `>= 4.5:1` text and `>= 3.0:1` border/arrow contrast across CVD types. | Leave SVG backgrounds transparent with unpinned colors, or use medium-luminance border hues as small text fill. | Dark-mode hosts swallow unpinned dark strokes on transparent SVGs, and mid-luminance text fails WCAG AA legibility. |
| Design near reader width (`<= 640–700 px`) and visually inspect the rendered PNG at true `1x` (`700 px`). | Judge quality from diagram source text or inspect only a `2x` (`1400 px`) Retina export. | Only the rendered bitmap reveals label collisions, and `2x` upscaling disguises `< 11 px` text that blurs at actual column width. |
| Place problem framing and thesis in prose before the figure, add a 1-sentence caption + `alt text`, cite source + cutoff date on empirical counts, and cut redundant topological narration. | Drop an unframed figure under a heading, narrate every arrow again in prose, or state undated/proposed counts as deployed fact. | Advance organizers prime reading, pruning duplicate narration lowers cognitive load (Mayer), and explicit provenance prevents drift. |
| Run `vizctl leak-check` on sources and vector files before publishing, storing `--deny-list` outside the scanned path. | Ship `.svg`, `.d2`, or `.excalidraw` files unchecked, or place the deny-list inside the target directory. | Vector and source files retain split `<tspan>` strings, local paths, tokens, and internal URLs invisible in bitmap previews. |

## Optional D2 lint checks (`vizctl lint-d2` / `vizctl render-d2`)

| Check | Result |
|---|---|
| D1: missing `title:` | Failure |
| D2: missing `direction:` | Failure |
| D4: unlabeled relationship | Failure |
| D5: more than 20 nodes | Readability warning |
| D6: multiple named classes without a legend (requires the literal English block key `legend:`, even in non-English diagrams; e.g. `legenda:` fails D6 and cascades D5/D9) | Failure |
| D7: incompatible recognized C4 class levels or unscoped components | Failure |
| D9: recognized container or data store without technology in its label | Warning |

No rule requires an organization-specific import or forbids project colors. Class-based checks apply only to recognizable conventions; the renderer and architectural review cover the remaining cases.
