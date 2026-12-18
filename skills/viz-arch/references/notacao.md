# Architecture notation

The Agent preserves the project's notation and applies consistent semantics across Mermaid, D2, and vector or canvas diagrams. No organization-specific palette, font, or template import is required; visual encoding follows perceptual accessibility and channel-orthogonality rules.

## Elements (architectural ontology)

Shape and class encode **what an element is** (its architectural ontology). Never flatten actors, data stores, queues, or boundaries into uniform generic rectangles just to highlight a change.

| Concept | Meaning | Optional D2 class name |
|---|---|---|
| Person | A role or actor using a system | `person` |
| Software system | A system in focus or a neighboring system | `system` |
| External system | A system outside the scope or ownership boundary | `system-external` |
| Container | A deployable or executable unit, such as an API, worker, or web application | `container` |
| Component | An internal code responsibility within a container | `component` |
| Data store | Persistent data such as a relational database or object store | `database` |
| Messaging channel | A queue, topic, or stream | `queue` |
| Boundary | A scope, ownership, deployment, or network grouping | `boundary` |

These class names support the optional D2 architecture linter (`vizctl lint-d2`). Other notation remains valid; Mermaid and raw SVG/canvas formats do not need to emulate D2 classes. Include implementation technology in labels when it helps the reader (conventionally in brackets, such as `[Go HTTP API]` or `[PostgreSQL]`, on container and data-store views).

## Relationships

- Label relationships with purpose, such as `"places an order"` or `"reads inventory"`, and add protocols or data formats when relevant (`[HTTPS/JSON]`, `[gRPC]`).
- Arrow direction consistently represents dependency or data flow; the title or surrounding prose states the convention when ambiguous.
- Structural views generally omit response arrows. Sequence views show responses when they explain the scenario.
- Distinguish synchronous calls from asynchronous delivery with labels or connector line styles, explained in a legend where needed. The class names `sync` and `async` are optional D2 conventions. Keep connector line styles distinct in role from element border styles.
- Target the responsible element inside a boundary rather than the outer grouping frame when that is the actual runtime relationship, and anchor every arrow at both ends to bounded elements (never to loose floating text).

## Orthogonal change (delta) and valence overlay

When a diagram explains a modification, migration, or failure mode, layer **diachronic change** or **outcome/epistemic valence** orthogonally onto the element's architectural shape using **triple redundancy** (prefix glyph + border pattern + accessible fill/stroke). Meaning must survive grayscale rendering and all forms of color-vision deficiency.

| Role | Prefix / text cue | Element border | Fill and stroke rule | Semantic constraint |
|---|---|---|---|---|
| Baseline (unchanged) | *(none)* | Solid neutral (`1–1.5 px`) | Neutral surface fill, pinned neutral stroke | Keep unchanged context achromatic so only the subject stands out (Von Restorff isolation). |
| Added | `+` | Solid accent (`1.5–2 px`) | Light accent tint + full-chroma stroke | Introduced by this change. |
| Modified | `~` | Dashed accent (for example `7 4`) | Light secondary-accent tint + full-chroma stroke | **Strictly** for changed elements or rules; never overload for "unchanged/cached" or "optional." |
| Removed | `-` + struck-through label | Dashed neutral (for example `8 5`) | Muted neutral fill + medium-neutral stroke | Retired by this change, or an explicit non-stored invariant. Never omit silently when removal matters. |
| Verified / chosen | `✓` | Solid (`1.5–2 px`) | Distinct CVD-safe hue from `+`, or untinted box when co-present with `+` | Confirmed invariant, accepted input, or chosen option. |
| Fault / rejected | `✗` | Dotted (`2 3`, `2 px`) or thick solid (`>= 2.5 px`) | Light alert tint + full-chroma alert stroke | Failure path, rejected input, or violated constraint. |
| Unknown / proposed | `?` | Fine-dotted or subdued frame | Unfilled or muted neutral surface | Unverified hypothesis or open question; never style as observed baseline or `~` modified. |

- **Keep valence visually distinct from `+` added**: In Bertin's retinal hierarchy, glyph shape alone is *associative*, not pre-attentively *selective*. Do not assign identical fill and border to `+` (new) and `✓` (existing good/verified) within the same figure; separate them via distinct CVD-safe hues or keep verified baseline statements untinted.
- **Sign-indexed legends (including baseline)**: Place a legend at the bottom whenever prefix signs, border styles, or multiple classes appear, listing **only** symbols actually present. Name the sign, border cue, and domain meaning in the diagram's own words (for example, `[swatch] + solid: added outbox worker`, `[swatch] ✗ dotted: hold expired`), never bare colors (`"blue = added"`). When baseline elements contrast with deltas, give baseline an explicit non-color swatch and structural label (`[swatch] solid outline, no prefix: unchanged baseline`) instead of a zero-sign color fallback such as `"plain gray"`.
- **D2 legend geometry and boundary padding**: Never represent edges (`sync`, `async`, redrive) or `person` actors as rounded rectangles in a D2 legend—render real edges between compact/invisible legend anchors and use `shape: person` for human actors so swatches match the diagram's actual ontology. Keep legend font size readable at `1x` (especially on wide layouts) and leave generous padding inside dashed `boundary` containers so edge labels never cross boundary borders.

