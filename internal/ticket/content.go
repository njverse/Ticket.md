package ticket

import (
	"errors"
	"fmt"
	"strings"
)

var sections = []struct{ id, heading string }{
	{"description", "Description"},
	{"acceptance-criteria", "Acceptance Criteria"},
	{"implementation-plan", "Implementation Plan"},
	{"development-notes", "Development Notes"},
	{"test-results", "Test Results"},
	{"final-summary", "Final Summary"},
}

var ErrAmbiguousSection = errors.New("duplicate Markdown section")

func SectionNames() []string {
	result := make([]string, 0, len(sections))
	for _, section := range sections {
		result = append(result, section.id)
	}
	return result
}

func NewBody(description string) string {
	var body strings.Builder
	for _, section := range sections {
		fmt.Fprintf(&body, "\n## %s\n\n", section.heading)
		if section.id == "description" && description != "" {
			body.WriteString(strings.TrimRight(description, "\r\n"))
			body.WriteByte('\n')
		}
	}
	return body.String()
}

func UpdateSection(body, id, content string, appendContent bool) (string, error) {
	var heading string
	for _, section := range sections {
		if section.id == id {
			heading = section.heading
			break
		}
	}
	if heading == "" {
		return "", fmt.Errorf("unknown section %q", id)
	}
	eol := "\n"
	if firstNewline := strings.IndexByte(body, '\n'); firstNewline > 0 && body[firstNewline-1] == '\r' {
		eol = "\r\n"
	}
	content = strings.TrimRight(content, "\r\n")
	if eol == "\r\n" {
		content = strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\n", eol)
	}
	start, end, err := sectionBounds(body, heading)
	if err != nil {
		return "", err
	}
	if start < 0 {
		if content == "" {
			return body, nil
		}
		return endWithBlankLine(body, eol) + "## " + heading + eol + eol + content + eol, nil
	}

	prefix := body[:start]
	if !strings.HasSuffix(prefix, "\n") {
		prefix += eol
	}
	existing := body[start:end]
	if appendContent {
		if content == "" {
			return body, nil
		}
		return prefix + endWithBlankLine(existing, eol) + content + eol + eol + body[end:], nil
	}
	if content == "" {
		if existing == "" {
			return body, nil
		}
		return prefix + eol + body[end:], nil
	}
	return prefix + eol + content + eol + eol + body[end:], nil
}

func endWithBlankLine(text, eol string) string {
	switch {
	case strings.HasSuffix(text, eol+eol):
		return text
	case strings.HasSuffix(text, eol), text == "":
		return text + eol
	default:
		return text + eol + eol
	}
}

func sectionBounds(body, heading string) (start, end int, err error) {
	start, end = -1, -1
	var fence rune
	var fenceLength int
	offset := 0
	for line := range strings.SplitAfterSeq(body, "\n") {
		offset += len(line)
		trimmed := strings.TrimRight(line, "\r\n")
		indent := len(trimmed) - len(strings.TrimLeft(trimmed, " "))
		if indent > 3 {
			continue
		}
		trimmed = trimmed[indent:]
		marker, length, trailing := fenceMarker(trimmed)
		if fence != 0 {
			if fence == marker && length >= fenceLength && strings.TrimSpace(trailing) == "" {
				fence = 0
			}
			continue
		}
		if length >= 3 && (marker != '`' || !strings.ContainsRune(trailing, '`')) {
			fence, fenceLength = marker, length
			continue
		}
		level := len(trimmed) - len(strings.TrimLeft(trimmed, "#"))
		if level < 1 || level > 2 || len(trimmed) <= level || !strings.ContainsRune(" \t", rune(trimmed[level])) {
			continue
		}
		if start >= 0 && end < 0 {
			end = offset - len(line)
		}
		title := strings.TrimSpace(trimmed[level:])
		if cut := strings.LastIndexAny(strings.TrimRight(title, "#"), " \t"); cut >= 0 {
			if strings.TrimSpace(strings.Trim(title[cut:], "#")) == "" {
				title = strings.TrimSpace(title[:cut])
			}
		}
		if level == 2 && title == heading {
			if start >= 0 {
				return -1, -1, fmt.Errorf("%w: %s", ErrAmbiguousSection, heading)
			}
			start = offset
		}
	}
	if start >= 0 && end < 0 {
		end = len(body)
	}
	return start, end, nil
}

func fenceMarker(line string) (rune, int, string) {
	if line == "" || (line[0] != '`' && line[0] != '~') {
		return 0, 0, line
	}
	marker := rune(line[0])
	rest := strings.TrimLeft(line, string(marker))
	return marker, len(line) - len(rest), rest
}
