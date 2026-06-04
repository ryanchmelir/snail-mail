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
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const (
	FulfillmentProviderLob          = "lob"
	LobAddressPlacementTopFirstPage = "top_first_page"
	lobAPIBaseURL                   = "https://api.lob.com"
	lobAddressPlacement             = LobAddressPlacementTopFirstPage
)

var ErrLiveFulfillmentDisabled = errors.New("live fulfillment sends disabled")
var ErrLobAddressInvalid = errors.New("lob address invalid")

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

func (p *LobFulfillmentProvider) ReturnAddressForValidation() (string, domain.Address, string, bool) {
	name := strings.TrimSpace(p.ReturnName)
	if name == "" || p.ReturnAddress.Empty() {
		return "", domain.Address{}, "", false
	}
	return name, p.ReturnAddress, "US", true
}

func (p *LobFulfillmentProvider) ValidateSubmitConfig() error {
	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		return fmt.Errorf("%w: lob api key is required", ErrFulfillmentConfigurationInvalid)
	}
	if IsLobLiveAPIKey(apiKey) && !p.AllowLiveSends {
		return ErrLiveFulfillmentDisabled
	}
	return nil
}

func (p *LobFulfillmentProvider) SubmitLetter(ctx context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	out, err := p.submitLetterRaw(ctx, request)
	if err != nil {
		return FulfillmentProviderSubmission{}, err
	}
	return FulfillmentProviderSubmission{
		ProviderSubmissionID: out.ID,
		Status:               lobLetterStatus(out.Status),
	}, nil
}