## Labels, glossing, and concrete examples

- **Cold-reader clarity**: Write plain domain words that an engineer unfamiliar with the local file can read without opening source code. Lead titles with the question answered or claim established (or explicit C4 view and scope) rather than a bare topic noun.
- **Gloss terse or opaque code symbols on first use**: Pair exact identifiers, enum tags, or bitmasks with plain meaning—for example, `Directories (case "D")` instead of bare `case "D"`, and `group and other (0077)` instead of bare `0077`.
- **No invented short-codes or unexplained acronyms**: Spell out concepts (`Key metric`, `Retry loop`); never invent reference codes (`K01`, `S1`, `RL`) to squeeze text into small boxes, and expand domain-specific acronyms on first appearance.
- **Concrete domain values**: Populate examples, cardinalities, keys, and payloads with realistic values (`3 holds on 1 drill`, `DRL-0042`, `2026-12-08 14:02`) rather than abstract placeholders (`N items`, `M`, `foo`, `TODO`).

## View-specific guidance, spatial micro-views, and format boundaries

### Architectural views

- **C4**: Select one primary abstraction level per view. Components belong inside their owning container boundary; context views emphasize the system in focus and its external actors and neighboring systems.
- **Sequence**: Show one coherent scenario with enough participants and responses to answer the question. Split scenarios when branches obscure interaction order.
- **Deployment**: Identify runtime locations and the deployable units placed there. Include environment, account, or region when the distinction matters.
- **Messaging**: Model channels (`queue`) as explicit elements when delivery behavior matters. Distinguish point-to-point, publish-subscribe, dead-letter handling, and competing consumers. Collapse replicas unless replica divergence is the subject.

### Spatial micro-views

Use fixed-coordinate vector or canvas micro-views when geometric alignment carries the explanation:

- **Before / After comparison**: Draw the **identical spatial layout twice** (preserving coordinates, column widths, and alignment) so only the delta changes between *Before* and *After* (Marton's variation theory; Gentner's structure-mapping). Mark absent slots explicitly with muted placeholder frames when new elements appear in *After*.
- **String, URI, or payload anatomy**: Render one concrete literal in monospace (such as `north/DRL-0042/3?due=2026-12-15`), underline or bracket each segment in place, and index segments to aligned rows explaining disposition (`✓` checked, `~` parsed then ignored, `✗` rejected) and rationale.
- **Record or schema card**: Show one concrete record or row with realistic field values, highlight added/modified/removed keys in place (`+ caused_by: clock:tick-7713`), and call out **explicit never-stored invariants** (`- member_phone` struck and dashed: *never stored in an event*).
- **Wireframe / layout delta**: Sketch low-fidelity UI chrome in neutral outline (not a screenshot) and tint/sign **only** the added, modified, or removed region alongside its trigger conditions.

### Format boundaries

- **Prose**: Trivial linear flows (`<= 3` sequential steps with no branching, concurrency, or boundary crossing) belong in prose.
- **`viz-table`**: Non-topological option comparisons and feature/criteria matrices belong in `viz-table`, not box-and-arrow diagrams.
- **`viz-chart`**: Quantitative series, proportions, latency distributions, and metric timelines belong in `viz-chart` with calibrated axes, never hand-drawn shapes.

## Accessibility, theme pinning, and delivery

- **Contrast thresholds**: Normal label and body text must meet **WCAG 1.4.3 AA (`>= 4.5:1`)** against its immediate fill (`>= 3.0:1` applies only to large bold titles). Pair light, low-saturation tint fills with dark ink (or dark fills with light ink); **never** use medium-luminance border hues as small text color on light backgrounds. Element borders, connector lines, and arrowheads must meet **WCAG 1.4.11 (`>= 3.0:1`)** against **both** the canvas background and adjacent element fills.
- **Color-vision deficiency (CVD) resilience**: Select palettes that remain distinguishable under **protanopia, deuteranopia, and tritanopia** (for example, Okabe-Ito-class blue, amber-orange, vermillion, and neutral combinations), and never pit red against green.
- **Opaque canvas and pinned colors**: Paint an explicit **opaque canvas background** (such as a full-size `#FEFEFE` background rectangle; avoid transparent canvases or literal `white` in tools like PlantUML that treat `white` as transparent) and explicitly pin every text, border, and connector color so host dark/light themes cannot invert or hide dark strokes.
- **Typography and delivery**: Keep text as real selectable `<text>` (never outlined paths), use system sans-serif for prose labels and monospace for literal tokens, and leave ~5% horizontal slack for cross-platform font metrics. Ship static visuals for code review and documents; animate only opacity, dash-offset, or highlights when temporal state change is the point, without moving or resizing objects. Reusable imports remain beside D2 source when required, and renderer-specific syntax or export commands belong to the selected technical skill.
