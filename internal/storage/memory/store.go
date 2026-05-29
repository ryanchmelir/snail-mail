package memory

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type Store struct {
	mu  sync.RWMutex
	now func() time.Time

	nextUserID     int
	nextDraftID    int
	nextLetterID   int
	nextEventID    int
	nextInviteID   int
	nextArtifactID int
	nextPaymentID  int
	nextPayEventID int
	nextContactID  int

	users                    map[domain.UserID]domain.User
	identities               map[string]domain.SSHIdentity
	invites                  map[string]domain.Invite
	drafts                   map[domain.DraftID]domain.Draft
	contacts                 map[domain.ContactID]domain.Contact
	letters                  map[domain.LetterID]domain.Letter
	artifacts                map[domain.RenderedArtifactID]domain.RenderedArtifact
	artifactByLetterHash     map[string]domain.RenderedArtifactID
	paymentIntents           map[domain.PaymentIntentID]domain.PaymentIntent
	paymentByUserKey         map[string]domain.PaymentIntentID
	paymentByProviderID      map[string]domain.PaymentIntentID
	paymentByCheckoutID      map[string]domain.PaymentIntentID
	paymentByPaymentIntentID map[string]domain.PaymentIntentID
	paymentEvents            map[domain.PaymentEventID]domain.PaymentEvent
	payEventByProviderID     map[string]domain.PaymentEventID
	events                   map[domain.LetterID][]domain.MailEvent
}

var _ storage.Store = (*Store)(nil)

func NewStore() *Store {
	return NewStoreWithClock(func() time.Time {
		return time.Now().UTC()
	})
}

func NewStoreWithClock(now func() time.Time) *Store {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}

	return &Store{
		now:                      now,
		users:                    make(map[domain.UserID]domain.User),
		identities:               make(map[string]domain.SSHIdentity),
		invites:                  make(map[string]domain.Invite),
		drafts:                   make(map[domain.DraftID]domain.Draft),
		contacts:                 make(map[domain.ContactID]domain.Contact),
		letters:                  make(map[domain.LetterID]domain.Letter),
		artifacts:                make(map[domain.RenderedArtifactID]domain.RenderedArtifact),
		artifactByLetterHash:     make(map[string]domain.RenderedArtifactID),
		paymentIntents:           make(map[domain.PaymentIntentID]domain.PaymentIntent),
		paymentByUserKey:         make(map[string]domain.PaymentIntentID),
		paymentByProviderID:      make(map[string]domain.PaymentIntentID),
		paymentByCheckoutID:      make(map[string]domain.PaymentIntentID),
		paymentByPaymentIntentID: make(map[string]domain.PaymentIntentID),
		paymentEvents:            make(map[domain.PaymentEventID]domain.PaymentEvent),
		payEventByProviderID:     make(map[string]domain.PaymentEventID),
		events:                   make(map[domain.LetterID][]domain.MailEvent),
	}
}

func (s *Store) CreateUser(ctx context.Context) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.nextUserID++
	user := domain.User{
		ID:        domain.UserID(formatID("user", s.nextUserID)),
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.users[user.ID] = user
	return user, nil
}

func (s *Store) CreateInvite(ctx context.Context, invite domain.Invite) (domain.Invite, error) {
	if err := ctx.Err(); err != nil {
		return domain.Invite{}, err
	}

	invite.Code = domain.NormalizeInviteCode(invite.Code)
	if invite.Code == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.invites[invite.Code]; ok {
		return domain.Invite{}, storage.ErrConflict
	}
	if invite.CreatedByUserID != "" {
		if _, ok := s.users[invite.CreatedByUserID]; !ok {
			return domain.Invite{}, storage.ErrNotFound
		}
	}

	s.nextInviteID++
	invite.ID = domain.InviteID(formatID("invite", s.nextInviteID))
	invite.CreatedAt = s.now()
	s.invites[invite.Code] = invite
	return invite, nil
}

