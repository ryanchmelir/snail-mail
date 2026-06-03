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
	request = normalizeValidationRequest(request)
	if !validationRequestValid(request) {
		return ValidationResult{}, errors.New("invalid address validation request")
	}
	if request.Country != "US" {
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

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(lobBaseURL(p.BaseURL), "/")+"/v1/us_verifications?case=proper", bytes.NewReader(body))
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
	return mapLobUSVerification(request, out, p.APIKey, lobTestFixturePayload(payload)), nil
}

func lobUSVerificationPayload(request ValidationRequest) (map[string]string, error) {
	request = normalizeValidationRequest(request)
	name := strings.TrimSpace(request.Name)
	lines := request.Address.Lines()
	if name == "" || len(lines) == 0 {
		return nil, errors.New("invalid address validation request")
	}

	payload := map[string]string{"recipient": name}
	if request.StructuredAddress.ValidUS() {
		if fixture, zipCode, ok := lobUSVerificationTestFixtureStructuredInput(request.StructuredAddress); ok {
			payload["primary_line"] = fixture
			payload["zip_code"] = zipCode
			return payload, nil
		}
		payload["primary_line"] = request.StructuredAddress.Street1
		if request.StructuredAddress.Street2 != "" {
			payload["secondary_line"] = request.StructuredAddress.Street2
		}
		payload["city"] = request.StructuredAddress.City
		payload["state"] = request.StructuredAddress.State
		payload["zip_code"] = request.StructuredAddress.PostalCode
		return payload, nil
	}

	if fixture, zipCode, ok := lobUSVerificationTestFixtureInput(lines); ok {
		payload["primary_line"] = fixture
		payload["zip_code"] = zipCode
		return payload, nil
	}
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

func lobUSVerificationTestFixtureStructuredInput(address domain.StructuredAddress) (string, string, bool) {
	address = address.Normalize()
	fixture := normalizedLobTestFixture(address.Street1)
	if !lobDocumentedUSVerificationTestFixture(fixture) {
		return "", "", false
	}
	zipCode := "11111"
	if validFiveDigitZIPCode(address.PostalCode) {
		zipCode = address.PostalCode[:5]
	}
	return fixture, zipCode, true
}

func lobUSVerificationTestFixtureInput(lines []string) (string, string, bool) {
	if len(lines) == 0 {
		return "", "", false
	}
	fixture := normalizedLobTestFixture(lines[0])
	if !lobDocumentedUSVerificationTestFixture(fixture) {
		if len(lines) == 1 {
			fixture = normalizedLobTestFixture(strings.Join(lines, ", "))
		}
		if !lobDocumentedUSVerificationTestFixture(fixture) {
			return "", "", false
		}
	}

	zipCode := "11111"
	if parsed, ok := parseLobUSAddress(lines); ok && validFiveDigitZIPCode(parsed.ZIPCode) {
		zipCode = parsed.ZIPCode[:5]
	}
	return fixture, zipCode, true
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
	ID                     string                       `json:"id"`
	Recipient              string                       `json:"recipient"`
	PrimaryLine            string                       `json:"primary_line"`
	SecondaryLine          string                       `json:"secondary_line"`
	Urbanization           string                       `json:"urbanization"`
	LastLine               string                       `json:"last_line"`
	Deliverability         string                       `json:"deliverability"`
	ValidAddress           *bool                        `json:"valid_address"`
	Components             *lobUSVerificationComponents `json:"components"`
	DeliverabilityAnalysis *lobDeliverabilityAnalysis   `json:"deliverability_analysis"`
	LobConfidenceScore     lobConfidenceScore           `json:"lob_confidence_score"`
}

type lobConfidenceScore struct {
	Score *float64 `json:"score"`
	Level string   `json:"level"`
}

type lobUSVerificationComponents struct {
	PrimaryNumber          string  `json:"primary_number"`
	StreetName             string  `json:"street_name"`
	SecondaryDesignator    string  `json:"secondary_designator"`
	SecondaryNumber        string  `json:"secondary_number"`
	PMBDesignator          string  `json:"pmb_designator"`
	PMBNumber              string  `json:"pmb_number"`
	AddressType            string  `json:"address_type"`
	RecordType             string  `json:"record_type"`
	ZIPCodeType            string  `json:"zip_code_type"`
	DefaultBuildingAddress lobFlag `json:"default_building_address"`
}

type lobDeliverabilityAnalysis struct {
	DPVConfirmation      string       `json:"dpv_confirmation"`
	DPVFootnotes         lobFootnotes `json:"dpv_footnotes"`
	DPVActive            lobFlag      `json:"dpv_active"`
	DPVVacant            lobFlag      `json:"dpv_vacant"`
	DPVCMRA              lobFlag      `json:"dpv_cmra"`
	DPVThrowback         lobFlag      `json:"dpv_throwback"`
	DPVNoSecureLocation  lobFlag      `json:"dpv_no_secure_location"`
	DPVDoorNotAccessible lobFlag      `json:"dpv_door_not_accessible"`
	EWSMatch             lobFlag      `json:"ews_match"`
	SuiteReturnCode      string       `json:"suite_return_code"`
	LACSIndicator        string       `json:"lacs_indicator"`
	LACSReturnCode       string       `json:"lacs_return_code"`
}

type lobFlag struct {
	value string
}

func (f *lobFlag) UnmarshalJSON(data []byte) error {
	if strings.EqualFold(strings.TrimSpace(string(data)), "null") {
		f.value = ""
		return nil
	}

	var boolValue bool
	if err := json.Unmarshal(data, &boolValue); err == nil {
		if boolValue {
			f.value = "Y"
		} else {
			f.value = "N"
		}
		return nil
	}

	var stringValue string
	if err := json.Unmarshal(data, &stringValue); err != nil {
		return err
	}
	f.value = strings.TrimSpace(stringValue)
	return nil
}

func (f lobFlag) evidenceState() EvidenceState {
	switch strings.ToLower(strings.TrimSpace(f.value)) {
	case "y", "yes", "true", "1":
		return EvidenceYes
	case "n", "no", "false", "0":
		return EvidenceNo
	default:
		return EvidenceUnknown
	}
}

type lobFootnotes []string

func (f *lobFootnotes) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*f = lobFootnotes(list)
		return nil
	}

	var stringValue string
	if err := json.Unmarshal(data, &stringValue); err != nil {
		return err
	}
	*f = lobFootnotes{stringValue}
	return nil
}

