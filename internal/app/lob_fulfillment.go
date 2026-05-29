package app

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const (
	FulfillmentProviderLob = "lob"
	lobAPIBaseURL          = "https://api.lob.com"
)

var ErrLiveFulfillmentDisabled = errors.New("live fulfillment sends disabled")

type LobConfig struct {
	APIKey         string
	WebhookSecret  string
	BaseURL        string
	HTTPClient     *http.Client
	AllowLiveSends bool
	ReturnName     string
	ReturnAddress  domain.Address
	Now            func() time.Time
}

type LobFulfillmentProvider struct {
	APIKey         string
	WebhookSecret  string
	BaseURL        string
	HTTPClient     *http.Client
	AllowLiveSends bool
	ReturnName     string
	ReturnAddress  domain.Address
	Now            func() time.Time
}

type LobAPIError struct {
	StatusCode int
	Message    string
}

func (e LobAPIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("lob api error (%d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("lob api error (%d)", e.StatusCode)
}

func NewLobFulfillmentProvider(config LobConfig) *LobFulfillmentProvider {
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &LobFulfillmentProvider{
		APIKey:         config.APIKey,
		WebhookSecret:  config.WebhookSecret,
		BaseURL:        config.BaseURL,
		HTTPClient:     client,
		AllowLiveSends: config.AllowLiveSends,
		ReturnName:     strings.TrimSpace(config.ReturnName),
		ReturnAddress:  config.ReturnAddress,
		Now:            config.Now,
	}
}

func (p *LobFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderLob
}

func (p *LobFulfillmentProvider) ValidateSubmitConfig() error {
	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		return fmt.Errorf("%w: lob api key is required", ErrFulfillmentConfigurationInvalid)
	}
	if IsLobLiveAPIKey(apiKey) && !p.AllowLiveSends {
		return ErrLiveFulfillmentDisabled
	}
	if _, err := parseLobAddress(strings.TrimSpace(p.ReturnName), p.ReturnAddress); err != nil {
		return fmt.Errorf("%w: lob return name and address are required", ErrFulfillmentConfigurationInvalid)
	}
	return nil
}

func (p *LobFulfillmentProvider) SubmitLetter(ctx context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	apiKey := strings.TrimSpace(p.APIKey)
	if request.IdempotencyKey == "" || request.ToName == "" || request.ToAddress.Empty() || !request.Artifact.Valid() {
		return FulfillmentProviderSubmission{}, storage.ErrInvalidArgument
	}
	if err := p.ValidateSubmitConfig(); err != nil {
		return FulfillmentProviderSubmission{}, err
	}

	toAddress, err := parseLobAddress(request.ToName, request.ToAddress)
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	fromAddress, err := parseLobAddress(strings.TrimSpace(p.ReturnName), p.ReturnAddress)
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writeLobAddressFields(writer, "to", toAddress)
	writeLobAddressFields(writer, "from", fromAddress)
	_ = writer.WriteField("description", "snail-mail letter")
	_ = writer.WriteField("color", "false")
	_ = writer.WriteField("double_sided", "false")
	_ = writer.WriteField("mail_type", "usps_first_class")
	_ = writer.WriteField("use_type", "operational")
	_ = writer.WriteField("metadata[letter_id]", string(request.LetterID))
	_ = writer.WriteField("metadata[user_id]", string(request.UserID))
	_ = writer.WriteField("metadata[rendered_artifact_id]", string(request.Artifact.ID))
	_ = writer.WriteField("metadata[artifact_hash]", request.Artifact.ContentHash)
	part, err := writer.CreateFormFile("file", "letter.pdf")
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	if _, err := part.Write(request.Artifact.Content); err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	if err := writer.Close(); err != nil {
		return FulfillmentProviderSubmission{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(lobBaseURL(p.BaseURL), "/")+"/v1/letters", body)
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Idempotency-Key", request.IdempotencyKey)
	req.SetBasicAuth(apiKey, "")

	resp, err := p.HTTPClient.Do(req)
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return FulfillmentProviderSubmission{}, parseLobAPIError(resp.StatusCode, respBody)
	}

	var out lobLetterResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	if out.ID == "" {
		return FulfillmentProviderSubmission{}, storage.ErrInvalidArgument
	}
	return FulfillmentProviderSubmission{
		ProviderSubmissionID: out.ID,
		Status:               lobLetterStatus(out.Status),
	}, nil
}

