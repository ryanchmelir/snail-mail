package render

import (
	"regexp"
	"strings"
)

type InputFormat string

const (
	InputFormatPlainText InputFormat = "plain_text"
	InputFormatMarkdown  InputFormat = "markdown"
)

type PreparedBody struct {
	Format   InputFormat
	Body     string
	Warnings []string
}

var htmlTagPattern = regexp.MustCompile(`<[A-Za-z][^>\n]*>`)

func PrepareBody(raw string, format InputFormat) PreparedBody {
	if format == "" {
		format = InputFormatPlainText
	}

	var warnings []string
	switch format {
	case InputFormatPlainText:
	case InputFormatMarkdown:
		warnings = append(warnings, "markdown is currently rendered as source text")
	default:
		warnings = append(warnings, "unsupported input format; rendered as plain text")
		format = InputFormatPlainText
	}

	body := normalizeBody(raw)
	if format == InputFormatMarkdown && htmlTagPattern.MatchString(body) {
		warnings = append(warnings, "raw html is rendered as text")
	}

	return PreparedBody{
		Format:   format,
		Body:     body,
		Warnings: warnings,
	}
}

func normalizeBody(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")

	var out strings.Builder
	for _, r := range raw {
		switch {
		case r == '\n':
			out.WriteRune(r)
		case r == '\t':
			out.WriteByte(' ')
		case r < 32:
			continue
		default:
			out.WriteRune(r)
		}
	}

	lines := strings.Split(out.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	body := strings.TrimSpace(strings.Join(lines, "\n"))
	for strings.Contains(body, "\n\n\n") {
		body = strings.ReplaceAll(body, "\n\n\n", "\n\n")
	}
	return body
}
