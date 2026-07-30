package storage

import (
	"context"
	"errors"
	"time"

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
	DeleteContact(ctx context.Context, id domain.ContactID) error

	SaveReturnAddress(ctx context.Context, address domain.ReturnAddress) (domain.ReturnAddress, error)
	GetReturnAddress(ctx context.Context, userID domain.UserID) (domain.ReturnAddress, error)

	CreateAddressValidation(ctx context.Context, validation domain.AddressValidation) (domain.AddressValidation, error)
	GetAddressValidation(ctx context.Context, id domain.AddressValidationID) (domain.AddressValidation, error)
	ListAddressValidations(ctx context.Context, userID domain.UserID, purpose domain.AddressValidationPurpose, limit int) ([]domain.AddressValidation, error)
	ListAddressValidationUsage(ctx context.Context, filter domain.AddressValidationUsageFilter) ([]domain.AddressValidationUsageBucket, error)
	ApproveAddressValidation(ctx context.Context, id domain.AddressValidationID) (domain.AddressValidation, error)
	CreateAddressValidationApproval(ctx context.Context, approval domain.AddressValidationApproval) (domain.AddressValidationApproval, error)
	GetAddressValidationApproval(ctx context.Context, id domain.AddressValidationApprovalID) (domain.AddressValidationApproval, error)
	GetAddressValidationApprovalByValidation(ctx context.Context, validationID domain.AddressValidationID) (domain.AddressValidationApproval, error)
	ListAddressValidationApprovals(ctx context.Context, userID domain.UserID, purpose domain.AddressValidationPurpose, limit int) ([]domain.AddressValidationApproval, error)

	SaveLetter(ctx context.Context, letter domain.Letter) (domain.Letter, error)
	GetLetter(ctx context.Context, id domain.LetterID) (domain.Letter, error)

	CreateRenderedArtifact(ctx context.Context, artifact domain.RenderedArtifact) (domain.RenderedArtifact, error)
	GetRenderedArtifact(ctx context.Context, id domain.RenderedArtifactID) (domain.RenderedArtifact, error)

	CreatePaymentIntent(ctx context.Context, intent domain.PaymentIntent) (domain.PaymentIntent, error)
	GetPaymentIntent(ctx context.Context, id domain.PaymentIntentID) (domain.PaymentIntent, error)
	ListPaymentIntents(ctx context.Context, userID domain.UserID) ([]domain.PaymentIntent, error)
	ListPaymentIntentsForBackfill(ctx context.Context) ([]domain.PaymentIntent, error)
	GetPaymentIntentByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentIntent, error)
	GetPaymentIntentByProviderIntent(ctx context.Context, provider string, providerIntentID string) (domain.PaymentIntent, error)
	GetPaymentIntentByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentIntent, error)
	UpdatePaymentIntentProviderReferences(ctx context.Context, id domain.PaymentIntentID, providerCheckoutSessionID string, providerPaymentIntentID string) (domain.PaymentIntent, error)
	UpdatePaymentIntentCheckout(ctx context.Context, id domain.PaymentIntentID, providerIntentID string, providerCheckoutSessionID string, providerPaymentIntentID string, checkoutURL string, status domain.PaymentIntentStatus, currency string, amountCents int) (domain.PaymentIntent, error)
	UpdatePaymentIntentStatus(ctx context.Context, id domain.PaymentIntentID, status domain.PaymentIntentStatus) (domain.PaymentIntent, error)
	CreatePaymentEvent(ctx context.Context, event domain.PaymentEvent) (domain.PaymentEvent, error)
	GetPaymentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.PaymentEvent, error)

	CreateMailOrder(ctx context.Context, order domain.MailOrder) (domain.MailOrder, error)
	GetMailOrder(ctx context.Context, id domain.MailOrderID) (domain.MailOrder, error)
	GetMailOrderByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.MailOrder, error)
	GetMailOrderByArtifact(ctx context.Context, userID domain.UserID, letterID domain.LetterID, artifactID domain.RenderedArtifactID) (domain.MailOrder, error)
	ListMailOrders(ctx context.Context, userID domain.UserID) ([]domain.MailOrder, error)
	UpdateMailOrderReturnAddressSnapshot(ctx context.Context, id domain.MailOrderID, name string, address domain.Address, validationID domain.AddressValidationID) (domain.MailOrder, error)
	UpdateMailOrderReturnAddressValidation(ctx context.Context, id domain.MailOrderID, validationID domain.AddressValidationID) (domain.MailOrder, error)
	UpdateMailOrderPaymentState(ctx context.Context, id domain.MailOrderID, status domain.MailOrderStatus, currentAttemptID domain.PaymentAttemptID, paidAttemptID domain.PaymentAttemptID) (domain.MailOrder, error)

	CreatePaymentAttempt(ctx context.Context, attempt domain.PaymentAttempt) (domain.PaymentAttempt, error)
	GetPaymentAttempt(ctx context.Context, id domain.PaymentAttemptID) (domain.PaymentAttempt, error)
	GetPaymentAttemptByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentAttempt, error)
	GetPaymentAttemptByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentAttempt, error)
	ListPaymentAttemptsByOrder(ctx context.Context, orderID domain.MailOrderID) ([]domain.PaymentAttempt, error)
	UpdatePaymentAttemptProviderReferences(ctx context.Context, id domain.PaymentAttemptID, providerIntentID string, providerCheckoutSessionID string, providerPaymentIntentID string, checkoutURL string, expiresAt time.Time) (domain.PaymentAttempt, error)
	UpdatePaymentAttemptStatus(ctx context.Context, id domain.PaymentAttemptID, status domain.PaymentAttemptStatus, supersededByAttemptID domain.PaymentAttemptID, failureCode string, failureMessage string) (domain.PaymentAttempt, error)

	CreateCheckoutLink(ctx context.Context, link domain.CheckoutLink) (domain.CheckoutLink, error)
	GetCheckoutLink(ctx context.Context, id domain.CheckoutLinkID) (domain.CheckoutLink, error)
	GetCheckoutLinkByTokenHash(ctx context.Context, tokenHash string) (domain.CheckoutLink, error)
	GetCheckoutLinkByPaymentIntent(ctx context.Context, paymentIntentID domain.PaymentIntentID) (domain.CheckoutLink, error)
	MarkCheckoutLinkVisited(ctx context.Context, id domain.CheckoutLinkID) (domain.CheckoutLink, error)
	UpdateCheckoutLinkProviderSession(ctx context.Context, id domain.CheckoutLinkID, providerCheckoutSessionID string, expiresAt time.Time) (domain.CheckoutLink, error)
	UpdateCheckoutLinkStatus(ctx context.Context, id domain.CheckoutLinkID, status domain.CheckoutLinkStatus) (domain.CheckoutLink, error)

	CreateFulfillmentSubmission(ctx context.Context, submission domain.FulfillmentSubmission) (domain.FulfillmentSubmission, error)
	GetFulfillmentSubmission(ctx context.Context, id domain.FulfillmentSubmissionID) (domain.FulfillmentSubmission, error)
	GetFulfillmentSubmissionByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.FulfillmentSubmission, error)
	GetFulfillmentSubmissionByProviderID(ctx context.Context, provider string, providerSubmissionID string) (domain.FulfillmentSubmission, error)
	GetFulfillmentSubmissionByLetter(ctx context.Context, letterID domain.LetterID) (domain.FulfillmentSubmission, error)
	ListFulfillmentSubmissionsByStatus(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, limit int) ([]domain.FulfillmentSubmission, error)
	ClaimFulfillmentSubmissions(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, owner string, leaseDuration time.Duration, limit int) ([]domain.FulfillmentSubmission, error)
	ClaimFulfillmentSubmissionsByProvider(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, provider string, owner string, leaseDuration time.Duration, limit int) ([]domain.FulfillmentSubmission, error)
	MarkFulfillmentSubmissionAttempted(ctx context.Context, id domain.FulfillmentSubmissionID, owner string) (domain.FulfillmentSubmission, error)
	ScheduleFulfillmentSubmissionRetry(ctx context.Context, id domain.FulfillmentSubmissionID, owner string, nextAttemptAt time.Time, failureCode string, failureMessage string) (domain.FulfillmentSubmission, error)
	UpdateFulfillmentSubmissionStatus(ctx context.Context, id domain.FulfillmentSubmissionID, status domain.FulfillmentSubmissionStatus, providerSubmissionID string, failureCode string, failureMessage string) (domain.FulfillmentSubmission, error)
	CreateFulfillmentEvent(ctx context.Context, event domain.FulfillmentEvent) (domain.FulfillmentEvent, error)
	GetFulfillmentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.FulfillmentEvent, error)

	AppendMailEvent(ctx context.Context, event domain.MailEvent) (domain.MailEvent, error)
	ListMailEvents(ctx context.Context, letterID domain.LetterID) ([]domain.MailEvent, error)
}
