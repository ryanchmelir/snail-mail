package app

import (
	"context"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	letterrender "github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

func checkoutDraftMatchesStoredPayment(ctx context.Context, store storage.Store, review SendReview, stored domain.PaymentIntent) (bool, error) {
	letter, err := store.GetLetter(ctx, stored.LetterID)
	if err != nil {
		return false, err
	}
	expected := review.Preview.Letter
	expected.CreatedAt = letter.CreatedAt
	rendered := letterrender.RenderPDFLetter(expected, letterrender.PDFOptions{})
	return rendered.ContentHash == stored.ArtifactHash, nil
}

func sendReviewForStoredPayment(ctx context.Context, store storage.Store, review SendReview, stored domain.PaymentIntent) (SendReview, error) {
	letter, err := store.GetLetter(ctx, stored.LetterID)
	if err != nil {
		return SendReview{}, err
	}
	artifact, err := store.GetRenderedArtifact(ctx, stored.ArtifactID)
	if err != nil {
		return SendReview{}, err
	}
	return sendReviewWithRenderedArtifact(review, letter, artifact), nil
}

func sendReviewWithRenderedArtifact(review SendReview, letter domain.Letter, artifact domain.RenderedArtifact) SendReview {
	review.Preview.Letter = letter
	review.Preview.Artifact = letterrender.Artifact{
		Format:           artifact.Format,
		ContentHash:      artifact.ContentHash,
		PageCount:        artifact.PageCount,
		WrittenPageCount: artifact.CustomerPageCount(),
		ByteCount:        artifact.ByteCount,
		Content:          append([]byte(nil), artifact.Content...),
	}
	return review
}
