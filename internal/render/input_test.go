package render

import (
	"reflect"
	"testing"
)

func TestPrepareBodyDefaultsToPlainTextAndNormalizesBody(t *testing.T) {
	got := PrepareBody(" Hello\r\n\r\n\tfrom\u0000 terminal \r\n", "")

	if got.Format != InputFormatPlainText {
		t.Fatalf("format = %q, want %q", got.Format, InputFormatPlainText)
	}
	if got.Body != "Hello\n\n from terminal" {
		t.Fatalf("body = %q", got.Body)
	}
	if len(got.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want none", got.Warnings)
	}
}

func TestPrepareBodyTreatsMarkdownAsSourceTextForNow(t *testing.T) {
	got := PrepareBody("# Hello\n\n<script>bad()</script>", InputFormatMarkdown)

	wantWarnings := []string{
		"markdown is currently rendered as source text",
		"raw html is rendered as text",
	}
	if got.Format != InputFormatMarkdown {
		t.Fatalf("format = %q, want %q", got.Format, InputFormatMarkdown)
	}
	if !reflect.DeepEqual(got.Warnings, wantWarnings) {
		t.Fatalf("warnings = %#v, want %#v", got.Warnings, wantWarnings)
	}
}

func TestPrepareBodyFallsBackForUnsupportedFormat(t *testing.T) {
	got := PrepareBody("Hello", InputFormat("html"))

	if got.Format != InputFormatPlainText {
		t.Fatalf("format = %q, want %q", got.Format, InputFormatPlainText)
	}
	if len(got.Warnings) != 1 {
		t.Fatalf("warnings = %#v, want fallback warning", got.Warnings)
	}
}
