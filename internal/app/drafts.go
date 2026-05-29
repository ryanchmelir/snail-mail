package app

import (
	"context"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type DraftService struct {
	store storage.Store
}

func NewDraftService(store storage.Store) *DraftService {
	return &DraftService{store: store}
}

func (s *DraftService) SaveDraft(ctx context.Context, userID domain.UserID, draftID domain.DraftID, input DraftInput) (domain.Draft, error) {
	preview := BuildDraftPreview(input)
	draft := domain.NewDraft(userID, preview.Letter)
	draft.ID = draftID
	return s.store.SaveDraft(ctx, draft)
}