func mapLobUSVerification(request ValidationRequest, out lobUSVerificationResponse, apiKey string, testFixture bool) ValidationResult {
	evidence := mapLobEvidence(request, out, apiKey, testFixture)
	decision := ClassifyValidationEvidence(evidence)
	status, correction := SnapshotFieldsFromDecision(evidence, decision)
	return ValidationResult{
		NormalizedName:      normalizedLobRecipient(request.Name, out.Recipient),
		NormalizedAddress:   normalizedLobAddress(request.Address, out),
		Country:             "US",
		Evidence:            evidence,
		Decision:            decision,
		Status:              status,
		Deliverability:      strings.TrimSpace(out.Deliverability),
		CorrectionRequired:  correction,
		Provider:            ProviderLob,
		ProviderReferenceID: strings.TrimSpace(out.ID),
		ProviderRawStatus:   strings.TrimSpace(out.Deliverability),
		ConfidenceScore:     normalizedLobConfidenceScore(out.LobConfidenceScore.Score),
	}
}

func mapLobEvidence(request ValidationRequest, out lobUSVerificationResponse, apiKey string, testFixture bool) AddressValidationEvidence {
	evidence := AddressValidationEvidence{
		Provider:               ProviderLob,
		ProviderReferenceID:    strings.TrimSpace(out.ID),
		ProviderMode:           lobAPIKeyMode(apiKey),
		ProviderFixture:        testFixture,
		Country:                "US",
		Deliverability:         strings.TrimSpace(out.Deliverability),
		ProviderDeliverability: strings.TrimSpace(out.Deliverability),
		ValidAddress:           evidenceStateFromBool(out.ValidAddress),
		NormalizedName:         normalizedLobRecipient(request.Name, out.Recipient),
		NormalizedAddress:      normalizedLobAddress(request.Address, out),
		Confidence: AddressValidationConfidenceEvidence{
			Score: out.LobConfidenceScore.Score,
			Level: strings.TrimSpace(out.LobConfidenceScore.Level),
		},
	}

	if out.Components != nil {
		evidence.Components = AddressValidationComponentEvidence{
			PrimaryNumberPresent:   evidenceStateFromPresent(out.Components.PrimaryNumber),
			SecondaryPresent:       evidenceStateFromPresent(out.Components.SecondaryDesignator, out.Components.SecondaryNumber),
			PMBPresent:             evidenceStateFromPresent(out.Components.PMBDesignator, out.Components.PMBNumber),
			AddressType:            strings.TrimSpace(out.Components.AddressType),
			RecordType:             strings.TrimSpace(out.Components.RecordType),
			ZIPCodeType:            strings.TrimSpace(out.Components.ZIPCodeType),
			DefaultBuildingAddress: out.Components.DefaultBuildingAddress.evidenceState(),
		}
	}

	if out.DeliverabilityAnalysis != nil {
		evidence.DeliveryPoint = AddressValidationDeliveryPoint{
			DPVConfirmation:      out.DeliverabilityAnalysis.DPVConfirmation,
			DPVFootnotes:         []string(out.DeliverabilityAnalysis.DPVFootnotes),
			DPVActive:            out.DeliverabilityAnalysis.DPVActive.evidenceState(),
			DPVVacant:            out.DeliverabilityAnalysis.DPVVacant.evidenceState(),
			DPVCMRA:              out.DeliverabilityAnalysis.DPVCMRA.evidenceState(),
			DPVThrowback:         out.DeliverabilityAnalysis.DPVThrowback.evidenceState(),
			DPVNoSecureLocation:  out.DeliverabilityAnalysis.DPVNoSecureLocation.evidenceState(),
			DPVDoorNotAccessible: out.DeliverabilityAnalysis.DPVDoorNotAccessible.evidenceState(),
			EWSMatch:             out.DeliverabilityAnalysis.EWSMatch.evidenceState(),
			SuiteReturnCode:      out.DeliverabilityAnalysis.SuiteReturnCode,
			LACSIndicator:        out.DeliverabilityAnalysis.LACSIndicator,
			LACSReturnCode:       out.DeliverabilityAnalysis.LACSReturnCode,
		}
	}

	enrichLobEvidenceFromProviderStatus(&evidence)
	enrichLobEvidenceFromStructuredInput(&evidence, request, out)
	return normalizeAddressValidationEvidence(evidence)
}

