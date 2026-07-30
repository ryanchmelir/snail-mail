package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type Store struct {
	db  *sql.DB
	now func() time.Time
}

var _ storage.Store = (*Store)(nil)

const (
	addressValidationSelectColumns         = "id, user_id, purpose, input_name, input_address_lines, normalized_name, normalized_address_lines, country, status, deliverability, correction_required, approved, provider, provider_reference_id, provider_raw_status, confidence_score, evidence_version, provider_evidence_json, evidence_hash, decision_outcome, correction_class, decision_reasons_json, created_at, updated_at, approved_at"
	addressValidationApprovalSelectColumns = "id, validation_id, user_id, purpose, decision_outcome, correction_class, approval_kind, selected_name, selected_address_lines, selected_country, selected_address_fingerprint, selected_address_source, reason_codes_json, evidence_version, evidence_hash, created_at"
	contactSelectColumns                   = "id, user_id, name, address, address_street1, address_street2, address_city, address_state, address_postal_code, address_country, address_validation_approval_id, address_validation_id, address_validation_checked_at, address_validation_fingerprint, created_at, updated_at"
	fulfillmentSubmissionSelectColumns     = "id, user_id, letter_id, rendered_artifact_id, payment_intent_id, idempotency_key, provider, provider_submission_id, status, failure_code, failure_message, attempt_count, created_at, updated_at, last_attempt_at, next_attempt_at, lease_owner, lease_expires_at, submitted_at, accepted_at, mailed_at, cancelled_at"
	fulfillmentSubmissionReturnColumns     = "f.id, f.user_id, f.letter_id, f.rendered_artifact_id, f.payment_intent_id, f.idempotency_key, f.provider, f.provider_submission_id, f.status, f.failure_code, f.failure_message, f.attempt_count, f.created_at, f.updated_at, f.last_attempt_at, f.next_attempt_at, f.lease_owner, f.lease_expires_at, f.submitted_at, f.accepted_at, f.mailed_at, f.cancelled_at"
	mailOrderSelectColumns                 = "id, user_id, letter_id, rendered_artifact_id, idempotency_key, status, currency, amount_cents, artifact_hash, page_count, receipt_email, return_name, return_address_lines, recipient_address_validation_id, return_address_validation_id, current_attempt_id, paid_attempt_id, created_at, updated_at, paid_at, cancelled_at, refunded_at"
	paymentAttemptSelectColumns            = "id, order_id, user_id, attempt_number, retry_of_attempt_id, superseded_by_attempt_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, provider_status, failure_code, failure_message, expires_at, created_at, updated_at, processing_at, paid_at, failed_at, cancelled_at, expired_at, superseded_at"
	returnAddressSelectColumns             = "id, user_id, name, address_lines, country, receipt_email, address_street1, address_street2, address_city, address_state, address_postal_code, address_validation_approval_id, address_validation_id, address_validation_fingerprint, created_at, updated_at"
)

func NewStore(db *sql.DB) *Store {
	return NewStoreWithClock(db, func() time.Time {
		return time.Now().UTC()
	})
}

func NewStoreWithClock(db *sql.DB, now func() time.Time) *Store {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &Store{db: db, now: now}
}

func (s *Store) CreateUser(ctx context.Context) (domain.User, error) {
	now := s.now()
	user := domain.User{
		ID:        domain.UserID(newID("user")),
		CreatedAt: now,
		UpdatedAt: now,
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO users (id, created_at, updated_at)
		VALUES ($1, $2, $3)
	`, user.ID, user.CreatedAt, user.UpdatedAt)
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Store) GetUser(ctx context.Context, id domain.UserID) (domain.User, error) {
	var user domain.User
	err := s.db.QueryRowContext(ctx, `
		SELECT id, created_at, updated_at
		FROM users
		WHERE id = $1
	`, id).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Store) CreateInvite(ctx context.Context, invite domain.Invite) (domain.Invite, error) {
	invite.Code = domain.NormalizeInviteCode(invite.Code)
	if invite.Code == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}

	invite.ID = domain.InviteID(newID("invite"))
	invite.CreatedAt = s.now()

	createdBy := nullableString(invite.CreatedByUserID)
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO invites (id, code, created_by_user_id, claimed_by_user_id, claimed_fingerprint, created_at, claimed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`, invite.ID, invite.Code, createdBy, nullableString(invite.ClaimedByUserID), nullableString(invite.ClaimedFingerprint), invite.CreatedAt, invite.ClaimedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.Invite{}, storage.ErrConflict
		}
		return domain.Invite{}, err
	}
	return invite, nil
}

func (s *Store) GetInviteByCode(ctx context.Context, code string) (domain.Invite, error) {
	code = domain.NormalizeInviteCode(code)
	if code == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}

	return s.getInviteByCode(ctx, code)
}

func (s *Store) ClaimInvite(ctx context.Context, code string, userID domain.UserID, fingerprint string) (domain.Invite, error) {
	code = domain.NormalizeInviteCode(code)
	fingerprint = normalizeFingerprint(fingerprint)
	if code == "" || userID == "" || fingerprint == "" {
		return domain.Invite{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return domain.Invite{}, err
	}

	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE invites
		SET claimed_by_user_id = $2,
			claimed_fingerprint = $3,
			claimed_at = $4
		WHERE code = $1
		  AND claimed_at IS NULL
	`, code, userID, fingerprint, now)
	if err != nil {
		return domain.Invite{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.Invite{}, err
	}
	if rows == 0 {
		invite, err := s.getInviteByCode(ctx, code)
		if errors.Is(err, storage.ErrNotFound) {
			return domain.Invite{}, storage.ErrNotFound
		}
		if err != nil {
			return domain.Invite{}, err
		}
		if invite.Claimed() {
			return domain.Invite{}, storage.ErrConflict
		}
		return domain.Invite{}, storage.ErrNotFound
	}

	return s.getInviteByCode(ctx, code)
}

func (s *Store) LinkSSHIdentity(ctx context.Context, identity domain.SSHIdentity) (domain.SSHIdentity, error) {
	fingerprint := normalizeFingerprint(identity.Fingerprint)
	if fingerprint == "" || identity.UserID == "" {
		return domain.SSHIdentity{}, storage.ErrInvalidArgument
	}

	now := s.now()
	identity.Fingerprint = fingerprint
	identity.CreatedAt = now
	identity.LastSeenAt = now

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO ssh_identities (fingerprint, user_id, revoked, created_at, last_seen_at)
		VALUES ($1, $2, $3, $4, $5)
	`, identity.Fingerprint, identity.UserID, identity.Revoked, identity.CreatedAt, identity.LastSeenAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.SSHIdentity{}, storage.ErrConflict
		}
		return domain.SSHIdentity{}, err
	}
	return identity, nil
}

func (s *Store) RevokeSSHIdentity(ctx context.Context, fingerprint string) error {
	fingerprint = normalizeFingerprint(fingerprint)
	if fingerprint == "" {
		return storage.ErrInvalidArgument
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE ssh_identities
		SET revoked = TRUE
		WHERE fingerprint = $1
	`, fingerprint)
	if err != nil {
		return err
	}
	return notFoundOnZeroRows(result)
}

func (s *Store) GetUserBySSHFingerprint(ctx context.Context, fingerprint string) (domain.User, error) {
	fingerprint = normalizeFingerprint(fingerprint)
	if fingerprint == "" {
		return domain.User{}, storage.ErrInvalidArgument
	}

	var user domain.User
	err := s.db.QueryRowContext(ctx, `
		SELECT u.id, u.created_at, u.updated_at
		FROM users u
		JOIN ssh_identities i ON i.user_id = u.id
		WHERE i.fingerprint = $1
		  AND i.revoked = FALSE
	`, fingerprint).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.User{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (s *Store) getInviteByCode(ctx context.Context, code string) (domain.Invite, error) {
	var (
		invite             domain.Invite
		createdBy          sql.NullString
		claimedBy          sql.NullString
		claimedFingerprint sql.NullString
		claimedAt          sql.NullTime
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT id, code, created_by_user_id, claimed_by_user_id, claimed_fingerprint, created_at, claimed_at
		FROM invites
		WHERE code = $1
	`, code).Scan(
		&invite.ID,
		&invite.Code,
		&createdBy,
		&claimedBy,
		&claimedFingerprint,
		&invite.CreatedAt,
		&claimedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Invite{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.Invite{}, err
	}

	invite.CreatedByUserID = domain.UserID(createdBy.String)
	invite.ClaimedByUserID = domain.UserID(claimedBy.String)
	invite.ClaimedFingerprint = claimedFingerprint.String
	if claimedAt.Valid {
		invite.ClaimedAt = &claimedAt.Time
	}
	return invite, nil
}

func (s *Store) SaveDraft(ctx context.Context, draft domain.Draft) (domain.Draft, error) {
	if draft.UserID == "" {
		return domain.Draft{}, storage.ErrInvalidArgument
	}

	now := s.now()
	if draft.ID == "" {
		draft.ID = domain.DraftID(newID("draft"))
		draft.CreatedAt = now
	} else {
		existing, err := s.GetDraft(ctx, draft.ID)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return domain.Draft{}, err
		}
		if err == nil {
			if existing.UserID != draft.UserID {
				return domain.Draft{}, storage.ErrConflict
			}
			draft.CreatedAt = existing.CreatedAt
		} else {
			draft.CreatedAt = now
		}
	}
	draft.UpdatedAt = now
	draft.Letter.UserID = draft.UserID

	addressLines, err := marshalAddressLines(draft.Letter.ToAddress)
	if err != nil {
		return domain.Draft{}, err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO drafts (id, user_id, letter_state, from_name, to_name, to_address_lines, body, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9)
		ON CONFLICT (id) DO UPDATE SET
			letter_state = EXCLUDED.letter_state,
			from_name = EXCLUDED.from_name,
			to_name = EXCLUDED.to_name,
			to_address_lines = EXCLUDED.to_address_lines,
			body = EXCLUDED.body,
			updated_at = EXCLUDED.updated_at
	`, draft.ID, draft.UserID, draft.Letter.State, draft.Letter.FromName, draft.Letter.ToName, addressLines, draft.Letter.Body, draft.CreatedAt, draft.UpdatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.Draft{}, storage.ErrNotFound
		}
		return domain.Draft{}, err
	}
	return draft, nil
}

func (s *Store) GetDraft(ctx context.Context, id domain.DraftID) (domain.Draft, error) {
	var (
		draft        domain.Draft
		state        string
		addressLines []byte
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, letter_state, from_name, to_name, to_address_lines, body, created_at, updated_at
		FROM drafts
		WHERE id = $1
	`, id).Scan(
		&draft.ID,
		&draft.UserID,
		&state,
		&draft.Letter.FromName,
		&draft.Letter.ToName,
		&addressLines,
		&draft.Letter.Body,
		&draft.CreatedAt,
		&draft.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Draft{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.Draft{}, err
	}

	address, err := unmarshalAddress(addressLines)
	if err != nil {
		return domain.Draft{}, err
	}
	draft.Letter.State = domain.LetterState(state)
	draft.Letter.UserID = draft.UserID
	draft.Letter.ToAddress = address
	return draft, nil
}

func (s *Store) SaveContact(ctx context.Context, contact domain.Contact) (domain.Contact, error) {
	normalizeContact(&contact)
	if !contact.Valid() {
		return domain.Contact{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, contact.UserID); err != nil {
		return domain.Contact{}, err
	}

	addressLines, err := marshalAddressLines(contact.Address)
	if err != nil {
		return domain.Contact{}, err
	}
	checkedAt := sql.NullTime{}
	if contact.AddressValidationCheckedAt != nil {
		checkedAt = sql.NullTime{Time: *contact.AddressValidationCheckedAt, Valid: true}
	}

	now := s.now()
	if contact.ID == "" {
		contact.ID = domain.ContactID(newID("contact"))
		contact.CreatedAt = now
	} else {
		existing, err := s.GetContact(ctx, contact.ID)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return domain.Contact{}, err
		}
		if err == nil {
			if existing.UserID != contact.UserID {
				return domain.Contact{}, storage.ErrConflict
			}
			contact.CreatedAt = existing.CreatedAt
		} else {
			contact.CreatedAt = now
		}
	}
	contact.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO contacts (
			id, user_id, name, address,
			address_street1, address_street2, address_city, address_state,
			address_postal_code, address_country,
			address_validation_approval_id, address_validation_id,
			address_validation_checked_at, address_validation_fingerprint,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (id) DO UPDATE SET
			name = EXCLUDED.name,
			address = EXCLUDED.address,
			address_street1 = EXCLUDED.address_street1,
			address_street2 = EXCLUDED.address_street2,
			address_city = EXCLUDED.address_city,
			address_state = EXCLUDED.address_state,
			address_postal_code = EXCLUDED.address_postal_code,
			address_country = EXCLUDED.address_country,
			address_validation_approval_id = EXCLUDED.address_validation_approval_id,
			address_validation_id = EXCLUDED.address_validation_id,
			address_validation_checked_at = EXCLUDED.address_validation_checked_at,
			address_validation_fingerprint = EXCLUDED.address_validation_fingerprint,
			updated_at = EXCLUDED.updated_at
	`, contact.ID, contact.UserID, contact.Name, addressLines,
		contact.StructuredAddress.Street1, contact.StructuredAddress.Street2, contact.StructuredAddress.City,
		contact.StructuredAddress.State, contact.StructuredAddress.PostalCode, contact.StructuredAddress.Country,
		nullableString(contact.AddressValidationApprovalID), nullableString(contact.AddressValidationID),
		checkedAt, contact.AddressValidationFingerprint, contact.CreatedAt, contact.UpdatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.Contact{}, storage.ErrConflict
		}
		return domain.Contact{}, err
	}
	return contact, nil
}

func (s *Store) GetContact(ctx context.Context, id domain.ContactID) (domain.Contact, error) {
	var (
		contact      domain.Contact
		addressJSON  []byte
		approvalID   sql.NullString
		validationID sql.NullString
		checkedAt    sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT `+contactSelectColumns+`
		FROM contacts
		WHERE id = $1
	`, id).Scan(
		&contact.ID,
		&contact.UserID,
		&contact.Name,
		&addressJSON,
		&contact.StructuredAddress.Street1,
		&contact.StructuredAddress.Street2,
		&contact.StructuredAddress.City,
		&contact.StructuredAddress.State,
		&contact.StructuredAddress.PostalCode,
		&contact.StructuredAddress.Country,
		&approvalID,
		&validationID,
		&checkedAt,
		&contact.AddressValidationFingerprint,
		&contact.CreatedAt,
		&contact.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Contact{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.Contact{}, err
	}
	contact.Address, err = unmarshalAddress(addressJSON)
	if err != nil {
		return domain.Contact{}, err
	}
	normalizeContact(&contact)
	contact.AddressValidationApprovalID = domain.AddressValidationApprovalID(approvalID.String)
	contact.AddressValidationID = domain.AddressValidationID(validationID.String)
	if checkedAt.Valid {
		contact.AddressValidationCheckedAt = &checkedAt.Time
	}
	return contact, nil
}

func (s *Store) ListContacts(ctx context.Context, userID domain.UserID) ([]domain.Contact, error) {
	if userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+contactSelectColumns+`
		FROM contacts
		WHERE user_id = $1
		ORDER BY lower(name) ASC, id ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var contacts []domain.Contact
	for rows.Next() {
		var contact domain.Contact
		var (
			addressJSON  []byte
			approvalID   sql.NullString
			validationID sql.NullString
			checkedAt    sql.NullTime
		)
		if err := rows.Scan(
			&contact.ID,
			&contact.UserID,
			&contact.Name,
			&addressJSON,
			&contact.StructuredAddress.Street1,
			&contact.StructuredAddress.Street2,
			&contact.StructuredAddress.City,
			&contact.StructuredAddress.State,
			&contact.StructuredAddress.PostalCode,
			&contact.StructuredAddress.Country,
			&approvalID,
			&validationID,
			&checkedAt,
			&contact.AddressValidationFingerprint,
			&contact.CreatedAt,
			&contact.UpdatedAt,
		); err != nil {
			return nil, err
		}
		contact.Address, err = unmarshalAddress(addressJSON)
		if err != nil {
			return nil, err
		}
		normalizeContact(&contact)
		contact.AddressValidationApprovalID = domain.AddressValidationApprovalID(approvalID.String)
		contact.AddressValidationID = domain.AddressValidationID(validationID.String)
		if checkedAt.Valid {
			contact.AddressValidationCheckedAt = &checkedAt.Time
		}
		contacts = append(contacts, contact)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return contacts, nil
}

func (s *Store) DeleteContact(ctx context.Context, id domain.ContactID) error {
	if id == "" {
		return storage.ErrInvalidArgument
	}
	result, err := s.db.ExecContext(ctx, `DELETE FROM contacts WHERE id = $1`, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return storage.ErrNotFound
	}
	return nil
}

func (s *Store) SaveReturnAddress(ctx context.Context, address domain.ReturnAddress) (domain.ReturnAddress, error) {
	normalizeReturnAddress(&address)
	if !address.Valid() {
		return domain.ReturnAddress{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, address.UserID); err != nil {
		return domain.ReturnAddress{}, err
	}

	addressLines, err := marshalAddressLines(address.Address)
	if err != nil {
		return domain.ReturnAddress{}, err
	}

	now := s.now()
	existing, err := s.GetReturnAddress(ctx, address.UserID)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return domain.ReturnAddress{}, err
	}
	if err == nil {
		if address.ID != "" && address.ID != existing.ID {
			return domain.ReturnAddress{}, storage.ErrConflict
		}
		address.ID = existing.ID
		address.CreatedAt = existing.CreatedAt
	} else {
		if address.ID == "" {
			address.ID = domain.ReturnAddressID(newID("returnaddr"))
		}
		address.CreatedAt = now
	}
	address.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO return_addresses (
			id, user_id, name, address_lines, country, receipt_email,
			address_street1, address_street2, address_city, address_state,
			address_postal_code,
			address_validation_approval_id, address_validation_id,
			address_validation_fingerprint, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		ON CONFLICT (user_id) DO UPDATE SET
			name = EXCLUDED.name,
			address_lines = EXCLUDED.address_lines,
			country = EXCLUDED.country,
			receipt_email = EXCLUDED.receipt_email,
			address_street1 = EXCLUDED.address_street1,
			address_street2 = EXCLUDED.address_street2,
			address_city = EXCLUDED.address_city,
			address_state = EXCLUDED.address_state,
			address_postal_code = EXCLUDED.address_postal_code,
			address_validation_approval_id = EXCLUDED.address_validation_approval_id,
			address_validation_id = EXCLUDED.address_validation_id,
			address_validation_fingerprint = EXCLUDED.address_validation_fingerprint,
			updated_at = EXCLUDED.updated_at
	`, address.ID, address.UserID, address.Name, addressLines, address.Country, address.ReceiptEmail,
		address.StructuredAddress.Street1, address.StructuredAddress.Street2, address.StructuredAddress.City,
		address.StructuredAddress.State, address.StructuredAddress.PostalCode,
		nullableString(address.AddressValidationApprovalID), nullableString(address.AddressValidationID),
		address.AddressValidationFingerprint, address.CreatedAt, address.UpdatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.ReturnAddress{}, storage.ErrConflict
		}
		return domain.ReturnAddress{}, err
	}
	return address, nil
}

