// Package mcp implements the opt-in `vizctl mcp` stdio JSON-RPC 2.0 MCP server,
// executing all vizctl linters, renderers, palette checks, and token inspection
// directly in-process without spawning external subprocesses.
package mcp

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/vizctl/internal/chartrender"
	"github.com/alexrios/vizctl/internal/cli"
	"github.com/alexrios/vizctl/internal/d2lint"
	"github.com/alexrios/vizctl/internal/d2render"
	"github.com/alexrios/vizctl/internal/excalidraw"
	"github.com/alexrios/vizctl/internal/iso"
	"github.com/alexrios/vizctl/internal/leakcheck"
	"github.com/alexrios/vizctl/internal/palette"
	"github.com/alexrios/vizctl/internal/speclint"
	"github.com/alexrios/vizctl/internal/tokens"
)

const (
	appURI          = "ui://vizctl/app.html"
	appMimeType     = "text/html;profile=mcp-app"
	serverName      = "vizctl"
	defaultProtoVer = "2025-03-26"
)

const usageText = `Usage: vizctl mcp [--app-html FILE]

Run vizctl as a stdio JSON-RPC 2.0 MCP server executing all linters, renderers,
palette validators, and token inspection in-process.

Flags:
  --app-html <FILE>   Optional HTML bundle served as ui://vizctl/app.html
                      (or set $VIZCTL_APP_HTML) to enable MCP App UI resources
  -h, --help          Show this help message and exit

Exit codes: 0 success, 2 CLI usage error.
`

const demoChartSpec = `{
  "$schema": "https://vega.github.io/schema/vega-lite/v5.json",
  "title": {
    "text": "Completed orders rose 40% in April",
    "subtitle": "Illustrative monthly data rendered offline via vizctl"
  },
  "width": 440,
  "height": 210,
  "data": {
    "values": [
      {"month": "Jan", "status": "Completed", "orders": 10},
      {"month": "Feb", "status": "Completed", "orders": 13},
      {"month": "Mar", "status": "Completed", "orders": 11},
      {"month": "Apr", "status": "Completed", "orders": 14},
      {"month": "Jan", "status": "Pending", "orders": 6},
      {"month": "Feb", "status": "Pending", "orders": 5},
      {"month": "Mar", "status": "Pending", "orders": 7},
      {"month": "Apr", "status": "Pending", "orders": 4},
      {"month": "Jan", "status": "Cancelled", "orders": 9},
      {"month": "Feb", "status": "Cancelled", "orders": 8},
      {"month": "Mar", "status": "Cancelled", "orders": 6},
      {"month": "Apr", "status": "Cancelled", "orders": 5}
    ]
  },
  "mark": "bar",
  "encoding": {
    "x": {"field": "month", "type": "nominal", "title": null, "sort": ["Jan", "Feb", "Mar", "Apr"]},
    "xOffset": {"field": "status", "type": "nominal"},
    "y": {"field": "orders", "type": "quantitative", "title": "Orders (count)"},
    "color": {"field": "status", "type": "nominal", "title": "Status"}
  }
}`

const demoExcalidrawScene = `{
  "type": "excalidraw",
  "version": 2,
  "source": "vizctl",
  "elements": [
    {
      "id": "title",
      "type": "text",
      "x": 40,
      "y": 24,
      "width": 360,
      "height": 28,
      "angle": 0,
      "strokeColor": "#0f172a",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": null,
      "seed": 1,
      "version": 1,
      "versionNonce": 1,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "text": "Architecture Delta: Add Outbox Relay",
      "fontSize": 20,
      "fontFamily": 2,
      "textAlign": "left",
      "verticalAlign": "top",
      "containerId": null,
      "originalText": "Architecture Delta: Add Outbox Relay",
      "lineHeight": 1.25
    },
    {
      "id": "api",
      "type": "rectangle",
      "x": 40,
      "y": 80,
      "width": 170,
      "height": 72,
      "angle": 0,
      "strokeColor": "#334155",
      "backgroundColor": "#f8fafc",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 1,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": {"type": 3},
      "seed": 2,
      "version": 1,
      "versionNonce": 2,
      "isDeleted": false,
      "boundElements": [
        {"id": "api-txt", "type": "text"},
        {"id": "arr-1", "type": "arrow"}
      ],
      "updated": 1,
      "link": null,
      "locked": false
    },
    {
      "id": "api-txt",
      "type": "text",
      "x": 55,
      "y": 104,
      "width": 140,
      "height": 24,
      "angle": 0,
      "strokeColor": "#0f172a",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": null,
      "seed": 3,
      "version": 1,
      "versionNonce": 3,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "text": "Order Service",
      "fontSize": 16,
      "fontFamily": 2,
      "textAlign": "center",
      "verticalAlign": "middle",
      "containerId": "api",
      "originalText": "Order Service",
      "lineHeight": 1.25
    },
    {
      "id": "relay",
      "type": "rectangle",
      "x": 280,
      "y": 80,
      "width": 190,
      "height": 72,
      "angle": 0,
      "strokeColor": "#047857",
      "backgroundColor": "#ecfdf5",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "dashed",
      "roughness": 1,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": {"type": 3},
      "seed": 4,
      "version": 1,
      "versionNonce": 4,
      "isDeleted": false,
      "boundElements": [
        {"id": "relay-txt", "type": "text"},
        {"id": "arr-1", "type": "arrow"},
        {"id": "arr-2", "type": "arrow"}
      ],
      "updated": 1,
      "link": null,
      "locked": false
    },
    {
      "id": "relay-txt",
      "type": "text",
      "x": 295,
      "y": 104,
      "width": 160,
      "height": 24,
      "angle": 0,
      "strokeColor": "#064e3b",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": null,
      "seed": 5,
      "version": 1,
      "versionNonce": 5,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "text": "+ Outbox Relay",
      "fontSize": 16,
      "fontFamily": 2,
      "textAlign": "center",
      "verticalAlign": "middle",
      "containerId": "relay",
      "originalText": "+ Outbox Relay",
      "lineHeight": 1.25
    },
    {
      "id": "broker",
      "type": "rectangle",
      "x": 540,
      "y": 80,
      "width": 170,
      "height": 72,
      "angle": 0,
      "strokeColor": "#334155",
      "backgroundColor": "#f8fafc",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 1,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": {"type": 3},
      "seed": 6,
      "version": 1,
      "versionNonce": 6,
      "isDeleted": false,
      "boundElements": [
        {"id": "broker-txt", "type": "text"},
        {"id": "arr-2", "type": "arrow"}
      ],
      "updated": 1,
      "link": null,
      "locked": false
    },
    {
      "id": "broker-txt",
      "type": "text",
      "x": 555,
      "y": 104,
      "width": 140,
      "height": 24,
      "angle": 0,
      "strokeColor": "#0f172a",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 0,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": null,
      "seed": 7,
      "version": 1,
      "versionNonce": 7,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "text": "Event Broker",
      "fontSize": 16,
      "fontFamily": 2,
      "textAlign": "center",
      "verticalAlign": "middle",
      "containerId": "broker",
      "originalText": "Event Broker",
      "lineHeight": 1.25
    },
    {
      "id": "arr-1",
      "type": "arrow",
      "x": 210,
      "y": 116,
      "width": 70,
      "height": 0,
      "angle": 0,
      "strokeColor": "#334155",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "solid",
      "roughness": 1,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": {"type": 2},
      "seed": 8,
      "version": 1,
      "versionNonce": 8,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "points": [[0, 0], [70, 0]],
      "startBinding": {"elementId": "api", "focus": 0, "gap": 4},
      "endBinding": {"elementId": "relay", "focus": 0, "gap": 4},
      "startArrowhead": null,
      "endArrowhead": "arrow"
    },
    {
      "id": "arr-2",
      "type": "arrow",
      "x": 470,
      "y": 116,
      "width": 70,
      "height": 0,
      "angle": 0,
      "strokeColor": "#047857",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 2,
      "strokeStyle": "dashed",
      "roughness": 1,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": {"type": 2},
      "seed": 9,
      "version": 1,
      "versionNonce": 9,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "points": [[0, 0], [70, 0]],
      "startBinding": {"elementId": "relay", "focus": 0, "gap": 4},
      "endBinding": {"elementId": "broker", "focus": 0, "gap": 4},
      "startArrowhead": null,
      "endArrowhead": "arrow"
    },
    {
      "id": "legend",
      "type": "text",
      "x": 40,
      "y": 176,
      "width": 320,
      "height": 22,
      "angle": 0,
      "strokeColor": "#334155",
      "backgroundColor": "transparent",
      "fillStyle": "solid",
      "strokeWidth": 1,
      "strokeStyle": "solid",
      "roughness": 0,
      "opacity": 100,
      "groupIds": [],
      "frameId": null,
      "roundness": null,
      "seed": 10,
      "version": 1,
      "versionNonce": 10,
      "isDeleted": false,
      "boundElements": null,
      "updated": 1,
      "link": null,
      "locked": false,
      "text": "Legend: + dashed green = Added component",
      "fontSize": 14,
      "fontFamily": 2,
      "textAlign": "left",
      "verticalAlign": "top",
      "containerId": null,
      "originalText": "Legend: + dashed green = Added component",
      "lineHeight": 1.25
    }
  ],
  "appState": {
    "viewBackgroundColor": "#ffffff"
  },
  "files": {}
}`