func lobAPIKeyMode(apiKey string) string {
	apiKey = strings.TrimSpace(apiKey)
	switch {
	case strings.HasPrefix(apiKey, "test_"):
		return "test"
	case strings.HasPrefix(apiKey, "live_"):
		return "live"
	default:
		return "unknown"
	}
}

func lobTestFixturePayload(payload map[string]string) bool {
	if len(payload) == 0 {
		return false
	}
	candidate := payload["primary_line"]
	if strings.TrimSpace(candidate) == "" {
		candidate = payload["address"]
	}
	return lobDocumentedUSVerificationTestFixture(normalizedLobTestFixture(candidate))
}

func normalizedLobTestFixture(value string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(value))), " ")
}

func lobDocumentedUSVerificationTestFixture(value string) bool {
	switch normalizedLobTestFixture(value) {
	case "commercial highrise",
		"residential highrise",
		"residential house",
		"po box",
		"rural route",
		"puerto rico",
		"military",
		"department of state",
		"deliverable",
		"missing unit",
		"incorrect unit",
		"unnecessary unit",
		"undeliverable block match",
		"undeliverable no match":
		return true
	default:
		return false
	}
}

func validFiveDigitZIPCode(value string) bool {
	return len(value) >= 5 &&
		value[0] >= '0' && value[0] <= '9' &&
		value[1] >= '0' && value[1] <= '9' &&
		value[2] >= '0' && value[2] <= '9' &&
		value[3] >= '0' && value[3] <= '9' &&
		value[4] >= '0' && value[4] <= '9'
}

