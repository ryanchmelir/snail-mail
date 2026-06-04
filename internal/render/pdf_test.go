package render

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

func TestRenderPDFLetterProducesDeterministicPDF(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Ada Lovelace",
		"Grace Hopper",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello from the terminal.",
	)

	first := RenderPDFLetter(letter, PDFOptions{})
	second := RenderPDFLetter(letter, PDFOptions{})

	if first.Format != FormatPDF {
		t.Fatalf("format = %q, want %q", first.Format, FormatPDF)
	}
	if !bytes.HasPrefix(first.Content, []byte("%PDF-1.4\n")) {
		t.Fatalf("content does not look like a PDF: %q", first.Content[:min(len(first.Content), 16)])
	}
	if !bytes.Equal(first.Content, second.Content) {
		t.Fatal("PDF content should be deterministic")
	}
	if first.ContentHash != second.ContentHash {
		t.Fatalf("hash changed: %s != %s", first.ContentHash, second.ContentHash)
	}
	if first.ByteCount != len(first.Content) {
		t.Fatalf("byte count = %d, content bytes = %d", first.ByteCount, len(first.Content))
	}
}

func TestRenderPDFLetterCarriesPageMetadata(t *testing.T) {
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "alpha beta gamma delta epsilon")

	artifact := RenderPDFLetter(letter, PDFOptions{LineWidth: 10, LinesPerPage: 3})

	if artifact.PageCount < 2 {
		t.Fatalf("page count = %d, want at least 2", artifact.PageCount)
	}
	if !strings.Contains(string(artifact.Content), "/Count "+strconv.Itoa(artifact.PageCount)) {
		t.Fatalf("PDF pages tree does not contain page count %d", artifact.PageCount)
	}
	if len(artifact.Pages) != artifact.PageCount {
		t.Fatalf("pages = %d, page count = %d", len(artifact.Pages), artifact.PageCount)
	}
	if artifact.WrittenPageCount < 1 || artifact.WrittenPageCount >= artifact.PageCount {
		t.Fatalf("written page count = %d, mailpiece page count = %d", artifact.WrittenPageCount, artifact.PageCount)
	}
}

func TestRenderPDFLetterUsesCarrierPageBeforeBody(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Ada Lovelace",
		"Grace Hopper",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello from the safe body area.",
	)
	letter.CreatedAt = time.Date(2026, 6, 3, 15, 4, 5, 0, time.UTC)

	artifact := RenderPDFLetter(letter, PDFOptions{})
	streams := pdfContentStreams(artifact.Content)

	if reserve := pdfPageHeightPoints - pdfFirstPageBodyTopPoints; reserve < 234 {
		t.Fatalf("first-page reserve = %d points, want at least 234 points", reserve)
	}
	if artifact.PageCount != 2 || artifact.WrittenPageCount != 1 {
		t.Fatalf("page counts = mailpiece %d written %d, want 2/1", artifact.PageCount, artifact.WrittenPageCount)
	}
	if len(streams) != 2 {
		t.Fatalf("content streams = %d, want 2", len(streams))
	}
	if got, want := strings.Join(artifact.Pages[0].Lines, "\n"), "A letter for Grace Hopper from Ada Lovelace\nSent June 3, 2026 via stamps.sh"; got != want {
		t.Fatalf("carrier page lines = %q, want %q", got, want)
	}
	if strings.Contains(streams[0], "Hello from the safe body area.") || strings.Contains(streams[0], "72 540 Td") {
		t.Fatalf("carrier page contains body content or old first-page body coordinate: %q", streams[0])
	}
	if !strings.Contains(streams[0], "A letter for Grace Hopper from Ada Lovelace") || !strings.Contains(streams[0], "Sent June 3, 2026 via stamps.sh") {
		t.Fatalf("carrier page missing centered block lines: %q", streams[0])
	}
	if !strings.Contains(streams[1], "72 720 Td") || !strings.Contains(streams[1], "Hello from the safe body area.") {
		t.Fatalf("body page missing normal margin/body text: %q", streams[1])
	}
}

func TestRenderPDFLetterOmitsCornerWatermark(t *testing.T) {
	lines := make([]string, pdfLinesThatFit(pdfPageHeightPoints-pdfMarginPoints)+1)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i+1)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), strings.Join(lines, "\n"))
	letter.CreatedAt = time.Date(2026, 6, 3, 15, 4, 5, 0, time.UTC)
	artifact := RenderPDFLetter(letter, PDFOptions{})
	content := string(artifact.Content)

	if artifact.PageCount != 3 || artifact.WrittenPageCount != 2 {
		t.Fatalf("page counts = mailpiece %d written %d, want 3/2", artifact.PageCount, artifact.WrittenPageCount)
	}
	if strings.Contains(content, "496 36 Td") {
		t.Fatalf("carrier page should not include the old bottom-right watermark coordinate")
	}
	if got := strings.Count(content, "Sent June 3, 2026 via stamps.sh"); got != 1 {
		t.Fatalf("sent line count = %d, want 1", got)
	}
}

func TestRenderPDFLetterDoesNotDuplicateEnvelopeAddressContent(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Private Sender",
		"Private Recipient",
		domain.NewAddress("123 Private Lane\nArlington, VA 22201"),
		"Hello from the body only.",
	)

	artifact := RenderPDFLetter(letter, PDFOptions{})
	bodyPreview := strings.Join(PreviewLines(artifact, 20), "\n")
	content := string(artifact.Content)
	for _, leaked := range []string{
		"123 Private Lane",
		"Arlington",
		"22201",
		"From:",
		"To:",
		"Address:",
	} {
		if strings.Contains(bodyPreview, leaked) || strings.Contains(content, leaked) {
			t.Fatalf("rendered artifact duplicated envelope content %q\npreview:\n%s", leaked, bodyPreview)
		}
	}
}

