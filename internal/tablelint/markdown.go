package tablelint

import (
	"errors"
	"fmt"
	"strings"
)

type markdownBlock struct {
	caption string
	lines   []string
}

func lintMarkdown(text string, opts options, rep *reporter) error {
	lines := strings.Split(text, "\n")
	var blocks []markdownBlock
	var current []string
	caption := ""

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	for i := range len(lines) + 1 {
		ln := ""
		if i < len(lines) {
			ln = lines[i]
		}
		// CommonMark §4.5: code fences allow at most 3 leading spaces (no leading tabs).
		leadSpaces := 0
		for leadSpaces < len(ln) && ln[leadSpaces] == ' ' && leadSpaces < 4 {
			leadSpaces++
		}
		isFenceIndent := leadSpaces <= 3 && (leadSpaces >= len(ln) || ln[leadSpaces] != '\t')
		trimmed := strings.TrimSpace(ln)
		if isFenceIndent && !inFence && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			ch := trimmed[0]
			count := 0
			for count < len(trimmed) && trimmed[count] == ch {
				count++
			}
			info := trimmed[count:]
			if count >= 3 && (ch == '~' || !strings.ContainsRune(info, '`')) {
				if len(current) > 0 {
					blocks = append(blocks, markdownBlock{caption: caption, lines: current})
					current, caption = nil, ""
				}
				inFence = true
				fenceChar = ch
				fenceLen = count
				continue
			}
		}
		if inFence {
			if isFenceIndent {
				count := 0
				for count < len(trimmed) && trimmed[count] == fenceChar {
					count++
				}
				if count >= fenceLen && strings.TrimSpace(trimmed[count:]) == "" {
					inFence = false
					fenceLen = 0
				}
			}
			continue
		}
		if strings.HasPrefix(trimmed, "|") {
			if len(current) == 0 {
				caption = extractMarkdownCaption(lines, i)
			}
			current = append(current, stripOuterPipes(trimmed))
			continue
		}
		if len(current) > 0 {
			blocks = append(blocks, markdownBlock{
				caption: caption,
				lines:   current,
			})
			current = nil
			caption = ""
		}
	}

	if len(blocks) == 0 {
		return errors.New("nenhuma tabela markdown encontrada")
	}

	for _, blk := range blocks {
		header := splitMarkdownRow(blk.lines[0])
		var align []string
		if len(blk.lines) > 1 {
			align = splitMarkdownRow(blk.lines[1])
		}
		var rows [][]string
		if len(blk.lines) > 2 {
			rows = make([][]string, 0, len(blk.lines)-2)
			for _, ln := range blk.lines[2:] {
				rows = append(rows, splitMarkdownRow(ln))
			}
		}

		ncols := numericColumns(header, rows)
		var unaligned []string
		for _, j := range ncols {
			if j >= len(align) || !alignRightRe.MatchString(strings.TrimSpace(align[j])) {
				unaligned = append(unaligned, header[j])
			}
		}
		rep.check(
			"T1",
			len(unaligned) > 0,
			fmt.Sprintf("coluna numérica sem alinhamento `---:`: %s", formatStringList(unaligned)),
			"Schwabish G3",
		)

		rawBlock := strings.Join(blk.lines, "\n") + blk.caption
		checkContent(header, rows, blk.caption, opts, rawBlock, false, rep)
	}

	return nil
}

func extractMarkdownCaption(lines []string, tableStart int) string {
	if tableStart <= 0 {
		return ""
	}
	prev := lines[tableStart-1]
	prevTrimmed := strings.TrimSpace(prev)
	if prevTrimmed != "" && !strings.HasPrefix(prevTrimmed, "|") {
		return prev
	}
	if prevTrimmed == "" && tableStart >= 2 {
		candidate := lines[tableStart-2]
		if isNumberedCaptionLine(candidate) {
			return candidate
		}
	}
	return ""
}

func isNumberedCaptionLine(line string) bool {
	s := strings.TrimSpace(line)
	if strings.HasPrefix(s, "|") {
		return false
	}
	s = strings.TrimLeft(s, "#*_ ")
	lower := strings.ToLower(s)
	return strings.HasPrefix(lower, "tabela ") ||
		strings.HasPrefix(lower, "tabela:") ||
		strings.HasPrefix(lower, "table ") ||
		strings.HasPrefix(lower, "table:")
}

func stripOuterPipes(trimmedLine string) string {
	s, _ := strings.CutPrefix(trimmedLine, "|")
	if strings.HasSuffix(s, "|") && !hasTrailingEscapedPipe(s) {
		s = s[:len(s)-1]
	}
	return s
}

func hasTrailingEscapedPipe(s string) bool {
	if !strings.HasSuffix(s, "|") {
		return false
	}
	backslashes := 0
	for i := len(s) - 2; i >= 0 && s[i] == '\\'; i-- {
		backslashes++
	}
	return backslashes%2 == 1
}

func splitMarkdownRow(s string) []string {
	var cells []string
	start := 0
	backslashes := 0
	for i := range len(s) {
		if s[i] == '\\' {
			backslashes++
			continue
		}
		if s[i] == '|' && backslashes%2 == 0 {
			cells = append(cells, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
		backslashes = 0
	}
	cells = append(cells, strings.TrimSpace(s[start:]))
	return cells
}