func (p *LobFulfillmentProvider) ParseWebhook(_ context.Context, payload []byte, headers Header) (FulfillmentProviderEvent, error) {
	if p.WebhookSecret == "" || headers == nil {
		return FulfillmentProviderEvent{}, ErrWebhookSignatureInvalid
	}
	if err := VerifyLobWebhookSignature(payload, headers.Get("Lob-Signature"), headers.Get("Lob-Signature-Timestamp"), p.WebhookSecret, 5*time.Minute, p.Now); err != nil {
		return FulfillmentProviderEvent{}, err
	}

	var raw lobWebhookPayload
	if err := json.Unmarshal(payload, &raw); err != nil {
		return FulfillmentProviderEvent{}, err
	}
	eventType := parseLobEventType(raw.EventType)
	if raw.ID == "" || eventType == "" {
		return FulfillmentProviderEvent{}, storage.ErrInvalidArgument
	}
	status, err := lobWebhookStatus(eventType, raw.Body.Status)
	if err != nil {
		return FulfillmentProviderEvent{}, err
	}
	providerSubmissionID := strings.TrimSpace(raw.ReferenceID)
	if providerSubmissionID == "" {
		providerSubmissionID = strings.TrimSpace(raw.Body.ID)
	}
	if providerSubmissionID == "" {
		return FulfillmentProviderEvent{}, storage.ErrInvalidArgument
	}
	redacted, _ := json.Marshal(lobRedactedWebhookPayload{
		ID:          raw.ID,
		EventType:   eventType,
		ReferenceID: providerSubmissionID,
		Object:      raw.Object,
	})

	return FulfillmentProviderEvent{
		Provider:             FulfillmentProviderLob,
		ProviderEventID:      raw.ID,
		ProviderSubmissionID: providerSubmissionID,
		EventType:            eventType,
		Status:               status,
		Message:              eventType,
		RawPayloadRedacted:   string(redacted),
	}, nil
}

func VerifyLobWebhookSignature(payload []byte, signatureHeader string, timestampHeader string, secret string, tolerance time.Duration, now func() time.Time) error {
	signatureHeader = strings.TrimSpace(signatureHeader)
	timestampHeader = strings.TrimSpace(timestampHeader)
	if signatureHeader == "" || timestampHeader == "" || secret == "" {
		return ErrWebhookSignatureInvalid
	}
	if tolerance == 0 {
		tolerance = 5 * time.Minute
	}
	if now == nil {
		now = time.Now
	}
	seconds, err := parseLobTimestamp(timestampHeader)
	if err != nil {
		return ErrWebhookSignatureInvalid
	}
	timestamp := time.Unix(seconds, 0)
	current := now()
	if timestamp.After(current.Add(tolerance)) || timestamp.Before(current.Add(-tolerance)) {
		return ErrWebhookSignatureInvalid
	}

	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s.%s", timestampHeader, payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(expected), []byte(signatureHeader)) {
		return ErrWebhookSignatureInvalid
	}
	return nil
}

func NewLobSignature(secret string, timestamp time.Time, payload []byte) string {
	timestampHeader := fmt.Sprintf("%d", timestamp.Unix())
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%s.%s", timestampHeader, payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func IsLobLiveAPIKey(apiKey string) bool {
	return strings.HasPrefix(strings.TrimSpace(apiKey), "live_")
}

func lobBaseURL(baseURL string) string {
	if baseURL != "" {
		return baseURL
	}
	return lobAPIBaseURL
}

func parseLobAPIError(statusCode int, body []byte) error {
	var payload struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err == nil && payload.Error.Message != "" {
		return LobAPIError{StatusCode: statusCode, Message: payload.Error.Message}
	}
	return LobAPIError{StatusCode: statusCode, Message: strings.TrimSpace(string(body))}
}

