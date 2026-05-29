package app

import (
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
)

type DraftInput struct {
	FromName string
	ToName   string
	Address  string
	Body     string
}

type DraftPreview struct {
	Letter        domain.Letter
	Artifact      render.Artifact
	MissingFields []string
}

func BuildDraftPreview(input DraftInput) DraftPreview {
	letter := domain.NewLetterDraft(
		input.FromName,
		input.ToName,
		domain.NewAddress(input.Address),
		input.Body,
	)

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
