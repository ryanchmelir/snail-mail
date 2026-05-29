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

func TestPDFStringEscaping(t *testing.T) {
	got := escapePDFString(`Ada (operator) \ terminal`)
	want := `Ada \(operator\) \\ terminal`
	if got != want {
		t.Fatalf("escaped = %q, want %q", got, want)
	}
}
