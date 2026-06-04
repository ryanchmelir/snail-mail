package app

import (
	"reflect"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
)

func TestBuildDraftPreviewNormalizesInput(t *testing.T) {
	preview := BuildDraftPreview(DraftInput{
		FromName: " Ada ",
		ToName:   " Grace ",
		Address:  " 123 Main St \n City, ST 12345 ",
		Body:     " Hello ",
	})

	if !preview.Complete() {
		t.Fatalf("preview should be complete, missing %v", preview.MissingFields)
	}
	if preview.Letter.State != domain.StateDraft {
		t.Fatalf("state = %s, want %s", preview.Letter.State, domain.StateDraft)
	}
	if preview.Artifact.PageCount != 2 || preview.Artifact.WrittenPageCount != 1 {
		t.Fatalf("artifact page counts = mailpiece %d written %d, want 2/1", preview.Artifact.PageCount, preview.Artifact.WrittenPageCount)
	}
	if preview.Artifact.ContentHash == "" {
		t.Fatal("artifact content hash should be populated")
	}
	if preview.Artifact.Format != "application/pdf" {
		t.Fatalf("artifact format = %q, want application/pdf", preview.Artifact.Format)
	}
	if preview.Artifact.ByteCount == 0 {
		t.Fatal("artifact byte count should be populated")
	}
	if got := preview.DisplayFromName(); got != "Ada" {
		t.Fatalf("from = %q, want %q", got, "Ada")
	}
	if got := preview.DisplayToName(); got != "Grace" {
		t.Fatalf("to = %q, want %q", got, "Grace")
	}
	if got := preview.DisplayAddressBlock(); got != "123 Main St\nCity, ST 12345" {
		t.Fatalf("address block = %q", got)
	}
	if got := preview.DisplayBody(); got != "Hello" {
		t.Fatalf("body = %q, want %q", got, "Hello")
	}
	if preview.BodyFormat != render.InputFormatPlainText {
		t.Fatalf("body format = %q, want plain text", preview.BodyFormat)
	}
}

func TestBuildDraftPreviewAppliesInputFormatRules(t *testing.T) {
	preview := BuildDraftPreview(DraftInput{
		FromName:   "Ada",
		ToName:     "Grace",
		Address:    "123 Main St",
		Body:       "# Hello\r\n<script>bad()</script>",
		BodyFormat: render.InputFormatMarkdown,
	})

	if preview.BodyFormat != render.InputFormatMarkdown {
		t.Fatalf("body format = %q, want markdown", preview.BodyFormat)
	}
	if preview.Letter.Body != "# Hello\n<script>bad()</script>" {
		t.Fatalf("body = %q", preview.Letter.Body)
	}
	if len(preview.InputWarnings) != 2 {
		t.Fatalf("input warnings = %#v, want markdown and html warnings", preview.InputWarnings)
	}
}

func TestBuildDraftPreviewReportsMissingFields(t *testing.T) {
	preview := BuildDraftPreview(DraftInput{})

	want := []string{"from name", "recipient name", "recipient address", "letter body"}
	if !reflect.DeepEqual(preview.MissingFields, want) {
		t.Fatalf("missing fields = %#v, want %#v", preview.MissingFields, want)
	}
	if preview.Complete() {
		t.Fatal("blank preview should not be complete")
	}
	if got := preview.MissingSummary(); got != "from name, recipient name, recipient address, letter body" {
		t.Fatalf("missing summary = %q", got)
	}
	if got := preview.DisplayFromName(); got != "(missing)" {
		t.Fatalf("from display = %q", got)
	}
	if got := preview.DisplayBody(); got != "(empty)" {
		t.Fatalf("body display = %q", got)
	}
}