const demoD2Source = `title: Order Outbox Flow (C4 Container)
direction: right

api: Order API {
  shape: rectangle
}
db: Orders DB {
  shape: cylinder
}
relay: Outbox Relay {
  shape: rectangle
}
broker: Event Broker {
  shape: queue
}

api -> db: Write order + outbox row
relay -> db: Poll unpublished rows
relay -> broker: Publish OrderCreated
`

type cliOptions struct {
	appHTML string
	help    bool
}

type server struct {
	version     string
	appHTMLPath string
}

type rpcRequest struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id,omitzero"`
	Method  string         `json:"method"`
	Params  jsontext.Value `json:"params,omitzero"`
}

type rpcResponse struct {
	JSONRPC string         `json:"jsonrpc"`
	ID      jsontext.Value `json:"id"`
	Result  any            `json:"result,omitzero"`
	Error   *rpcError      `json:"error,omitzero"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type checkRow struct {
	Status string `json:"status"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type paletteResult struct {
	Kind     string     `json:"kind"`
	Colors   []string   `json:"colors"`
	Mode     string     `json:"mode"`
	Pairs    string     `json:"pairs"`
	Ordinal  bool       `json:"ordinal"`
	Surface  string     `json:"surface"`
	ExitCode int        `json:"exitCode"`
	OK       bool       `json:"ok"`
	Summary  string     `json:"summary"`
	Checks   []checkRow `json:"checks"`
	Raw      string     `json:"raw"`
}

type lintItem struct {
	Level   string `json:"level"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type chartResult struct {
	Title       string     `json:"title"`
	SpecJSON    string     `json:"specJson"`
	LightSVG    string     `json:"lightSvg"`
	DarkSVG     string     `json:"darkSvg"`
	LintOK      bool       `json:"lintOk"`
	LintRaw     string     `json:"lintRaw"`
	LintItems   []lintItem `json:"lintItems"`
	RenderError string     `json:"renderError"`
}

type excalidrawResult struct {
	Title       string     `json:"title"`
	SceneJSON   string     `json:"sceneJson"`
	SVG         string     `json:"svg"`
	Strict      bool       `json:"strict"`
	LintOK      bool       `json:"lintOk"`
	LintRaw     string     `json:"lintRaw"`
	LintItems   []lintItem `json:"lintItems"`
	RenderError string     `json:"renderError"`
}

type d2Result struct {
	Title       string     `json:"title"`
	Source      string     `json:"source"`
	Layout      string     `json:"layout"`
	Sketch      bool       `json:"sketch"`
	SVG         string     `json:"svg"`
	LintOK      bool       `json:"lintOk"`
	LintRaw     string     `json:"lintRaw"`
	LintItems   []lintItem `json:"lintItems"`
	RenderError string     `json:"renderError"`
}

type isoStepResult struct {
	ID      string           `json:"id"`
	Label   string           `json:"label"`
	Title   string           `json:"title"`
	Summary string           `json:"summary"`
	Metrics []iso.Metric     `json:"metrics,omitzero"`
	Legend  []iso.LegendItem `json:"legend,omitzero"`
	Changes []string         `json:"changes,omitzero"`
	SVG     string           `json:"svg"`
	Spec    *iso.Spec        `json:"spec,omitzero"`
	Scene   *iso.Scene       `json:"scene,omitzero"`
}

type isoResult struct {
	Title       string          `json:"title"`
	Summary     string          `json:"summary"`
	Lang        string          `json:"lang,omitzero"`
	SpecJSON    string          `json:"specJson"`
	Spec        *iso.Spec       `json:"spec,omitzero"`
	SVG         string          `json:"svg"`
	Steps       []isoStepResult `json:"steps,omitzero"`
	LintOK      bool            `json:"lintOk"`
	LintRaw     string          `json:"lintRaw"`
	LintItems   []lintItem      `json:"lintItems"`
	RenderError string          `json:"renderError"`
}

type labPayload struct {
	ActiveTab         string            `json:"activeTab,omitzero"`
	ActiveProfile     string            `json:"activeProfile"`
	AvailableProfiles []string          `json:"availableProfiles"`
	VizctlVersion     string            `json:"vizctlVersion,omitzero"`
	Tokens            map[string]any    `json:"tokens,omitzero"`
	Palette           *paletteResult    `json:"palette,omitzero"`
	Chart             *chartResult      `json:"chart,omitzero"`
	Excalidraw        *excalidrawResult `json:"excalidraw,omitzero"`
	D2                *d2Result         `json:"d2,omitzero"`
	Iso               *isoResult        `json:"iso,omitzero"`
}

// Run executes the `vizctl mcp` subcommand reading JSON-RPC messages from os.Stdin.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	return RunWithIO(args, version, os.Stdin, stdout, stderr)
}

// RunWithIO executes `vizctl mcp` using the provided stdin reader.
func RunWithIO(args []string, version string, stdin io.Reader, stdout, stderr io.Writer) int {
	opts, err := parseArgs(args)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "vizctl mcp: %v\n", err)
		return 2
	}
	if opts.help {
		_, _ = io.WriteString(stdout, usageText)
		return 0
	}

	appHTMLPath := strings.TrimSpace(opts.appHTML)
	if appHTMLPath == "" {
		appHTMLPath = strings.TrimSpace(os.Getenv("VIZCTL_APP_HTML"))
	}

	srv := &server{
		version:     cmp.Or(strings.TrimSpace(version), "dev"),
		appHTMLPath: appHTMLPath,
	}
	return srv.serve(stdin, stdout, stderr)
}

func parseArgs(args []string) (cliOptions, error) {
	var opts cliOptions
	sc := cli.NewScanner(args)
	for sc.Next() {
		if !sc.IsFlag() {
			return opts, fmt.Errorf("unknown argument %q", sc.Raw())
		}
		switch sc.Name() {
		case "-h", "--help":
			opts.help = true
		case "--app-html":
			v, err := sc.Value()
			if err != nil {
				return opts, fmt.Errorf("--app-html requires a file path")
			}
			opts.appHTML = v
		default:
			return opts, fmt.Errorf("unknown argument %q", sc.Raw())
		}
	}
	return opts, nil
}

func (s *server) serve(stdin io.Reader, stdout, stderr io.Writer) int {
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			if werr := writeResponse(stdout, rpcResponse{
				JSONRPC: "2.0",
				ID:      jsontext.Value("null"),
				Error:   &rpcError{Code: -32700, Message: "parse error: " + err.Error()},
			}); werr != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl mcp: encode error: %v\n", werr)
				return 1
			}
			continue
		}
		if len(req.ID) == 0 {
			// Notification; never reply.
			continue
		}
		if req.JSONRPC != "2.0" {
			if werr := writeResponse(stdout, rpcResponse{
				JSONRPC: "2.0",
				ID:      req.ID,
				Error:   &rpcError{Code: -32600, Message: "invalid request: jsonrpc must be \"2.0\""},
			}); werr != nil {
				_, _ = fmt.Fprintf(stderr, "vizctl mcp: encode error: %v\n", werr)
				return 1
			}
			continue
		}
		res, rpcErr := s.handle(req.Method, req.Params)
		resp := rpcResponse{
			JSONRPC: "2.0",
			ID:      req.ID,
			Result:  res,
			Error:   rpcErr,
		}
		if err := writeResponse(stdout, resp); err != nil {
			_, _ = fmt.Fprintf(stderr, "vizctl mcp: encode error: %v\n", err)
			return 1
		}
	}
	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		_, _ = fmt.Fprintf(stderr, "vizctl mcp: stdin error: %v\n", err)
		return 1
	}
	return 0
}

func writeResponse(w io.Writer, resp rpcResponse) error {
	b, err := json.Marshal(resp)
	if err != nil {
		return err
	}
	b = append(b, '\n')
	_, err = w.Write(b)
	return err
}

func (s *server) handle(method string, params jsontext.Value) (any, *rpcError) {
	switch method {
	case "initialize":
		proto := defaultProtoVer
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(params) > 0 {
			_ = json.Unmarshal(params, &initParams)
			proto = cmp.Or(initParams.ProtocolVersion, proto)
		}
		caps := map[string]any{
			"tools": map[string]any{},
		}
		if s.appHTMLPath != "" {
			caps["resources"] = map[string]any{}
		}
		return map[string]any{
			"protocolVersion": proto,
			"capabilities":    caps,
			"serverInfo": map[string]any{
				"name":    serverName,
				"version": s.version,
			},
		}, nil

	case "ping":
		return map[string]any{}, nil

	case "resources/list":
		if s.appHTMLPath == "" {
			return map[string]any{
				"resources": []map[string]any{},
			}, nil
		}
		return map[string]any{
			"resources": []map[string]any{
				{
					"uri":         appURI,
					"name":        "vizctl",
					"description": "Interactive MCP App UI for vizctl named profiles, palette/CVD validation, Vega-Lite charts, Excalidraw, D2 & Iso 2.5D previews, and active tokens.",
					"mimeType":    appMimeType,
					"_meta": map[string]any{
						"ui": map[string]any{
							"prefersBorder": true,
						},
					},
				},
			},
		}, nil

	case "resources/read":
		var p struct {
			URI string `json:"uri"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params"}
		}
		if s.appHTMLPath == "" || p.URI != appURI {
			return nil, &rpcError{Code: -32002, Message: "resource not found: " + p.URI}
		}
		html, err := os.ReadFile(s.appHTMLPath)
		if err != nil {
			return nil, &rpcError{Code: -32603, Message: "failed to read app html: " + err.Error()}
		}
		return map[string]any{
			"contents": []map[string]any{
				{
					"uri":      appURI,
					"mimeType": appMimeType,
					"text":     string(html),
					"_meta": map[string]any{
						"ui": map[string]any{
							"prefersBorder": true,
						},
					},
				},
			},
		}, nil

	case "tools/list":
		return s.buildToolsList(), nil

	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(params, &call); err != nil {
			return nil, &rpcError{Code: -32602, Message: "invalid params: " + err.Error()}
		}
		return s.handleToolCall(call.Name, call.Arguments), nil

	default:
		return nil, &rpcError{Code: -32601, Message: "method not found: " + method}
	}
}

