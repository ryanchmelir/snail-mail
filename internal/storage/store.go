package storage

import (
	"context"
	"errors"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

var (
	ErrNotFound        = errors.New("not found")
	ErrConflict        = errors.New("conflict")
	ErrInvalidArgument = errors.New("invalid argument")
)

type Store interface {
	CreateUser(ctx context.Context) (domain.User, error)
	GetUser(ctx context.Context, id domain.UserID) (domain.User, error)

	LinkSSHIdentity(ctx context.Context, identity domain.SSHIdentity) (domain.SSHIdentity, error)
	RevokeSSHIdentity(ctx context.Context, fingerprint string) error
	GetUserBySSHFingerprint(ctx context.Context, fingerprint string) (domain.User, error)

	CreateInvite(ctx context.Context, invite domain.Invite) (domain.Invite, error)
	GetInviteByCode(ctx context.Context, code string) (domain.Invite, error)
	ClaimInvite(ctx context.Context, code string, userID domain.UserID, fingerprint string) (domain.Invite, error)

	SaveDraft(ctx context.Context, draft domain.Draft) (domain.Draft, error)
	GetDraft(ctx context.Context, id domain.DraftID) (domain.Draft, error)

	SaveContact(ctx context.Context, contact domain.Contact) (domain.Contact, error)
	GetContact(ctx context.Context, id domain.ContactID) (domain.Contact, error)
	ListContacts(ctx context.Context, userID domain.UserID) ([]domain.Contact, error)

	SaveLetter(ctx context.Context, letter domain.Letter) (domain.Letter, error)
	GetLetter(ctx context.Context, id domain.LetterID) (domain.Letter, error)

	CreateRenderedArtifact(ctx context.Context, artifact domain.RenderedArtifact) (domain.RenderedArtifact, error)
	GetRenderedArtifact(ctx context.Context, id domain.RenderedArtifactID) (domain.RenderedArtifact, error)

	CreatePaymentIntent(ctx context.Context, intent domain.PaymentIntent) (domain.PaymentIntent, error)
	GetPaymentIntent(ctx context.Context, id domain.PaymentIntentID) (domain.PaymentIntent, error)
	ListPaymentIntents(ctx context.Context, userID domain.UserID) ([]domain.PaymentIntent, error)
	GetPaymentIntentByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentIntent, error)
	GetPaymentIntentByProviderIntent(ctx context.Context, provider string, providerIntentID string) (domain.PaymentIntent, error)
	GetPaymentIntentByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentIntent, error)
	UpdatePaymentIntentProviderReferences(ctx context.Context, id domain.PaymentIntentID, providerCheckoutSessionID string, providerPaymentIntentID string) (domain.PaymentIntent, error)
	UpdatePaymentIntentStatus(ctx context.Context, id domain.PaymentIntentID, status domain.PaymentIntentStatus) (domain.PaymentIntent, error)
	CreatePaymentEvent(ctx context.Context, event domain.PaymentEvent) (domain.PaymentEvent, error)
	GetPaymentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.PaymentEvent, error)

	AppendMailEvent(ctx context.Context, event domain.MailEvent) (domain.MailEvent, error)
	ListMailEvents(ctx context.Context, letterID domain.LetterID) ([]domain.MailEvent, error)
}
