package address

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const lobAPIBaseURL = "https://api.lob.com"

var ErrLobConfigInvalid = errors.New("lob address validation configuration invalid")

type LobConfig struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

type LobProvider struct {
	APIKey     string
	BaseURL    string
	HTTPClient *http.Client
}

type LobAddressAPIError struct {
	StatusCode int
}

func (e LobAddressAPIError) Error() string {
	return fmt.Sprintf("lob address verification api error (%d)", e.StatusCode)
}

func NewLobProvider(config LobConfig) *LobProvider {
	client := config.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &LobProvider{
		APIKey:     strings.TrimSpace(config.APIKey),
		BaseURL:    strings.TrimSpace(config.BaseURL),
		HTTPClient: client,
	}
}

func (p *LobProvider) ProviderName() string {
	return ProviderLob
}

func (p *LobProvider) ValidateAddress(ctx context.Context, request ValidationRequest) (ValidationResult, error) {
	if err := ctx.Err(); err != nil {
		return ValidationResult{}, err
	}
	if strings.TrimSpace(p.APIKey) == "" || p.HTTPClient == nil {
		return ValidationResult{}, ErrLobConfigInvalid
	}
	if request.UserID == "" || !request.Purpose.Valid() || strings.TrimSpace(request.Name) == "" || request.Address.Empty() {
		return ValidationResult{}, errors.New("invalid address validation request")
	}
	country := strings.ToUpper(strings.TrimSpace(request.Country))
	if country == "" {
		country = "US"
	}
	if country != "US" {
		return ValidationResult{}, ErrProviderUnavailable
	}

	payload, err := lobUSVerificationPayload(request)
	if err != nil {
		return ValidationResult{}, err
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return ValidationResult{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(lobBaseURL(p.BaseURL), "/")+"/v1/us_verifications?case=upper", bytes.NewReader(body))
	if err != nil {
		return ValidationResult{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(strings.TrimSpace(p.APIKey), "")

	resp, err := p.HTTPClient.Do(req)
	if err != nil {
		return ValidationResult{}, ErrProviderUnavailable
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ValidationResult{}, ErrProviderUnavailable
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ValidationResult{}, LobAddressAPIError{StatusCode: resp.StatusCode}
	}

	var out lobUSVerificationResponse
	if err := json.Unmarshal(respBody, &out); err != nil {
		return ValidationResult{}, ErrProviderUnavailable
	}
	if strings.TrimSpace(out.ID) == "" || strings.TrimSpace(out.Deliverability) == "" {
		return ValidationResult{}, ErrProviderUnavailable
	}
	return mapLobUSVerification(request, out), nil
}

func lobUSVerificationPayload(request ValidationRequest) (map[string]string, error) {
	name := strings.TrimSpace(request.Name)
	lines := request.Address.Lines()
	if name == "" || len(lines) == 0 {
		return nil, errors.New("invalid address validation request")
	}

	payload := map[string]string{"recipient": name}
	if parsed, ok := parseLobUSAddress(lines); ok {
		payload["primary_line"] = parsed.PrimaryLine
		if parsed.SecondaryLine != "" {
			payload["secondary_line"] = parsed.SecondaryLine
		}
		payload["city"] = parsed.City
		payload["state"] = parsed.State
		payload["zip_code"] = parsed.ZIPCode
		return payload, nil
	}

	payload["address"] = strings.Join(lines, ", ")
	return payload, nil
}

type lobUSAddress struct {
	PrimaryLine   string
	SecondaryLine string
	City          string
	State         string
	ZIPCode       string
}

var lobUSLastLinePattern = regexp.MustCompile(`^(.+),\s*([A-Za-z]{2})\s+(\d{5}(?:-\d{4})?)$`)

func parseLobUSAddress(lines []string) (lobUSAddress, bool) {
	if len(lines) < 2 {
		return lobUSAddress{}, false
	}
	matches := lobUSLastLinePattern.FindStringSubmatch(strings.TrimSpace(lines[len(lines)-1]))
	if len(matches) != 4 {
		return lobUSAddress{}, false
	}

	secondary := ""
	if len(lines) > 2 {
		secondary = strings.Join(lines[1:len(lines)-1], " ")
	}
	return lobUSAddress{
		PrimaryLine:   strings.TrimSpace(lines[0]),
		SecondaryLine: strings.TrimSpace(secondary),
		City:          strings.TrimSpace(matches[1]),
		State:         strings.ToUpper(strings.TrimSpace(matches[2])),
		ZIPCode:       strings.TrimSpace(matches[3]),
	}, true
}

type lobUSVerificationResponse struct {
	ID                 string             `json:"id"`
	Recipient          string             `json:"recipient"`
	PrimaryLine        string             `json:"primary_line"`
	SecondaryLine      string             `json:"secondary_line"`
	Urbanization       string             `json:"urbanization"`
	LastLine           string             `json:"last_line"`
	Deliverability     string             `json:"deliverability"`
	LobConfidenceScore lobConfidenceScore `json:"lob_confidence_score"`
}

type lobConfidenceScore struct {
	Score *float64 `json:"score"`
}

func mapLobUSVerification(request ValidationRequest, out lobUSVerificationResponse) ValidationResult {
	status, correction := mapLobDeliverability(out.Deliverability)
	return ValidationResult{
		NormalizedName:      normalizedLobRecipient(request.Name, out.Recipient),
		NormalizedAddress:   normalizedLobAddress(request.Address, out),
		Country:             "US",
		Status:              status,
		Deliverability:      strings.TrimSpace(out.Deliverability),
		CorrectionRequired:  correction,
		Provider:            ProviderLob,
		ProviderReferenceID: strings.TrimSpace(out.ID),
		ProviderRawStatus:   strings.TrimSpace(out.Deliverability),
		ConfidenceScore:     normalizedLobConfidenceScore(out.LobConfidenceScore.Score),
	}
}

func mapLobDeliverability(deliverability string) (domain.AddressValidationStatus, domain.AddressValidationCorrection) {
	switch strings.TrimSpace(deliverability) {
	case "deliverable":
		return domain.AddressValidationDeliverable, domain.AddressCorrectionNone
	case "deliverable_missing_unit":
		return domain.AddressValidationNeedsCorrection, domain.AddressCorrectionMissingUnit
	case "deliverable_incorrect_unit":
		return domain.AddressValidationNeedsCorrection, domain.AddressCorrectionIncorrectUnit
	case "deliverable_unnecessary_unit":
		return domain.AddressValidationNeedsCorrection, domain.AddressCorrectionUnnecessaryUnit
	case "undeliverable":
		return domain.AddressValidationUndeliverable, domain.AddressCorrectionUnknown
	default:
		return domain.AddressValidationProviderUnavailable, domain.AddressCorrectionUnknown
	}
}

func normalizedLobRecipient(inputName, recipient string) string {
	recipient = strings.TrimSpace(recipient)
	if recipient != "" {
		return recipient
	}
	return strings.TrimSpace(inputName)
}

func normalizedLobAddress(input domain.Address, out lobUSVerificationResponse) domain.Address {
	var lines []string
	for _, line := range []string{out.PrimaryLine, out.SecondaryLine, out.Urbanization, out.LastLine} {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return input
	}
	return domain.NewAddressLines(lines)
}

func normalizedLobConfidenceScore(score *float64) float64 {
	if score == nil {
		return 0
	}
	if *score <= 0 {
		return 0
	}
	if *score >= 100 {
		return 1
	}
	return *score / 100
}

func lobBaseURL(baseURL string) string {
	if strings.TrimSpace(baseURL) != "" {
		return strings.TrimSpace(baseURL)
	}
	return lobAPIBaseURL
}