func (s *server) buildToolsList() map[string]any {
	hasUI := s.appHTMLPath != ""

	inlineMeta := map[string]any{
		"ui": map[string]any{
			"resourceUri": appURI,
		},
	}
	paneMeta := map[string]any{
		"ui": map[string]any{
			"resourceUri": appURI,
		},
		"com.google.antigravity/ui": map[string]any{
			"entrypoints": []map[string]any{
				{"type": "aux_pane", "title": "vizctl"},
				{"type": "global", "title": "vizctl"},
			},
		},
	}
	appOnlyMeta := map[string]any{
		"ui": map[string]any{
			"visibility": []string{"app"},
		},
	}

	profileProp := map[string]any{
		"description": "Named vizctl profile (e.g. 'default' or a profile under ~/.config/vizctl/profiles/).",
		"type":        "string",
	}

	paletteSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"colors": map[string]any{
				"description": "Hex colors array (e.g. [\"#00826B\",\"#B34323\"]) or comma-separated string. Defaults to active vizctl categorical palette.",
				"oneOf": []map[string]any{
					{"type": "array", "items": map[string]any{"type": "string"}},
					{"type": "string"},
				},
			},
			"mode":    map[string]any{"type": "string", "enum": []string{"light", "dark"}},
			"pairs":   map[string]any{"type": "string", "enum": []string{"adjacent", "all"}},
			"ordinal": map[string]any{"type": "boolean"},
			"surface": map[string]any{"type": "string"},
			"profile": profileProp,
		},
	}
	chartSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"spec": map[string]any{
				"description": "Vega-Lite v5 JSON spec as string (optional; defaults to built-in demo bar chart).",
				"type":        "string",
			},
			"profile": profileProp,
		},
	}
	excalidrawSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"scene": map[string]any{
				"description": "Excalidraw JSON v2 string or file path (optional; defaults to built-in neutral delta diagram).",
				"type":        "string",
			},
			"strict": map[string]any{
				"description": "Treat E2..E7 scene warnings as lint failures (default: true).",
				"type":        "boolean",
			},
			"profile": profileProp,
		},
	}
	d2Schema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"source": map[string]any{
				"description": "D2 diagram source text or file path (optional; defaults to built-in neutral C4 outbox diagram).",
				"type":        "string",
			},
			"layout": map[string]any{
				"description": "D2 layout engine (default: tala).",
				"type":        "string",
				"enum":        []string{"tala", "elk", "dagre"},
			},
			"sketch": map[string]any{
				"description": "Render in hand-drawn sketch style (default: false).",
				"type":        "boolean",
			},
			"profile": profileProp,
		},
	}
	isoSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"spec": map[string]any{
				"description": "2.5D isometric JSON spec string or file path (v1 single-state scene or v2 multi-state steps[]; optional, defaults to built-in checkout cache-aside demo).",
				"type":        "string",
			},
			"profile": map[string]any{
				"description": "Accepted for tool-schema consistency; Iso 2.5D uses its built-in WCAG-checked light/dark palettes rather than named token profiles.",
				"type":        "string",
			},
		},
	}
	selectProfileSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"profile": profileProp,
		},
	}

	makeTool := func(name, title, desc string, schema map[string]any, meta map[string]any) map[string]any {
		t := map[string]any{
			"name":        name,
			"title":       title,
			"description": desc,
			"inputSchema": schema,
		}
		if hasUI && meta != nil {
			t["_meta"] = meta
		}
		return t
	}

	tools := []map[string]any{
		makeTool(
			"preview_palette",
			"Preview palette (inline MCP App)",
			"Validate a color palette with vizctl and render an interactive inline palette/CVD preview with live editing.",
			paletteSchema,
			inlineMeta,
		),
		makeTool(
			"preview_chart",
			"Preview Vega-Lite chart (inline MCP App)",
			"Render a Vega-Lite v5 chart offline via vizctl in light and dark mode with an interactive inline preview and lint diagnostics.",
			chartSchema,
			inlineMeta,
		),
		makeTool(
			"preview_excalidraw",
			"Preview Excalidraw diagram (inline MCP App)",
			"Lint and render an Excalidraw JSON v2 scene offline via vizctl with an interactive inline SVG preview and E1..E7 diagnostics.",
			excalidrawSchema,
			inlineMeta,
		),
		makeTool(
			"preview_d2",
			"Preview D2 diagram (inline MCP App)",
			"Lint and render a D2 diagram offline via vizctl (tala/elk/dagre, optional sketch) with an interactive inline SVG preview and D1..D9 diagnostics.",
			d2Schema,
			inlineMeta,
		),
		makeTool(
			"preview_iso",
			"Preview 2.5D Iso diagram (inline MCP App)",
			"Lint and render a 2.5D isometric interactive architecture diagram offline via vizctl. Supports v2 multi-state steps[] evolution, topological auto-layout, node sublabel and badge pills, lang (en/pt-BR), live flow animation, component inspector, and I1..I4 diagnostics.",
			isoSchema,
			inlineMeta,
		),
		makeTool(
			"open_vizctl",
			"vizctl",
			"Open the interactive vizctl UI (named profiles, palette validator, chart/Excalidraw/D2/Iso 2.5D previews, token browser) in the side pane or sidebar.",
			paletteSchema,
			paneMeta,
		),
	}

	if hasUI {
		tools = append(tools,
			makeTool(
				"validate_palette_app",
				"Revalidate palette (app-only)",
				"App-only callback to run vizctl validate-palette live from the UI.",
				paletteSchema,
				appOnlyMeta,
			),
			makeTool(
				"render_chart_app",
				"Rerender chart (app-only)",
				"App-only callback to run vizctl render-chart and lint-chart live from the UI.",
				chartSchema,
				appOnlyMeta,
			),
			makeTool(
				"render_excalidraw_app",
				"Rerender Excalidraw (app-only)",
				"App-only callback to run vizctl lint-excalidraw and render-excalidraw live from the UI.",
				excalidrawSchema,
				appOnlyMeta,
			),
			makeTool(
				"render_d2_app",
				"Rerender D2 (app-only)",
				"App-only callback to run vizctl lint-d2 and render-d2 live from the UI.",
				d2Schema,
				appOnlyMeta,
			),
			makeTool(
				"render_iso_app",
				"Rerender 2.5D Iso (app-only)",
				"App-only callback to run vizctl lint-iso and render-iso live from the UI.",
				isoSchema,
				appOnlyMeta,
			),
			makeTool(
				"select_profile_app",
				"Switch named profile (app-only)",
				"App-only callback to switch the active vizctl profile and refresh tokens, palette, and chart.",
				selectProfileSchema,
				appOnlyMeta,
			),
		)
	}

	return map[string]any{"tools": tools}
}

