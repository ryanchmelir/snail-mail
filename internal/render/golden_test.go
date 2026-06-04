package render

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

type goldenMetadata struct {
	Format           string `json:"format"`
	ContentHash      string `json:"content_hash"`
	PageCount        int    `json:"page_count"`
	WrittenPageCount int    `json:"written_page_count"`
	CharCount        int    `json:"char_count"`
	WordCount        int    `json:"word_count"`
	ByteCount        int    `json:"byte_count"`
}

func TestRenderTextLetterGolden(t *testing.T) {
	artifact := RenderTextLetter(goldenLetter(), TextOptions{LineWidth: 36, LinesPerPage: 8})
	got := strings.TrimRight(string(artifact.Content), "\n")

	assertGoldenString(t, "basic_letter.text.golden", got)
}

func TestRenderPreviewGolden(t *testing.T) {
	artifact := RenderTextLetter(goldenLetter(), TextOptions{LineWidth: 36, LinesPerPage: 8})
	got := strings.Join(PreviewLines(artifact, 12), "\n")

	assertGoldenString(t, "basic_letter.preview.golden", got)
}

func TestRenderPDFMetadataGolden(t *testing.T) {
	artifact := RenderPDFLetter(goldenLetter(), PDFOptions{LineWidth: 36, LinesPerPage: 8})
	metadata := goldenMetadata{
		Format:           artifact.Format,
		ContentHash:      artifact.ContentHash,
		PageCount:        artifact.PageCount,
		WrittenPageCount: artifact.WrittenPageCount,
		CharCount:        artifact.CharCount,
		WordCount:        artifact.WordCount,
		ByteCount:        artifact.ByteCount,
	}
	gotBytes, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		t.Fatalf("marshal metadata: %v", err)
	}
	got := string(gotBytes)

	assertGoldenString(t, "basic_letter.pdfmeta.golden.json", got)
}

func goldenLetter() domain.Letter {
	letter := domain.NewLetterDraft(
		"Ada Lovelace",
		"Grace Hopper",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello from the terminal.\n\nThis line is deliberately long enough to wrap into a second line at thirty six columns.",
	)
	letter.CreatedAt = time.Date(2026, 6, 3, 15, 4, 5, 0, time.UTC)
	return letter
}

func assertGoldenString(t *testing.T, name, got string) {
	t.Helper()

	path := filepath.Join("testdata", name)
	wantBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v\nactual:\n%s", path, err, got)
	}
	want := strings.TrimRight(string(wantBytes), "\n")
	if got != want {
		t.Fatalf("golden mismatch for %s\nwant:\n%s\n\ngot:\n%s", path, want, got)
	}
}
