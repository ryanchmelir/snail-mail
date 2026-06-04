package app

import (
	"context"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	letterrender "github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const storedPreviewLineLimit = 80

type RenderService struct {
	store storage.Store
}

func NewRenderService(store storage.Store) *RenderService {
	return &RenderService{store: store}
}

func (s *RenderService) RenderLetter(ctx context.Context, letter domain.Letter) (domain.RenderedArtifact, error) {
	pdf := letterrender.RenderPDFLetter(letter, letterrender.PDFOptions{})
	artifact := domain.NewRenderedMailpieceArtifact(
		letter,
		pdf.Format,
		pdf.ContentHash,
		pdf.PageCount,
		pdf.WrittenPageCount,
		pdf.Content,
		letterrender.PreviewLines(pdf, storedPreviewLineLimit),
	)
	return s.store.CreateRenderedArtifact(ctx, artifact)
}