func (s *server) vizctlVersionString() string {
	return fmt.Sprintf(
		"vizctl %s (godraw %s, vego %s, d2 %s, iso 2.5d)",
		s.version,
		excalidraw.GodrawVersion(),
		chartrender.VegoVersion(),
		d2render.D2Version(),
	)
}

func runInProcess(fn func([]string, io.Writer, io.Writer) int, args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	code := fn(args, &stdout, &stderr)
	return stdout.String(), stderr.String(), code
}

func listAvailableProfiles() []string {
	out := []string{"default"}
	for _, name := range tokens.ListProfiles() {
		if name != "" && name != "default" && !strings.HasPrefix(name, ".") {
			out = append(out, name)
		}
	}
	return out
}

func ensureProfileListed(available []string, active string) []string {
	if len(available) == 0 {
		available = []string{"default"}
	}
	active = strings.TrimSpace(active)
	if active == "" || active == "unknown" || slices.Contains(available, active) {
		return available
	}
	return append(slices.Clone(available), active)
}

func loadTokens(profile string) (map[string]any, string) {
	prof := strings.TrimSpace(profile)
	cliArgs := []string{"--scope", "chart", "--format", "json"}
	if prof != "" {
		cliArgs = append(cliArgs, "--profile", prof)
	}
	out, _, code := runInProcess(tokens.Run, cliArgs...)
	if code != 0 {
		active := cmp.Or(prof, "default")
		return map[string]any{"profile": active}, active
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		active := cmp.Or(prof, "default")
		return map[string]any{"profile": active}, active
	}
	docProfile, _ := doc["profile"].(string)
	active := cmp.Or(strings.TrimSpace(docProfile), prof, "default")
	return doc, active
}

func defaultColorsFromTokens(tok map[string]any) []string {
	if pal, ok := tok["chart_palettes"].(map[string]any); ok {
		if cat, ok := pal["categorical"].([]any); ok {
			out := make([]string, 0, len(cat))
			for _, v := range cat {
				if s, ok := v.(string); ok && s != "" {
					out = append(out, s)
				}
			}
			if len(out) >= 2 {
				return out
			}
		}
	}
	return []string{"#00826B", "#B34323", "#194BE5", "#B87C00", "#0284C7", "#9D174D"}
}