func (s *Store) GetInviteByCode(ctx context.Context, code string) (domain.Invite, error) {
	if err := ctx.Err(); err != nil {
		return domain.Invite{}, err
	}

	code = domain.NormalizeInviteCode(code)
	if code == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	invite, ok := s.invites[code]
	if !ok {
		return domain.Invite{}, storage.ErrNotFound
	}
	return invite, nil
}

func (s *Store) ClaimInvite(ctx context.Context, code string, userID domain.UserID, fingerprint string) (domain.Invite, error) {
	if err := ctx.Err(); err != nil {
		return domain.Invite{}, err
	}

	code = domain.NormalizeInviteCode(code)
	fingerprint = normalizeFingerprint(fingerprint)
	if code == "" || userID == "" || fingerprint == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[userID]; !ok {
		return domain.Invite{}, storage.ErrNotFound
	}
	invite, ok := s.invites[code]
	if !ok {
		return domain.Invite{}, storage.ErrNotFound
	}
	if invite.Claimed() {
		return domain.Invite{}, storage.ErrConflict
	}

	now := s.now()
	invite.ClaimedAt = &now
	invite.ClaimedByUserID = userID
	invite.ClaimedFingerprint = fingerprint
	s.invites[code] = invite
	return invite, nil
}

func (s *Store) GetUser(ctx context.Context, id domain.UserID) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	user, ok := s.users[id]
	if !ok {
		return domain.User{}, storage.ErrNotFound
	}
	return user, nil
}

