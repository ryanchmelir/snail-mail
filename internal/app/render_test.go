package app

import (
	"bytes"
	"context"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestRenderServiceStoresRenderedArtifact(t *testing.T) {
	store := memory.NewStore()
	service := NewRenderService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from a paid terminal")
	letter.UserID = user.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}

	artifact, err := service.RenderLetter(ctx, letter)
	if err != nil {
		t.Fatalf("render letter: %v", err)
	}
	if artifact.Format != render.FormatPDF {
		t.Fatalf("format = %q, want %q", artifact.Format, render.FormatPDF)
	}
	if artifact.ID == "" {
		t.Fatal("artifact id should be assigned")
	}
	if !bytes.HasPrefix(artifact.Content, []byte("%PDF-1.4\n")) {
		t.Fatal("artifact content should be PDF bytes")
	}
	if artifact.PageCount != 2 || artifact.WrittenPageCount != 1 {
		t.Fatalf("page counts = mailpiece %d written %d, want 2/1", artifact.PageCount, artifact.WrittenPageCount)
	}
	if len(artifact.PreviewLines) == 0 {
		t.Fatal("artifact preview lines should be stored")
	}

	got, err := store.GetRenderedArtifact(ctx, artifact.ID)
	if err != nil {
		t.Fatalf("get rendered artifact: %v", err)
	}
	if got.ContentHash != artifact.ContentHash {
		t.Fatalf("content hash = %q, want %q", got.ContentHash, artifact.ContentHash)
	}
}
