package render

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const (
	pdfPageWidthPoints        = 612
	pdfPageHeightPoints       = 792
	pdfMarginPoints           = 72
	pdfFirstPageBodyTopPoints = 540
	pdfFontSizePoints         = 11
	pdfLineHeightPoints       = 16
	pdfDefaultLineWidth       = 70
	pdfBrandFontSizePoints    = 8
	pdfBrandXPoints           = 496
	pdfBrandYPoints           = 36
	pdfBrandText              = "stamps.sh"
)

type PDFOptions struct {
	LineWidth    int
	LinesPerPage int
}

func RenderPDFLetter(letter domain.Letter, opts PDFOptions) Artifact {
	normalized := normalizePDFOptions(opts)
	lines := bodyLines(letter.Body, normalized.LineWidth)
	pages := paginatePDFLines(lines, normalized.FirstPageLines, normalized.SubsequentPageLines)
	body := normalizedLetterBody(letter.Body)
	content := buildPDF(pages)

	return Artifact{
		Format:      FormatPDF,
		ContentHash: hashBytes(content),
		PageCount:   len(pages),
		CharCount:   len([]rune(body)),
		WordCount:   len(strings.Fields(body)),
		ByteCount:   len(content),
		Pages:       pages,
		Content:     content,
	}
}

type normalizedPDFOptions struct {
	LineWidth           int
	FirstPageLines      int
	SubsequentPageLines int
}

func normalizePDFOptions(opts PDFOptions) normalizedPDFOptions {
	lineWidth := opts.LineWidth
	if lineWidth <= 0 {
		lineWidth = pdfDefaultLineWidth
	}
	firstPageLines := pdfLinesThatFit(pdfFirstPageBodyTopPoints)
	subsequentPageLines := pdfLinesThatFit(pdfPageHeightPoints - pdfMarginPoints)
	if opts.LinesPerPage > 0 {
		firstPageLines = opts.LinesPerPage
		subsequentPageLines = opts.LinesPerPage
	}
	return normalizedPDFOptions{
		LineWidth:           lineWidth,
		FirstPageLines:      firstPageLines,
		SubsequentPageLines: subsequentPageLines,
	}
}

func pdfLinesThatFit(topY int) int {
	if topY < pdfMarginPoints {
		return 0
	}
	return ((topY - pdfMarginPoints) / pdfLineHeightPoints) + 1
}

func paginatePDFLines(lines []string, firstPageLines, subsequentPageLines int) []Page {
	if firstPageLines <= 0 {
		firstPageLines = 1
	}
	if subsequentPageLines <= 0 {
		subsequentPageLines = firstPageLines
	}
	if len(lines) == 0 {
		return []Page{{Number: 1}}
	}

	var pages []Page
	start := 0
	pageCapacity := firstPageLines
	for start < len(lines) {
		end := start + pageCapacity
		if end > len(lines) {
			end = len(lines)
		}
		pageLines := make([]string, end-start)
		copy(pageLines, lines[start:end])
		pages = append(pages, Page{
			Number: len(pages) + 1,
			Lines:  pageLines,
		})
		start = end
		pageCapacity = subsequentPageLines
	}
	return pages
}

func buildPDF(pages []Page) []byte {
	if len(pages) == 0 {
		pages = []Page{{Number: 1}}
	}

	objects := make([]string, 4+(len(pages)*2))
	objects[1] = "<< /Type /Catalog /Pages 2 0 R >>"
	objects[3] = "<< /Type /Font /Subtype /Type1 /BaseFont /Courier >>"

	kids := make([]string, 0, len(pages))
	for i, page := range pages {
		pageObjectID := 4 + (i * 2)
		contentObjectID := pageObjectID + 1
		kids = append(kids, fmt.Sprintf("%d 0 R", pageObjectID))

		objects[pageObjectID] = fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>",
			pdfPageWidthPoints,
			pdfPageHeightPoints,
			contentObjectID,
		)

		stream := pdfPageStream(page)
		objects[contentObjectID] = fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream)
	}

	objects[2] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n% snail-mail deterministic artifact\n")
	offsets := make([]int, len(objects))
	for id := 1; id < len(objects); id++ {
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, objects[id])
	}

	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(objects))
	out.WriteString("0000000000 65535 f \n")
	for id := 1; id < len(objects); id++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects), xrefOffset)

	return out.Bytes()
}

func pdfPageStream(page Page) string {
	var out strings.Builder
	topY := pdfPageHeightPoints - pdfMarginPoints
	if page.Number == 1 {
		topY = pdfFirstPageBodyTopPoints
	}
	fmt.Fprintf(&out, "0.55 g\nBT\n/F1 %d Tf\n%d %d Td\n(%s) Tj\nET\n0 g\n", pdfBrandFontSizePoints, pdfBrandXPoints, pdfBrandYPoints, escapePDFString(pdfBrandText))
	fmt.Fprintf(&out, "BT\n/F1 %d Tf\n%d TL\n%d %d Td\n", pdfFontSizePoints, pdfLineHeightPoints, pdfMarginPoints, topY)
	for i, line := range page.Lines {
		if i > 0 {
			out.WriteString("T*\n")
		}
		if line == "" {
			continue
		}
		out.WriteString("(")
		out.WriteString(escapePDFString(line))
		out.WriteString(") Tj\n")
	}
	out.WriteString("ET")
	return out.String()
}

func escapePDFString(s string) string {
	var out strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '(', ')':
			out.WriteByte('\\')
			out.WriteRune(r)
		case '\n', '\r', '\t':
			out.WriteByte(' ')
		default:
			if r < 32 || r > 126 {
				for _, b := range []byte(string(r)) {
					fmt.Fprintf(&out, "\\%03o", b)
				}
				continue
			}
			out.WriteRune(r)
		}
	}
	return out.String()
}