func TestRenderPDFLetterHandlesBlankAndShortBodies(t *testing.T) {
	blank := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), " \n\t "),
		PDFOptions{},
	)
	if blank.PageCount != 2 || blank.WrittenPageCount != 1 || len(blank.Pages) != 2 || strings.Join(blank.Pages[0].Lines, "\n") != "A letter for Grace from Ada" || len(blank.Pages[1].Lines) != 0 {
		t.Fatalf("blank artifact pages = %#v", blank.Pages)
	}
	if !bytes.HasPrefix(blank.Content, []byte("%PDF-1.4\n")) {
		t.Fatalf("blank PDF content does not look like a PDF")
	}

	short := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), "Hi."),
		PDFOptions{},
	)
	if short.PageCount != 2 || short.WrittenPageCount != 1 || len(short.Pages[1].Lines) != 1 || short.Pages[1].Lines[0] != "Hi." {
		t.Fatalf("short artifact pages = %#v", short.Pages)
	}
}

func TestRenderPDFLetterWrapsLongUnbrokenWords(t *testing.T) {
	body := strings.Repeat("W", pdfDefaultLineWidth+17)
	artifact := RenderPDFLetter(domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), body), PDFOptions{})

	if len(artifact.Pages[1].Lines) != 2 {
		t.Fatalf("lines = %#v, want long word split into two lines", artifact.Pages[1].Lines)
	}
	for _, page := range artifact.Pages[1:] {
		for _, line := range page.Lines {
			if len([]rune(line)) > pdfDefaultLineWidth {
				t.Fatalf("line %q exceeds PDF default width %d", line, pdfDefaultLineWidth)
			}
		}
	}
}

func TestRenderPDFLetterPaginatesLongLettersDeterministically(t *testing.T) {
	bodyCapacity := pdfLinesThatFit(pdfPageHeightPoints - pdfMarginPoints)
	lines := make([]string, bodyCapacity+5)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i+1)
	}
	artifact := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), strings.Join(lines, "\n")),
		PDFOptions{},
	)

	if artifact.PageCount != 3 || artifact.WrittenPageCount != 2 {
		t.Fatalf("page counts = mailpiece %d written %d, want 3/2", artifact.PageCount, artifact.WrittenPageCount)
	}
	if got, want := strings.Join(artifact.Pages[0].Lines, "\n"), "A letter for Grace from Ada"; got != want {
		t.Fatalf("carrier page lines = %q, want %q", got, want)
	}
	if len(artifact.Pages[1].Lines) != bodyCapacity {
		t.Fatalf("first body page line count = %d, want %d", len(artifact.Pages[1].Lines), bodyCapacity)
	}
	if len(artifact.Pages[2].Lines) != 5 {
		t.Fatalf("second body page line count = %d, want 5", len(artifact.Pages[2].Lines))
	}
	content := string(artifact.Content)
	if strings.Contains(content, "72 540 Td") {
		t.Fatalf("old first-page reserved body origin should not be used")
	}
	if got := strings.Count(content, "72 720 Td"); got != 2 {
		t.Fatalf("normal body origin count = %d, want 2", got)
	}
	if !strings.Contains(string(artifact.Content), "/Count 3") {
		t.Fatalf("PDF pages tree does not contain page count 3")
	}
}

func TestRenderPDFLetterPreservesCarrierNameCasing(t *testing.T) {
	letter := domain.NewLetterDraft(
		"ryan chmelir",
		"CHARLES Chmelir",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello.",
	)
	letter.CreatedAt = time.Date(2026, 6, 3, 15, 4, 5, 0, time.UTC)

	artifact := RenderPDFLetter(letter, PDFOptions{})
	got := strings.Join(artifact.Pages[0].Lines, "\n")
	want := "A letter for CHARLES Chmelir from ryan chmelir\nSent June 3, 2026 via stamps.sh"
	if got != want {
		t.Fatalf("carrier page lines = %q, want %q", got, want)
	}
}

func TestRenderPDFLetterEscapesSpecialCharacters(t *testing.T) {
	artifact := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), `Hello (friend) \ café Ω`),
		PDFOptions{},
	)
	content := string(artifact.Content)
	for _, want := range []string{`Hello \(friend\) \\ caf\303\251 \316\251`} {
		if !strings.Contains(content, want) {
			t.Fatalf("PDF content = %q, missing escaped sequence %q", content, want)
		}
	}
}

func pdfContentStreams(content []byte) []string {
	remaining := string(content)
	var streams []string
	for {
		start := strings.Index(remaining, "stream")
		if start < 0 {
			return streams
		}
		after := remaining[start+len("stream"):]
		after = strings.TrimPrefix(after, "\r\n")
		after = strings.TrimPrefix(after, "\n")
		end := strings.Index(after, "endstream")
		if end < 0 {
			return streams
		}
		stream := strings.TrimSuffix(after[:end], "\n")
		stream = strings.TrimSuffix(stream, "\r")
		streams = append(streams, stream)
		remaining = after[end+len("endstream"):]
	}
}

func TestPDFStringEscaping(t *testing.T) {
	got := escapePDFString(`Ada (operator) \ terminal`)
	want := `Ada \(operator\) \\ terminal`
	if got != want {
		t.Fatalf("escaped = %q, want %q", got, want)
	}
}