func (s *Store) GetReturnAddress(ctx context.Context, userID domain.UserID) (domain.ReturnAddress, error) {
	if userID == "" {
		return domain.ReturnAddress{}, storage.ErrInvalidArgument
	}
	return s.getReturnAddress(ctx, "SELECT "+returnAddressSelectColumns+" FROM return_addresses WHERE user_id = $1", userID)
}

func (s *Store) CreateAddressValidation(ctx context.Context, validation domain.AddressValidation) (domain.AddressValidation, error) {
	normalizeAddressValidation(&validation)
	if !validation.Valid() {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, validation.UserID); err != nil {
		return domain.AddressValidation{}, err
	}

	inputLines, err := marshalAddressLines(validation.InputAddress)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	normalizedLines, err := marshalAddressLines(validation.NormalizedAddress)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if strings.TrimSpace(validation.ProviderEvidenceJSON) == "" {
		validation.ProviderEvidenceJSON = "{}"
	}
	decisionReasons, err := marshalStringSlice(validation.DecisionReasonCodes)
	if err != nil {
		return domain.AddressValidation{}, err
	}

	now := s.now()
	if validation.ID == "" {
		validation.ID = domain.AddressValidationID(newID("addrval"))
	}
	validation.CreatedAt = now
	validation.UpdatedAt = now
	if validation.Approved && validation.ApprovedAt == nil {
		validation.ApprovedAt = &now
	}
	if !validation.Approved {
		validation.ApprovedAt = nil
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO address_validations (
			id, user_id, purpose, input_name, input_address_lines, normalized_name,
			normalized_address_lines, country, status, deliverability,
			correction_required, approved, provider, provider_reference_id,
			provider_raw_status, confidence_score, evidence_version, provider_evidence_json,
			evidence_hash, decision_outcome, correction_class, decision_reasons_json,
			created_at, updated_at, approved_at
		)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7::jsonb, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18::jsonb, $19, $20, $21, $22::jsonb, $23, $24, $25)
	`, validation.ID, validation.UserID, validation.Purpose, validation.InputName, inputLines, validation.NormalizedName,
		normalizedLines, validation.Country, validation.Status, validation.Deliverability, validation.CorrectionRequired,
		validation.Approved, validation.Provider, validation.ProviderReferenceID, validation.ProviderRawStatus,
		validation.ConfidenceScore, validation.EvidenceVersion, validation.ProviderEvidenceJSON,
		validation.EvidenceHash, validation.DecisionOutcome, validation.CorrectionClass, decisionReasons,
		validation.CreatedAt, validation.UpdatedAt, validation.ApprovedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.AddressValidation{}, storage.ErrConflict
		}
		return domain.AddressValidation{}, err
	}
	return validation, nil
}

func (s *Store) GetAddressValidation(ctx context.Context, id domain.AddressValidationID) (domain.AddressValidation, error) {
	if id == "" {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	return s.getAddressValidation(ctx, "SELECT "+addressValidationSelectColumns+" FROM address_validations WHERE id = $1", id)
}

func (s *Store) ListAddressValidations(ctx context.Context, userID domain.UserID, purpose domain.AddressValidationPurpose, limit int) ([]domain.AddressValidation, error) {
	if userID == "" || !purpose.Valid() {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+addressValidationSelectColumns+`
		FROM address_validations
		WHERE user_id = $1 AND purpose = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`, userID, purpose, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var validations []domain.AddressValidation
	for rows.Next() {
		validation, err := scanAddressValidation(rows)
		if err != nil {
			return nil, err
		}
		validations = append(validations, validation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return validations, nil
}

func (s *Store) ListAddressValidationUsage(ctx context.Context, filter domain.AddressValidationUsageFilter) ([]domain.AddressValidationUsageBucket, error) {
	filter = domain.NormalizeAddressValidationUsageFilter(filter)
	if !filter.Valid() {
		return nil, storage.ErrInvalidArgument
	}

	where := []string{"1=1"}
	args := make([]any, 0, 4)
	addFilter := func(condition string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(condition, len(args)))
	}
	if filter.Provider != "" {
		addFilter("LOWER(provider) = $%d", filter.Provider)
	}
	if filter.Purpose != "" {
		addFilter("purpose = $%d", filter.Purpose)
	}
	if !filter.Since.IsZero() {
		addFilter("created_at >= $%d", filter.Since)
	}
	if !filter.Until.IsZero() {
		addFilter("created_at < $%d", filter.Until)
	}

	rows, err := s.db.QueryContext(ctx, fmt.Sprintf(`
		SELECT
			LOWER(provider),
			purpose,
			status,
			deliverability,
			correction_required,
			provider_raw_status,
			COUNT(*),
			COALESCE(SUM(CASE WHEN approved THEN 1 ELSE 0 END), 0),
			MIN(created_at),
			MAX(created_at)
		FROM address_validations
		WHERE %s
		GROUP BY LOWER(provider), purpose, status, deliverability, correction_required, provider_raw_status
		ORDER BY LOWER(provider), purpose, status, deliverability, correction_required, provider_raw_status
	`, strings.Join(where, " AND ")), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buckets []domain.AddressValidationUsageBucket
	for rows.Next() {
		var (
			bucket        domain.AddressValidationUsageBucket
			requestCount  int64
			approvedCount int64
		)
		if err := rows.Scan(
			&bucket.Provider,
			&bucket.Purpose,
			&bucket.Status,
			&bucket.Deliverability,
			&bucket.CorrectionRequired,
			&bucket.ProviderRawStatus,
			&requestCount,
			&approvedCount,
			&bucket.FirstCreatedAt,
			&bucket.LastCreatedAt,
		); err != nil {
			return nil, err
		}
		bucket.RequestCount = int(requestCount)
		bucket.ApprovedCount = int(approvedCount)
		buckets = append(buckets, bucket)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return buckets, nil
}

func (s *Store) ApproveAddressValidation(ctx context.Context, id domain.AddressValidationID) (domain.AddressValidation, error) {
	if id == "" {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}

	existing, err := s.GetAddressValidation(ctx, id)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if existing.Status != domain.AddressValidationDeliverable && existing.Status != domain.AddressValidationNeedsCorrection {
		return domain.AddressValidation{}, storage.ErrConflict
	}

	now := s.now()
	approvedAt := existing.ApprovedAt
	if approvedAt == nil {
		approvedAt = &now
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE address_validations
		SET approved = TRUE,
			approved_at = $2,
			updated_at = $3
		WHERE id = $1
	`, id, approvedAt, now)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.AddressValidation{}, err
	}
	return s.GetAddressValidation(ctx, id)
}

