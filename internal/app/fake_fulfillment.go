package app

import (
	"context"
	"fmt"
	"sync"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type FakeFulfillmentProvider struct {
	mu          sync.Mutex
	next        int
	submissions map[string]FulfillmentProviderSubmission
}

func NewFakeFulfillmentProvider() *FakeFulfillmentProvider {
	return &FakeFulfillmentProvider{
		submissions: make(map[string]FulfillmentProviderSubmission),
	}
}

func (p *FakeFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (p *FakeFulfillmentProvider) SubmitLetter(ctx context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	if err := ctx.Err(); err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	if request.IdempotencyKey == "" || request.LetterID == "" || request.UserID == "" || request.ToName == "" || request.ToAddress.Empty() || !request.Artifact.Valid() {
		return FulfillmentProviderSubmission{}, storage.ErrInvalidArgument
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if existing, ok := p.submissions[request.IdempotencyKey]; ok {
		return existing, nil
	}
	p.next++
	submission := FulfillmentProviderSubmission{
		ProviderSubmissionID: fmt.Sprintf("ltr_fake_%06d", p.next),
		Status:               domain.FulfillmentStatusSubmitted,
	}
	p.submissions[request.IdempotencyKey] = submission
	return submission, nil
}

func (p *FakeFulfillmentProvider) ParseWebhook(_ context.Context, _ []byte, _ Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

func (p *FakeFulfillmentProvider) InspectFulfillmentSubmission(_ context.Context, query FulfillmentProviderInspectionQuery) (FulfillmentProviderInspection, error) {
	submission := query.Submission
	return FulfillmentProviderInspection{
		Provider:             FulfillmentProviderFake,
		Supported:            true,
		LookupMode:           "fake_local",
		Found:                submission.ProviderSubmissionID != "",
		MatchCount:           boolCount(submission.ProviderSubmissionID != ""),
		ProviderSubmissionID: submission.ProviderSubmissionID,
		Status:               submission.Status,
		Message:              "fake provider has no external mail state",
		CheckedAt:            fulfillmentInspectionTime(nil),
	}, nil
}

func boolCount(v bool) int {
	if v {
		return 1
	}
	return 0
}
