package render

import (
	"bytes"
	"strconv"
	"strings"
	"testing"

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
}

func TestRenderPDFLetterReservesFirstPageLobAddressBand(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Ada Lovelace",
		"Grace Hopper",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello from the safe body area.",
	)

	artifact := RenderPDFLetter(letter, PDFOptions{})
	content := string(artifact.Content)

	if reserve := pdfPageHeightPoints - pdfFirstPageBodyTopPoints; reserve < 234 {
		t.Fatalf("first-page reserve = %d points, want at least 234 points", reserve)
	}
	if !strings.Contains(content, "72 540 Td") {
		t.Fatalf("PDF first-page text origin missing body-safe coordinate: %q", content)
	}
	if strings.Count(content, "72 540 Td") != 1 {
		t.Fatalf("first-page body-safe coordinate count = %d, want 1", strings.Count(content, "72 540 Td"))
	}
	if len(artifact.Pages[0].Lines) > pdfLinesThatFit(pdfFirstPageBodyTopPoints) {
		t.Fatalf("first page lines = %d, exceeds first-page body capacity", len(artifact.Pages[0].Lines))
	}
}

func TestRenderPDFLetterIncludesQuietBrandMarkOutsideBodyFlow(t *testing.T) {
	lines := make([]string, pdfLinesThatFit(pdfFirstPageBodyTopPoints)+1)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i+1)
	}
	artifact := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), strings.Join(lines, "\n")),
		PDFOptions{},
	)
	content := string(artifact.Content)

	if artifact.PageCount != 2 {
		t.Fatalf("page count = %d, want 2", artifact.PageCount)
	}
	if got := strings.Count(content, "("+pdfBrandText+") Tj"); got != artifact.PageCount {
		t.Fatalf("brand mark count = %d, want %d", got, artifact.PageCount)
	}
	if !strings.Contains(content, "496 36 Td\n("+pdfBrandText+") Tj") {
		t.Fatalf("brand mark missing footer coordinate: %q", content)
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
		"Private Sender",
		"Private Recipient",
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
	if blank.PageCount != 1 || len(blank.Pages) != 1 || len(blank.Pages[0].Lines) != 0 {
		t.Fatalf("blank artifact pages = %#v", blank.Pages)
	}
	if !bytes.HasPrefix(blank.Content, []byte("%PDF-1.4\n")) {
		t.Fatalf("blank PDF content does not look like a PDF")
	}

	short := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), "Hi."),
		PDFOptions{},
	)
	if short.PageCount != 1 || len(short.Pages[0].Lines) != 1 || short.Pages[0].Lines[0] != "Hi." {
		t.Fatalf("short artifact pages = %#v", short.Pages)
	}
}

func TestRenderPDFLetterWrapsLongUnbrokenWords(t *testing.T) {
	body := strings.Repeat("W", pdfDefaultLineWidth+17)
	artifact := RenderPDFLetter(domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), body), PDFOptions{})

	if len(artifact.Pages[0].Lines) != 2 {
		t.Fatalf("lines = %#v, want long word split into two lines", artifact.Pages[0].Lines)
	}
	for _, page := range artifact.Pages {
		for _, line := range page.Lines {
			if len([]rune(line)) > pdfDefaultLineWidth {
				t.Fatalf("line %q exceeds PDF default width %d", line, pdfDefaultLineWidth)
			}
		}
	}
}

func TestRenderPDFLetterPaginatesLongLettersDeterministically(t *testing.T) {
	lines := make([]string, pdfLinesThatFit(pdfFirstPageBodyTopPoints)+5)
	for i := range lines {
		lines[i] = "line " + strconv.Itoa(i+1)
	}
	artifact := RenderPDFLetter(
		domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), strings.Join(lines, "\n")),
		PDFOptions{},
	)

	if artifact.PageCount != 2 {
		t.Fatalf("page count = %d, want 2", artifact.PageCount)
	}
	if len(artifact.Pages[0].Lines) != pdfLinesThatFit(pdfFirstPageBodyTopPoints) {
		t.Fatalf("first page line count = %d", len(artifact.Pages[0].Lines))
	}
	if len(artifact.Pages[1].Lines) != 5 {
		t.Fatalf("second page line count = %d, want 5", len(artifact.Pages[1].Lines))
	}
	content := string(artifact.Content)
	if strings.Count(content, "72 540 Td") != 1 {
		t.Fatalf("first-page reserved body origin count = %d, want 1", strings.Count(content, "72 540 Td"))
	}
	if !strings.Contains(content, "72 720 Td") {
		t.Fatalf("second-page body origin missing normal top margin coordinate: %q", content)
	}
	if !strings.Contains(string(artifact.Content), "/Count 2") {
		t.Fatalf("PDF pages tree does not contain page count 2")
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

func TestPDFStringEscaping(t *testing.T) {
	got := escapePDFString(`Ada (operator) \ terminal`)
	want := `Ada \(operator\) \\ terminal`
	if got != want {
		t.Fatalf("escaped = %q, want %q", got, want)
	}
}