func defaultSurfaceFromTokens(tok map[string]any, mode string) string {
	if cs, ok := tok["chart_surfaces"].(map[string]any); ok {
		if surf, ok := cs["surface"].(map[string]any); ok {
			if s, ok := surf[mode].(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	if mode == "dark" {
		return "#0C1516"
	}
	return "#FFFFFF"
}

func parseColorsArg(raw any, fallback []string) []string {
	switch v := raw.(type) {
	case string:
		out := []string{}
		for part := range strings.SplitSeq(v, ",") {
			if t := strings.TrimSpace(part); t != "" {
				out = append(out, t)
			}
		}
		if len(out) >= 2 {
			return out
		}
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if t := strings.TrimSpace(s); t != "" {
					out = append(out, t)
				}
			}
		}
		if len(out) >= 2 {
			return out
		}
	}
	if fallback == nil {
		return []string{}
	}
	return fallback
}

type vizctlPaletteJSON struct {
	OK      bool     `json:"ok"`
	Mode    string   `json:"mode"`
	Surface string   `json:"surface"`
	Kind    string   `json:"kind"`
	Pairs   string   `json:"pairs"`
	Colors  []string `json:"colors"`
	Checks  []struct {
		Status string `json:"status"`
		Name   string `json:"name"`
		Detail string `json:"detail"`
	} `json:"checks"`
}

func validatePalette(args map[string]any, tok map[string]any) *paletteResult {
	colors := parseColorsArg(args["colors"], defaultColorsFromTokens(tok))
	mode := "light"
	if m, ok := args["mode"].(string); ok && (m == "light" || m == "dark") {
		mode = m
	}
	pairs := "adjacent"
	if p, ok := args["pairs"].(string); ok && (p == "adjacent" || p == "all") {
		pairs = p
	}
	ordinal := false
	if o, ok := args["ordinal"].(bool); ok {
		ordinal = o
	}
	surface := defaultSurfaceFromTokens(tok, mode)
	if s, ok := args["surface"].(string); ok && strings.TrimSpace(s) != "" {
		surface = strings.TrimSpace(s)
	}

	cliArgs := []string{strings.Join(colors, ","), "--mode", mode, "--surface", surface, "--format", "json"}
	if ordinal {
		cliArgs = append(cliArgs, "--ordinal")
	} else {
		cliArgs = append(cliArgs, "--pairs", pairs)
	}
	stdout, stderr, code := runInProcess(palette.Run, cliArgs...)
	raw := joinOutput(stdout, stderr)

	checks := []checkRow{}
	ok := code == 0
	var parsed vizctlPaletteJSON
	if err := json.Unmarshal([]byte(stdout), &parsed); err == nil {
		ok = parsed.OK
		for _, c := range parsed.Checks {
			checks = append(checks, checkRow{
				Status: c.Status,
				Label:  c.Name,
				Detail: c.Detail,
			})
		}
	}

	statusLabel := "FAIL"
	if ok {
		statusLabel = "OK"
	}
	summary := fmt.Sprintf("Palette (%s, %s, %s): %s", mode, surface, strings.Join(colors, ", "), statusLabel)
	return &paletteResult{
		Kind:     "palette",
		Colors:   colors,
		Mode:     mode,
		Pairs:    pairs,
		Ordinal:  ordinal,
		Surface:  surface,
		ExitCode: code,
		OK:       ok,
		Summary:  summary,
		Checks:   checks,
		Raw:      raw,
	}
}

type vizctlChartLintJSON struct {
	OK       bool     `json:"ok"`
	Path     string   `json:"path"`
	Failures []string `json:"failures"`
	Warnings []string `json:"warnings"`
}

type vizctlMultiFileLintJSON struct {
	OK    bool `json:"ok"`
	Files []struct {
		Path     string           `json:"path"`
		OK       bool             `json:"ok"`
		Failures []jsontext.Value `json:"failures"`
		Warnings []jsontext.Value `json:"warnings"`
	} `json:"files"`
}

func renderChart(args map[string]any) *chartResult {
	spec := demoChartSpec
	if s, ok := args["spec"].(string); ok && strings.TrimSpace(s) != "" {
		spec = s
	}
	profile, _ := args["profile"].(string)
	profile = strings.TrimSpace(profile)

	tmpDir, err := os.MkdirTemp("", "vizctl-mcp-*")
	if err != nil {
		return &chartResult{Title: "Error", SpecJSON: spec, LintItems: []lintItem{}, RenderError: err.Error()}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	specPath := filepath.Join(tmpDir, "spec.vl.json")
	lightPath := filepath.Join(tmpDir, "light.svg")
	darkPath := filepath.Join(tmpDir, "dark.svg")
	if err := os.WriteFile(specPath, []byte(spec), 0o600); err != nil {
		return &chartResult{Title: "Error", SpecJSON: spec, LintItems: []lintItem{}, RenderError: err.Error()}
	}

	lintOut, lintErr, lintCode := runInProcess(speclint.Run, specPath, "--format", "json")
	lintRaw := joinOutput(lintOut, lintErr)
	items := []lintItem{}
	lintOK := lintCode == 0
	var lintParsed vizctlChartLintJSON
	if err := json.Unmarshal([]byte(lintOut), &lintParsed); err == nil {
		lintOK = lintParsed.OK
		for _, f := range lintParsed.Failures {
			code, msg := splitRuleMessage(f)
			items = append(items, lintItem{Level: "FAIL", Code: code, Message: msg})
		}
		for _, w := range lintParsed.Warnings {
			code, msg := splitRuleMessage(w)
			items = append(items, lintItem{Level: "WARN", Code: code, Message: msg})
		}
	} else if lintCode != 0 && lintRaw != "" {
		items = append(items, lintItem{Level: "FAIL", Message: lintRaw})
	}

	lightArgs := []string{specPath, "-o", lightPath, "--no-lint"}
	darkArgs := []string{specPath, "-o", darkPath, "--dark", "--no-lint"}
	if profile != "" {
		lightArgs = append(lightArgs, "--profile", profile)
		darkArgs = append(darkArgs, "--profile", profile)
	}
	_, lErr, lCode := runInProcess(chartrender.Run, lightArgs...)
	_, dErr, dCode := runInProcess(chartrender.Run, darkArgs...)
	if lCode != 0 || dCode != 0 {
		renderErr := strings.TrimSpace(lErr + " " + dErr)
		if strings.Contains(renderErr, "leak_check") {
			return &chartResult{
				Title:       "Blocked by leak-check",
				SpecJSON:    "",
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: renderErr,
			}
		}
		return &chartResult{
			Title:       "Render error",
			SpecJSON:    spec,
			LintOK:      lintOK,
			LintRaw:     lintRaw,
			LintItems:   items,
			RenderError: renderErr,
		}
	}

	lightSVG, _ := os.ReadFile(lightPath)
	darkSVG, _ := os.ReadFile(darkPath)

	title := "vizctl chart"
	var parsed map[string]any
	if err := json.Unmarshal([]byte(spec), &parsed); err == nil {
		if tObj, ok := parsed["title"].(map[string]any); ok {
			if txt, ok := tObj["text"].(string); ok && txt != "" {
				title = txt
			}
		} else if tStr, ok := parsed["title"].(string); ok && tStr != "" {
			title = tStr
		}
	}

	return &chartResult{
		Title:     title,
		SpecJSON:  spec,
		LightSVG:  string(lightSVG),
		DarkSVG:   string(darkSVG),
		LintOK:    lintOK,
		LintRaw:   lintRaw,
		LintItems: items,
	}
}

func renderExcalidraw(args map[string]any) *excalidrawResult {
	sceneJSON := demoExcalidrawScene
	fallbackTitle := "Excalidraw diagram"
	fromFile := false
	if s, ok := args["scene"].(string); ok && strings.TrimSpace(s) != "" {
		trimmed := strings.TrimSpace(s)
		if !strings.HasPrefix(trimmed, "{") {
			if b, err := os.ReadFile(trimmed); err == nil {
				sceneJSON = string(b)
				fallbackTitle = filepath.Base(trimmed)
				fromFile = true
			} else {
				sceneJSON = s
			}
		} else {
			sceneJSON = s
		}
	}

	strict := true
	if v, ok := args["strict"].(bool); ok {
		strict = v
	}

	title := extractExcalidrawTitle(sceneJSON, fallbackTitle)

	tmpDir, err := os.MkdirTemp("", "vizctl-mcp-excalidraw-*")
	if err != nil {
		outTitle, outScene := title, sceneJSON
		if fromFile {
			outTitle, outScene = "Excalidraw diagram", ""
		}
		return &excalidrawResult{
			Title:       outTitle,
			SceneJSON:   outScene,
			Strict:      strict,
			LintItems:   []lintItem{},
			RenderError: err.Error(),
		}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	scenePath := filepath.Join(tmpDir, "scene.excalidraw")
	svgPath := filepath.Join(tmpDir, "scene.svg")
	if err := os.WriteFile(scenePath, []byte(sceneJSON), 0o600); err != nil {
		outTitle, outScene := title, sceneJSON
		if fromFile {
			outTitle, outScene = "Excalidraw diagram", ""
		}
		return &excalidrawResult{
			Title:       outTitle,
			SceneJSON:   outScene,
			Strict:      strict,
			LintItems:   []lintItem{},
			RenderError: err.Error(),
		}
	}

	lintArgs := []string{scenePath}
	if strict {
		lintArgs = append(lintArgs, "--strict")
	}
	lintArgs = append(lintArgs, "--format", "json")
	lintOut, lintErr, lintCode := runInProcess(excalidraw.RunLint, lintArgs...)
	lintRaw := joinOutput(lintOut, lintErr)
	lintOK, items := parseMultiFileLint(lintOut, lintRaw, lintCode)

	rOut, rErr, rCode := runInProcess(excalidraw.Run, scenePath, "-o", svgPath, "--no-lint")
	if rCode != 0 {
		renderErr := cmp.Or(strings.TrimSpace(rErr), strings.TrimSpace(rOut), "render-excalidraw failed")
		if strings.Contains(renderErr, "leak_check") {
			return &excalidrawResult{
				Title:       "Blocked by leak-check",
				SceneJSON:   "",
				Strict:      strict,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: renderErr,
			}
		}
		if fromFile {
			return &excalidrawResult{
				Title:       "Excalidraw diagram",
				SceneJSON:   "",
				Strict:      strict,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: renderErr,
			}
		}
		return &excalidrawResult{
			Title:       title,
			SceneJSON:   sceneJSON,
			Strict:      strict,
			LintOK:      lintOK,
			LintRaw:     lintRaw,
			LintItems:   items,
			RenderError: renderErr,
		}
	}

	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		if fromFile {
			return &excalidrawResult{
				Title:       "Excalidraw diagram",
				SceneJSON:   "",
				Strict:      strict,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: err.Error(),
			}
		}
		return &excalidrawResult{
			Title:       title,
			SceneJSON:   sceneJSON,
			Strict:      strict,
			LintOK:      lintOK,
			LintRaw:     lintRaw,
			LintItems:   items,
			RenderError: err.Error(),
		}
	}

	return &excalidrawResult{
		Title:     title,
		SceneJSON: sceneJSON,
		SVG:       string(svgBytes),
		Strict:    strict,
		LintOK:    lintOK,
		LintRaw:   lintRaw,
		LintItems: items,
	}
}

func renderD2(args map[string]any) *d2Result {
	source := demoD2Source
	fallbackTitle := "D2 diagram"
	fromFile := false
	if s, ok := args["source"].(string); ok && strings.TrimSpace(s) != "" {
		trimmed := strings.TrimSpace(s)
		if !strings.Contains(trimmed, "\n") {
			if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
				if b, err := os.ReadFile(trimmed); err == nil {
					source = string(b)
					fallbackTitle = filepath.Base(trimmed)
					fromFile = true
				} else {
					source = s
				}
			} else {
				source = s
			}
		} else {
			source = s
		}
	}

	layout := "tala"
	if l, ok := args["layout"].(string); ok && (l == "tala" || l == "elk" || l == "dagre") {
		layout = l
	}
	sketch := false
	if sk, ok := args["sketch"].(bool); ok {
		sketch = sk
	}

	title := extractD2Title(source, fallbackTitle)

	tmpDir, err := os.MkdirTemp("", "vizctl-mcp-d2-*")
	if err != nil {
		outTitle, outSource := title, source
		if fromFile {
			outTitle, outSource = fallbackTitle, ""
		}
		return &d2Result{
			Title:       outTitle,
			Source:      outSource,
			Layout:      layout,
			Sketch:      sketch,
			LintItems:   []lintItem{},
			RenderError: err.Error(),
		}
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	d2Path := filepath.Join(tmpDir, "diagram.d2")
	svgPath := filepath.Join(tmpDir, "diagram.svg")
	if err := os.WriteFile(d2Path, []byte(source), 0o600); err != nil {
		outTitle, outSource := title, source
		if fromFile {
			outTitle, outSource = fallbackTitle, ""
		}
		return &d2Result{
			Title:       outTitle,
			Source:      outSource,
			Layout:      layout,
			Sketch:      sketch,
			LintItems:   []lintItem{},
			RenderError: err.Error(),
		}
	}

	lintOut, lintErr, lintCode := runInProcess(d2lint.Run, d2Path, "--format", "json")
	lintRaw := joinOutput(lintOut, lintErr)
	lintOK, items := parseMultiFileLint(lintOut, lintRaw, lintCode)

	renderArgs := []string{d2Path, "-o", svgPath, "--layout", layout}
	if sketch {
		renderArgs = append(renderArgs, "--sketch")
	}
	renderArgs = append(renderArgs, "--no-lint")
	rOut, rErr, rCode := runInProcess(d2render.Run, renderArgs...)
	if rCode != 0 {
		renderErr := cmp.Or(strings.TrimSpace(rErr), strings.TrimSpace(rOut), "render-d2 failed")
		if strings.Contains(renderErr, "leak_check") {
			return &d2Result{
				Title:       "Blocked by leak-check",
				Source:      "",
				Layout:      layout,
				Sketch:      sketch,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: renderErr,
			}
		}
		if fromFile {
			return &d2Result{
				Title:       fallbackTitle,
				Source:      "",
				Layout:      layout,
				Sketch:      sketch,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: renderErr,
			}
		}
		return &d2Result{
			Title:       title,
			Source:      source,
			Layout:      layout,
			Sketch:      sketch,
			LintOK:      lintOK,
			LintRaw:     lintRaw,
			LintItems:   items,
			RenderError: renderErr,
		}
	}

	svgBytes, err := os.ReadFile(svgPath)
	if err != nil {
		if fromFile {
			return &d2Result{
				Title:       fallbackTitle,
				Source:      "",
				Layout:      layout,
				Sketch:      sketch,
				LintOK:      lintOK,
				LintRaw:     "",
				LintItems:   []lintItem{},
				RenderError: err.Error(),
			}
		}
		return &d2Result{
			Title:       title,
			Source:      source,
			Layout:      layout,
			Sketch:      sketch,
			LintOK:      lintOK,
			LintRaw:     lintRaw,
			LintItems:   items,
			RenderError: err.Error(),
		}
	}

	return &d2Result{
		Title:     title,
		Source:    source,
		Layout:    layout,
		Sketch:    sketch,
		SVG:       string(svgBytes),
		LintOK:    lintOK,
		LintRaw:   lintRaw,
		LintItems: items,
	}
}

const demoIsoSpec = `{
  "version": 1,
  "title": "Checkout API with Cache-Aside",
  "summary": "Read requests hit Redis first (85% hit rate) before falling back to Postgres.",
  "metrics": [
    { "label": "p95 Latency", "value": "40 ms", "tone": "ok" },
    { "label": "Cache Hit", "value": "85%", "tone": "ok" },
    { "label": "DB CPU", "value": "25%", "tone": "neutral" }
  ],
  "legend": [
    { "kind": "sync", "label": "Sync request (HTTPS/HTTP/RESP)" },
    { "kind": "async", "label": "Fallback query (SQL)" },
    { "kind": "added", "label": "Added cache tier" }
  ],
  "scene": {
    "zones": [
      { "id": "vpc", "label": "Production VPC", "members": ["app", "cache", "db"] }
    ],
    "entities": [
      { "id": "client", "kind": "client",  "label": "Browser",      "x": 0, "y": 1, "detail": "Sends GET /cart over HTTPS." },
      { "id": "lb",     "kind": "lb",      "label": "ALB",          "x": 2, "y": 1, "detail": "Terminates TLS 1.3 and balances API pods." },
      { "id": "app",    "kind": "service", "label": "Checkout API", "x": 4, "y": 1, "replicas": 2, "detail": "Stateless API checking Redis before Postgres." },
      { "id": "cache",  "kind": "cache",   "label": "Redis",        "x": 6, "y": 0, "delta": "added", "detail": "In-memory cache with 60s TTL (85% hit rate)." },
      { "id": "db",     "kind": "db",      "label": "Postgres",     "x": 6, "y": 2, "detail": "Primary relational store." }
    ],
    "links": [
      { "id": "c-lb", "from": "client", "to": "lb",    "protocol": "HTTPS", "style": "sync" },
      { "id": "lb-a", "from": "lb",     "to": "app",   "protocol": "HTTP",  "style": "sync" },
      { "id": "a-c",  "from": "app",    "to": "cache", "protocol": "RESP",  "style": "sync",  "bend": "x-first" },
      { "id": "a-db", "from": "app",    "to": "db",    "protocol": "SQL",   "style": "async", "bend": "y-first" }
    ],
    "flows": [
      { "id": "hit",  "label": "Cache hit (85%)",  "route": ["c-lb", "lb-a", "a-c"],  "tone": "primary",   "rate": 0.85, "bounce": true },
      { "id": "miss", "label": "Cache miss (15%)", "route": ["c-lb", "lb-a", "a-db"], "tone": "secondary", "rate": 0.15, "bounce": true }
    ]
  }
}`

func renderIso(args map[string]any) *isoResult {
	specJSON := demoIsoSpec
	fromFile := false
	if s, ok := args["spec"].(string); ok && strings.TrimSpace(s) != "" {
		trimmed := strings.TrimSpace(s)
		if !strings.HasPrefix(trimmed, "{") && !strings.Contains(trimmed, "\n") {
			if info, err := os.Stat(trimmed); err == nil && !info.IsDir() {
				b, err := os.ReadFile(trimmed)
				if err != nil {
					return &isoResult{
						Title:       "2.5D Iso diagram",
						SpecJSON:    "",
						LintItems:   []lintItem{},
						RenderError: fmt.Sprintf("read spec file %q: %v", trimmed, err),
					}
				}
				specJSON = string(b)
				fromFile = true
			} else {
				specJSON = s
			}
		} else {
			specJSON = s
		}
	}

	spec, err := iso.ParseSpec([]byte(specJSON))
	if err != nil {
		outSpec := specJSON
		if fromFile {
			outSpec = ""
		}
		return &isoResult{
			Title:       "2.5D Iso diagram",
			SpecJSON:    outSpec,
			LintItems:   []lintItem{},
			RenderError: err.Error(),
		}
	}

	if tmpDir, err := os.MkdirTemp("", "vizctl-mcp-iso-*"); err != nil {
		return &isoResult{
			Title:       "Blocked by leak-check",
			SpecJSON:    "",
			LintItems:   []lintItem{},
			RenderError: fmt.Sprintf("leak-check temp dir: %v", err),
		}
	} else {
		defer func() { _ = os.RemoveAll(tmpDir) }()
		specPath := filepath.Join(tmpDir, "spec.iso.json")
		if err := os.WriteFile(specPath, []byte(specJSON), 0o600); err != nil {
			return &isoResult{
				Title:       "Blocked by leak-check",
				SpecJSON:    "",
				LintItems:   []lintItem{},
				RenderError: fmt.Sprintf("leak-check stage spec: %v", err),
			}
		}
		lcOut, lcErr, lcCode := runInProcess(leakcheck.Run, specPath)
		if lcCode != 0 {
			msg := cmp.Or(strings.TrimSpace(lcErr), strings.TrimSpace(lcOut), "leak-check blocked preview")
			return &isoResult{
				Title:       "Blocked by leak-check",
				SpecJSON:    "",
				LintItems:   []lintItem{},
				RenderError: "leak-check failed: " + msg,
			}
		}
	}

	findings := iso.LintSpec(spec)
	items := make([]lintItem, 0, len(findings))
	lintOK := true
	var rawLines []string
	for _, f := range findings {
		lvl := "warn"
		if f.Severity == "error" {
			lvl = "error"
			lintOK = false
		}
		items = append(items, lintItem{Level: lvl, Code: f.Rule, Message: f.Message})
		rawLines = append(rawLines, fmt.Sprintf("[%s] %s: %s", strings.ToUpper(f.Severity), f.Rule, f.Message))
	}

	lang := cmp.Or(strings.TrimSpace(spec.Lang), "en")
	resolved := spec.ResolveSteps()
	steps := make([]isoStepResult, 0, len(resolved))
	var step0Spec *iso.Spec
	for i, rs := range resolved {
		stepSpec := rs.ToSpec(lang)
		vc := iso.BuildStepCanvas(rs)
		sceneCopy := rs.Scene
		svgID := "viz-svg"
		idPrefix := ""
		if len(resolved) > 1 && i > 0 {
			svgID = fmt.Sprintf("viz-svg-%d", i)
			idPrefix = fmt.Sprintf("s%d-", i)
		}
		steps = append(steps, isoStepResult{
			ID:      rs.ID,
			Label:   rs.Label,
			Title:   cmp.Or(rs.Title, spec.Title, "2.5D Iso diagram"),
			Summary: cmp.Or(rs.Summary, spec.Summary),
			Metrics: rs.Metrics,
			Legend:  rs.Legend,
			Changes: rs.Changes,
			SVG:     vc.ToSVGScoped(svgID, idPrefix),
			Spec:    stepSpec,
			Scene:   &sceneCopy,
		})
		if i == 0 {
			step0Spec = stepSpec
		}
	}

	title := cmp.Or(spec.Title, "2.5D Iso diagram")
	summary := spec.Summary
	svg := ""
	if len(steps) > 0 {
		title = cmp.Or(steps[0].Title, title)
		summary = cmp.Or(steps[0].Summary, summary)
		svg = steps[0].SVG
	}

	// Post-render leak-check across every rendered Iso SVG (fail-closed on any staging error).
	if len(steps) > 0 {
		tmpDir, err := os.MkdirTemp("", "vizctl-mcp-iso-svg-*")
		if err != nil {
			return &isoResult{
				Title:       "Blocked by leak-check",
				SpecJSON:    "",
				LintItems:   []lintItem{},
				LintOK:      lintOK,
				RenderError: fmt.Sprintf("leak-check temp dir: %v", err),
			}
		}
		defer func() { _ = os.RemoveAll(tmpDir) }()
		svgPaths := make([]string, 0, len(steps))
		for i, st := range steps {
			p := filepath.Join(tmpDir, fmt.Sprintf("step-%d.svg", i))
			if err := os.WriteFile(p, []byte(st.SVG), 0o600); err != nil {
				return &isoResult{
					Title:       "Blocked by leak-check",
					SpecJSON:    "",
					LintItems:   []lintItem{},
					LintOK:      lintOK,
					RenderError: fmt.Sprintf("leak-check stage svg: %v", err),
				}
			}
			svgPaths = append(svgPaths, p)
		}
		if lcOut, lcErr, lcCode := runInProcess(leakcheck.Run, svgPaths...); lcCode != 0 {
			msg := cmp.Or(strings.TrimSpace(lcErr), strings.TrimSpace(lcOut), "leak-check blocked preview")
			return &isoResult{
				Title:       "Blocked by leak-check",
				SpecJSON:    "",
				LintItems:   []lintItem{},
				LintOK:      lintOK,
				RenderError: "leak-check failed: " + msg,
			}
		}
	}

	return &isoResult{
		Title:     title,
		Summary:   summary,
		Lang:      lang,
		SpecJSON:  specJSON,
		Spec:      step0Spec,
		SVG:       svg,
		Steps:     steps,
		LintOK:    lintOK,
		LintRaw:   strings.Join(rawLines, "\n"),
		LintItems: items,
	}
}

func parseMultiFileLint(stdout, raw string, exitCode int) (bool, []lintItem) {
	items := []lintItem{}
	lintOK := exitCode == 0
	var parsed vizctlMultiFileLintJSON
	if err := json.Unmarshal([]byte(stdout), &parsed); err == nil {
		lintOK = parsed.OK
		if len(parsed.Files) > 0 {
			f := parsed.Files[0]
			for _, rawItem := range f.Failures {
				items = append(items, parseRawLintItem(rawItem, "FAIL"))
			}
			for _, rawItem := range f.Warnings {
				items = append(items, parseRawLintItem(rawItem, "WARN"))
			}
		}
	} else if exitCode != 0 && raw != "" {
		items = append(items, lintItem{Level: "FAIL", Message: raw})
	}
	return lintOK, items
}

func parseRawLintItem(raw jsontext.Value, defaultLevel string) lintItem {
	var asStr string
	if err := json.Unmarshal(raw, &asStr); err == nil {
		code, text := splitRuleMessage(asStr)
		return lintItem{Level: defaultLevel, Code: code, Message: text}
	}
	var asObj struct {
		Rule     string `json:"rule"`
		Code     string `json:"code"`
		Severity string `json:"severity"`
		Level    string `json:"level"`
		Message  string `json:"message"`
	}
	if err := json.Unmarshal(raw, &asObj); err == nil {
		level := strings.ToUpper(cmp.Or(asObj.Severity, asObj.Level, defaultLevel))
		if level != "FAIL" && level != "WARN" {
			level = defaultLevel
		}
		return lintItem{
			Level:   level,
			Code:    cmp.Or(asObj.Rule, asObj.Code),
			Message: strings.TrimSpace(asObj.Message),
		}
	}
	return lintItem{Level: defaultLevel, Message: strings.TrimSpace(string(raw))}
}

func extractExcalidrawTitle(sceneJSON, fallback string) string {
	var doc struct {
		Elements []struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			ContainerID any    `json:"containerId"`
			IsDeleted   bool   `json:"isDeleted"`
		} `json:"elements"`
	}
	if err := json.Unmarshal([]byte(sceneJSON), &doc); err == nil {
		for _, el := range doc.Elements {
			if el.IsDeleted || el.Type != "text" || el.ContainerID != nil {
				continue
			}
			firstLine, _, _ := strings.Cut(strings.TrimSpace(el.Text), "\n")
			if firstLine != "" {
				return firstLine
			}
		}
	}
	return fallback
}

func extractD2Title(source, fallback string) string {
	for line := range strings.SplitSeq(source, "\n") {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(trimmed, "title:"); ok {
			t := strings.TrimSpace(rest)
			t = strings.Trim(t, `"'`)
			if t != "" {
				return t
			}
		}
	}
	return fallback
}

func joinOutput(stdout, stderr string) string {
	out := strings.TrimSpace(stdout)
	errStr := strings.TrimSpace(stderr)
	if out == "" {
		return errStr
	}
	if errStr == "" {
		return out
	}
	return out + "\n" + errStr
}

func splitRuleMessage(s string) (code, msg string) {
	trimmed := strings.TrimSpace(s)
	head, rest, ok := strings.Cut(trimmed, " ")
	if ok && len(head) >= 2 && (head[0] == 'L' || head[0] == 'E' || head[0] == 'D') && head[1] >= '0' && head[1] <= '9' {
		return strings.TrimSuffix(head, ":"), strings.TrimSpace(rest)
	}
	return "", trimmed
}

func toolResult(text string, payload labPayload) map[string]any {
	return map[string]any{
		"content":           []map[string]any{{"type": "text", "text": text}},
		"structuredContent": payload,
	}
}

func (s *server) handleToolCall(name string, args map[string]any) map[string]any {
	if args == nil {
		args = map[string]any{}
	}
	requestedProfile, _ := args["profile"].(string)
	tok, activeProfile := loadTokens(requestedProfile)
	availableProfiles := ensureProfileListed(listAvailableProfiles(), activeProfile)
	ver := s.vizctlVersionString()

	base := func(tab string, withTokens bool) labPayload {
		p := labPayload{
			ActiveTab:         tab,
			ActiveProfile:     activeProfile,
			AvailableProfiles: availableProfiles,
			VizctlVersion:     ver,
		}
		if withTokens {
			p.Tokens = tok
		}
		return p
	}
	renderDefaultChart := func() *chartResult {
		chartArgs := map[string]any{"profile": activeProfile}
		if spec, ok := args["spec"].(string); ok && strings.TrimSpace(spec) != "" {
			chartArgs["spec"] = spec
		}
		return renderChart(chartArgs)
	}

	switch name {
	case "preview_palette":
		pal := validatePalette(args, tok)
		p := base("palette", true)
		p.Palette = pal
		return toolResult(pal.Summary+"\n"+pal.Raw, p)

	case "validate_palette_app":
		pal := validatePalette(args, tok)
		p := base("", false)
		p.Palette = pal
		return toolResult(pal.Summary, p)

	case "preview_chart":
		ch := renderChart(args)
		p := base("chart", true)
		p.Chart = ch
		text := fmt.Sprintf("Chart rendered: %s (light %d B, dark %d B, lint ok: %v)", ch.Title, len(ch.LightSVG), len(ch.DarkSVG), ch.LintOK)
		if ch.RenderError != "" {
			text = "Chart render error: " + ch.RenderError
		}
		return toolResult(text, p)

	case "render_chart_app":
		ch := renderChart(args)
		p := base("", false)
		p.Chart = ch
		return toolResult(ch.Title, p)

	case "preview_excalidraw":
		ex := renderExcalidraw(args)
		p := base("excalidraw", true)
		p.Excalidraw = ex
		text := fmt.Sprintf("Excalidraw rendered: %s (%d B, strict: %v, lint ok: %v)", ex.Title, len(ex.SVG), ex.Strict, ex.LintOK)
		if ex.RenderError != "" {
			text = "Excalidraw render error: " + ex.RenderError
		}
		return toolResult(text, p)

	case "render_excalidraw_app":
		ex := renderExcalidraw(args)
		p := base("", false)
		p.Excalidraw = ex
		return toolResult(ex.Title, p)

	case "preview_d2":
		d2Res := renderD2(args)
		p := base("d2", true)
		p.D2 = d2Res
		text := fmt.Sprintf("D2 rendered: %s (%d B, layout: %s, sketch: %v, lint ok: %v)", d2Res.Title, len(d2Res.SVG), d2Res.Layout, d2Res.Sketch, d2Res.LintOK)
		if d2Res.RenderError != "" {
			text = "D2 render error: " + d2Res.RenderError
		}
		return toolResult(text, p)

	case "render_d2_app":
		d2Res := renderD2(args)
		p := base("", false)
		p.D2 = d2Res
		return toolResult(d2Res.Title, p)

	case "preview_iso":
		isoRes := renderIso(args)
		p := base("iso", true)
		p.Iso = isoRes
		text := fmt.Sprintf("2.5D Iso rendered: %s (%d B, lint ok: %v)", isoRes.Title, len(isoRes.SVG), isoRes.LintOK)
		if len(isoRes.Steps) > 1 {
			text = fmt.Sprintf("2.5D Iso rendered: %s (%d steps, %d B, lint ok: %v)", isoRes.Title, len(isoRes.Steps), len(isoRes.SVG), isoRes.LintOK)
		}
		if isoRes.RenderError != "" {
			text = "2.5D Iso render error: " + isoRes.RenderError
		}
		return toolResult(text, p)

	case "render_iso_app":
		isoRes := renderIso(args)
		p := base("", false)
		p.Iso = isoRes
		return toolResult(isoRes.Title, p)

	case "select_profile_app":
		p := base("", true)
		p.Palette = validatePalette(map[string]any{}, tok)
		p.Chart = renderDefaultChart()
		return toolResult(fmt.Sprintf("Switched profile to %s", activeProfile), p)

	case "open_vizctl":
		p := base("palette", true)
		p.Palette = validatePalette(args, tok)
		p.Chart = renderDefaultChart()
		return toolResult("vizctl UI opened.\n"+p.Palette.Summary, p)

	default:
		return map[string]any{
			"isError": true,
			"content": []map[string]any{{"type": "text", "text": "unknown tool: " + name}},
		}
	}
}