func evidenceStateFromBool(value *bool) EvidenceState {
	if value == nil {
		return EvidenceUnknown
	}
	if *value {
		return EvidenceYes
	}
	return EvidenceNo
}

func evidenceStateFromPresent(values ...string) EvidenceState {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return EvidenceYes
		}
	}
	return EvidenceNo
}

func enrichLobEvidenceFromProviderStatus(evidence *AddressValidationEvidence) {
	if evidence == nil {
		return
	}
	deliverability := normalizedDeliverability(evidence.Deliverability)
	switch deliverability {
	case "deliverable_missing_unit":
		evidence.Components.SecondaryRequired = EvidenceYes
		evidence.Components.SecondaryPresent = EvidenceNo
		evidence.Components.SecondaryValid = EvidenceNo
	case "deliverable_incorrect_unit":
		evidence.Components.SecondaryRequired = EvidenceYes
		evidence.Components.SecondaryPresent = EvidenceYes
		evidence.Components.SecondaryValid = EvidenceNo
	case "deliverable_unnecessary_unit":
		evidence.Components.SecondaryRequired = EvidenceNo
	}

	switch strings.ToUpper(strings.TrimSpace(evidence.DeliveryPoint.DPVConfirmation)) {
	case "D":
		evidence.Components.SecondaryRequired = EvidenceYes
		evidence.Components.SecondaryPresent = EvidenceNo
		evidence.Components.SecondaryValid = EvidenceNo
	case "S":
		evidence.Components.SecondaryRequired = EvidenceYes
		evidence.Components.SecondaryPresent = EvidenceYes
		evidence.Components.SecondaryValid = EvidenceNo
	}

	for _, footnote := range normalizeFootnotes(evidence.DeliveryPoint.DPVFootnotes) {
		switch footnote {
		case "N1", "C1":
			evidence.Components.SecondaryRequired = EvidenceYes
			evidence.Components.SecondaryPresent = EvidenceNo
			evidence.Components.SecondaryValid = EvidenceNo
		case "CC":
			evidence.Components.SecondaryRequired = EvidenceYes
			evidence.Components.SecondaryPresent = EvidenceYes
			evidence.Components.SecondaryValid = EvidenceNo
		case "R1":
			evidence.Components.PMBRequired = EvidenceYes
			evidence.Components.PMBPresent = EvidenceNo
		case "M1", "M3":
			evidence.Components.PrimaryNumberPresent = EvidenceNo
		case "P1", "P3":
			evidence.Components.POBoxOrRRBoxRequired = EvidenceYes
			evidence.Components.POBoxOrRRBoxValid = EvidenceNo
		}
	}
}

func enrichLobEvidenceFromStructuredInput(evidence *AddressValidationEvidence, request ValidationRequest, out lobUSVerificationResponse) {
	if evidence == nil {
		return
	}
	input := request.StructuredAddress.Normalize()
	if !input.ValidUS() {
		return
	}

	if out.Components != nil {
		if primaryNumber := strings.TrimSpace(out.Components.PrimaryNumber); primaryNumber != "" {
			evidence.Components.PrimaryNumberChanged = changedState(inputPrimaryNumber(input.Street1), primaryNumber)
		}
		if streetName := strings.TrimSpace(out.Components.StreetName); streetName != "" {
			evidence.Components.StreetNameChanged = changedState(streetNameCore(input.Street1), streetNameCore(streetName))
		}
	}

	normalized, ok := domain.StructuredAddressFromLegacyLines(evidence.NormalizedAddress, input.Country)
	if !ok {
		return
	}
	normalized = normalized.Normalize()
	evidence.Components.StreetSuffixChanged = changedState(streetSuffix(input.Street1), streetSuffix(normalized.Street1))
	evidence.Components.CityChanged = changedState(input.City, normalized.City)
	evidence.Components.StateChanged = changedState(input.State, normalized.State)
	evidence.Components.FiveDigitZIPChanged = changedState(firstFiveZIP(input.PostalCode), firstFiveZIP(normalized.PostalCode))
	if firstFiveZIP(input.PostalCode) == firstFiveZIP(normalized.PostalCode) &&
		len(strings.TrimSpace(input.PostalCode)) == 5 &&
		len(strings.TrimSpace(normalized.PostalCode)) == 10 {
		evidence.Components.ZIPPlus4Added = EvidenceYes
	} else {
		evidence.Components.ZIPPlus4Added = EvidenceNo
	}
	evidence.Components.CountryChanged = changedState(input.Country, normalized.Country)
}

