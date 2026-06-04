package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const (
	FormatTextPlain = "text/plain"
	FormatPDF       = "application/pdf"

	defaultLineWidth    = 72
	defaultLinesPerPage = 54
)

type TextOptions struct {
	LineWidth    int
	LinesPerPage int
}

type Artifact struct {
	Format           string
	ContentHash      string
	PageCount        int
	WrittenPageCount int
	CharCount        int
	WordCount        int
	ByteCount        int
	Pages            []Page
	Content          []byte
}

type Page struct {
	Number int
	Lines  []string
}

func RenderTextLetter(letter domain.Letter, opts TextOptions) Artifact {
	opts = normalizeTextOptions(opts)

	lines := letterLines(letter, opts.LineWidth)
	pages := paginate(lines, opts.LinesPerPage)
	body := normalizedLetterBody(letter.Body)
	content := []byte(strings.Join(lines, "\n"))

	return Artifact{
		Format:           FormatTextPlain,
		ContentHash:      hashBytes(content),
		PageCount:        len(pages),
		WrittenPageCount: len(pages),
		CharCount:        len([]rune(body)),
		WordCount:        len(strings.Fields(body)),
		ByteCount:        len(content),
		Pages:            pages,
		Content:          content,
	}
}

func CustomerPageCount(artifact Artifact) int {
	if artifact.WrittenPageCount > 0 {
		return artifact.WrittenPageCount
	}
	if artifact.PageCount > 0 {
		return artifact.PageCount
	}
	return 1
}

func normalizeTextOptions(opts TextOptions) TextOptions {
	if opts.LineWidth <= 0 {
		opts.LineWidth = defaultLineWidth
	}
	if opts.LinesPerPage <= 0 {
		opts.LinesPerPage = defaultLinesPerPage
	}
	return opts
}

func letterLines(letter domain.Letter, width int) []string {
	return bodyLines(letter.Body, width)
}

func bodyLines(body string, width int) []string {
	var lines []string
	body = normalizedLetterBody(body)
	if body == "" {
		return lines
	}

	paragraphs := strings.Split(body, "\n\n")
	for i, paragraph := range paragraphs {
		paragraph = strings.TrimSpace(paragraph)
		if paragraph != "" {
			for _, line := range strings.Split(paragraph, "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					lines = append(lines, "")
					continue
				}
				lines = append(lines, wrapLine(line, width)...)
			}
		}
		if i < len(paragraphs)-1 {
			lines = append(lines, "")
		}
	}
	return lines
}

func normalizedLetterBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = strings.ReplaceAll(body, "\r", "\n")
	body = strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		if r == '\t' || unicode.IsControl(r) {
			return ' '
		}
		return r
	}, body)
	return strings.TrimSpace(body)
}

func wrapLine(line string, width int) []string {
	words := strings.Fields(line)
	if len(words) == 0 {
		return []string{""}
	}

	var lines []string
	current := words[0]
	for _, word := range words[1:] {
		if runeLen(current)+1+runeLen(word) <= width {
			current += " " + word
			continue
		}
		lines = append(lines, current)
		current = word
	}
	lines = append(lines, current)

	var out []string
	for _, line := range lines {
		out = append(out, hardWrap(line, width)...)
	}
	return out
}

func hardWrap(line string, width int) []string {
	if runeLen(line) <= width {
		return []string{line}
	}

	var out []string
	var current []rune
	for _, r := range line {
		current = append(current, r)
		if len(current) == width {
			out = append(out, string(current))
			current = current[:0]
		}
	}
	if len(current) > 0 {
		out = append(out, string(current))
	}
	return out
}

func paginate(lines []string, linesPerPage int) []Page {
	if len(lines) == 0 {
		return []Page{{Number: 1}}
	}

	pages := make([]Page, 0, (len(lines)/linesPerPage)+1)
	for start := 0; start < len(lines); start += linesPerPage {
		end := start + linesPerPage
		if end > len(lines) {
			end = len(lines)
		}
		pageLines := make([]string, end-start)
		copy(pageLines, lines[start:end])
		pages = append(pages, Page{
			Number: len(pages) + 1,
			Lines:  pageLines,
		})
	}
	return pages
}

func hashBytes(content []byte) string {
	sum := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func runeLen(s string) int {
	return len([]rune(s))
}

func PreviewLines(artifact Artifact, maxLines int) []string {
	if maxLines <= 0 || len(artifact.Pages) == 0 {
		return nil
	}

	var out []string
	for _, page := range artifact.Pages {
		out = append(out, fmt.Sprintf("--- page %d/%d ---", page.Number, artifact.PageCount))
		for _, line := range page.Lines {
			out = append(out, strings.TrimRightFunc(line, unicode.IsSpace))
			if len(out) >= maxLines {
				return append(out, "...")
			}
		}
	}
	return out
}

func PreviewPageLines(artifact Artifact, pageIndex, maxLines int) []string {
	if maxLines <= 0 || len(artifact.Pages) == 0 {
		return nil
	}
	if pageIndex < 0 {
		pageIndex = 0
	}
	if pageIndex >= len(artifact.Pages) {
		pageIndex = len(artifact.Pages) - 1
	}

	page := artifact.Pages[pageIndex]
	out := []string{fmt.Sprintf("--- page %d/%d ---", page.Number, artifact.PageCount)}
	for _, line := range page.Lines {
		out = append(out, strings.TrimRightFunc(line, unicode.IsSpace))
		if len(out) >= maxLines {
			return append(out, "...")
		}
	}
	return out
}