func (p *LobFulfillmentProvider) submitLetterRaw(ctx context.Context, request FulfillmentRequest) (lobLetterResponse, error) {
	apiKey := strings.TrimSpace(p.APIKey)
	if request.IdempotencyKey == "" || request.ToName == "" || request.ToAddress.Empty() || !request.Artifact.Valid() {
		return lobLetterResponse{}, fmt.Errorf("%w: lob submit request requires idempotency key, recipient name/address, and a valid rendered artifact", storage.ErrInvalidArgument)
	}
	if err := p.ValidateSubmitConfig(); err != nil {
		return lobLetterResponse{}, err
	}

	toAddress, err := parseLobAddress(request.ToName, request.ToAddress)
	if err != nil {
		return lobLetterResponse{}, fmt.Errorf("lob recipient address invalid: %w", err)
	}
	fromName := strings.TrimSpace(request.FromName)
	fromPostalAddress := request.FromAddress
	if (fromName == "" || fromPostalAddress.Empty()) && !p.ReturnAddress.Empty() {
		fromName = strings.TrimSpace(p.ReturnName)
		fromPostalAddress = p.ReturnAddress
	}
	fromAddress, err := parseLobAddress(fromName, fromPostalAddress)
	if err != nil {
		return lobLetterResponse{}, fmt.Errorf("%w: lob return address invalid: %w", ErrFulfillmentConfigurationInvalid, err)
	}

	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	writeLobAddressFields(writer, "to", toAddress)
	writeLobAddressFields(writer, "from", fromAddress)
	_ = writer.WriteField("description", "stamps.sh letter")
	_ = writer.WriteField("address_placement", lobAddressPlacement)
	_ = writer.WriteField("color", "false")
	_ = writer.WriteField("double_sided", "false")
	_ = writer.WriteField("mail_type", "usps_first_class")
	_ = writer.WriteField("use_type", "operational")
	_ = writer.WriteField("metadata[letter_id]", string(request.LetterID))
	_ = writer.WriteField("metadata[user_id]", string(request.UserID))
	_ = writer.WriteField("metadata[rendered_artifact_id]", string(request.Artifact.ID))
	_ = writer.WriteField("metadata[artifact_hash]", request.Artifact.ContentHash)
	_ = writer.WriteField("metadata[mailpiece_page_count]", strconv.Itoa(request.Artifact.PageCount))
	_ = writer.WriteField("metadata[written_page_count]", strconv.Itoa(request.Artifact.CustomerPageCount()))
	part, err := writer.CreateFormFile("file", "letter.pdf")
	if err != nil {
		return lobLetterResponse{}, err
	}
	if _, err := part.Write(request.Artifact.Content); err != nil {
		return lobLetterResponse{}, err
	}
	if err := writer.Close(); err != nil {
		return lobLetterResponse{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(lobBaseURL(p.BaseURL), "/")+"/v1/letters", body)
	if err != nil {
		return lobLetterResponse{}, err
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Idempotency-Key", request.IdempotencyKey)
	req.SetBasicAuth(apiKey, "")

	resp, err := p.HTTPClient.Do(req)
	if err != nil {
		return lobLetterResponse{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return lobLetterResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return lobLetterResponse{}, parseLobAPIError(resp.StatusCode, respBody)
	}

	var out lobLetterResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return lobLetterResponse{}, err
	}
	if out.ID == "" {
		return lobLetterResponse{}, storage.ErrInvalidArgument
	}
	return out, nil
}

func (p *LobFulfillmentProvider) InspectFulfillmentSubmission(ctx context.Context, query FulfillmentProviderInspectionQuery) (FulfillmentProviderInspection, error) {
	apiKey := strings.TrimSpace(p.APIKey)
	if apiKey == "" {
		return FulfillmentProviderInspection{}, fmt.Errorf("%w: lob api key is required", ErrFulfillmentConfigurationInvalid)
	}
	submission := query.Submission
	if strings.TrimSpace(submission.ProviderSubmissionID) != "" {
		return p.inspectLobLetterByID(ctx, submission.ProviderSubmissionID)
	}
	return p.inspectLobLetterByMetadata(ctx, submission)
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

func (p *LobFulfillmentProvider) inspectLobLetterByID(ctx context.Context, providerSubmissionID string) (FulfillmentProviderInspection, error) {
	providerSubmissionID = strings.TrimSpace(providerSubmissionID)
	if providerSubmissionID == "" {
		return FulfillmentProviderInspection{}, storage.ErrInvalidArgument
	}
	reqURL := strings.TrimRight(lobBaseURL(p.BaseURL), "/") + "/v1/letters/" + url.PathEscape(providerSubmissionID)
	respBody, statusCode, err := p.doLobReadRequest(ctx, reqURL)
	if err != nil {
		return FulfillmentProviderInspection{}, err
	}
	if statusCode == http.StatusNotFound {
		return FulfillmentProviderInspection{
			Provider:             FulfillmentProviderLob,
			Supported:            true,
			LookupMode:           "provider_submission_id",
			Found:                false,
			ProviderSubmissionID: providerSubmissionID,
			Message:              "no Lob letter found for provider submission id",
			CheckedAt:            fulfillmentInspectionTime(p.Now),
		}, nil
	}
	if statusCode < 200 || statusCode >= 300 {
		return FulfillmentProviderInspection{}, parseLobAPIError(statusCode, respBody)
	}
	var letter lobLetterResponse
	if err := json.Unmarshal(respBody, &letter); err != nil {
		return FulfillmentProviderInspection{}, err
	}
	if letter.ID == "" {
		return FulfillmentProviderInspection{}, storage.ErrInvalidArgument
	}
	return lobInspectionFromLetter(letter, "provider_submission_id", 1, "found Lob letter by provider submission id", p.Now), nil
}

func (p *LobFulfillmentProvider) inspectLobLetterByMetadata(ctx context.Context, submission domain.FulfillmentSubmission) (FulfillmentProviderInspection, error) {
	if submission.LetterID == "" || submission.UserID == "" || submission.ArtifactID == "" {
		return FulfillmentProviderInspection{}, storage.ErrInvalidArgument
	}
	req, err := url.Parse(strings.TrimRight(lobBaseURL(p.BaseURL), "/") + "/v1/letters")
	if err != nil {
		return FulfillmentProviderInspection{}, err
	}
	values := req.Query()
	values.Set("limit", "10")
	values.Set("metadata[letter_id]", string(submission.LetterID))
	values.Set("metadata[user_id]", string(submission.UserID))
	values.Set("metadata[rendered_artifact_id]", string(submission.ArtifactID))
	req.RawQuery = values.Encode()

	respBody, statusCode, err := p.doLobReadRequest(ctx, req.String())
	if err != nil {
		return FulfillmentProviderInspection{}, err
	}
	if statusCode < 200 || statusCode >= 300 {
		return FulfillmentProviderInspection{}, parseLobAPIError(statusCode, respBody)
	}
	var list lobLetterListResponse
	if err := json.Unmarshal(respBody, &list); err != nil {
		return FulfillmentProviderInspection{}, err
	}
	if len(list.Data) == 0 {
		return FulfillmentProviderInspection{
			Provider:   FulfillmentProviderLob,
			Supported:  true,
			LookupMode: "metadata",
			Found:      false,
			MatchCount: 0,
			Message:    "no Lob letters found by fulfillment metadata",
			CheckedAt:  fulfillmentInspectionTime(p.Now),
		}, nil
	}
	message := "found Lob letter by fulfillment metadata"
	if len(list.Data) > 1 {
		message = "multiple Lob letters matched fulfillment metadata; inspect provider state before recovery"
	}
	return lobInspectionFromLetter(list.Data[0], "metadata", len(list.Data), message, p.Now), nil
}

func (p *LobFulfillmentProvider) doLobReadRequest(ctx context.Context, reqURL string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, 0, err
	}
	req.SetBasicAuth(strings.TrimSpace(p.APIKey), "")
	client := p.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, 0, err
	}
	return respBody, resp.StatusCode, nil
}

func lobInspectionFromLetter(letter lobLetterResponse, lookupMode string, matchCount int, message string, now func() time.Time) FulfillmentProviderInspection {
	status := lobLetterStatus(letter.Status)
	return FulfillmentProviderInspection{
		Provider:             FulfillmentProviderLob,
		Supported:            true,
		LookupMode:           lookupMode,
		Found:                true,
		MatchCount:           matchCount,
		ProviderSubmissionID: letter.ID,
		RawStatus:            strings.TrimSpace(letter.Status),
		Status:               status,
		Message:              message,
		CheckedAt:            fulfillmentInspectionTime(now),
	}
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

func IsLobTestAPIKey(apiKey string) bool {
	return strings.HasPrefix(strings.TrimSpace(apiKey), "test_")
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

var lobLastLinePatterns = []*regexp.Regexp{
	regexp.MustCompile(`^(.+),\s*([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`),
	regexp.MustCompile(`^(.+)\s+([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`),
}

func parseLobAddress(name string, address domain.Address) (lobAddress, error) {
	name = strings.TrimSpace(name)
	lines := lobAddressLines(address)
	if name == "" || len(lines) < 2 {
		return lobAddress{}, lobAddressInvalid("lob address requires a name and at least two address lines")
	}
	matches := parseLobLastLine(lines[len(lines)-1])
	if len(matches) != 4 {
		return lobAddress{}, lobAddressInvalid(`lob address last line must be "City, ST ZIP" or "City ST ZIP"`)
	}
	line2 := ""
	if len(lines) > 2 {
		line2 = strings.Join(lines[1:len(lines)-1], " ")
	}
	return lobAddress{
		Name:         name,
		AddressLine1: strings.TrimSpace(lines[0]),
		AddressLine2: strings.TrimSpace(line2),
		City:         strings.TrimSpace(matches[1]),
		State:        strings.ToUpper(strings.TrimSpace(matches[2])),
		ZIP:          strings.TrimSpace(matches[3]),
		Country:      "US",
	}, nil
}

func lobAddressLines(address domain.Address) []string {
	lines := address.Lines()
	if len(lines) == 1 {
		if expanded, ok := splitSingleLineLobAddress(lines[0]); ok {
			return expanded
		}
	}
	return lines
}

func splitSingleLineLobAddress(line string) ([]string, bool) {
	parts := strings.Split(strings.TrimSpace(line), ",")
	clean := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			clean = append(clean, part)
		}
	}
	if len(clean) < 2 {
		return nil, false
	}
	var street, lastLine string
	if len(clean) == 2 {
		street = clean[0]
		lastLine = clean[1]
	} else {
		street = strings.Join(clean[:len(clean)-2], ", ")
		lastLine = clean[len(clean)-2] + ", " + clean[len(clean)-1]
	}
	if strings.TrimSpace(street) == "" || len(parseLobLastLine(lastLine)) != 4 {
		return nil, false
	}
	return []string{street, lastLine}, true
}

func parseLobLastLine(line string) []string {
	line = strings.TrimSpace(line)
	for _, pattern := range lobLastLinePatterns {
		if matches := pattern.FindStringSubmatch(line); len(matches) == 4 {
			return matches
		}
	}
	return nil
}

func lobAddressInvalid(message string) error {
	return fmt.Errorf("%w: %w: %s", storage.ErrInvalidArgument, ErrLobAddressInvalid, message)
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

type lobLetterListResponse struct {
	Data []lobLetterResponse `json:"data"`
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