func (s *Store) CreateAddressValidationApproval(ctx context.Context, approval domain.AddressValidationApproval) (domain.AddressValidationApproval, error) {
	normalizeAddressValidationApproval(&approval)
	if !approval.Valid() {
		return domain.AddressValidationApproval{}, storage.ErrInvalidArgument
	}
	validation, err := s.GetAddressValidation(ctx, approval.ValidationID)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	if validation.UserID != approval.UserID || validation.Purpose != approval.Purpose {
		return domain.AddressValidationApproval{}, storage.ErrConflict
	}
	if !validation.Approved || (validation.Status != domain.AddressValidationDeliverable && validation.Status != domain.AddressValidationNeedsCorrection) {
		return domain.AddressValidationApproval{}, storage.ErrConflict
	}

	addressLines, err := marshalAddressLines(approval.SelectedAddress)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	reasonsJSON, err := marshalStringSlice(approval.ReasonCodes)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	now := s.now()
	if approval.ID == "" {
		approval.ID = domain.AddressValidationApprovalID(newID("addrapp"))
	}
	approval.CreatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO address_validation_approvals (
			id, validation_id, user_id, purpose, decision_outcome, correction_class,
			approval_kind, selected_name, selected_address_lines, selected_country,
			selected_address_fingerprint, selected_address_source, reason_codes_json,
			evidence_version, evidence_hash, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10, $11, $12, $13::jsonb, $14, $15, $16)
	`, approval.ID, approval.ValidationID, approval.UserID, approval.Purpose, approval.DecisionOutcome,
		approval.CorrectionClass, approval.ApprovalKind, approval.SelectedName, addressLines,
		approval.SelectedCountry, approval.SelectedAddressFingerprint, approval.SelectedAddressSource,
		reasonsJSON, approval.EvidenceVersion, approval.EvidenceHash, approval.CreatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.AddressValidationApproval{}, storage.ErrConflict
		}
		return domain.AddressValidationApproval{}, err
	}
	return approval, nil
}

func (s *Store) GetAddressValidationApproval(ctx context.Context, id domain.AddressValidationApprovalID) (domain.AddressValidationApproval, error) {
	if id == "" {
		return domain.AddressValidationApproval{}, storage.ErrInvalidArgument
	}
	return s.getAddressValidationApproval(ctx, "SELECT "+addressValidationApprovalSelectColumns+" FROM address_validation_approvals WHERE id = $1", id)
}

func (s *Store) GetAddressValidationApprovalByValidation(ctx context.Context, validationID domain.AddressValidationID) (domain.AddressValidationApproval, error) {
	if validationID == "" {
		return domain.AddressValidationApproval{}, storage.ErrInvalidArgument
	}
	return s.getAddressValidationApproval(ctx, "SELECT "+addressValidationApprovalSelectColumns+" FROM address_validation_approvals WHERE validation_id = $1", validationID)
}

func (s *Store) ListAddressValidationApprovals(ctx context.Context, userID domain.UserID, purpose domain.AddressValidationPurpose, limit int) ([]domain.AddressValidationApproval, error) {
	if userID == "" || !purpose.Valid() {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 100
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+addressValidationApprovalSelectColumns+`
		FROM address_validation_approvals
		WHERE user_id = $1 AND purpose = $2
		ORDER BY created_at DESC, id DESC
		LIMIT $3
	`, userID, purpose, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var approvals []domain.AddressValidationApproval
	for rows.Next() {
		approval, err := scanAddressValidationApproval(rows)
		if err != nil {
			return nil, err
		}
		approvals = append(approvals, approval)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return approvals, nil
}

func (s *Store) SaveLetter(ctx context.Context, letter domain.Letter) (domain.Letter, error) {
	if letter.UserID == "" || !letter.State.Valid() {
		return domain.Letter{}, storage.ErrInvalidArgument
	}

	now := s.now()
	if letter.ID == "" {
		letter.ID = domain.LetterID(newID("letter"))
		letter.CreatedAt = now
	} else {
		existing, err := s.GetLetter(ctx, letter.ID)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return domain.Letter{}, err
		}
		if err == nil {
			if existing.UserID != letter.UserID {
				return domain.Letter{}, storage.ErrConflict
			}
			letter.CreatedAt = existing.CreatedAt
		} else {
			letter.CreatedAt = now
		}
	}
	letter.UpdatedAt = now

	addressLines, err := marshalAddressLines(letter.ToAddress)
	if err != nil {
		return domain.Letter{}, err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO letters (id, user_id, state, from_name, to_name, to_address_lines, body, recipient_address_validation_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10)
		ON CONFLICT (id) DO UPDATE SET
			state = EXCLUDED.state,
			from_name = EXCLUDED.from_name,
			to_name = EXCLUDED.to_name,
			to_address_lines = EXCLUDED.to_address_lines,
			body = EXCLUDED.body,
			recipient_address_validation_id = EXCLUDED.recipient_address_validation_id,
			updated_at = EXCLUDED.updated_at
	`, letter.ID, letter.UserID, letter.State, letter.FromName, letter.ToName, addressLines, letter.Body, nullableString(letter.RecipientAddressValidationID), letter.CreatedAt, letter.UpdatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.Letter{}, storage.ErrNotFound
		}
		return domain.Letter{}, err
	}
	return letter, nil
}

func (s *Store) GetLetter(ctx context.Context, id domain.LetterID) (domain.Letter, error) {
	var (
		letter                domain.Letter
		state                 string
		addressLines          []byte
		recipientValidationID sql.NullString
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT id, user_id, state, from_name, to_name, to_address_lines, body, recipient_address_validation_id, created_at, updated_at
		FROM letters
		WHERE id = $1
	`, id).Scan(
		&letter.ID,
		&letter.UserID,
		&state,
		&letter.FromName,
		&letter.ToName,
		&addressLines,
		&letter.Body,
		&recipientValidationID,
		&letter.CreatedAt,
		&letter.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Letter{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.Letter{}, err
	}

	address, err := unmarshalAddress(addressLines)
	if err != nil {
		return domain.Letter{}, err
	}
	letter.State = domain.LetterState(state)
	letter.ToAddress = address
	letter.RecipientAddressValidationID = domain.AddressValidationID(recipientValidationID.String)
	return letter, nil
}

func (s *Store) CreateRenderedArtifact(ctx context.Context, artifact domain.RenderedArtifact) (domain.RenderedArtifact, error) {
	if !artifact.Valid() {
		return domain.RenderedArtifact{}, storage.ErrInvalidArgument
	}

	letter, err := s.GetLetter(ctx, artifact.LetterID)
	if err != nil {
		return domain.RenderedArtifact{}, err
	}
	if letter.UserID != artifact.UserID {
		return domain.RenderedArtifact{}, storage.ErrInvalidArgument
	}

	if artifact.ID == "" {
		artifact.ID = domain.RenderedArtifactID(newID("artifact"))
	}
	artifact.CreatedAt = s.now()
	previewLines, err := marshalStringSlice(artifact.PreviewLines)
	if err != nil {
		return domain.RenderedArtifact{}, err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO rendered_artifacts (id, letter_id, user_id, format, content_hash, page_count, written_page_count, byte_count, content, preview_lines, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11)
	`, artifact.ID, artifact.LetterID, artifact.UserID, artifact.Format, artifact.ContentHash, artifact.PageCount, artifact.CustomerPageCount(), artifact.ByteCount, artifact.Content, previewLines, artifact.CreatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.RenderedArtifact{}, storage.ErrConflict
		}
		return domain.RenderedArtifact{}, err
	}
	return artifact.Clone(), nil
}

