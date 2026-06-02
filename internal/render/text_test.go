package render

import (
	"strings"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

func TestRenderTextLetterProducesDeterministicArtifact(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Ada Lovelace",
		"Grace Hopper",
		domain.NewAddress("123 Main St\nArlington, VA 22201"),
		"Hello from the terminal.",
	)

	first := RenderTextLetter(letter, TextOptions{LineWidth: 20, LinesPerPage: 4})
	second := RenderTextLetter(letter, TextOptions{LineWidth: 20, LinesPerPage: 4})

	if first.ContentHash == "" || !strings.HasPrefix(first.ContentHash, "sha256:") {
		t.Fatalf("content hash = %q", first.ContentHash)
	}
	if first.ContentHash != second.ContentHash {
		t.Fatalf("hash changed: %s != %s", first.ContentHash, second.ContentHash)
	}
	if first.Format != "text/plain" {
		t.Fatalf("format = %q", first.Format)
	}
	if first.WordCount != 4 {
		t.Fatalf("word count = %d, want 4", first.WordCount)
	}
	if first.PageCount != len(first.Pages) {
		t.Fatalf("page count = %d, pages = %d", first.PageCount, len(first.Pages))
	}
}

func TestRenderTextLetterWrapsAndPaginates(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Ada",
		"Grace",
		domain.NewAddress("123 Main St"),
		"alpha beta gamma delta epsilon",
	)

	artifact := RenderTextLetter(letter, TextOptions{LineWidth: 10, LinesPerPage: 3})
	if artifact.PageCount < 2 {
		t.Fatalf("page count = %d, want at least 2", artifact.PageCount)
	}

	for _, page := range artifact.Pages {
		if len(page.Lines) > 3 {
			t.Fatalf("page %d has %d lines, want <= 3", page.Number, len(page.Lines))
		}
		for _, line := range page.Lines {
			if len([]rune(line)) > 10 {
				t.Fatalf("line %q exceeds width 10", line)
			}
		}
	}
}

func TestRenderTextLetterDoesNotIncludeEnvelopeAddressContent(t *testing.T) {
	letter := domain.NewLetterDraft(
		"Private Sender",
		"Private Recipient",
		domain.NewAddress("123 Private Lane\nArlington, VA 22201"),
		"Body text only.",
	)

	artifact := RenderTextLetter(letter, TextOptions{LineWidth: 40, LinesPerPage: 10})
	text := string(artifact.Content)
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
		if strings.Contains(text, leaked) {
			t.Fatalf("text artifact duplicated envelope content %q: %q", leaked, text)
		}
	}
	if text != "Body text only." {
		t.Fatalf("text artifact content = %q", text)
	}
}

func TestRenderTextLetterNormalizesUnsupportedControlCharacters(t *testing.T) {
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello\tthere\x00friend")

	artifact := RenderTextLetter(letter, TextOptions{LineWidth: 80, LinesPerPage: 10})
	if got := string(artifact.Content); got != "Hello there friend" {
		t.Fatalf("content = %q", got)
	}
}

func TestPreviewLinesTruncates(t *testing.T) {
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "one two three four five six")
	artifact := RenderTextLetter(letter, TextOptions{LineWidth: 8, LinesPerPage: 2})

	lines := PreviewLines(artifact, 3)
	if len(lines) != 4 {
		t.Fatalf("preview line count = %d, want 4 including ellipsis", len(lines))
	}
	if lines[len(lines)-1] != "..." {
		t.Fatalf("last line = %q, want ellipsis", lines[len(lines)-1])
	}
}

func TestPreviewPageLinesSelectsPage(t *testing.T) {
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "one two three four five six")
	artifact := RenderTextLetter(letter, TextOptions{LineWidth: 8, LinesPerPage: 2})

	lines := PreviewPageLines(artifact, 1, 4)
	if len(lines) == 0 || !strings.Contains(lines[0], "page 2/") {
		t.Fatalf("preview page header = %#v, want page 2", lines)
	}
}