func lobLetterStatus(status string) domain.FulfillmentSubmissionStatus {
	switch status {
	case "rendered":
		return domain.FulfillmentStatusAccepted
	case "failed":
		return domain.FulfillmentStatusFailed
	default:
		return domain.FulfillmentStatusSubmitted
	}
}

func lobWebhookStatus(eventType string, objectStatus string) (domain.FulfillmentSubmissionStatus, error) {
	switch eventType {
	case "letter.created":
		return domain.FulfillmentStatusSubmitted, nil
	case "letter.rendered_pdf", "letter.rendered_thumbnails":
		return domain.FulfillmentStatusAccepted, nil
	case "letter.mailed", "letter.in_transit", "letter.in_local_area", "letter.processed_for_delivery", "letter.delivered",
		"letter.certified.mailed", "letter.certified.in_transit", "letter.certified.in_local_area", "letter.certified.processed_for_delivery", "letter.certified.delivered", "letter.certified.pickup_available":
		return domain.FulfillmentStatusMailed, nil
	case "letter.failed", "letter.rejected", "letter.certified.issue":
		return domain.FulfillmentStatusFailed, nil
	case "letter.deleted":
		return domain.FulfillmentStatusCancelled, nil
	}
	switch objectStatus {
	case "rendered":
		return domain.FulfillmentStatusAccepted, nil
	case "failed":
		return domain.FulfillmentStatusFailed, nil
	default:
		return "", ErrWebhookEventUnsupported
	}
}

type lobAddress struct {
	Name         string
	AddressLine1 string
	AddressLine2 string
	City         string
	State        string
	ZIP          string
	Country      string
}

var lobLastLinePattern = regexp.MustCompile(`^(.+),\s*([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`)

func parseLobAddress(name string, address domain.Address) (lobAddress, error) {
	name = strings.TrimSpace(name)
	lines := address.Lines()
	if name == "" || len(lines) < 2 {
		return lobAddress{}, storage.ErrInvalidArgument
	}
	matches := lobLastLinePattern.FindStringSubmatch(lines[len(lines)-1])
	if len(matches) != 4 {
		return lobAddress{}, storage.ErrInvalidArgument
	}
	line2 := ""
	if len(lines) > 2 {
		line2 = strings.Join(lines[1:len(lines)-1], " ")
	}
	return lobAddress{
		Name:         name,
		AddressLine1: lines[0],
		AddressLine2: line2,
		City:         strings.TrimSpace(matches[1]),
		State:        strings.ToUpper(matches[2]),
		ZIP:          matches[3],
		Country:      "US",
	}, nil
}

func writeLobAddressFields(writer *multipart.Writer, prefix string, address lobAddress) {
	_ = writer.WriteField(prefix+"[name]", address.Name)
	_ = writer.WriteField(prefix+"[address_line1]", address.AddressLine1)
	if address.AddressLine2 != "" {
		_ = writer.WriteField(prefix+"[address_line2]", address.AddressLine2)
	}
	_ = writer.WriteField(prefix+"[address_city]", address.City)
	_ = writer.WriteField(prefix+"[address_state]", address.State)
	_ = writer.WriteField(prefix+"[address_zip]", address.ZIP)
	_ = writer.WriteField(prefix+"[address_country]", address.Country)
}

func parseLobTimestamp(value string) (int64, error) {
	return strconv.ParseInt(value, 10, 64)
}

func parseLobEventType(raw json.RawMessage) string {
	var asString string
	if err := json.Unmarshal(raw, &asString); err == nil {
		return strings.TrimSpace(asString)
	}
	var asObject struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &asObject); err == nil {
		return strings.TrimSpace(asObject.ID)
	}
	return ""
}

type lobLetterResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

type lobWebhookPayload struct {
	ID          string          `json:"id"`
	EventType   json.RawMessage `json:"event_type"`
	ReferenceID string          `json:"reference_id"`
	Object      string          `json:"object"`
	Body        struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	} `json:"body"`
}

type lobRedactedWebhookPayload struct {
	ID          string `json:"id"`
	EventType   string `json:"event_type"`
	ReferenceID string `json:"reference_id"`
	Object      string `json:"object"`
}
