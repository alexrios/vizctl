# vizctl

Single offline Go CLI for linting, leak-checking, palette validation, token inspection, and rendering Excalidraw (`godraw`), D2 (`d2` with TALA, ELK, and Dagre layout engines), 2.5D isometric interactive HTML (`internal/iso`), Vega-Lite (`vego`), and data tables. Built in pure Go (`CGO_ENABLED=0`) without external binaries, headless browsers, or a JavaScript runtime.

![One command: lint, render, leak-check, and 1x preview](docs/pipeline.png)

*Source: [docs/pipeline.excalidraw](docs/pipeline.excalidraw), rendered with `vizctl render-excalidraw --strict`.*

## Install

On **macOS** (Homebrew Cask, published via `.goreleaser.yaml`):

```sh
brew install alexrios/tap/vizctl
```

On **Linux** (or macOS without Homebrew), download a release tarball from GitHub Releases or install with Go (`1.27+`):

```sh
go install github.com/alexrios/vizctl/cmd/vizctl@latest
```

Or build from a local clone via [`mise`](https://mise.jdx.dev) (`mise.toml` pins Go `1.27.5`):

```sh
mise run install         # build bin/vizctl and symlink ~/.local/bin/vizctl
mise run install-skills  # link skills/ into ~/.agents, ~/.claude, ~/.gemini
vizctl doctor            # check embedded engines, profiles, and ~/.agents/skills/ links
```

If you switch between install methods (`brew`, `go install`, and `mise run install`), check that an older binary copy is not shadowing the symlink:

```sh
which -a vizctl && ls -la "$(which vizctl)" && vizctl version
```

If `~/.local/bin/vizctl` is a regular file copy from an older release instead of a symlink to `~/dev/vizctl/bin/vizctl`, run `mise run install` in `~/dev/vizctl` to replace it with a symlink (`ln -sfn`).

## Agent Setup

Paste this prompt into your coding agent for first-time setup:

```text
Set up `vizctl` (`v0.10.0`, https://github.com/alexrios/vizctl) on this workstation for use with my diagram, chart, and table skills.

1. Install the binary for this OS:
   - macOS (Homebrew Cask): `brew install alexrios/tap/vizctl`
   - Linux (or without Homebrew): download the matching archive from GitHub Releases or run `go install github.com/alexrios/vizctl/cmd/vizctl@latest` (requires Go 1.27+).
2. Clone the repository at tag `v0.10.0` (detached HEAD is expected; upgrade later with `git fetch --tags && git checkout <new-tag>`):
   - `git clone --branch v0.10.0 https://github.com/alexrios/vizctl.git ~/dev/vizctl`
   - Run `mise run install-skills` inside `~/dev/vizctl` (links all 4 skills into `~/.agents/skills/`, 3 — `viz-arch`, `viz-chart`, `viz-table` — into `~/.claude/skills/`, and 2 — `viz-arch`, `draw-excalidraw` — into `~/.gemini/config/skills/`). Without `mise`, run `ln -sfn ~/dev/vizctl/skills/<name> <target-dir>/<name>` for `~/.agents/skills/` (all 4, checked by `vizctl doctor`) plus whichever client directories you use.
3. Run `vizctl doctor` and report the status of embedded engines, profiles under `~/.config/vizctl/` (checks `tokens.json`, `theme.json`, and `theme-dark.json` — not `iso.json` or `VIZCTL_ISO_FILE`), and the 4 symlinks under `~/.agents/skills/` (uses `os.Lstat`, so dangling symlinks still report `[ok]`, and ignores `~/.claude/skills/` and `~/.gemini/config/skills/`).
4. If I have an organization token/theme addon repo (`tokens.json`, `theme.json`, `theme-dark.json`), ask for its path before configuring `~/.config/vizctl/`. Otherwise keep the embedded neutral default profile (inspect with `vizctl tokens --format json`).
5. Verify the setup by running `ls -la "$(which vizctl)" && vizctl version` (expected: `0.10.0`) and `vizctl tokens --scope chart --format json`.
```

## Commands

Flags and positional arguments accept any order. Boolean flags accept explicit `=true` / `=false` suffixes (on `cli.Scanner` commands and `excalidraw`). Render commands run lint and `leak-check` in-process by default:

- `render-excalidraw`, `render-d2`, and `render-chart` accept repeatable `-o` / `--out` targets and skip gates with `--no-lint` and `--no-leak-check`.
- `render-iso` accepts a **single required** `-o` / `--output` / `--out <file.html>` target and skips gates with `--no-lint` (`--skip-lint`) and `--no-leak-check` (`--skip-leak-check`).

`validate-palette`, `lint-chart`, `lint-d2`, `lint-excalidraw`, `lint-iso`, and `lint-table` accept `--format text|json` (default: `text`).

| Command | Alias | Checks / Flags | Example |
| --- | --- | --- | --- |
| `render-excalidraw` | `excalidraw`, `draw` | `E1..E7` + leak-check; `--strict`, `--preview`, `--preview-1x`, `--transparent`, `--scale`, `--no-lint`, `--no-leak-check`, `--deny-list`, `--allow-host` | `vizctl render-excalidraw a.excalidraw -o a.svg -o a.png --scale 2 --preview` |
| `lint-excalidraw` | — | `E1..E7` (`--strict`, `--transparent`, `--format text\|json`) | `vizctl lint-excalidraw a.excalidraw --strict` |
| `render-d2` | `d2` | `D1, D2, D4..D7, D9` + leak-check; `--layout tala\|elk\|dagre`, `--preview`, `--preview-1x`, `--theme`, `--dark-theme`, `--pad`, `--sketch`, `--scale`, `--timeout`, `--no-lint`, `--no-leak-check`, `--deny-list`, `--allow-host` | `vizctl render-d2 a.d2 -o a.svg --preview-1x a-1x.png` |
| `lint-d2` | — | `D1, D2, D4..D7, D9` (`--format text\|json`) | `vizctl lint-d2 a.d2` |
| `render-iso` | `iso` | `I1..I4` + leak-check; single `-o`/`--output`/`--out`, `--profile NAME`, `--embed`, `--preview-1x`, `--step`, `--strict`, `--no-lint`/`--skip-lint`, `--no-leak-check`/`--skip-leak-check`, `--deny-list`, `--allow-host` | `vizctl render-iso s.iso.json -o s.html --preview-1x s-1x.png` |
| `lint-iso` | — | `I1..I4` (`--strict`, `--format text\|json`) | `vizctl lint-iso s.iso.json --strict` |
| `render-chart` | `render` | `L1..L12` + leak-check; `--scale`, `--dark`, `--profile NAME`, `--theme FILE`, `--no-theme`, `--no-lint`, `--no-leak-check`, `--deny-list`, `--allow-host` | `vizctl render-chart c.vl.json -o c.svg -o c.png --scale 2 --dark` |
| `lint-chart` | `lint-spec` | `L1..L12` (`--format text\|json`) | `vizctl lint-chart c.vl.json` |
| `validate-palette` | — | OKLab + CVD + WCAG (`--mode light\|dark`, `--surface "#hex"`, `--pairs adjacent\|all`, `--ordinal`, `--tritan`, `--format text\|json`) | `vizctl validate-palette "#0072B2,#D55E00,#009E73" --mode light --pairs all` |
| `lint-table` | — | `T1..T14` (MD/HTML; `--max-cols` default `7`, `--locale` default `pt`, `--format text\|json`) | `vizctl lint-table t.md --max-cols 9 --locale en` |
| `leak-check` | — | paths, URLs, emails, secrets split across SVG/XML/HTML/JSON nodes | `vizctl leak-check . --deny-list ../deny.txt` |
| `tokens` | — | profile JSON/table (`--scope`, `--profile`, `--format`) | `vizctl tokens --scope chart --format json` |
| `mcp` | — | opt-in stdio MCP server (optional `--app-html FILE` / `VIZCTL_APP_HTML` for MCP App clients; 6 model+app tools including `preview_iso`, plus 6 app-only callbacks including `render_iso_app` registered in `tools/list` when `--app-html` / `VIZCTL_APP_HTML` is configured — see [`alexrios/vizctl-antigravity`](https://github.com/alexrios/vizctl-antigravity)) | `vizctl mcp --app-html app.html` |
| `doctor` | — | prints `vizctl 0.10.0 (godraw v0.1.0, vego v0.1.1, d2 v0.9.0, iso 2.5d)`, profiles (`tokens.json`, `theme.json`, `theme-dark.json`), `~/.agents/skills/` symlinks | `vizctl doctor` |
| `version` | `--version`, `-v` | prints `vizctl 0.10.0 (godraw v0.1.0, vego v0.1.1, d2 v0.9.0, iso 2.5d)` | `vizctl version` |
| `help` | `-h`, `--help` | global or per-command flags | `vizctl help render-iso` |

For `leak-check` (and render commands that forward `--deny-list` and repeatable `--allow-host`), `--deny-list` must live outside the scanned target paths (otherwise exits `2`). `leak-check` runs a raw line-by-line Pass 1 (splitting on `\r\n`, `\n`, and bare `\r`) plus a structured Pass 2: strict XML parsing for `.svg`, `.xml`, and `.xhtml` (falling back to the HTML scanner if XML parsing fails); fallback HTML scanning for `.html` and `.htm` (skipping `<script>` and `<style>` bodies in Pass 2 only); and JSON decoded string/link reconstruction for `.json`, `.excalidraw`, and `.iso.json`. Both XML and HTML passes inspect leak-sensitive attributes (`data-*`, `aria-*`, `href`, `src`, `action`, `formaction`, `title`, `alt`, `label`, `summary`, `content`, `placeholder`, `value`, `desc`), and email detection filters retina/asset suffixes (such as `icon@2x.png`) while still catching real emails (such as `alice@2x.io`). `--pairs adjacent` (default) checks neighboring palette entries; `--pairs all` checks every pair. `--preview` automatically writes `<stem>-1x.png` beside the first `-o` (or input file), whereas `--preview-1x <file.png>` writes to an explicit path; both emit a `1x` reader-width PNG (`<= 700 px`). Run `vizctl help <command>` for full flags and rule text.

**Exit codes:** `0` ok (warnings allowed unless `--strict`) · `1` rule/leak/palette/render failure (and spec read/JSON parse errors in `render-chart` only) · `2` CLI usage, input read/parse error (including `lint-iso` and `render-iso`), or deny-list containment error.

**Glossary:** `C4` (Simon Brown's software architecture model: Context, Container, Component, Code) · `CVD` (color-vision deficiency, simulated via Machado 2009) · `Dagre` / `ELK` / `TALA` (D2 graph layout engines) · `Kahn + barycenter` (layered DAG ordering: topological sorting with crossing-reduction heuristics) · `MCP` / `MCP App` (Model Context Protocol; interactive HTML UI extension loaded as a `ui://` resource over stdio) · `OKLab` (perceptual color space) · `WCAG` (Web Content Accessibility Guidelines contrast ratios).

## Architecture & Trust Boundaries

Package layering flows one way from leaf helpers up to CLI/MCP entry points:

- **Leaf helpers:** `internal/cli` (flag scanner), `internal/fileutil` (atomic `StageFile`/`CommitFile` writes and PNG downscaling).
- **Gates & config:** `internal/leakcheck`, `internal/palette`, `internal/tokens`, `internal/speclint`, `internal/d2lint`, `internal/tablelint`.
- **Renderers:** `internal/excalidraw` (`godraw`), `internal/d2render` (`d2`), `internal/chartrender` (`vego`), and `internal/iso` (reuses `d2fonts`, `d2raster`, `d2scene`, and `lib/textmeasure`).
- **Aggregators:** `internal/mcp` (stdio JSON-RPC server) and `cmd/vizctl` (`main`, `doctor`).

Trust boundaries and operational notes:

- **`mcp`:** `preview_excalidraw`/`render_excalidraw_app`, `preview_d2`/`render_d2_app`, and `preview_iso`/`render_iso_app` (not `preview_chart`) accept arbitrary local file paths instead of inline spec/source text, with no root-directory confinement. When content is read from disk (`fromFile`), error payloads redact the file body, whereas successful result payloads return `SceneJSON`/`Source`/`SpecJSON` verbatim alongside the rendered `SVG`. Enforces `jsonrpc: "2.0"` and exposes no `--deny-list` or `--allow-host` flags.
- **`chartrender` (`render-chart`):** `embedLocalData` resolves absolute and `../` local paths referenced by `data.url` (no root confinement; `.csv` is parsed as CSV and any other extension as JSON). Runs `leak-check` on the spec before rendering and on embedded data files after inlining; PNG-only renders do not scan a rendered SVG.
- **`d2render` (`render-d2`):** Compiles with `FS: nil`, resolving relative D2 imports (including `../`) against the input directory on disk. Calls `imgbundler.BundleLocal` on rendered SVGs, blocks HTTP image fetches during rasterization via `offlineRoundTripper`, and writes a `0600` temp `.svg` to run `leak-check` on PNG-only renders.
- **`iso` (`render-iso`):** Escapes SVG attributes/text with `html.EscapeString` and rewrites `</` to `\u003c/` inside the inline JSON payload. Stages HTML atomically via `fileutil.StageFile`/`CommitFile` (preserving pre-existing `-o` files on failure) and creates a `0600` `$TMPDIR` scratch `.html` copy when `-o` lacks `.html`/`.htm`. `--preview-1x` PNG is written directly via `os.WriteFile` (`0o644`) *after* HTML commits (non-atomic; never written if HTML fails `leak-check`).
- **`excalidraw` (`render-excalidraw`):** Stages all file outputs via `fileutil.StageFile`/`CommitFile` (preserving pre-existing outputs on failure) and stages stdin (`-`) and stdout SVGs via `0600` temp files for `leak-check`.

## Examples

All images below use the embedded neutral default profile (no `~/.config/vizctl/` overrides) and illustrative sample data. `docs/`, `images/`, and `examples/iso/` stay repo-only and are excluded from release tarballs (`.goreleaser.yaml`).

### Excalidraw

![Architecture delta diagram showing added Redis cache with solid blue border, modified Order API, and removed Legacy Poller](images/excalidraw-delta.png)

*Rendered with `vizctl render-excalidraw ... --scale 2 --strict`.*

### D2

| TALA layout | Dagre sketch layout |
| --- | --- |
| ![C4 container diagram showing Order API, PostgreSQL, Outbox Relay, Event Queue, and Mailer Worker with labeled edges](images/d2-architecture.png) | ![Hand-drawn Dagre sketch of the Order Platform outbox architecture with Buyer, containers, Event Queue, and legend](images/d2-sketch.png) |
| *Rendered with `vizctl render-d2 ... --layout tala --scale 1.5`.* | *Rendered with `vizctl render-d2 ... --layout dagre --sketch --scale 1.5`.* |

### 2.5D Isometric (`render-iso`)

`internal/iso` turns a declarative `.iso.json` spec into a dual output: a self-contained, offline HTML/SVG player (`ToSVGScoped`, with zero external CDNs or external script loads — inline JSON data and player JS `<script>` tags only) and an optional `<= 700 px` `1x` PNG preview rasterized in pure Go via `d2scene` and `d2raster`.

```sh
vizctl lint-iso examples/iso/checkout-evolution.iso.json --strict
vizctl render-iso examples/iso/checkout-evolution.iso.json -o out/checkout-evolution.html --step 0 --preview-1x out/step0-1x.png
```

Key `.iso.json` capabilities (authoritative schema in `internal/iso/schema.go`; rules `I1..I4` via `vizctl help lint-iso`):

- **Spec versions:** `version: 1` (single-state `scene`) and `version: 2` (multi-state `steps[]` evolution with `Prev`/`Next` stepper and change chips).
- **Layout:** `layout: "auto"` runs a deterministic layered DAG grid layout (Kahn + barycenter). If **any** entity omits `x` or `y`, full auto-layout runs and overwrites **all** entities' coordinates even when `layout: "manual"` is set.
- **Entities & annotations:** closed set of 7 kinds (`client`, `lb`, `service`, `db`, `cache`, `queue`, `external`), optional `sublabel`, floating `badge` (`{text, tone}`), `replicas`, `detail`, and delta states (`none`, `added`, `modified`, `removed`, `fault`).
- **Tones:** closed enum `neutral`, `primary`, `secondary`, `ok`, `warn`, `danger`.
- **Player chrome:** `lang: "en" | "pt-BR"` (default `"en"`), dark-mode toggle with golden hover/selection highlight (`#F5B942`), animated flow packets (`rate`, `bounce`), and `--embed` compact mode. Whenever rendered inside an iframe (`window.parent !== window`, not gated on `--embed`), the player posts `vizctl:resize` auto-height messages.
- **Lint rules (`I1..I4`):** `I1` schema/version/lang/layout/badge tone/unique IDs · `I2` referential integrity (`links`, `zones.members`, contiguous `flows.route`) · `I3` grid collision check (post auto-layout) · `I4` density budget (`> 12` entities or `> 18` links warns) and required legend.

Ready-to-run specs in `examples/iso/` (`examples/iso/out/` is gitignored):

- `auto-layout-demo.iso.json`
- `checkout-cache.iso.json`
- `checkout-evolution.iso.json`
- `edge-read-replicas.iso.json`
- `payments-async.iso.json`

<!-- Optional visual walkthrough GIF/screenshot of checkout-evolution.html (step switching, golden dark-mode highlight, packet animation) can be captured under images/ and linked here later. -->

### Vega-Lite Charts

| Grouped bar (light) | Grouped bar (dark) |
| --- | --- |
| ![Grouped bar chart on light surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-light.png) | ![Grouped bar chart on dark slate surface comparing p95 API latency before and after cache rollout across four regions](images/chart-bar-dark.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --dark --scale 2`.* |

| Multi-series line | Sequential heatmap (`pt-BR` locale) |
| --- | --- |
| ![Multi-series line chart showing hourly queue ingestion, processing, and retry rates peaking near 02:00 UTC](images/chart-line.png) | ![Sequential blue heatmap showing weekday error rate spikes concentrated in the 09h UTC deploy window](images/chart-heatmap.png) |
| *Rendered with `vizctl render-chart ... --scale 2`.* | *Rendered with `vizctl render-chart ... --scale 2`.* |

## Custom Org Profiles

`vizctl` ships neutral, colorblind-safe defaults. Override without modifying the repo by placing JSON files under `~/.config/vizctl/` (or `$XDG_CONFIG_HOME/vizctl/`). Run `vizctl tokens --format json` to inspect the embedded schema. Custom `theme.json` values merge underneath each spec's `config` block (spec wins).

| File | Env override | Used by |
| --- | --- | --- |
| `tokens.json` | `VIZCTL_TOKENS_FILE` | `vizctl tokens` (`--profile NAME\|FILE`), `vizctl doctor` |
| `theme.json` | `VIZCTL_THEME_FILE` | `vizctl render-chart` (`--profile NAME`, `--theme FILE`), `vizctl doctor` |
| `theme-dark.json` | `VIZCTL_THEME_DARK_FILE` | `vizctl render-chart --dark` (`--profile NAME`), `vizctl doctor` |
| `iso.json` | `VIZCTL_ISO_FILE` | `vizctl render-iso` (`--profile NAME`) |

To keep multiple named profiles side by side (added in `v0.6.0`), place them under `~/.config/vizctl/profiles/<NAME>/{tokens,theme,theme-dark,iso}.json` and select one via `--profile <NAME>` or `VIZCTL_PROFILE=<NAME>`. Pass `default` to force the embedded neutral profile even when root files exist:

```sh
vizctl tokens --profile default --format json
vizctl render-chart chart.vl.json -o chart.svg --profile acme
VIZCTL_PROFILE=acme vizctl doctor
```

Resolution order (`internal/tokens/tokens.go`):

- **`tokens.json` (`loadProfile`):** explicit `--profile FILE|NAME` (when path exists, contains `/` or `\`, or ends in `.json`, reads that file; `default` returns embedded neutral; a missing named profile exits `2` and does **not** fall through) → `VIZCTL_TOKENS_FILE` → `VIZCTL_PROFILE` (`default` returns embedded neutral; a missing named profile exits `2` and does **not** fall through) → root `~/.config/vizctl/tokens.json` → embedded neutral default.
- **`theme.json`, `theme-dark.json`, and `iso.json` (`ResolveConfigFile`):** explicit `VIZCTL_*_FILE` override → `--profile <NAME>` / `VIZCTL_PROFILE` (does not accept `--profile FILE`; `default` returns `""`, and a missing file under a named profile immediately returns `""` — embedded default — without falling through to the root config dir) → root `~/.config/vizctl/<file>` → embedded neutral default.

### Isometric color profiles

Place an optional `iso.json` in `~/.config/vizctl/profiles/acme/` (or set `VIZCTL_ISO_FILE`). Each key is a built-in `#RRGGBB` color from the ISO canvas or player template; each value replaces that color across light/dark styles and PNG previews (CSS `rgba(...)` glows remain untouched). Both keys and values must be exact 7-character `#RRGGBB` hex strings, and case-insensitive duplicate keys are rejected. Syntax and uniqueness are checked only — overrides are **not** WCAG or CVD validated. Overriding a solid face color also replaces its SVG gradient with the same solid color as the PNG preview. Partial maps retain all other defaults:

```json
{"#F6F1E9": "#F8FAFC", "#11161D": "#101827", "#0060A8": "#3154AF"}
```

```sh
vizctl render-iso examples/iso/checkout-evolution.iso.json --profile acme -o checkout.html --preview-1x checkout.png
```

MCP Iso tools (`preview_iso`, `render_iso_app`) use the built-in palette only and ignore `iso.json` / `VIZCTL_ISO_FILE`.

Additional runtime environment variables:

- `EXCALIDRAW_FONTS_URL`: optional CJK font mirror, local directory, or `none` for `render-excalidraw` (same as `--fonts-url`).
- `ALLOW_HOSTS`: extends the safe URL host allow-list in `leak-check` (same as repeatable `--allow-host`).

## Limitations & Non-Goals

- **Font fallback:** `render-chart` checks `~/Library/Fonts` only (macOS path in `internal/chartrender/chartrender.go`); Linux and headless environments fall back to the Go Font Family (`BSD-3-Clause`) embedded in `vego`. `godraw` embeds 21 core fonts with optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for CJK glyphs. `d2` uses bundled and system fonts. For `render-iso`, `--preview-1x` measures and renders text with bundled `d2` fonts (`SourceSansPro`, `SourceCodePro`) whereas standalone HTML relies on OS system font stacks.
- **`leak-check` scope & atomic output staging:** Scans text, Markdown, D2, SVG/XML/XHTML/HTML, and JSON/Excalidraw/`.iso.json` files only; skips `.git`, `__pycache__`, `node_modules`, `.venv`, and binary extensions (`.png`, `.jpg`, `.jpeg`, `.gif`, `.webp`, `.ico`, `.pdf`, `.pyc`, `.woff`/`.woff2`, `.ttf`/`.otf`, `.zip`, `.gz`). `render-excalidraw`, `render-d2`, `render-chart`, and `render-iso` (HTML only) stage outputs via `fileutil.StageFile`/`CommitFile` so failed checks preserve pre-existing outputs; `render-iso` writes `--preview-1x` PNG directly after HTML commits.
- **MCP preview `leak-check`:** `preview_chart`, `preview_excalidraw`, `preview_d2`, and `preview_iso` all run `leak-check` in-process and block leaked previews with a render error.
- **Tables are lint-only:** `lint-table` validates Markdown pipe tables and HTML `<table class="viz">` artifacts; there is no table-to-PNG renderer.
- **D2 multi-board PNGs:** `render-d2` rasterizes the root board only even when a source declares `layers`, `scenarios`, or `steps`.
- **Chart locale:** `render-chart` always applies `pt-BR` number and date locales (`vego.PtBRFormat()`, `vego.PtBRTimeFormat()`); there is no `--locale` flag on `render-chart` (visible as comma decimals on the [heatmap colorbar above](#vega-lite-charts)).
- **Input read/parse exit codes:** Unlike other subcommands (exit `2`, including `lint-iso` and `render-iso`), `render-chart` exits `1` on spec read or JSON parse errors.
- **2.5D Isometric (`render-iso`) scope & parity:**
  - Built-in palettes apply by default; `iso.json` / `VIZCTL_ISO_FILE` can remap `#RRGGBB` hexes in CLI renders (syntax and uniqueness checked only — not WCAG/CVD validated), while MCP Iso tools use the built-in palette only. For the built-in themes, `[Primary, Secondary, Ok]` are checked via `internal/palette` (`LightPalette` strictly; `DarkPalette` for CVD floor and surface contrast) alongside direct WCAG contrast checks on core inks, links, tones, and floating badges.
  - Link routing uses L-bends and 1-midline doglegs only, not general multi-obstacle routing, so dense graphs can crowd labels and badges.
  - `--preview-1x` (`d2raster`) renders flat solid fills and omits SVG gradients, `<filter>` blur/drop shadows, dark-mode CSS overrides, hover/selection golden glow (`#F5B942`), and packet animation. Use `1x` PNG previews to verify geometry and label legibility, not final HTML effects.
  - Whenever loaded in an iframe (`window.parent !== window`, regardless of `--embed`), the standalone HTML posts `{ type: "vizctl:resize", height }` via `ResizeObserver` (`>= 2px` debounce, height clamped to `0..10000`) targeting `document.referrer` origin, then `window.location.origin`, falling back to `"*"` only for opaque/`file://` iframes. Parent hosts should validate `ev.data?.type === "vizctl:resize"` and check for a finite number.
- **Offline default & opt-in network:** `d2render`, `vego`, and `internal/iso` perform no runtime network calls (`d2render` blocks HTTP asset fetches via `offlineRoundTripper`; `player.html.tmpl` has zero external CDNs or external script loads — inline JSON data and player JS `<script>` tags only). Optional `--fonts-url` / `EXCALIDRAW_FONTS_URL` for Excalidraw CJK fonts and consumer HTML Vega-Embed snippets in the bundled skills are opt-in outside the default CLI render path.

## Bundled Skills (`skills/`)

| Skill | Scope |
| --- | --- |
| `viz-arch` | Architecture & spatial micro-diagram rules, entropy gate (prose vs table vs chart), 2.5D isometric HTML (`render-iso`/`lint-iso`) workflow, clean-context brief |
| `viz-chart` | Vega-Lite chart canon, channel mapping, destination sizing |
| `viz-table` | Markdown & HTML table canon (`T1..T14`), `n/d` vs `n/a`, no em-dash |
| `draw-excalidraw` | Native Excalidraw JSON v2 authoring, delta semiotics (`+`/`~`/`-`), `1x` review |

## Dev & Releases

```sh
mise run test                      # go test -race -count=1 ./...
mise run lint                      # gofmt + go vet ./...
goreleaser check                   # validate .goreleaser.yaml
goreleaser release --snapshot --clean
```

## License

[AGPL-3.0](LICENSE). Embedded third-party notices live in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) (`godraw` MIT, `vego` MIT, `d2` MPL-2.0).