func changedState(left, right string) EvidenceState {
	left = comparableAddressComponent(left)
	right = comparableAddressComponent(right)
	if left == "" || right == "" {
		return EvidenceUnknown
	}
	if left == right {
		return EvidenceNo
	}
	return EvidenceYes
}

func comparableAddressComponent(value string) string {
	value = strings.ToUpper(strings.TrimSpace(value))
	value = strings.NewReplacer(".", "", ",", "", "#", "", "-", " ").Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func inputPrimaryNumber(line string) string {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return ""
	}
	return strings.Trim(fields[0], ".,#")
}

func streetNameCore(line string) string {
	line = comparableAddressComponent(line)
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	if maybePrimaryNumber(fields[0]) {
		fields = fields[1:]
	}
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if canonical, ok := streetDirectionAliases[field]; ok {
			field = canonical
		}
		if _, ok := streetSuffixAliases[field]; ok {
			continue
		}
		out = append(out, field)
	}
	return strings.Join(out, " ")
}

func streetSuffix(line string) string {
	fields := strings.Fields(comparableAddressComponent(line))
	for i := len(fields) - 1; i >= 0; i-- {
		if canonical, ok := streetSuffixAliases[fields[i]]; ok {
			return canonical
		}
	}
	return ""
}

func maybePrimaryNumber(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	for _, ch := range value {
		if ch >= '0' && ch <= '9' {
			return true
		}
		if ch >= 'A' && ch <= 'Z' {
			continue
		}
		return false
	}
	return false
}

func firstFiveZIP(value string) string {
	value = strings.TrimSpace(value)
	if len(value) < 5 {
		return ""
	}
	for i := 0; i < 5; i++ {
		if value[i] < '0' || value[i] > '9' {
			return ""
		}
	}
	return value[:5]
}

var streetDirectionAliases = map[string]string{
	"N":         "NORTH",
	"NORTH":     "NORTH",
	"S":         "SOUTH",
	"SOUTH":     "SOUTH",
	"E":         "EAST",
	"EAST":      "EAST",
	"W":         "WEST",
	"WEST":      "WEST",
	"NE":        "NORTHEAST",
	"NORTHEAST": "NORTHEAST",
	"NW":        "NORTHWEST",
	"NORTHWEST": "NORTHWEST",
	"SE":        "SOUTHEAST",
	"SOUTHEAST": "SOUTHEAST",
	"SW":        "SOUTHWEST",
	"SOUTHWEST": "SOUTHWEST",
}

var streetSuffixAliases = map[string]string{
	"ALLEY":     "ALY",
	"ALY":       "ALY",
	"AV":        "AVE",
	"AVE":       "AVE",
	"AVENUE":    "AVE",
	"BLVD":      "BLVD",
	"BOULEVARD": "BLVD",
	"CIR":       "CIR",
	"CIRCLE":    "CIR",
	"CT":        "CT",
	"COURT":     "CT",
	"DR":        "DR",
	"DRIVE":     "DR",
	"HWY":       "HWY",
	"HIGHWAY":   "HWY",
	"LN":        "LN",
	"LANE":      "LN",
	"PKWY":      "PKWY",
	"PARKWAY":   "PKWY",
	"PL":        "PL",
	"PLACE":     "PL",
	"RD":        "RD",
	"ROAD":      "RD",
	"ST":        "ST",
	"STREET":    "ST",
	"TER":       "TER",
	"TERRACE":   "TER",
	"TRL":       "TRL",
	"TRAIL":     "TRL",
	"WAY":       "WAY",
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
