package app

import (
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
)

type DraftInput struct {
	FromName     string
	ContactEmail string
	ToName       string
	Address      string
	Body         string
	BodyFormat   render.InputFormat
}

type DraftPreview struct {
	Letter        domain.Letter
	Artifact      render.Artifact
	BodyFormat    render.InputFormat
	InputWarnings []string
	MissingFields []string
}

func BuildDraftPreview(input DraftInput) DraftPreview {
	body := render.PrepareBody(input.Body, input.BodyFormat)
	letter := domain.NewLetterDraft(
		input.FromName,
		input.ToName,
		domain.NewAddress(input.Address),
		body.Body,
	)
	letter.CreatedAt = time.Now().UTC()

	var missing []string
	if letter.FromName == "" {
		missing = append(missing, "from name")
	}
	if letter.ToName == "" {
		missing = append(missing, "recipient name")
	}
	if letter.ToAddress.Empty() {
		missing = append(missing, "recipient address")
	}
	if letter.Body == "" {
		missing = append(missing, "letter body")
	}

	return DraftPreview{
		Letter:        letter,
		Artifact:      render.RenderPDFLetter(letter, render.PDFOptions{}),
		BodyFormat:    body.Format,
		InputWarnings: body.Warnings,
		MissingFields: missing,
	}
}

func (p DraftPreview) Complete() bool {
	return len(p.MissingFields) == 0
}

func (p DraftPreview) MissingSummary() string {
	return strings.Join(p.MissingFields, ", ")
}

func (p DraftPreview) DisplayFromName() string {
	if p.Letter.FromName == "" {
		return "(missing)"
	}
	return p.Letter.FromName
}

func (p DraftPreview) DisplayToName() string {
	if p.Letter.ToName == "" {
		return "(missing)"
	}
	return p.Letter.ToName
}

func (p DraftPreview) DisplayAddressBlock() string {
	if p.Letter.ToAddress.Empty() {
		return "(missing)"
	}
	return p.Letter.ToAddress.String()
}

func (p DraftPreview) DisplayBody() string {
	if p.Letter.Body == "" {
		return "(empty)"
	}
	return p.Letter.Body
}
