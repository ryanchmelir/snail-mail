package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type FulfillmentWebhookAlertSinkConfig struct {
	URL           string
	BearerToken   string
	Timeout       time.Duration
	Client        *http.Client
	AllowInsecure bool
}

type FulfillmentWebhookAlertSink struct {
	endpoint    string
	bearerToken string
	timeout     time.Duration
	client      *http.Client
}

type fulfillmentWebhookAlertPayload struct {
	Owner           string `json:"owner"`
	Source          string `json:"source"`
	Code            string `json:"code"`
	Severity        string `json:"severity"`
	Count           int    `json:"count"`
	ConsecutiveRuns int    `json:"consecutive_runs"`
	Message         string `json:"message"`
	StartedAt       string `json:"started_at"`
	FinishedAt      string `json:"finished_at"`
}

func NewFulfillmentWebhookAlertSink(config FulfillmentWebhookAlertSinkConfig) (*FulfillmentWebhookAlertSink, error) {
	endpoint := strings.TrimSpace(config.URL)
	if endpoint == "" {
		return nil, storage.ErrInvalidArgument
	}
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return nil, storage.ErrInvalidArgument
	}
	if parsed.Scheme != "https" && !(config.AllowInsecure && parsed.Scheme == "http") {
		return nil, errors.New("fulfillment alert webhook URL must use https")
	}
	timeout := config.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	client := config.Client
	if client == nil {
		client = http.DefaultClient
	}
	return &FulfillmentWebhookAlertSink{
		endpoint:    endpoint,
		bearerToken: strings.TrimSpace(config.BearerToken),
		timeout:     timeout,
		client:      client,
	}, nil
}

func (s *FulfillmentWebhookAlertSink) DeliverFulfillmentAlert(ctx context.Context, alert FulfillmentAlertRecord) error {
	if s == nil || s.endpoint == "" || s.client == nil {
		return storage.ErrInvalidArgument
	}
	payload := fulfillmentWebhookAlertPayloadFromRecord(alert)
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "snailmail-fulfillment-alerts")
	if s.bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+s.bearerToken)
	}

	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("fulfillment alert webhook returned status %d", resp.StatusCode)
	}
	return nil
}

func fulfillmentWebhookAlertPayloadFromRecord(alert FulfillmentAlertRecord) fulfillmentWebhookAlertPayload {
	return fulfillmentWebhookAlertPayload{
		Owner:           redactFulfillmentAlertText(alert.Owner),
		Source:          redactFulfillmentAlertText(alert.Source),
		Code:            redactFulfillmentAlertText(alert.Code),
		Severity:        redactFulfillmentAlertText(alert.Severity),
		Count:           alert.Count,
		ConsecutiveRuns: alert.ConsecutiveRuns,
		Message:         redactFulfillmentAlertText(alert.Message),
		StartedAt:       formatFulfillmentWebhookAlertTime(alert.StartedAt),
		FinishedAt:      formatFulfillmentWebhookAlertTime(alert.FinishedAt),
	}
}

func formatFulfillmentWebhookAlertTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

var (
	fulfillmentAlertSecretPattern = regexp.MustCompile(`\b(?:live|test|sk_live|sk_test|whsec)_[A-Za-z0-9][A-Za-z0-9_./+-]*`)
	fulfillmentAlertAuthPattern   = regexp.MustCompile(`(?i)\b(?:bearer|basic)\s+[A-Za-z0-9_./+=:-]+`)
	fulfillmentAlertFieldPattern  = regexp.MustCompile(`(?i)\b(?:letter[_ -]?body|body|content|to_address|from_address|return_address|address)\s*[:=]\s*("[^"]*"|[^;]+)`)
	fulfillmentAlertStreetPattern = regexp.MustCompile(`(?i)\b\d{1,6}\s+[A-Za-z0-9][A-Za-z0-9 .'-]{0,80}\s+(?:street|st|avenue|ave|road|rd|way|lane|ln|drive|dr|boulevard|blvd|court|ct|place|pl)\b`)
)

func redactFulfillmentAlertText(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	lines := strings.Split(value, "\n")
	if len(lines) > 1 {
		value = strings.TrimSpace(lines[0]) + " [redacted multiline details]"
	}
	value = fulfillmentAlertFieldPattern.ReplaceAllString(value, "[redacted-detail]")
	value = fulfillmentAlertStreetPattern.ReplaceAllString(value, "[redacted-address]")
	value = fulfillmentAlertSecretPattern.ReplaceAllString(value, "[redacted-secret]")
	value = fulfillmentAlertAuthPattern.ReplaceAllString(value, "[redacted-auth]")
	runes := []rune(value)
	if len(runes) > 500 {
		value = string(runes[:500]) + "..."
	}
	return value
}