func (s *Store) GetRenderedArtifact(ctx context.Context, id domain.RenderedArtifactID) (domain.RenderedArtifact, error) {
	var (
		artifact    domain.RenderedArtifact
		previewJSON []byte
	)

	err := s.db.QueryRowContext(ctx, `
		SELECT id, letter_id, user_id, format, content_hash, page_count, written_page_count, byte_count, content, preview_lines, created_at
		FROM rendered_artifacts
		WHERE id = $1
	`, id).Scan(
		&artifact.ID,
		&artifact.LetterID,
		&artifact.UserID,
		&artifact.Format,
		&artifact.ContentHash,
		&artifact.PageCount,
		&artifact.WrittenPageCount,
		&artifact.ByteCount,
		&artifact.Content,
		&previewJSON,
		&artifact.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.RenderedArtifact{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.RenderedArtifact{}, err
	}

	artifact.PreviewLines, err = unmarshalStringSlice(previewJSON)
	if err != nil {
		return domain.RenderedArtifact{}, err
	}
	return artifact.Clone(), nil
}

func (s *Store) CreatePaymentIntent(ctx context.Context, intent domain.PaymentIntent) (domain.PaymentIntent, error) {
	if !intent.Valid() {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	if _, err := s.GetUser(ctx, intent.UserID); err != nil {
		return domain.PaymentIntent{}, err
	}
	letter, err := s.GetLetter(ctx, intent.LetterID)
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if letter.UserID != intent.UserID {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	artifact, err := s.GetRenderedArtifact(ctx, intent.ArtifactID)
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if artifact.UserID != intent.UserID || artifact.LetterID != intent.LetterID || artifact.ContentHash != intent.ArtifactHash {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	if intent.ID == "" {
		intent.ID = domain.PaymentIntentID(newID("payment"))
	}
	now := s.now()
	intent.CreatedAt = now
	intent.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO payment_intents (id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
	`, intent.ID, intent.UserID, intent.LetterID, intent.ArtifactID, intent.IdempotencyKey, intent.Provider, intent.ProviderIntentID, intent.ProviderCheckoutSessionID, intent.ProviderPaymentIntentID, intent.CheckoutURL, intent.Status, intent.Currency, intent.AmountCents, intent.ArtifactHash, intent.PageCount, intent.CreatedAt, intent.UpdatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		return domain.PaymentIntent{}, err
	}
	return intent, nil
}

func (s *Store) GetPaymentIntent(ctx context.Context, id domain.PaymentIntentID) (domain.PaymentIntent, error) {
	return s.getPaymentIntent(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		WHERE id = $1
	`, id)
}

func (s *Store) ListPaymentIntents(ctx context.Context, userID domain.UserID) ([]domain.PaymentIntent, error) {
	if userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var intents []domain.PaymentIntent
	for rows.Next() {
		var intent domain.PaymentIntent
		if err := rows.Scan(
			&intent.ID,
			&intent.UserID,
			&intent.LetterID,
			&intent.ArtifactID,
			&intent.IdempotencyKey,
			&intent.Provider,
			&intent.ProviderIntentID,
			&intent.ProviderCheckoutSessionID,
			&intent.ProviderPaymentIntentID,
			&intent.CheckoutURL,
			&intent.Status,
			&intent.Currency,
			&intent.AmountCents,
			&intent.ArtifactHash,
			&intent.PageCount,
			&intent.CreatedAt,
			&intent.UpdatedAt,
		); err != nil {
			return nil, err
		}
		intents = append(intents, intent)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return intents, nil
}

func (s *Store) ListPaymentIntentsForBackfill(ctx context.Context) ([]domain.PaymentIntent, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		ORDER BY user_id ASC, letter_id ASC, rendered_artifact_id ASC, created_at ASC, id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var intents []domain.PaymentIntent
	for rows.Next() {
		var intent domain.PaymentIntent
		if err := rows.Scan(
			&intent.ID,
			&intent.UserID,
			&intent.LetterID,
			&intent.ArtifactID,
			&intent.IdempotencyKey,
			&intent.Provider,
			&intent.ProviderIntentID,
			&intent.ProviderCheckoutSessionID,
			&intent.ProviderPaymentIntentID,
			&intent.CheckoutURL,
			&intent.Status,
			&intent.Currency,
			&intent.AmountCents,
			&intent.ArtifactHash,
			&intent.PageCount,
			&intent.CreatedAt,
			&intent.UpdatedAt,
		); err != nil {
			return nil, err
		}
		intents = append(intents, intent)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return intents, nil
}

func (s *Store) GetPaymentIntentByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentIntent, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if userID == "" || idempotencyKey == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	return s.getPaymentIntent(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		WHERE user_id = $1
		  AND idempotency_key = $2
	`, userID, idempotencyKey)
}

func (s *Store) GetPaymentIntentByProviderIntent(ctx context.Context, provider string, providerIntentID string) (domain.PaymentIntent, error) {
	provider = strings.TrimSpace(provider)
	providerIntentID = strings.TrimSpace(providerIntentID)
	if provider == "" || providerIntentID == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	return s.getPaymentIntent(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		WHERE provider = $1
		  AND provider_intent_id = $2
	`, provider, providerIntentID)
}

func (s *Store) GetPaymentIntentByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentIntent, error) {
	provider = strings.TrimSpace(provider)
	providerReferenceID = strings.TrimSpace(providerReferenceID)
	if provider == "" || providerReferenceID == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	return s.getPaymentIntent(ctx, `
		SELECT id, user_id, letter_id, rendered_artifact_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, artifact_hash, page_count, created_at, updated_at
		FROM payment_intents
		WHERE provider = $1
		  AND (
			provider_intent_id = $2
			OR provider_checkout_session_id = $2
			OR provider_payment_intent_id = $2
		  )
	`, provider, providerReferenceID)
}

func (s *Store) UpdatePaymentIntentProviderReferences(ctx context.Context, id domain.PaymentIntentID, providerCheckoutSessionID string, providerPaymentIntentID string) (domain.PaymentIntent, error) {
	if id == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	providerCheckoutSessionID = strings.TrimSpace(providerCheckoutSessionID)
	providerPaymentIntentID = strings.TrimSpace(providerPaymentIntentID)

	intent, err := s.GetPaymentIntent(ctx, id)
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if providerCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != providerCheckoutSessionID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	if providerPaymentIntentID != "" && intent.ProviderPaymentIntentID != "" && intent.ProviderPaymentIntentID != providerPaymentIntentID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE payment_intents
		SET provider_checkout_session_id = CASE WHEN $2 <> '' AND provider_checkout_session_id = '' THEN $2 ELSE provider_checkout_session_id END,
			provider_payment_intent_id = CASE WHEN $3 <> '' AND provider_payment_intent_id = '' THEN $3 ELSE provider_payment_intent_id END,
			updated_at = $4
		WHERE id = $1
		  AND ($2 = '' OR provider_checkout_session_id = '' OR provider_checkout_session_id = $2)
		  AND ($3 = '' OR provider_payment_intent_id = '' OR provider_payment_intent_id = $3)
	`, id, providerCheckoutSessionID, providerPaymentIntentID, s.now())
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		return domain.PaymentIntent{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetPaymentIntent(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.PaymentIntent{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.PaymentIntent{}, getErr
		}
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	return s.GetPaymentIntent(ctx, id)
}

func (s *Store) UpdatePaymentIntentCheckout(ctx context.Context, id domain.PaymentIntentID, providerIntentID string, providerCheckoutSessionID string, providerPaymentIntentID string, checkoutURL string, status domain.PaymentIntentStatus, currency string, amountCents int) (domain.PaymentIntent, error) {
	if id == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	providerIntentID = strings.TrimSpace(providerIntentID)
	providerCheckoutSessionID = strings.TrimSpace(providerCheckoutSessionID)
	providerPaymentIntentID = strings.TrimSpace(providerPaymentIntentID)
	checkoutURL = strings.TrimSpace(checkoutURL)
	currency = strings.TrimSpace(currency)
	if providerIntentID == "" || checkoutURL == "" || !status.Valid() || currency == "" || amountCents < 0 {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	intent, err := s.GetPaymentIntent(ctx, id)
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if intent.CheckoutURL != "" && intent.ProviderIntentID != providerIntentID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	if providerCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != "" && intent.ProviderCheckoutSessionID != providerCheckoutSessionID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	if providerPaymentIntentID != "" && intent.ProviderPaymentIntentID != "" && intent.ProviderPaymentIntentID != providerPaymentIntentID {
		return domain.PaymentIntent{}, storage.ErrConflict
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE payment_intents
		SET provider_intent_id = $2,
			provider_checkout_session_id = CASE WHEN $3 <> '' AND provider_checkout_session_id = '' THEN $3 ELSE provider_checkout_session_id END,
			provider_payment_intent_id = CASE WHEN $4 <> '' AND provider_payment_intent_id = '' THEN $4 ELSE provider_payment_intent_id END,
			checkout_url = $5,
			status = $6,
			currency = $7,
			amount_cents = $8,
			updated_at = $9
		WHERE id = $1
		  AND (checkout_url = '' OR provider_intent_id = $2)
		  AND ($3 = '' OR provider_checkout_session_id = '' OR provider_checkout_session_id = $3)
		  AND ($4 = '' OR provider_payment_intent_id = '' OR provider_payment_intent_id = $4)
	`, id, providerIntentID, providerCheckoutSessionID, providerPaymentIntentID, checkoutURL, status, currency, amountCents, s.now())
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		return domain.PaymentIntent{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetPaymentIntent(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.PaymentIntent{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.PaymentIntent{}, getErr
		}
		return domain.PaymentIntent{}, storage.ErrConflict
	}
	return s.GetPaymentIntent(ctx, id)
}

func (s *Store) UpdatePaymentIntentStatus(ctx context.Context, id domain.PaymentIntentID, status domain.PaymentIntentStatus) (domain.PaymentIntent, error) {
	if id == "" || !status.Valid() {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE payment_intents
		SET status = $2,
			updated_at = $3
		WHERE id = $1
	`, id, status, s.now())
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.PaymentIntent{}, err
	}
	return s.GetPaymentIntent(ctx, id)
}

func (s *Store) getPaymentIntent(ctx context.Context, query string, args ...any) (domain.PaymentIntent, error) {
	var intent domain.PaymentIntent
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&intent.ID,
		&intent.UserID,
		&intent.LetterID,
		&intent.ArtifactID,
		&intent.IdempotencyKey,
		&intent.Provider,
		&intent.ProviderIntentID,
		&intent.ProviderCheckoutSessionID,
		&intent.ProviderPaymentIntentID,
		&intent.CheckoutURL,
		&intent.Status,
		&intent.Currency,
		&intent.AmountCents,
		&intent.ArtifactHash,
		&intent.PageCount,
		&intent.CreatedAt,
		&intent.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	return intent, nil
}

func (s *Store) CreatePaymentEvent(ctx context.Context, event domain.PaymentEvent) (domain.PaymentEvent, error) {
	if !event.Valid() {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}

	intent, err := s.GetPaymentIntent(ctx, event.PaymentIntentID)
	if err != nil {
		return domain.PaymentEvent{}, err
	}
	if intent.UserID != event.UserID || intent.Provider != event.Provider || !intent.MatchesProviderReference(event.ProviderIntentID) {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}

	if event.ID == "" {
		event.ID = domain.PaymentEventID(newID("payevent"))
	}
	event.CreatedAt = s.now()

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO payment_events (id, payment_intent_id, user_id, provider, provider_event_id, provider_intent_id, event_type, status, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
	`, event.ID, event.PaymentIntentID, event.UserID, event.Provider, event.ProviderEventID, event.ProviderIntentID, event.EventType, event.Status, event.CreatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentEvent{}, storage.ErrConflict
		}
		return domain.PaymentEvent{}, err
	}
	return event, nil
}

func (s *Store) GetPaymentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.PaymentEvent, error) {
	provider = strings.TrimSpace(provider)
	providerEventID = strings.TrimSpace(providerEventID)
	if provider == "" || providerEventID == "" {
		return domain.PaymentEvent{}, storage.ErrInvalidArgument
	}

	var event domain.PaymentEvent
	err := s.db.QueryRowContext(ctx, `
		SELECT id, payment_intent_id, user_id, provider, provider_event_id, provider_intent_id, event_type, status, created_at
		FROM payment_events
		WHERE provider = $1
		  AND provider_event_id = $2
	`, provider, providerEventID).Scan(
		&event.ID,
		&event.PaymentIntentID,
		&event.UserID,
		&event.Provider,
		&event.ProviderEventID,
		&event.ProviderIntentID,
		&event.EventType,
		&event.Status,
		&event.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentEvent{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.PaymentEvent{}, err
	}
	return event, nil
}

func (s *Store) CreateMailOrder(ctx context.Context, order domain.MailOrder) (domain.MailOrder, error) {
	normalizeMailOrder(&order)
	if !order.Valid() {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, order.UserID); err != nil {
		return domain.MailOrder{}, err
	}
	letter, err := s.GetLetter(ctx, order.LetterID)
	if err != nil {
		return domain.MailOrder{}, err
	}
	if letter.UserID != order.UserID {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	artifact, err := s.GetRenderedArtifact(ctx, order.ArtifactID)
	if err != nil {
		return domain.MailOrder{}, err
	}
	if artifact.UserID != order.UserID || artifact.LetterID != order.LetterID || artifact.ContentHash != order.ArtifactHash {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}

	if order.ID == "" {
		order.ID = domain.MailOrderID(newID("order"))
	}
	now := s.now()
	order.CreatedAt = now
	order.UpdatedAt = now
	stampMailOrderStatus(&order, now)
	addressJSON, err := marshalAddressLines(order.ReturnAddress)
	if err != nil {
		return domain.MailOrder{}, err
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO mail_orders (id, user_id, letter_id, rendered_artifact_id, idempotency_key, status, currency, amount_cents, artifact_hash, page_count, receipt_email, return_name, return_address_lines, recipient_address_validation_id, return_address_validation_id, current_attempt_id, paid_attempt_id, created_at, updated_at, paid_at, cancelled_at, refunded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
	`, order.ID, order.UserID, order.LetterID, order.ArtifactID, order.IdempotencyKey, order.Status, order.Currency, order.AmountCents, order.ArtifactHash, order.PageCount, order.ReceiptEmail, order.ReturnName, addressJSON, nullableString(order.RecipientAddressValidationID), nullableString(order.ReturnAddressValidationID), nullableString(order.CurrentAttemptID), nullableString(order.PaidAttemptID), order.CreatedAt, order.UpdatedAt, nullableTime(order.PaidAt), nullableTime(order.CancelledAt), nullableTime(order.RefundedAt))
	if err != nil {
		if isConstraintError(err) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return domain.MailOrder{}, err
	}
	return order, nil
}

func (s *Store) GetMailOrder(ctx context.Context, id domain.MailOrderID) (domain.MailOrder, error) {
	if id == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	return s.getMailOrder(ctx, `
		SELECT `+mailOrderSelectColumns+`
		FROM mail_orders
		WHERE id = $1
	`, id)
}

func (s *Store) GetMailOrderByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.MailOrder, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if userID == "" || idempotencyKey == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	return s.getMailOrder(ctx, `
		SELECT `+mailOrderSelectColumns+`
		FROM mail_orders
		WHERE user_id = $1
		  AND idempotency_key = $2
	`, userID, idempotencyKey)
}

func (s *Store) GetMailOrderByArtifact(ctx context.Context, userID domain.UserID, letterID domain.LetterID, artifactID domain.RenderedArtifactID) (domain.MailOrder, error) {
	if userID == "" || letterID == "" || artifactID == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	return s.getMailOrder(ctx, `
		SELECT `+mailOrderSelectColumns+`
		FROM mail_orders
		WHERE user_id = $1
		  AND letter_id = $2
		  AND rendered_artifact_id = $3
	`, userID, letterID, artifactID)
}

func (s *Store) ListMailOrders(ctx context.Context, userID domain.UserID) ([]domain.MailOrder, error) {
	if userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, userID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+mailOrderSelectColumns+`
		FROM mail_orders
		WHERE user_id = $1
		ORDER BY created_at DESC, id DESC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orders []domain.MailOrder
	for rows.Next() {
		order, err := scanMailOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orders, nil
}

func (s *Store) UpdateMailOrderReturnAddressSnapshot(ctx context.Context, id domain.MailOrderID, name string, address domain.Address, validationID domain.AddressValidationID) (domain.MailOrder, error) {
	name = strings.TrimSpace(name)
	validationID = domain.AddressValidationID(strings.TrimSpace(string(validationID)))
	if id == "" || name == "" || address.Empty() || validationID == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	order, err := s.GetMailOrder(ctx, id)
	if err != nil {
		return domain.MailOrder{}, err
	}
	validation, err := s.GetAddressValidation(ctx, validationID)
	if err != nil {
		return domain.MailOrder{}, err
	}
	if validation.UserID != order.UserID || validation.Purpose != domain.AddressValidationPurposeReturn {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	addressJSON, err := marshalAddressLines(address)
	if err != nil {
		return domain.MailOrder{}, err
	}

	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE mail_orders
		SET return_name = $2,
			return_address_lines = $3,
			return_address_validation_id = $4,
			updated_at = $5
		WHERE id = $1
	`, id, name, addressJSON, validationID, now)
	if err != nil {
		if isConstraintError(err) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return domain.MailOrder{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.MailOrder{}, err
	}
	return s.GetMailOrder(ctx, id)
}

func (s *Store) UpdateMailOrderPaymentState(ctx context.Context, id domain.MailOrderID, status domain.MailOrderStatus, currentAttemptID domain.PaymentAttemptID, paidAttemptID domain.PaymentAttemptID) (domain.MailOrder, error) {
	if id == "" || !status.Valid() {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	order, err := s.GetMailOrder(ctx, id)
	if err != nil {
		return domain.MailOrder{}, err
	}
	if currentAttemptID != "" {
		attempt, err := s.GetPaymentAttempt(ctx, currentAttemptID)
		if err != nil {
			return domain.MailOrder{}, err
		}
		if attempt.OrderID != id || attempt.UserID != order.UserID {
			return domain.MailOrder{}, storage.ErrInvalidArgument
		}
	}
	if paidAttemptID != "" {
		attempt, err := s.GetPaymentAttempt(ctx, paidAttemptID)
		if err != nil {
			return domain.MailOrder{}, err
		}
		if attempt.OrderID != id || attempt.UserID != order.UserID || attempt.Status != domain.PaymentAttemptPaid {
			return domain.MailOrder{}, storage.ErrInvalidArgument
		}
		if order.PaidAttemptID != "" && order.PaidAttemptID != paidAttemptID {
			return domain.MailOrder{}, storage.ErrConflict
		}
	}
	if status == domain.MailOrderPaid && order.PaidAttemptID == "" && paidAttemptID == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}

	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE mail_orders
		SET status = $2,
			current_attempt_id = CASE WHEN $3::text IS NOT NULL THEN $3 ELSE current_attempt_id END,
			paid_attempt_id = CASE WHEN $4::text IS NOT NULL THEN $4 ELSE paid_attempt_id END,
			updated_at = $5,
			paid_at = CASE WHEN $2 = $6 THEN COALESCE(paid_at, $5) ELSE paid_at END,
			cancelled_at = CASE WHEN $2 = $7 THEN COALESCE(cancelled_at, $5) ELSE cancelled_at END,
			refunded_at = CASE WHEN $2 = $8 THEN COALESCE(refunded_at, $5) ELSE refunded_at END
		WHERE id = $1
	`, id, status, nullableString(currentAttemptID), nullableString(paidAttemptID), now, domain.MailOrderPaid, domain.MailOrderCancelled, domain.MailOrderRefunded)
	if err != nil {
		if isConstraintError(err) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return domain.MailOrder{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.MailOrder{}, err
	}
	return s.GetMailOrder(ctx, id)
}

func (s *Store) UpdateMailOrderReturnAddressValidation(ctx context.Context, id domain.MailOrderID, validationID domain.AddressValidationID) (domain.MailOrder, error) {
	validationID = domain.AddressValidationID(strings.TrimSpace(string(validationID)))
	if id == "" || validationID == "" {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	order, err := s.GetMailOrder(ctx, id)
	if err != nil {
		return domain.MailOrder{}, err
	}
	validation, err := s.GetAddressValidation(ctx, validationID)
	if err != nil {
		return domain.MailOrder{}, err
	}
	if validation.UserID != order.UserID || validation.Purpose != domain.AddressValidationPurposeReturn {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}

	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE mail_orders
		SET return_address_validation_id = $2,
			updated_at = $3
		WHERE id = $1
	`, id, validationID, now)
	if err != nil {
		if isConstraintError(err) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return domain.MailOrder{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.MailOrder{}, err
	}
	return s.GetMailOrder(ctx, id)
}

func (s *Store) CreatePaymentAttempt(ctx context.Context, attempt domain.PaymentAttempt) (domain.PaymentAttempt, error) {
	normalizePaymentAttempt(&attempt)
	if !attempt.Valid() {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	order, err := s.GetMailOrder(ctx, attempt.OrderID)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if order.UserID != attempt.UserID || order.Currency != attempt.Currency || order.AmountCents != attempt.AmountCents {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	if attempt.RetryOfAttemptID != "" {
		retryOf, err := s.GetPaymentAttempt(ctx, attempt.RetryOfAttemptID)
		if err != nil {
			return domain.PaymentAttempt{}, err
		}
		if retryOf.OrderID != attempt.OrderID {
			return domain.PaymentAttempt{}, storage.ErrInvalidArgument
		}
	}
	if attempt.SupersededByAttemptID != "" {
		supersededBy, err := s.GetPaymentAttempt(ctx, attempt.SupersededByAttemptID)
		if err != nil {
			return domain.PaymentAttempt{}, err
		}
		if supersededBy.OrderID != attempt.OrderID {
			return domain.PaymentAttempt{}, storage.ErrInvalidArgument
		}
	}

	if attempt.ID == "" {
		attempt.ID = domain.PaymentAttemptID(newID("attempt"))
	}
	now := s.now()
	attempt.CreatedAt = now
	attempt.UpdatedAt = now
	stampPaymentAttemptStatus(&attempt, now)

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO payment_attempts (id, order_id, user_id, attempt_number, retry_of_attempt_id, superseded_by_attempt_id, idempotency_key, provider, provider_intent_id, provider_checkout_session_id, provider_payment_intent_id, checkout_url, status, currency, amount_cents, provider_status, failure_code, failure_message, expires_at, created_at, updated_at, processing_at, paid_at, failed_at, cancelled_at, expired_at, superseded_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27)
	`, attempt.ID, attempt.OrderID, attempt.UserID, attempt.AttemptNumber, nullableString(attempt.RetryOfAttemptID), nullableString(attempt.SupersededByAttemptID), attempt.IdempotencyKey, attempt.Provider, attempt.ProviderIntentID, attempt.ProviderCheckoutSessionID, attempt.ProviderPaymentIntentID, attempt.CheckoutURL, attempt.Status, attempt.Currency, attempt.AmountCents, attempt.ProviderStatus, attempt.FailureCode, attempt.FailureMessage, nullableTime(attempt.ExpiresAt), attempt.CreatedAt, attempt.UpdatedAt, nullableTime(attempt.ProcessingAt), nullableTime(attempt.PaidAt), nullableTime(attempt.FailedAt), nullableTime(attempt.CancelledAt), nullableTime(attempt.ExpiredAt), nullableTime(attempt.SupersededAt))
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentAttempt{}, storage.ErrConflict
		}
		return domain.PaymentAttempt{}, err
	}
	return attempt, nil
}

func (s *Store) GetPaymentAttempt(ctx context.Context, id domain.PaymentAttemptID) (domain.PaymentAttempt, error) {
	if id == "" {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	return s.getPaymentAttempt(ctx, `
		SELECT `+paymentAttemptSelectColumns+`
		FROM payment_attempts
		WHERE id = $1
	`, id)
}

func (s *Store) GetPaymentAttemptByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.PaymentAttempt, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if userID == "" || idempotencyKey == "" {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	return s.getPaymentAttempt(ctx, `
		SELECT `+paymentAttemptSelectColumns+`
		FROM payment_attempts
		WHERE user_id = $1
		  AND idempotency_key = $2
	`, userID, idempotencyKey)
}

func (s *Store) GetPaymentAttemptByProviderReference(ctx context.Context, provider string, providerReferenceID string) (domain.PaymentAttempt, error) {
	provider = strings.TrimSpace(provider)
	providerReferenceID = strings.TrimSpace(providerReferenceID)
	if provider == "" || providerReferenceID == "" {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	return s.getPaymentAttempt(ctx, `
		SELECT `+paymentAttemptSelectColumns+`
		FROM payment_attempts
		WHERE provider = $1
		  AND (
			provider_intent_id = $2
			OR provider_checkout_session_id = $2
			OR provider_payment_intent_id = $2
		  )
	`, provider, providerReferenceID)
}

func (s *Store) ListPaymentAttemptsByOrder(ctx context.Context, orderID domain.MailOrderID) ([]domain.PaymentAttempt, error) {
	if orderID == "" {
		return nil, storage.ErrInvalidArgument
	}
	if _, err := s.GetMailOrder(ctx, orderID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+paymentAttemptSelectColumns+`
		FROM payment_attempts
		WHERE order_id = $1
		ORDER BY attempt_number ASC, id ASC
	`, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var attempts []domain.PaymentAttempt
	for rows.Next() {
		attempt, err := scanPaymentAttempt(rows)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, attempt)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return attempts, nil
}

func (s *Store) UpdatePaymentAttemptProviderReferences(ctx context.Context, id domain.PaymentAttemptID, providerIntentID string, providerCheckoutSessionID string, providerPaymentIntentID string, checkoutURL string, expiresAt time.Time) (domain.PaymentAttempt, error) {
	providerIntentID = strings.TrimSpace(providerIntentID)
	providerCheckoutSessionID = strings.TrimSpace(providerCheckoutSessionID)
	providerPaymentIntentID = strings.TrimSpace(providerPaymentIntentID)
	checkoutURL = strings.TrimSpace(checkoutURL)
	if id == "" || (providerIntentID == "" && providerCheckoutSessionID == "" && providerPaymentIntentID == "" && checkoutURL == "" && expiresAt.IsZero()) {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	attempt, err := s.GetPaymentAttempt(ctx, id)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if providerCheckoutSessionID != "" && attempt.ProviderCheckoutSessionID != "" && attempt.ProviderCheckoutSessionID != providerCheckoutSessionID {
		return domain.PaymentAttempt{}, storage.ErrConflict
	}
	if providerPaymentIntentID != "" && attempt.ProviderPaymentIntentID != "" && attempt.ProviderPaymentIntentID != providerPaymentIntentID {
		return domain.PaymentAttempt{}, storage.ErrConflict
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE payment_attempts
		SET provider_intent_id = CASE WHEN $2 <> '' THEN $2 ELSE provider_intent_id END,
			provider_checkout_session_id = CASE WHEN $3 <> '' AND provider_checkout_session_id = '' THEN $3 ELSE provider_checkout_session_id END,
			provider_payment_intent_id = CASE WHEN $4 <> '' AND provider_payment_intent_id = '' THEN $4 ELSE provider_payment_intent_id END,
			checkout_url = CASE WHEN $5 <> '' THEN $5 ELSE checkout_url END,
			expires_at = CASE WHEN $6::timestamptz IS NOT NULL THEN $6 ELSE expires_at END,
			updated_at = $7
		WHERE id = $1
		  AND ($3 = '' OR provider_checkout_session_id = '' OR provider_checkout_session_id = $3)
		  AND ($4 = '' OR provider_payment_intent_id = '' OR provider_payment_intent_id = $4)
	`, id, providerIntentID, providerCheckoutSessionID, providerPaymentIntentID, checkoutURL, nullableTime(expiresAt), s.now())
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentAttempt{}, storage.ErrConflict
		}
		return domain.PaymentAttempt{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetPaymentAttempt(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.PaymentAttempt{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.PaymentAttempt{}, getErr
		}
		return domain.PaymentAttempt{}, storage.ErrConflict
	}
	return s.GetPaymentAttempt(ctx, id)
}

func (s *Store) UpdatePaymentAttemptStatus(ctx context.Context, id domain.PaymentAttemptID, status domain.PaymentAttemptStatus, supersededByAttemptID domain.PaymentAttemptID, failureCode string, failureMessage string) (domain.PaymentAttempt, error) {
	failureCode = strings.TrimSpace(failureCode)
	failureMessage = strings.TrimSpace(failureMessage)
	if id == "" || !status.Valid() {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	if status == domain.PaymentAttemptSuperseded && supersededByAttemptID == "" {
		return domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}
	attempt, err := s.GetPaymentAttempt(ctx, id)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if supersededByAttemptID != "" {
		if supersededByAttemptID == id {
			return domain.PaymentAttempt{}, storage.ErrInvalidArgument
		}
		supersededBy, err := s.GetPaymentAttempt(ctx, supersededByAttemptID)
		if err != nil {
			return domain.PaymentAttempt{}, err
		}
		if supersededBy.OrderID != attempt.OrderID {
			return domain.PaymentAttempt{}, storage.ErrInvalidArgument
		}
	}

	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE payment_attempts
		SET status = $2,
			superseded_by_attempt_id = CASE WHEN $3::text IS NOT NULL THEN $3 ELSE superseded_by_attempt_id END,
			failure_code = $4,
			failure_message = $5,
			updated_at = $6,
			processing_at = CASE WHEN $2 = $7 THEN COALESCE(processing_at, $6) ELSE processing_at END,
			paid_at = CASE WHEN $2 = $8 THEN COALESCE(paid_at, $6) ELSE paid_at END,
			failed_at = CASE WHEN $2 = $9 THEN COALESCE(failed_at, $6) ELSE failed_at END,
			cancelled_at = CASE WHEN $2 = $10 THEN COALESCE(cancelled_at, $6) ELSE cancelled_at END,
			expired_at = CASE WHEN $2 = $11 THEN COALESCE(expired_at, $6) ELSE expired_at END,
			superseded_at = CASE WHEN $2 = $12 THEN COALESCE(superseded_at, $6) ELSE superseded_at END
		WHERE id = $1
	`, id, status, nullableString(supersededByAttemptID), failureCode, failureMessage, now, domain.PaymentAttemptProcessing, domain.PaymentAttemptPaid, domain.PaymentAttemptFailed, domain.PaymentAttemptCanceled, domain.PaymentAttemptExpired, domain.PaymentAttemptSuperseded)
	if err != nil {
		if isConstraintError(err) {
			return domain.PaymentAttempt{}, storage.ErrConflict
		}
		return domain.PaymentAttempt{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.PaymentAttempt{}, err
	}
	return s.GetPaymentAttempt(ctx, id)
}

func (s *Store) CreateFulfillmentSubmission(ctx context.Context, submission domain.FulfillmentSubmission) (domain.FulfillmentSubmission, error) {
	submission.IdempotencyKey = strings.TrimSpace(submission.IdempotencyKey)
	submission.Provider = strings.TrimSpace(submission.Provider)
	submission.ProviderSubmissionID = strings.TrimSpace(submission.ProviderSubmissionID)
	submission.FailureCode = strings.TrimSpace(submission.FailureCode)
	submission.FailureMessage = strings.TrimSpace(submission.FailureMessage)
	if !submission.Valid() {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	if _, err := s.GetUser(ctx, submission.UserID); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	letter, err := s.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if letter.UserID != submission.UserID {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	artifact, err := s.GetRenderedArtifact(ctx, submission.ArtifactID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if artifact.UserID != submission.UserID || artifact.LetterID != submission.LetterID {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	intent, err := s.GetPaymentIntent(ctx, submission.PaymentIntentID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if intent.UserID != submission.UserID || intent.LetterID != submission.LetterID || intent.ArtifactID != submission.ArtifactID {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	if submission.ID == "" {
		submission.ID = domain.FulfillmentSubmissionID(newID("fulfill"))
	}
	now := s.now()
	submission.CreatedAt = now
	submission.UpdatedAt = now
	stampFulfillmentStatus(&submission, now)

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO fulfillment_submissions (id, user_id, letter_id, rendered_artifact_id, payment_intent_id, idempotency_key, provider, provider_submission_id, status, failure_code, failure_message, attempt_count, created_at, updated_at, last_attempt_at, next_attempt_at, lease_owner, lease_expires_at, submitted_at, accepted_at, mailed_at, cancelled_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22)
	`, submission.ID, submission.UserID, submission.LetterID, submission.ArtifactID, submission.PaymentIntentID, submission.IdempotencyKey, submission.Provider, submission.ProviderSubmissionID, submission.Status, submission.FailureCode, submission.FailureMessage, submission.AttemptCount, submission.CreatedAt, submission.UpdatedAt, submission.LastAttemptAt, submission.NextAttemptAt, submission.LeaseOwner, submission.LeaseExpiresAt, submission.SubmittedAt, submission.AcceptedAt, submission.MailedAt, submission.CancelledAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.FulfillmentSubmission{}, storage.ErrConflict
		}
		return domain.FulfillmentSubmission{}, err
	}
	return submission, nil
}

func (s *Store) GetFulfillmentSubmission(ctx context.Context, id domain.FulfillmentSubmissionID) (domain.FulfillmentSubmission, error) {
	if id == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	return s.getFulfillmentSubmission(ctx, `
		SELECT `+fulfillmentSubmissionSelectColumns+`
		FROM fulfillment_submissions
		WHERE id = $1
	`, id)
}

func (s *Store) GetFulfillmentSubmissionByIdempotencyKey(ctx context.Context, userID domain.UserID, idempotencyKey string) (domain.FulfillmentSubmission, error) {
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if userID == "" || idempotencyKey == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	return s.getFulfillmentSubmission(ctx, `
		SELECT `+fulfillmentSubmissionSelectColumns+`
		FROM fulfillment_submissions
		WHERE user_id = $1
		  AND idempotency_key = $2
	`, userID, idempotencyKey)
}

func (s *Store) GetFulfillmentSubmissionByProviderID(ctx context.Context, provider string, providerSubmissionID string) (domain.FulfillmentSubmission, error) {
	provider = strings.TrimSpace(provider)
	providerSubmissionID = strings.TrimSpace(providerSubmissionID)
	if provider == "" || providerSubmissionID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	return s.getFulfillmentSubmission(ctx, `
		SELECT `+fulfillmentSubmissionSelectColumns+`
		FROM fulfillment_submissions
		WHERE provider = $1
		  AND provider_submission_id = $2
	`, provider, providerSubmissionID)
}

func (s *Store) GetFulfillmentSubmissionByLetter(ctx context.Context, letterID domain.LetterID) (domain.FulfillmentSubmission, error) {
	if letterID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetLetter(ctx, letterID); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	return s.getFulfillmentSubmission(ctx, `
		SELECT `+fulfillmentSubmissionSelectColumns+`
		FROM fulfillment_submissions
		WHERE letter_id = $1
		ORDER BY
			CASE WHEN status IN ('pending', 'submission_unknown', 'submitted', 'accepted') THEN 0 ELSE 1 END,
			updated_at DESC,
			id DESC
		LIMIT 1
	`, letterID)
}

func (s *Store) ListFulfillmentSubmissionsByStatus(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, limit int) ([]domain.FulfillmentSubmission, error) {
	if len(statuses) == 0 {
		return nil, storage.ErrInvalidArgument
	}
	if limit <= 0 {
		limit = 100
	}
	placeholders := make([]string, 0, len(statuses))
	args := make([]any, 0, len(statuses)+1)
	for i, status := range statuses {
		if !status.Valid() {
			return nil, storage.ErrInvalidArgument
		}
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, status)
	}
	args = append(args, limit)

	rows, err := s.db.QueryContext(ctx, `
		SELECT `+fulfillmentSubmissionSelectColumns+`
		FROM fulfillment_submissions
		WHERE status IN (`+strings.Join(placeholders, ", ")+`)
		ORDER BY created_at ASC, id ASC
		LIMIT $`+fmt.Sprint(len(args))+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var submissions []domain.FulfillmentSubmission
	for rows.Next() {
		submission, err := scanFulfillmentSubmission(rows)
		if err != nil {
			return nil, err
		}
		submissions = append(submissions, submission)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return submissions, nil
}

func (s *Store) ClaimFulfillmentSubmissions(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, owner string, leaseDuration time.Duration, limit int) ([]domain.FulfillmentSubmission, error) {
	return s.claimFulfillmentSubmissions(ctx, statuses, "", owner, leaseDuration, limit)
}

func (s *Store) ClaimFulfillmentSubmissionsByProvider(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, provider string, owner string, leaseDuration time.Duration, limit int) ([]domain.FulfillmentSubmission, error) {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return nil, storage.ErrInvalidArgument
	}
	return s.claimFulfillmentSubmissions(ctx, statuses, provider, owner, leaseDuration, limit)
}

func (s *Store) claimFulfillmentSubmissions(ctx context.Context, statuses []domain.FulfillmentSubmissionStatus, provider string, owner string, leaseDuration time.Duration, limit int) ([]domain.FulfillmentSubmission, error) {
	owner = strings.TrimSpace(owner)
	if len(statuses) == 0 || owner == "" || leaseDuration <= 0 {
		return nil, storage.ErrInvalidArgument
	}
	if limit <= 0 {
		limit = 100
	}
	placeholders := make([]string, 0, len(statuses))
	args := make([]any, 0, len(statuses)+4)
	for i, status := range statuses {
		if !status.Valid() {
			return nil, storage.ErrInvalidArgument
		}
		placeholders = append(placeholders, fmt.Sprintf("$%d", i+1))
		args = append(args, status)
	}
	providerClause := ""
	if provider != "" {
		providerIndex := len(args) + 1
		args = append(args, provider)
		providerClause = " AND provider = $" + fmt.Sprint(providerIndex)
	}
	now := s.now()
	ownerIndex := len(args) + 1
	expiresIndex := len(args) + 2
	nowIndex := len(args) + 3
	limitIndex := len(args) + 4
	args = append(args, owner, now.Add(leaseDuration), now, limit)

	rows, err := s.db.QueryContext(ctx, `
		WITH claimed AS (
			SELECT id
			FROM fulfillment_submissions
			WHERE status IN (`+strings.Join(placeholders, ", ")+`)
			  `+providerClause+`
			  AND (next_attempt_at IS NULL OR next_attempt_at <= $`+fmt.Sprint(nowIndex)+`)
			  AND (lease_expires_at IS NULL OR lease_expires_at <= $`+fmt.Sprint(nowIndex)+`)
			ORDER BY created_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $`+fmt.Sprint(limitIndex)+`
		)
		UPDATE fulfillment_submissions f
		SET lease_owner = $`+fmt.Sprint(ownerIndex)+`,
			lease_expires_at = $`+fmt.Sprint(expiresIndex)+`,
			updated_at = $`+fmt.Sprint(nowIndex)+`
		FROM claimed
		WHERE f.id = claimed.id
		RETURNING `+fulfillmentSubmissionReturnColumns+`
	`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var submissions []domain.FulfillmentSubmission
	for rows.Next() {
		submission, err := scanFulfillmentSubmission(rows)
		if err != nil {
			return nil, err
		}
		submissions = append(submissions, submission)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return submissions, nil
}

func (s *Store) MarkFulfillmentSubmissionAttempted(ctx context.Context, id domain.FulfillmentSubmissionID, owner string) (domain.FulfillmentSubmission, error) {
	owner = strings.TrimSpace(owner)
	if id == "" || owner == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE fulfillment_submissions
		SET attempt_count = attempt_count + 1,
			last_attempt_at = $3,
			updated_at = $3
		WHERE id = $1
		  AND lease_owner = $2
		  AND lease_expires_at > $3
		  AND status = $4
	`, id, owner, now, domain.FulfillmentStatusPending)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetFulfillmentSubmission(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.FulfillmentSubmission{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.FulfillmentSubmission{}, getErr
		}
		return domain.FulfillmentSubmission{}, storage.ErrConflict
	}
	return s.GetFulfillmentSubmission(ctx, id)
}

func (s *Store) ScheduleFulfillmentSubmissionRetry(ctx context.Context, id domain.FulfillmentSubmissionID, owner string, nextAttemptAt time.Time, failureCode string, failureMessage string) (domain.FulfillmentSubmission, error) {
	owner = strings.TrimSpace(owner)
	failureCode = strings.TrimSpace(failureCode)
	failureMessage = strings.TrimSpace(failureMessage)
	if id == "" || owner == "" || nextAttemptAt.IsZero() {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE fulfillment_submissions
		SET next_attempt_at = $4,
			lease_owner = '',
			lease_expires_at = NULL,
			failure_code = $5,
			failure_message = $6,
			updated_at = $3
		WHERE id = $1
		  AND status = $7
		  AND lease_owner = $2
		  AND lease_expires_at > $3
	`, id, owner, now, nextAttemptAt, failureCode, failureMessage, domain.FulfillmentStatusPending)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetFulfillmentSubmission(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.FulfillmentSubmission{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.FulfillmentSubmission{}, getErr
		}
		return domain.FulfillmentSubmission{}, storage.ErrConflict
	}
	return s.GetFulfillmentSubmission(ctx, id)
}

func (s *Store) UpdateFulfillmentSubmissionStatus(ctx context.Context, id domain.FulfillmentSubmissionID, status domain.FulfillmentSubmissionStatus, providerSubmissionID string, failureCode string, failureMessage string) (domain.FulfillmentSubmission, error) {
	providerSubmissionID = strings.TrimSpace(providerSubmissionID)
	failureCode = strings.TrimSpace(failureCode)
	failureMessage = strings.TrimSpace(failureMessage)
	if id == "" || !status.Valid() {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	submission, err := s.GetFulfillmentSubmission(ctx, id)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if providerSubmissionID != "" && submission.ProviderSubmissionID != "" && submission.ProviderSubmissionID != providerSubmissionID {
		return domain.FulfillmentSubmission{}, storage.ErrConflict
	}
	now := s.now()
	stamp := submission
	stamp.Status = status
	stampFulfillmentStatus(&stamp, now)

	result, err := s.db.ExecContext(ctx, `
		UPDATE fulfillment_submissions
		SET provider_submission_id = CASE WHEN $2 <> '' AND provider_submission_id = '' THEN $2 ELSE provider_submission_id END,
			status = $3,
			failure_code = $4,
			failure_message = $5,
			updated_at = $6,
			next_attempt_at = NULL,
			lease_owner = '',
			lease_expires_at = NULL,
			submitted_at = COALESCE(submitted_at, $7),
			accepted_at = COALESCE(accepted_at, $8),
			mailed_at = COALESCE(mailed_at, $9),
			cancelled_at = COALESCE(cancelled_at, $10)
		WHERE id = $1
		  AND ($2 = '' OR provider_submission_id = '' OR provider_submission_id = $2)
	`, id, providerSubmissionID, status, failureCode, failureMessage, now, stamp.SubmittedAt, stamp.AcceptedAt, stamp.MailedAt, stamp.CancelledAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.FulfillmentSubmission{}, storage.ErrConflict
		}
		return domain.FulfillmentSubmission{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetFulfillmentSubmission(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.FulfillmentSubmission{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.FulfillmentSubmission{}, getErr
		}
		return domain.FulfillmentSubmission{}, storage.ErrConflict
	}
	return s.GetFulfillmentSubmission(ctx, id)
}

func (s *Store) CreateFulfillmentEvent(ctx context.Context, event domain.FulfillmentEvent) (domain.FulfillmentEvent, error) {
	event.Provider = strings.TrimSpace(event.Provider)
	event.ProviderEventID = strings.TrimSpace(event.ProviderEventID)
	event.ProviderSubmissionID = strings.TrimSpace(event.ProviderSubmissionID)
	event.EventType = strings.TrimSpace(event.EventType)
	event.Message = strings.TrimSpace(event.Message)
	if !event.Valid() {
		return domain.FulfillmentEvent{}, storage.ErrInvalidArgument
	}

	submission, err := s.GetFulfillmentSubmission(ctx, event.SubmissionID)
	if err != nil {
		return domain.FulfillmentEvent{}, err
	}
	if submission.UserID != event.UserID || submission.LetterID != event.LetterID || submission.Provider != event.Provider || submission.ProviderSubmissionID != event.ProviderSubmissionID {
		return domain.FulfillmentEvent{}, storage.ErrInvalidArgument
	}

	if event.ID == "" {
		event.ID = domain.FulfillmentEventID(newID("fullevent"))
	}
	event.CreatedAt = s.now()

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO fulfillment_events (id, submission_id, letter_id, user_id, provider, provider_event_id, provider_submission_id, event_type, from_status, to_status, message, raw_payload_redacted, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
	`, event.ID, event.SubmissionID, event.LetterID, event.UserID, event.Provider, event.ProviderEventID, event.ProviderSubmissionID, event.EventType, event.FromStatus, event.ToStatus, event.Message, event.RawPayloadRedacted, event.CreatedAt)
	if err != nil {
		if isConstraintError(err) {
			return domain.FulfillmentEvent{}, storage.ErrConflict
		}
		return domain.FulfillmentEvent{}, err
	}
	return event, nil
}

func (s *Store) GetFulfillmentEventByProviderEventID(ctx context.Context, provider string, providerEventID string) (domain.FulfillmentEvent, error) {
	provider = strings.TrimSpace(provider)
	providerEventID = strings.TrimSpace(providerEventID)
	if provider == "" || providerEventID == "" {
		return domain.FulfillmentEvent{}, storage.ErrInvalidArgument
	}

	var event domain.FulfillmentEvent
	err := s.db.QueryRowContext(ctx, `
		SELECT id, submission_id, letter_id, user_id, provider, provider_event_id, provider_submission_id, event_type, from_status, to_status, message, raw_payload_redacted, created_at
		FROM fulfillment_events
		WHERE provider = $1
		  AND provider_event_id = $2
	`, provider, providerEventID).Scan(
		&event.ID,
		&event.SubmissionID,
		&event.LetterID,
		&event.UserID,
		&event.Provider,
		&event.ProviderEventID,
		&event.ProviderSubmissionID,
		&event.EventType,
		&event.FromStatus,
		&event.ToStatus,
		&event.Message,
		&event.RawPayloadRedacted,
		&event.CreatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FulfillmentEvent{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.FulfillmentEvent{}, err
	}
	return event, nil
}

func (s *Store) CreateCheckoutLink(ctx context.Context, link domain.CheckoutLink) (domain.CheckoutLink, error) {
	link.Provider = strings.TrimSpace(link.Provider)
	link.ProviderCheckoutSessionID = strings.TrimSpace(link.ProviderCheckoutSessionID)
	link.TokenHash = strings.TrimSpace(link.TokenHash)
	link.TokenNonce = strings.TrimSpace(link.TokenNonce)
	if !link.Valid() {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}

	intent, err := s.GetPaymentIntent(ctx, link.PaymentIntentID)
	if err != nil {
		return domain.CheckoutLink{}, err
	}
	if intent.UserID != link.UserID || intent.Provider != link.Provider {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	if _, err := s.GetUser(ctx, link.UserID); err != nil {
		return domain.CheckoutLink{}, err
	}

	if link.ID == "" {
		link.ID = domain.CheckoutLinkID(newID("checkout"))
	}
	now := s.now()
	link.CreatedAt = now
	link.UpdatedAt = now

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO checkout_links (id, user_id, payment_intent_id, provider, provider_checkout_session_id, token_hash, token_nonce, status, expires_at, created_at, updated_at, first_visited_at, last_visited_at, visit_count)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
	`, link.ID, link.UserID, link.PaymentIntentID, link.Provider, link.ProviderCheckoutSessionID, link.TokenHash, link.TokenNonce, link.Status, link.ExpiresAt, link.CreatedAt, link.UpdatedAt, nullableTime(link.FirstVisitedAt), nullableTime(link.LastVisitedAt), link.VisitCount)
	if err != nil {
		if isConstraintError(err) {
			return domain.CheckoutLink{}, storage.ErrConflict
		}
		return domain.CheckoutLink{}, err
	}
	return link, nil
}

func (s *Store) GetCheckoutLink(ctx context.Context, id domain.CheckoutLinkID) (domain.CheckoutLink, error) {
	if id == "" {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	return s.getCheckoutLink(ctx, `
		SELECT id, user_id, payment_intent_id, provider, provider_checkout_session_id, token_hash, token_nonce, status, expires_at, created_at, updated_at, first_visited_at, last_visited_at, visit_count
		FROM checkout_links
		WHERE id = $1
	`, id)
}

func (s *Store) GetCheckoutLinkByTokenHash(ctx context.Context, tokenHash string) (domain.CheckoutLink, error) {
	tokenHash = strings.TrimSpace(tokenHash)
	if tokenHash == "" {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	return s.getCheckoutLink(ctx, `
		SELECT id, user_id, payment_intent_id, provider, provider_checkout_session_id, token_hash, token_nonce, status, expires_at, created_at, updated_at, first_visited_at, last_visited_at, visit_count
		FROM checkout_links
		WHERE token_hash = $1
	`, tokenHash)
}

func (s *Store) GetCheckoutLinkByPaymentIntent(ctx context.Context, paymentIntentID domain.PaymentIntentID) (domain.CheckoutLink, error) {
	if paymentIntentID == "" {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	return s.getCheckoutLink(ctx, `
		SELECT id, user_id, payment_intent_id, provider, provider_checkout_session_id, token_hash, token_nonce, status, expires_at, created_at, updated_at, first_visited_at, last_visited_at, visit_count
		FROM checkout_links
		WHERE payment_intent_id = $1
	`, paymentIntentID)
}

func (s *Store) MarkCheckoutLinkVisited(ctx context.Context, id domain.CheckoutLinkID) (domain.CheckoutLink, error) {
	if id == "" {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	now := s.now()
	result, err := s.db.ExecContext(ctx, `
		UPDATE checkout_links
		SET first_visited_at = COALESCE(first_visited_at, $2),
			last_visited_at = $2,
			visit_count = visit_count + 1,
			updated_at = $2
		WHERE id = $1
	`, id, now)
	if err != nil {
		return domain.CheckoutLink{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.CheckoutLink{}, err
	}
	return s.GetCheckoutLink(ctx, id)
}

func (s *Store) UpdateCheckoutLinkProviderSession(ctx context.Context, id domain.CheckoutLinkID, providerCheckoutSessionID string, expiresAt time.Time) (domain.CheckoutLink, error) {
	providerCheckoutSessionID = strings.TrimSpace(providerCheckoutSessionID)
	if id == "" || providerCheckoutSessionID == "" {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE checkout_links
			SET provider_checkout_session_id = CASE WHEN provider_checkout_session_id = '' OR provider_checkout_session_id LIKE 'pending_checkout_%' THEN $2 ELSE provider_checkout_session_id END,
				expires_at = CASE WHEN $3::timestamptz IS NOT NULL THEN $3 ELSE expires_at END,
				updated_at = $4
			WHERE id = $1
			  AND (provider_checkout_session_id = '' OR provider_checkout_session_id LIKE 'pending_checkout_%' OR provider_checkout_session_id = $2)
		`, id, providerCheckoutSessionID, nullableTime(expiresAt), s.now())
	if err != nil {
		if isConstraintError(err) {
			return domain.CheckoutLink{}, storage.ErrConflict
		}
		return domain.CheckoutLink{}, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return domain.CheckoutLink{}, err
	}
	if rows == 0 {
		if _, getErr := s.GetCheckoutLink(ctx, id); errors.Is(getErr, storage.ErrNotFound) {
			return domain.CheckoutLink{}, storage.ErrNotFound
		} else if getErr != nil {
			return domain.CheckoutLink{}, getErr
		}
		return domain.CheckoutLink{}, storage.ErrConflict
	}
	return s.GetCheckoutLink(ctx, id)
}

func (s *Store) UpdateCheckoutLinkStatus(ctx context.Context, id domain.CheckoutLinkID, status domain.CheckoutLinkStatus) (domain.CheckoutLink, error) {
	if id == "" || !status.Valid() {
		return domain.CheckoutLink{}, storage.ErrInvalidArgument
	}
	result, err := s.db.ExecContext(ctx, `
		UPDATE checkout_links
		SET status = $2,
			updated_at = $3
		WHERE id = $1
	`, id, status, s.now())
	if err != nil {
		return domain.CheckoutLink{}, err
	}
	if err := notFoundOnZeroRows(result); err != nil {
		return domain.CheckoutLink{}, err
	}
	return s.GetCheckoutLink(ctx, id)
}

func (s *Store) getCheckoutLink(ctx context.Context, query string, args ...any) (domain.CheckoutLink, error) {
	var (
		link         domain.CheckoutLink
		firstVisited sql.NullTime
		lastVisited  sql.NullTime
	)
	err := s.db.QueryRowContext(ctx, query, args...).Scan(
		&link.ID,
		&link.UserID,
		&link.PaymentIntentID,
		&link.Provider,
		&link.ProviderCheckoutSessionID,
		&link.TokenHash,
		&link.TokenNonce,
		&link.Status,
		&link.ExpiresAt,
		&link.CreatedAt,
		&link.UpdatedAt,
		&firstVisited,
		&lastVisited,
		&link.VisitCount,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.CheckoutLink{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.CheckoutLink{}, err
	}
	if firstVisited.Valid {
		link.FirstVisitedAt = firstVisited.Time
	}
	if lastVisited.Valid {
		link.LastVisitedAt = lastVisited.Time
	}
	return link, nil
}

func (s *Store) AppendMailEvent(ctx context.Context, event domain.MailEvent) (domain.MailEvent, error) {
	if event.LetterID == "" || event.Type == "" {
		return domain.MailEvent{}, storage.ErrInvalidArgument
	}

	letter, err := s.GetLetter(ctx, event.LetterID)
	if err != nil {
		return domain.MailEvent{}, err
	}
	if event.UserID == "" {
		event.UserID = letter.UserID
	}
	if event.UserID != letter.UserID {
		return domain.MailEvent{}, storage.ErrInvalidArgument
	}

	event.ID = domain.MailEventID(newID("event"))
	event.CreatedAt = s.now()

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO mail_events (id, letter_id, user_id, type, from_state, to_state, message, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`, event.ID, event.LetterID, event.UserID, event.Type, event.FromState, event.ToState, event.Message, event.CreatedAt)
	if err != nil {
		return domain.MailEvent{}, err
	}
	return event, nil
}

func (s *Store) ListMailEvents(ctx context.Context, letterID domain.LetterID) ([]domain.MailEvent, error) {
	if _, err := s.GetLetter(ctx, letterID); err != nil {
		return nil, err
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT id, letter_id, user_id, type, from_state, to_state, message, created_at
		FROM mail_events
		WHERE letter_id = $1
		ORDER BY created_at ASC
	`, letterID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []domain.MailEvent
	for rows.Next() {
		var event domain.MailEvent
		err := rows.Scan(
			&event.ID,
			&event.LetterID,
			&event.UserID,
			&event.Type,
			&event.FromState,
			&event.ToState,
			&event.Message,
			&event.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func marshalAddressLines(address domain.Address) (string, error) {
	return marshalStringSlice(address.Lines())
}

func unmarshalAddress(raw []byte) (domain.Address, error) {
	var lines []string
	if err := json.Unmarshal(raw, &lines); err != nil {
		return domain.Address{}, err
	}
	return domain.NewAddressLines(lines), nil
}

func marshalStringSlice(lines []string) (string, error) {
	if lines == nil {
		lines = []string{}
	}
	b, err := json.Marshal(lines)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func unmarshalStringSlice(raw []byte) ([]string, error) {
	var lines []string
	if err := json.Unmarshal(raw, &lines); err != nil {
		return nil, err
	}
	if lines == nil {
		return []string{}, nil
	}
	return lines, nil
}

func normalizeMailOrder(order *domain.MailOrder) {
	order.IdempotencyKey = strings.TrimSpace(order.IdempotencyKey)
	order.Currency = strings.TrimSpace(order.Currency)
	order.ArtifactHash = strings.TrimSpace(order.ArtifactHash)
	order.ReceiptEmail = strings.TrimSpace(order.ReceiptEmail)
	order.ReturnName = strings.TrimSpace(order.ReturnName)
	order.RecipientAddressValidationID = domain.AddressValidationID(strings.TrimSpace(string(order.RecipientAddressValidationID)))
	order.ReturnAddressValidationID = domain.AddressValidationID(strings.TrimSpace(string(order.ReturnAddressValidationID)))
}

func normalizePaymentAttempt(attempt *domain.PaymentAttempt) {
	attempt.IdempotencyKey = strings.TrimSpace(attempt.IdempotencyKey)
	attempt.Provider = strings.TrimSpace(attempt.Provider)
	attempt.ProviderIntentID = strings.TrimSpace(attempt.ProviderIntentID)
	attempt.ProviderCheckoutSessionID = strings.TrimSpace(attempt.ProviderCheckoutSessionID)
	attempt.ProviderPaymentIntentID = strings.TrimSpace(attempt.ProviderPaymentIntentID)
	attempt.CheckoutURL = strings.TrimSpace(attempt.CheckoutURL)
	attempt.Currency = strings.TrimSpace(attempt.Currency)
	attempt.ProviderStatus = strings.TrimSpace(attempt.ProviderStatus)
	attempt.FailureCode = strings.TrimSpace(attempt.FailureCode)
	attempt.FailureMessage = strings.TrimSpace(attempt.FailureMessage)
}

func normalizeAddressValidation(validation *domain.AddressValidation) {
	validation.InputName = strings.TrimSpace(validation.InputName)
	validation.NormalizedName = strings.TrimSpace(validation.NormalizedName)
	validation.Country = strings.ToUpper(strings.TrimSpace(validation.Country))
	validation.Deliverability = strings.TrimSpace(validation.Deliverability)
	validation.Provider = strings.TrimSpace(validation.Provider)
	validation.ProviderReferenceID = strings.TrimSpace(validation.ProviderReferenceID)
	validation.ProviderRawStatus = strings.TrimSpace(validation.ProviderRawStatus)
	validation.EvidenceVersion = strings.TrimSpace(validation.EvidenceVersion)
	validation.ProviderEvidenceJSON = strings.TrimSpace(validation.ProviderEvidenceJSON)
	validation.EvidenceHash = strings.TrimSpace(validation.EvidenceHash)
	validation.DecisionOutcome = domain.AddressValidationDecisionOutcome(strings.TrimSpace(string(validation.DecisionOutcome)))
	validation.CorrectionClass = domain.AddressValidationCorrectionClass(strings.TrimSpace(string(validation.CorrectionClass)))
	validation.DecisionReasonCodes = normalizeStringSlice(validation.DecisionReasonCodes)
	if validation.Country == "" {
		validation.Country = "US"
	}
}

func normalizeAddressValidationApproval(approval *domain.AddressValidationApproval) {
	approval.ID = domain.AddressValidationApprovalID(strings.TrimSpace(string(approval.ID)))
	approval.ValidationID = domain.AddressValidationID(strings.TrimSpace(string(approval.ValidationID)))
	approval.DecisionOutcome = domain.AddressValidationDecisionOutcome(strings.TrimSpace(string(approval.DecisionOutcome)))
	approval.CorrectionClass = domain.AddressValidationCorrectionClass(strings.TrimSpace(string(approval.CorrectionClass)))
	approval.ApprovalKind = domain.AddressValidationApprovalKind(strings.TrimSpace(string(approval.ApprovalKind)))
	approval.SelectedName = strings.TrimSpace(approval.SelectedName)
	approval.SelectedCountry = strings.ToUpper(strings.TrimSpace(approval.SelectedCountry))
	if approval.SelectedCountry == "" {
		approval.SelectedCountry = "US"
	}
	approval.SelectedAddressFingerprint = strings.TrimSpace(approval.SelectedAddressFingerprint)
	approval.SelectedAddressSource = domain.AddressValidationSelectedAddressSource(strings.TrimSpace(string(approval.SelectedAddressSource)))
	approval.ReasonCodes = normalizeStringSlice(approval.ReasonCodes)
	approval.EvidenceVersion = strings.TrimSpace(approval.EvidenceVersion)
	approval.EvidenceHash = strings.TrimSpace(approval.EvidenceHash)
}

func normalizeContact(contact *domain.Contact) {
	contact.Name = strings.TrimSpace(contact.Name)
	contact.StructuredAddress = contact.StructuredAddress.Normalize()
	if contact.StructuredAddress.ValidUS() {
		rendered := contact.StructuredAddress.MailingAddress()
		if contact.Address.Empty() || contact.Address.String() == rendered.String() {
			contact.Address = rendered
		} else {
			contact.StructuredAddress = domain.StructuredAddress{}
		}
	}
	contact.AddressValidationApprovalID = domain.AddressValidationApprovalID(strings.TrimSpace(string(contact.AddressValidationApprovalID)))
	contact.AddressValidationID = domain.AddressValidationID(strings.TrimSpace(string(contact.AddressValidationID)))
	contact.AddressValidationFingerprint = strings.TrimSpace(contact.AddressValidationFingerprint)
	if contact.AddressValidationCheckedAt != nil {
		checkedAt := contact.AddressValidationCheckedAt.UTC()
		contact.AddressValidationCheckedAt = &checkedAt
	}
}

func normalizeReturnAddress(address *domain.ReturnAddress) {
	address.Name = strings.TrimSpace(address.Name)
	address.Country = strings.ToUpper(strings.TrimSpace(address.Country))
	address.ReceiptEmail = strings.TrimSpace(address.ReceiptEmail)
	address.StructuredAddress = address.StructuredAddress.Normalize()
	if address.Country == "" {
		address.Country = "US"
	}
	if address.StructuredAddress.ValidUS() {
		rendered := address.StructuredAddress.MailingAddress()
		if address.Address.Empty() || address.Address.String() == rendered.String() {
			address.Address = rendered
			address.Country = address.StructuredAddress.Country
		} else {
			address.StructuredAddress = domain.StructuredAddress{}
		}
	}
	address.AddressValidationApprovalID = domain.AddressValidationApprovalID(strings.TrimSpace(string(address.AddressValidationApprovalID)))
	address.AddressValidationID = domain.AddressValidationID(strings.TrimSpace(string(address.AddressValidationID)))
	address.AddressValidationFingerprint = strings.TrimSpace(address.AddressValidationFingerprint)
}

func normalizeStringSlice(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			normalized = append(normalized, value)
		}
	}
	return normalized
}

type rowScanner interface {
	Scan(dest ...any) error
}

func (s *Store) getReturnAddress(ctx context.Context, query string, args ...any) (domain.ReturnAddress, error) {
	address, err := scanReturnAddress(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ReturnAddress{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.ReturnAddress{}, err
	}
	return address, nil
}

func scanReturnAddress(scanner rowScanner) (domain.ReturnAddress, error) {
	var (
		address      domain.ReturnAddress
		addressLines []byte
		approvalID   sql.NullString
		validationID sql.NullString
	)
	err := scanner.Scan(
		&address.ID,
		&address.UserID,
		&address.Name,
		&addressLines,
		&address.Country,
		&address.ReceiptEmail,
		&address.StructuredAddress.Street1,
		&address.StructuredAddress.Street2,
		&address.StructuredAddress.City,
		&address.StructuredAddress.State,
		&address.StructuredAddress.PostalCode,
		&approvalID,
		&validationID,
		&address.AddressValidationFingerprint,
		&address.CreatedAt,
		&address.UpdatedAt,
	)
	if err != nil {
		return domain.ReturnAddress{}, err
	}
	postalAddress, err := unmarshalAddress(addressLines)
	if err != nil {
		return domain.ReturnAddress{}, err
	}
	address.Address = postalAddress
	normalizeReturnAddress(&address)
	address.AddressValidationApprovalID = domain.AddressValidationApprovalID(approvalID.String)
	address.AddressValidationID = domain.AddressValidationID(validationID.String)
	return address, nil
}

func (s *Store) getAddressValidation(ctx context.Context, query string, args ...any) (domain.AddressValidation, error) {
	validation, err := scanAddressValidation(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AddressValidation{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.AddressValidation{}, err
	}
	return validation, nil
}

func scanAddressValidation(scanner rowScanner) (domain.AddressValidation, error) {
	var (
		validation      domain.AddressValidation
		inputLines      []byte
		normalizedLines []byte
		evidenceJSON    []byte
		reasonsJSON     []byte
		approvedAt      sql.NullTime
	)
	err := scanner.Scan(
		&validation.ID,
		&validation.UserID,
		&validation.Purpose,
		&validation.InputName,
		&inputLines,
		&validation.NormalizedName,
		&normalizedLines,
		&validation.Country,
		&validation.Status,
		&validation.Deliverability,
		&validation.CorrectionRequired,
		&validation.Approved,
		&validation.Provider,
		&validation.ProviderReferenceID,
		&validation.ProviderRawStatus,
		&validation.ConfidenceScore,
		&validation.EvidenceVersion,
		&evidenceJSON,
		&validation.EvidenceHash,
		&validation.DecisionOutcome,
		&validation.CorrectionClass,
		&reasonsJSON,
		&validation.CreatedAt,
		&validation.UpdatedAt,
		&approvedAt,
	)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	inputAddress, err := unmarshalAddress(inputLines)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	normalizedAddress, err := unmarshalAddress(normalizedLines)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	validation.InputAddress = inputAddress
	validation.NormalizedAddress = normalizedAddress
	validation.ProviderEvidenceJSON = string(evidenceJSON)
	reasons, err := unmarshalStringSlice(reasonsJSON)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	validation.DecisionReasonCodes = reasons
	if approvedAt.Valid {
		validation.ApprovedAt = &approvedAt.Time
	}
	return validation, nil
}

func (s *Store) getAddressValidationApproval(ctx context.Context, query string, args ...any) (domain.AddressValidationApproval, error) {
	approval, err := scanAddressValidationApproval(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.AddressValidationApproval{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	return approval, nil
}

func scanAddressValidationApproval(scanner rowScanner) (domain.AddressValidationApproval, error) {
	var (
		approval     domain.AddressValidationApproval
		addressLines []byte
		reasonsJSON  []byte
	)
	err := scanner.Scan(
		&approval.ID,
		&approval.ValidationID,
		&approval.UserID,
		&approval.Purpose,
		&approval.DecisionOutcome,
		&approval.CorrectionClass,
		&approval.ApprovalKind,
		&approval.SelectedName,
		&addressLines,
		&approval.SelectedCountry,
		&approval.SelectedAddressFingerprint,
		&approval.SelectedAddressSource,
		&reasonsJSON,
		&approval.EvidenceVersion,
		&approval.EvidenceHash,
		&approval.CreatedAt,
	)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	selectedAddress, err := unmarshalAddress(addressLines)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	reasons, err := unmarshalStringSlice(reasonsJSON)
	if err != nil {
		return domain.AddressValidationApproval{}, err
	}
	approval.SelectedAddress = selectedAddress
	approval.ReasonCodes = reasons
	return approval, nil
}

func (s *Store) getMailOrder(ctx context.Context, query string, args ...any) (domain.MailOrder, error) {
	order, err := scanMailOrder(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.MailOrder{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.MailOrder{}, err
	}
	return order, nil
}

func scanMailOrder(scanner rowScanner) (domain.MailOrder, error) {
	var (
		order                 domain.MailOrder
		addressJSON           []byte
		recipientValidationID sql.NullString
		returnValidationID    sql.NullString
		current               sql.NullString
		paidAttempt           sql.NullString
		paidAt                sql.NullTime
		cancelledAt           sql.NullTime
		refundedAt            sql.NullTime
	)
	err := scanner.Scan(
		&order.ID,
		&order.UserID,
		&order.LetterID,
		&order.ArtifactID,
		&order.IdempotencyKey,
		&order.Status,
		&order.Currency,
		&order.AmountCents,
		&order.ArtifactHash,
		&order.PageCount,
		&order.ReceiptEmail,
		&order.ReturnName,
		&addressJSON,
		&recipientValidationID,
		&returnValidationID,
		&current,
		&paidAttempt,
		&order.CreatedAt,
		&order.UpdatedAt,
		&paidAt,
		&cancelledAt,
		&refundedAt,
	)
	if err != nil {
		return domain.MailOrder{}, err
	}
	address, err := unmarshalAddress(addressJSON)
	if err != nil {
		return domain.MailOrder{}, err
	}
	order.ReturnAddress = address
	order.RecipientAddressValidationID = domain.AddressValidationID(recipientValidationID.String)
	order.ReturnAddressValidationID = domain.AddressValidationID(returnValidationID.String)
	order.CurrentAttemptID = domain.PaymentAttemptID(current.String)
	order.PaidAttemptID = domain.PaymentAttemptID(paidAttempt.String)
	if paidAt.Valid {
		order.PaidAt = paidAt.Time
	}
	if cancelledAt.Valid {
		order.CancelledAt = cancelledAt.Time
	}
	if refundedAt.Valid {
		order.RefundedAt = refundedAt.Time
	}
	return order, nil
}

func (s *Store) getPaymentAttempt(ctx context.Context, query string, args ...any) (domain.PaymentAttempt, error) {
	attempt, err := scanPaymentAttempt(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.PaymentAttempt{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	return attempt, nil
}

func scanPaymentAttempt(scanner rowScanner) (domain.PaymentAttempt, error) {
	var (
		attempt      domain.PaymentAttempt
		retryOf      sql.NullString
		supersededBy sql.NullString
		expires      sql.NullTime
		processing   sql.NullTime
		paid         sql.NullTime
		failed       sql.NullTime
		cancelled    sql.NullTime
		expired      sql.NullTime
		superseded   sql.NullTime
	)
	err := scanner.Scan(
		&attempt.ID,
		&attempt.OrderID,
		&attempt.UserID,
		&attempt.AttemptNumber,
		&retryOf,
		&supersededBy,
		&attempt.IdempotencyKey,
		&attempt.Provider,
		&attempt.ProviderIntentID,
		&attempt.ProviderCheckoutSessionID,
		&attempt.ProviderPaymentIntentID,
		&attempt.CheckoutURL,
		&attempt.Status,
		&attempt.Currency,
		&attempt.AmountCents,
		&attempt.ProviderStatus,
		&attempt.FailureCode,
		&attempt.FailureMessage,
		&expires,
		&attempt.CreatedAt,
		&attempt.UpdatedAt,
		&processing,
		&paid,
		&failed,
		&cancelled,
		&expired,
		&superseded,
	)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	attempt.RetryOfAttemptID = domain.PaymentAttemptID(retryOf.String)
	attempt.SupersededByAttemptID = domain.PaymentAttemptID(supersededBy.String)
	if expires.Valid {
		attempt.ExpiresAt = expires.Time
	}
	if processing.Valid {
		attempt.ProcessingAt = processing.Time
	}
	if paid.Valid {
		attempt.PaidAt = paid.Time
	}
	if failed.Valid {
		attempt.FailedAt = failed.Time
	}
	if cancelled.Valid {
		attempt.CancelledAt = cancelled.Time
	}
	if expired.Valid {
		attempt.ExpiredAt = expired.Time
	}
	if superseded.Valid {
		attempt.SupersededAt = superseded.Time
	}
	return attempt, nil
}

func (s *Store) getFulfillmentSubmission(ctx context.Context, query string, args ...any) (domain.FulfillmentSubmission, error) {
	submission, err := scanFulfillmentSubmission(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FulfillmentSubmission{}, storage.ErrNotFound
	}
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	return submission, nil
}

func scanFulfillmentSubmission(scanner rowScanner) (domain.FulfillmentSubmission, error) {
	var (
		submission   domain.FulfillmentSubmission
		lastAttempt  sql.NullTime
		nextAttempt  sql.NullTime
		leaseExpires sql.NullTime
		submitted    sql.NullTime
		accepted     sql.NullTime
		mailed       sql.NullTime
		cancelled    sql.NullTime
	)
	err := scanner.Scan(
		&submission.ID,
		&submission.UserID,
		&submission.LetterID,
		&submission.ArtifactID,
		&submission.PaymentIntentID,
		&submission.IdempotencyKey,
		&submission.Provider,
		&submission.ProviderSubmissionID,
		&submission.Status,
		&submission.FailureCode,
		&submission.FailureMessage,
		&submission.AttemptCount,
		&submission.CreatedAt,
		&submission.UpdatedAt,
		&lastAttempt,
		&nextAttempt,
		&submission.LeaseOwner,
		&leaseExpires,
		&submitted,
		&accepted,
		&mailed,
		&cancelled,
	)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if lastAttempt.Valid {
		submission.LastAttemptAt = &lastAttempt.Time
	}
	if nextAttempt.Valid {
		submission.NextAttemptAt = &nextAttempt.Time
	}
	if leaseExpires.Valid {
		submission.LeaseExpiresAt = &leaseExpires.Time
	}
	if submitted.Valid {
		submission.SubmittedAt = &submitted.Time
	}
	if accepted.Valid {
		submission.AcceptedAt = &accepted.Time
	}
	if mailed.Valid {
		submission.MailedAt = &mailed.Time
	}
	if cancelled.Valid {
		submission.CancelledAt = &cancelled.Time
	}
	return submission, nil
}

func stampFulfillmentStatus(submission *domain.FulfillmentSubmission, now time.Time) {
	switch submission.Status {
	case domain.FulfillmentStatusSubmitted:
		if submission.SubmittedAt == nil {
			submission.SubmittedAt = &now
		}
	case domain.FulfillmentStatusAccepted:
		if submission.SubmittedAt == nil {
			submission.SubmittedAt = &now
		}
		if submission.AcceptedAt == nil {
			submission.AcceptedAt = &now
		}
	case domain.FulfillmentStatusMailed:
		if submission.SubmittedAt == nil {
			submission.SubmittedAt = &now
		}
		if submission.AcceptedAt == nil {
			submission.AcceptedAt = &now
		}
		if submission.MailedAt == nil {
			submission.MailedAt = &now
		}
	case domain.FulfillmentStatusCancelled:
		if submission.CancelledAt == nil {
			submission.CancelledAt = &now
		}
	}
}

func stampMailOrderStatus(order *domain.MailOrder, now time.Time) {
	switch order.Status {
	case domain.MailOrderPaid:
		if order.PaidAt.IsZero() {
			order.PaidAt = now
		}
	case domain.MailOrderCancelled:
		if order.CancelledAt.IsZero() {
			order.CancelledAt = now
		}
	case domain.MailOrderRefunded:
		if order.RefundedAt.IsZero() {
			order.RefundedAt = now
		}
	}
}

func stampPaymentAttemptStatus(attempt *domain.PaymentAttempt, now time.Time) {
	switch attempt.Status {
	case domain.PaymentAttemptProcessing:
		if attempt.ProcessingAt.IsZero() {
			attempt.ProcessingAt = now
		}
	case domain.PaymentAttemptPaid:
		if attempt.PaidAt.IsZero() {
			attempt.PaidAt = now
		}
	case domain.PaymentAttemptFailed:
		if attempt.FailedAt.IsZero() {
			attempt.FailedAt = now
		}
	case domain.PaymentAttemptCanceled:
		if attempt.CancelledAt.IsZero() {
			attempt.CancelledAt = now
		}
	case domain.PaymentAttemptExpired:
		if attempt.ExpiredAt.IsZero() {
			attempt.ExpiredAt = now
		}
	case domain.PaymentAttemptSuperseded:
		if attempt.SupersededAt.IsZero() {
			attempt.SupersededAt = now
		}
	}
}

func notFoundOnZeroRows(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return storage.ErrNotFound
	}
	return nil
}

func isConstraintError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "foreign key")
}

func normalizeFingerprint(fingerprint string) string {
	return strings.TrimSpace(fingerprint)
}

func nullableString[T ~string](v T) sql.NullString {
	if v == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: string(v), Valid: true}
}

func nullableTime(t time.Time) sql.NullTime {
	if t.IsZero() {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: t, Valid: true}
}

func newID(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(fmt.Sprintf("generate %s id: %v", prefix, err))
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
