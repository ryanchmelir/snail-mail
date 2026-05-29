package render

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const (
	pdfPageWidthPoints  = 612
	pdfPageHeightPoints = 792
	pdfMarginPoints     = 72
	pdfFontSizePoints   = 10
	pdfLineHeightPoints = 14
)

type PDFOptions struct {
	LineWidth    int
	LinesPerPage int
}

func RenderPDFLetter(letter domain.Letter, opts PDFOptions) Artifact {
	text := RenderTextLetter(letter, TextOptions{
		LineWidth:    opts.LineWidth,
		LinesPerPage: opts.LinesPerPage,
	})
	content := buildPDF(text.Pages)

	return Artifact{
		Format:      FormatPDF,
		ContentHash: hashBytes(content),
		PageCount:   text.PageCount,
		CharCount:   text.CharCount,
		WordCount:   text.WordCount,
		ByteCount:   len(content),
		Pages:       text.Pages,
		Content:     content,
	}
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

		stream := pdfPageStream(page.Lines)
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

func pdfPageStream(lines []string) string {
	var out strings.Builder
	fmt.Fprintf(&out, "BT\n/F1 %d Tf\n%d TL\n%d %d Td\n", pdfFontSizePoints, pdfLineHeightPoints, pdfMarginPoints, pdfPageHeightPoints-pdfMarginPoints)
	for i, line := range lines {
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