func (s *Store) LinkSSHIdentity(ctx context.Context, identity domain.SSHIdentity) (domain.SSHIdentity, error) {
	if err := ctx.Err(); err != nil {
		return domain.SSHIdentity{}, err
	}

	fingerprint := normalizeFingerprint(identity.Fingerprint)
	if fingerprint == "" || identity.UserID == "" {
		return domain.SSHIdentity{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[identity.UserID]; !ok {
		return domain.SSHIdentity{}, storage.ErrNotFound
	}
	if _, ok := s.identities[fingerprint]; ok {
		return domain.SSHIdentity{}, storage.ErrConflict
	}

	now := s.now()
	identity.Fingerprint = fingerprint
	identity.CreatedAt = now
	identity.LastSeenAt = now
	s.identities[fingerprint] = identity
	return identity, nil
}

func (s *Store) RevokeSSHIdentity(ctx context.Context, fingerprint string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	fingerprint = normalizeFingerprint(fingerprint)
	if fingerprint == "" {
		return storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	identity, ok := s.identities[fingerprint]
	if !ok {
		return storage.ErrNotFound
	}
	identity.Revoked = true
	s.identities[fingerprint] = identity
	return nil
}

func (s *Store) GetUserBySSHFingerprint(ctx context.Context, fingerprint string) (domain.User, error) {
	if err := ctx.Err(); err != nil {
		return domain.User{}, err
	}

	fingerprint = normalizeFingerprint(fingerprint)
	if fingerprint == "" {
		return domain.User{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	identity, ok := s.identities[fingerprint]
	if !ok || identity.Revoked {
		return domain.User{}, storage.ErrNotFound
	}

	user, ok := s.users[identity.UserID]
	if !ok {
		return domain.User{}, storage.ErrNotFound
	}
	return user, nil
}

func (s *Store) SaveDraft(ctx context.Context, draft domain.Draft) (domain.Draft, error) {
	if err := ctx.Err(); err != nil {
		return domain.Draft{}, err
	}
	if draft.UserID == "" {
		return domain.Draft{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[draft.UserID]; !ok {
		return domain.Draft{}, storage.ErrNotFound
	}

	now := s.now()
	if draft.ID == "" {
		s.nextDraftID++
		draft.ID = domain.DraftID(formatID("draft", s.nextDraftID))
		draft.CreatedAt = now
	} else if existing, ok := s.drafts[draft.ID]; ok {
		if existing.UserID != draft.UserID {
			return domain.Draft{}, storage.ErrConflict
		}
		draft.CreatedAt = existing.CreatedAt
	} else {
		draft.CreatedAt = now
	}
	draft.UpdatedAt = now
	draft.Letter.UserID = draft.UserID

	s.drafts[draft.ID] = draft
	return draft, nil
}

func (s *Store) GetDraft(ctx context.Context, id domain.DraftID) (domain.Draft, error) {
	if err := ctx.Err(); err != nil {
		return domain.Draft{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	draft, ok := s.drafts[id]
	if !ok {
		return domain.Draft{}, storage.ErrNotFound
	}
	return draft, nil
}

func (s *Store) SaveContact(ctx context.Context, contact domain.Contact) (domain.Contact, error) {
	if err := ctx.Err(); err != nil {
		return domain.Contact{}, err
	}
	if !contact.Valid() {
		return domain.Contact{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[contact.UserID]; !ok {
		return domain.Contact{}, storage.ErrNotFound
	}

	now := s.now()
	if contact.ID == "" {
		s.nextContactID++
		contact.ID = domain.ContactID(formatID("contact", s.nextContactID))
		contact.CreatedAt = now
	} else if existing, ok := s.contacts[contact.ID]; ok {
		if existing.UserID != contact.UserID {
			return domain.Contact{}, storage.ErrConflict
		}
		contact.CreatedAt = existing.CreatedAt
	} else {
		contact.CreatedAt = now
	}
	contact.UpdatedAt = now

	s.contacts[contact.ID] = contact
	return contact, nil
}

func (s *Store) GetContact(ctx context.Context, id domain.ContactID) (domain.Contact, error) {
	if err := ctx.Err(); err != nil {
		return domain.Contact{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	contact, ok := s.contacts[id]
	if !ok {
		return domain.Contact{}, storage.ErrNotFound
	}
	return contact, nil
}

func (s *Store) ListContacts(ctx context.Context, userID domain.UserID) ([]domain.Contact, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if userID == "" {
		return nil, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.users[userID]; !ok {
		return nil, storage.ErrNotFound
	}

	var contacts []domain.Contact
	for _, contact := range s.contacts {
		if contact.UserID == userID {
			contacts = append(contacts, contact)
		}
	}
	sort.Slice(contacts, func(i, j int) bool {
		left := strings.ToLower(contacts[i].Name)
		right := strings.ToLower(contacts[j].Name)
		if left == right {
			return contacts[i].ID < contacts[j].ID
		}
		return left < right
	})
	return contacts, nil
}

func (s *Store) SaveLetter(ctx context.Context, letter domain.Letter) (domain.Letter, error) {
	if err := ctx.Err(); err != nil {
		return domain.Letter{}, err
	}
	if letter.UserID == "" || !letter.State.Valid() {
		return domain.Letter{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[letter.UserID]; !ok {
		return domain.Letter{}, storage.ErrNotFound
	}

	now := s.now()
	if letter.ID == "" {
		s.nextLetterID++
		letter.ID = domain.LetterID(formatID("letter", s.nextLetterID))
		letter.CreatedAt = now
	} else if existing, ok := s.letters[letter.ID]; ok {
		if existing.UserID != letter.UserID {
			return domain.Letter{}, storage.ErrConflict
		}
		letter.CreatedAt = existing.CreatedAt
	} else {
		letter.CreatedAt = now
	}
	letter.UpdatedAt = now

	s.letters[letter.ID] = letter
	return letter, nil
}

func (s *Store) GetLetter(ctx context.Context, id domain.LetterID) (domain.Letter, error) {
	if err := ctx.Err(); err != nil {
		return domain.Letter{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	letter, ok := s.letters[id]
	if !ok {
		return domain.Letter{}, storage.ErrNotFound
	}
	return letter, nil
}

func (s *Store) CreateRenderedArtifact(ctx context.Context, artifact domain.RenderedArtifact) (domain.RenderedArtifact, error) {
	if err := ctx.Err(); err != nil {
		return domain.RenderedArtifact{}, err
	}
	if !artifact.Valid() {
		return domain.RenderedArtifact{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	letter, ok := s.letters[artifact.LetterID]
	if !ok {
		return domain.RenderedArtifact{}, storage.ErrNotFound
	}
	if letter.UserID != artifact.UserID {
		return domain.RenderedArtifact{}, storage.ErrInvalidArgument
	}

	key := artifactStorageKey(artifact.LetterID, artifact.ContentHash)
	if _, ok := s.artifactByLetterHash[key]; ok {
		return domain.RenderedArtifact{}, storage.ErrConflict
	}
	if artifact.ID != "" {
		if _, ok := s.artifacts[artifact.ID]; ok {
			return domain.RenderedArtifact{}, storage.ErrConflict
		}
	} else {
		s.nextArtifactID++
		artifact.ID = domain.RenderedArtifactID(formatID("artifact", s.nextArtifactID))
	}
	artifact.CreatedAt = s.now()
	artifact = artifact.Clone()

	s.artifacts[artifact.ID] = artifact
	s.artifactByLetterHash[key] = artifact.ID
	return artifact.Clone(), nil
}

func (s *Store) GetRenderedArtifact(ctx context.Context, id domain.RenderedArtifactID) (domain.RenderedArtifact, error) {
	if err := ctx.Err(); err != nil {
		return domain.RenderedArtifact{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	artifact, ok := s.artifacts[id]
	if !ok {
		return domain.RenderedArtifact{}, storage.ErrNotFound
	}
	return artifact.Clone(), nil
}

func (s *Store) CreatePaymentIntent(ctx context.Context, intent domain.PaymentIntent) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	if !intent.Valid() {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, ok := s.users[intent.UserID]; !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	letter, ok := s.letters[intent.LetterID]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	if letter.UserID != intent.UserID {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	artifact, ok := s.artifacts[intent.ArtifactID]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	if artifact.UserID != intent.UserID || artifact.LetterID != intent.LetterID {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	if artifact.ContentHash != intent.ArtifactHash {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	userKey := paymentUserKey(intent.UserID, intent.IdempotencyKey)
	if _, ok := s.paymentByUserKey[userKey]; ok {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	providerKey := paymentProviderKey(intent.Provider, intent.ProviderIntentID)
	if _, ok := s.paymentByProviderID[providerKey]; ok {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	if intent.ProviderCheckoutSessionID != "" {
		if _, ok := s.paymentByCheckoutID[paymentProviderKey(intent.Provider, intent.ProviderCheckoutSessionID)]; ok {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
	}
	if intent.ProviderPaymentIntentID != "" {
		if _, ok := s.paymentByPaymentIntentID[paymentProviderKey(intent.Provider, intent.ProviderPaymentIntentID)]; ok {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
	}
	if intent.ID != "" {
		if _, ok := s.paymentIntents[intent.ID]; ok {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
	} else {
		s.nextPaymentID++
		intent.ID = domain.PaymentIntentID(formatID("payment", s.nextPaymentID))
	}

	now := s.now()
	intent.CreatedAt = now
	intent.UpdatedAt = now

	s.paymentIntents[intent.ID] = intent
	s.paymentByUserKey[userKey] = intent.ID
	s.paymentByProviderID[providerKey] = intent.ID
	if intent.ProviderCheckoutSessionID != "" {
		s.paymentByCheckoutID[paymentProviderKey(intent.Provider, intent.ProviderCheckoutSessionID)] = intent.ID
	}
	if intent.ProviderPaymentIntentID != "" {
		s.paymentByPaymentIntentID[paymentProviderKey(intent.Provider, intent.ProviderPaymentIntentID)] = intent.ID
	}
	return intent, nil
}

func (s *Store) GetPaymentIntent(ctx context.Context, id domain.PaymentIntentID) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	intent, ok := s.paymentIntents[id]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return intent, nil
}

func (s *Store) ListPaymentIntents(ctx context.Context, userID domain.UserID) ([]domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if userID == "" {
		return nil, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.users[userID]; !ok {
		return nil, storage.ErrNotFound
	}

	var intents []domain.PaymentIntent
	for _, intent := range s.paymentIntents {
		if intent.UserID == userID {
			intents = append(intents, intent)
		}
	}
	sort.Slice(intents, func(i, j int) bool {
		if intents[i].CreatedAt.Equal(intents[j].CreatedAt) {
			return intents[i].ID > intents[j].ID
		}
		return intents[i].CreatedAt.After(intents[j].CreatedAt)
	})
	return intents, nil
}

func (s *Store) GetPaymentIntentByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	if userID == "" || strings.TrimSpace(idempotencyKey) == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.paymentByUserKey[paymentUserKey(userID, idempotencyKey)]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return s.paymentIntents[id], nil
}

func (s *Store) GetPaymentIntentByProviderIntent(ctx context.Context, provider string, providerIntentID string) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	provider = strings.TrimSpace(provider)
	providerIntentID = strings.TrimSpace(providerIntentID)
	if provider == "" || providerIntentID == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.paymentByProviderID[paymentProviderKey(provider, providerIntentID)]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return s.paymentIntents[id], nil
}

func (s *Store) GetPaymentIntentByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	provider = strings.TrimSpace(provider)
	providerReferenceID = strings.TrimSpace(providerReferenceID)
	if provider == "" || providerReferenceID == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, lookup := range []map[string]domain.PaymentIntentID{
		s.paymentByProviderID,
		s.paymentByCheckoutID,
		s.paymentByPaymentIntentID,
	} {
		id, ok := lookup[paymentProviderKey(provider, providerReferenceID)]
		if ok {
			return s.paymentIntents[id], nil
		}
	}
	return domain.PaymentIntent{}, storage.ErrNotFound
}

func (s *Store) UpdatePaymentIntentProviderReferences(ctx context.Context, id domain.PaymentIntentID, providerCheckoutSessionID string, providerPaymentIntentID string) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	if id == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	providerCheckoutSessionID = strings.TrimSpace(providerCheckoutSessionID)
	providerPaymentIntentID = strings.TrimSpace(providerPaymentIntentID)

	s.mu.Lock()
	defer s.mu.Unlock()

	intent, ok := s.paymentIntents[id]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	if providerCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != providerCheckoutSessionID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	if providerPaymentIntentID != "" && intent.ProviderPaymentIntentID != "" && intent.ProviderPaymentIntentID != providerPaymentIntentID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}

	if providerCheckoutSessionID != "" && intent.ProviderCheckoutSessionID == "" {
		key := paymentProviderKey(intent.Provider, providerCheckoutSessionID)
		if existingID, ok := s.paymentByCheckoutID[key]; ok && existingID != intent.ID {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		intent.ProviderCheckoutSessionID = providerCheckoutSessionID
		s.paymentByCheckoutID[key] = intent.ID
	}
	if providerPaymentIntentID != "" && intent.ProviderPaymentIntentID == "" {
		key := paymentProviderKey(intent.Provider, providerPaymentIntentID)
		if existingID, ok := s.paymentByPaymentIntentID[key]; ok && existingID != intent.ID {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		intent.ProviderPaymentIntentID = providerPaymentIntentID
		s.paymentByPaymentIntentID[key] = intent.ID
	}
	intent.UpdatedAt = s.now()
	s.paymentIntents[id] = intent
	return intent, nil
}

func (s *Store) UpdatePaymentIntentStatus(ctx context.Context, id domain.PaymentIntentID, status domain.PaymentIntentStatus) (domain.PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentIntent{}, err
	}
	if id == "" || !status.Valid() {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	intent, ok := s.paymentIntents[id]
	if !ok {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	intent.Status = status
	intent.UpdatedAt = s.now()
	s.paymentIntents[id] = intent
	return intent, nil
}

func (s *Store) CreatePaymentEvent(ctx context.Context, event domain.PaymentEvent) (domain.PaymentEvent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentEvent{}, err
	}
	if !event.Valid() {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	intent, ok := s.paymentIntents[event.PaymentIntentID]
	if !ok {
		return domain.PaymentEvent{}, storage.ErrNotFound
	}
	if intent.UserID != event.UserID || intent.Provider != event.Provider || !intent.MatchesProviderReference(event.ProviderIntentID) {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}
	key := paymentProviderKey(event.Provider, event.ProviderEventID)
	if _, ok := s.payEventByProviderID[key]; ok {
		return domain.PaymentEvent{}, storage.ErrConflict
	}
	if event.ID != "" {
		if _, ok := s.paymentEvents[event.ID]; ok {
			return domain.PaymentEvent{}, storage.ErrConflict
		}
	} else {
		s.nextPayEventID++
		event.ID = domain.PaymentEventID(formatID("payevent", s.nextPayEventID))
	}
	event.CreatedAt = s.now()

	s.paymentEvents[event.ID] = event
	s.payEventByProviderID[key] = event.ID
	return event, nil
}

func (s *Store) GetPaymentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.PaymentEvent, error) {
	if err := ctx.Err(); err != nil {
		return domain.PaymentEvent{}, err
	}
	provider = strings.TrimSpace(provider)
	providerEventID = strings.TrimSpace(providerEventID)
	if provider == "" || providerEventID == "" {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	id, ok := s.payEventByProviderID[paymentProviderKey(provider, providerEventID)]
	if !ok {
		return domain.PaymentEvent{}, storage.ErrNotFound
	}
	return s.paymentEvents[id], nil
}

func (s *Store) AppendMailEvent(ctx context.Context, event domain.MailEvent) (domain.MailEvent, error) {
	if err := ctx.Err(); err != nil {
		return domain.MailEvent{}, err
	}
	if event.LetterID == "" || event.Type == "" {
		return domain.MailEvent{}, storage.ErrInvalidArgument
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	letter, ok := s.letters[event.LetterID]
	if !ok {
		return domain.MailEvent{}, storage.ErrNotFound
	}
	if event.UserID == "" {
		event.UserID = letter.UserID
	}
	if event.UserID != letter.UserID {
		return domain.MailEvent{}, storage.ErrInvalidArgument
	}

	s.nextEventID++
	event.ID = domain.MailEventID(formatID("event", s.nextEventID))
	event.CreatedAt = s.now()

	s.events[event.LetterID] = append(s.events[event.LetterID], event)
	return event, nil
}

func (s *Store) ListMailEvents(ctx context.Context, letterID domain.LetterID) ([]domain.MailEvent, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	if _, ok := s.letters[letterID]; !ok {
		return nil, storage.ErrNotFound
	}

	events := s.events[letterID]
	out := make([]domain.MailEvent, len(events))
	copy(out, events)
	return out, nil
}

func formatID(prefix string, n int) string {
	return fmt.Sprintf("%s_%06d", prefix, n)
}

func normalizeFingerprint(fingerprint string) string {
	return strings.TrimSpace(fingerprint)
}

func artifactStorageKey(letterID domain.LetterID, contentHash string) string {
	return string(letterID) + "\x00" + contentHash
}

func paymentUserKey(userID domain.UserID, idempotencyKey string) string {
	return string(userID) + "\x00" + strings.TrimSpace(idempotencyKey)
}

func paymentProviderKey(provider, providerIntentID string) string {
	return strings.TrimSpace(provider) + "\x00" + strings.TrimSpace(providerIntentID)
}
