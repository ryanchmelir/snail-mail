package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/ssh"
	wishtea "github.com/charmbracelet/wish/bubbletea"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
)

type step int

const (
	stepWelcome step = iota
	stepFrom
	stepTo
	stepAddress
	stepBody
	stepPreview
	stepReview
	stepSent
)

type Model struct {
	r *lipgloss.Renderer

	width  int
	height int

	step        step
	previewPage int

	fromName textinput.Model
	toName   textinput.Model
	address  textarea.Model
	body     textarea.Model

	userID          domain.UserID
	sessionLabel    string
	draftID         domain.DraftID
	draftService    *app.DraftService
	checkoutService *app.CheckoutService
	sendReview      app.SendReview
	checkoutReview  app.CheckoutReview
	autosaveStatus  string
	checkoutStatus  string
}

type Option func(*Model)

func WithSessionIdentity(identity app.SessionIdentity) Option {
	return func(m *Model) {
		m.userID = identity.User.ID
		if identity.NewUser {
			m.sessionLabel = fmt.Sprintf("acct %s linked", identity.User.ID)
			return
		}
		m.sessionLabel = fmt.Sprintf("acct %s", identity.User.ID)
	}
}

func WithDraftService(service *app.DraftService) Option {
	return func(m *Model) {
		m.draftService = service
	}
}

func WithCheckoutService(service *app.CheckoutService) Option {
	return func(m *Model) {
		m.checkoutService = service
	}
}

func NewModel(s ssh.Session, opts ...Option) *Model {
	return newModel(wishtea.MakeRenderer(s), opts...)
}

func newModel(r *lipgloss.Renderer, opts ...Option) *Model {
	if r == nil {
		r = lipgloss.DefaultRenderer()
	}

	inp := func(ph string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.Prompt = ""
		ti.TextStyle = r.NewStyle()
		ti.PlaceholderStyle = r.NewStyle().Foreground(lipgloss.Color("241"))
		ti.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("229"))
		return ti
	}

	addr := textarea.New()
	addr.Placeholder = "123 Main St\nCity, ST 12345"
	addr.Prompt = ""
	addr.ShowLineNumbers = false
	addr.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("229"))
	addr.FocusedStyle.CursorLine = r.NewStyle().Background(lipgloss.Color("236"))
	addr.KeyMap.InsertNewline.SetEnabled(true)

	body := textarea.New()
	body.Placeholder = "Write your letter…"
	body.Prompt = ""
	body.ShowLineNumbers = false
	body.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("229"))
	body.FocusedStyle.CursorLine = r.NewStyle().Background(lipgloss.Color("236"))
	body.KeyMap.InsertNewline.SetEnabled(true)

	m := &Model{
		r:               r,
		step:            stepWelcome,
		fromName:        inp("Ada Lovelace"),
		toName:          inp("Grace Hopper"),
		address:         addr,
		body:            body,
		checkoutService: app.NewCheckoutService(app.DefaultPricingPolicy(), app.NewFakePaymentProvider()),
	}
	for _, opt := range opts {
		opt(m)
	}
	return m
}

func (m *Model) Init() tea.Cmd {
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		switch {
		case key == "ctrl+c":
			return m, tea.Quit
		case key == "q" && m.qQuits():
			return m, tea.Quit
		}

		if m.step == stepPreview {
			switch key {
			case "right", "l", "pgdown":
				m.movePreviewPage(1)
				return m, nil
			case "left", "h", "pgup":
				m.movePreviewPage(-1)
				return m, nil
			}
		}

		// Global navigation (paged wizard).
		switch key {
		case "esc":
			m.back()
			return m, nil
		case "enter":
			if m.step == stepSent {
				return m, tea.Quit
			}
			// Enter on text inputs moves forward; for textareas, Enter inserts newline.
			if m.step == stepFrom || m.step == stepTo || m.step == stepWelcome || m.step == stepPreview {
				m.next()
				return m, nil
			}
		case "ctrl+n":
			m.next()
			return m, nil
		case "ctrl+p":
			m.back()
			return m, nil
		case "ctrl+s":
			switch m.step {
			case stepPreview:
				if !m.draftPreview().Complete() {
					return m, nil
				}
				m.sendReview = m.buildSendReview()
				m.checkoutStatus = ""
				m.step = stepReview
				return m, nil
			case stepReview:
				review, err := m.checkoutService.CreatePaymentIntentForUser(
					context.Background(),
					m.userID,
					m.checkoutIdempotencyKey(),
					m.draftInput(),
				)
				if err != nil {
					m.checkoutStatus = "checkout failed"
					return m, nil
				}
				m.checkoutReview = review
				m.checkoutStatus = ""
				m.step = stepSent
				return m, nil
			}
		}
	}

	// Delegate input to the active control only (keeps rendering stable).
	switch m.step {
	case stepFrom:
		m.fromName, cmd = m.fromName.Update(msg)
	case stepTo:
		m.toName, cmd = m.toName.Update(msg)
	case stepAddress:
		m.address, cmd = m.address.Update(msg)
	case stepBody:
		m.body, cmd = m.body.Update(msg)
	}
	if _, ok := msg.(tea.KeyMsg); ok && m.editing() {
		m.saveDraft()
	}
	return m, cmd
}

func (m *Model) View() string {
	title := m.r.NewStyle().Bold(true).Render("snail-mail")
	sub := m.r.NewStyle().Foreground(lipgloss.Color("241")).Render("ssh → physical mail (prototype)")

	muted := m.r.NewStyle().Foreground(lipgloss.Color("244"))
	box := m.r.NewStyle().
		Border(lipgloss.RoundedBorder()).
		Padding(0, 1).
		BorderForeground(lipgloss.Color("238"))

	header := lipgloss.JoinVertical(lipgloss.Left, title, sub, m.stepper())
	if session := m.sessionText(); session != "" {
		header = lipgloss.JoinVertical(lipgloss.Left, title, sub, session, m.stepper())
	}
	footer := muted.Render(m.statusText())

	page := lipgloss.JoinVertical(lipgloss.Left, header, "", m.viewBody(box), "", footer)
	if m.height > 0 {
		page = m.r.NewStyle().Height(m.height).MaxHeight(m.height).Render(page)
	}
	return page + "\n"
}

func (m *Model) viewBody(box lipgloss.Style) string {
	switch m.step {
	case stepWelcome:
		return box.Render("Welcome.\n\nCompose and send real mail from an SSH session.\n\nPress Enter to start.")
	case stepFrom:
		return box.Render(m.fromName.View())
	case stepTo:
		return box.Render(m.toName.View())
	case stepAddress:
		return box.Render(m.address.View())
	case stepBody:
		return box.Render(m.body.View())
	case stepPreview:
		return box.Render(m.previewText())
	case stepReview:
		return box.Render(m.reviewText())
	case stepSent:
		return box.Render(m.sentText())
	default:
		return ""
	}
}

func (m *Model) statusText() string {
	prefix := ""
	if m.autosaveStatus != "" && m.editing() {
		prefix = m.autosaveStatus + " • "
	}

	switch m.step {
	case stepWelcome:
		return "enter start • q quit"
	case stepFrom:
		return prefix + "enter next • ctrl+c quit"
	case stepTo:
		return prefix + "enter next • esc back • ctrl+c quit"
	case stepAddress, stepBody:
		return prefix + "ctrl+n next • esc back • ctrl+c quit"
	case stepPreview:
		if !m.draftPreview().Complete() {
			return "left/right page • esc edit • complete missing fields • q quit"
		}
		return "left/right page • ctrl+s review • esc edit • q quit"
	case stepReview:
		return "ctrl+s confirm • esc preview • q quit"
	case stepSent:
		return "enter close • q quit"
	default:
		return "ctrl+c quit"
	}
}

func (m *Model) qQuits() bool {
	return m.step == stepWelcome || m.step == stepPreview || m.step == stepReview || m.step == stepSent
}

func (m *Model) editing() bool {
	return m.step == stepFrom || m.step == stepTo || m.step == stepAddress || m.step == stepBody
}

func (m *Model) sessionText() string {
	var parts []string
	if m.sessionLabel != "" {
		parts = append(parts, m.sessionLabel)
	}
	if m.autosaveStatus != "" && !m.editing() {
		parts = append(parts, m.autosaveStatus)
	}
	return strings.Join(parts, " • ")
}

func (m *Model) next() {
	switch m.step {
	case stepWelcome:
		m.step = stepFrom
		m.fromName.Focus()
	case stepFrom:
		m.step = stepTo
		m.fromName.Blur()
		m.toName.Focus()
	case stepTo:
		m.step = stepAddress
		m.toName.Blur()
		m.address.Focus()
	case stepAddress:
		m.step = stepBody
		m.address.Blur()
		m.body.Focus()
	case stepBody:
		m.step = stepPreview
		m.previewPage = 0
		m.body.Blur()
	case stepPreview:
		// require explicit send
	case stepReview:
		// require explicit confirmation
	case stepSent:
		// handled directly by Update so the copy and behavior stay aligned.
	}
}

func (m *Model) previewText() string {
	review := m.buildSendReview()
	preview := review.Preview
	artifact := preview.Artifact
	previewLines := render.PreviewPageLines(artifact, m.previewPage, m.previewLineLimit(preview))
	text := fmt.Sprintf(
		"From: %s\nTo:   %s\nAddr:\n%s\n\nArtifact:\nFormat: %s\nPages:  %d\nWords:  %d\nBytes:  %d\nHash:   %s\nPrice:  %s\n\nPrint preview:\n%s",
		preview.DisplayFromName(),
		preview.DisplayToName(),
		preview.DisplayAddressBlock(),
		artifact.Format,
		artifact.PageCount,
		artifact.WordCount,
		artifact.ByteCount,
		shortHash(artifact.ContentHash),
		review.Quote.Total.Display(),
		strings.Join(previewLines, "\n"),
	)
	if !preview.Complete() {
		text += "\n\nMissing: " + preview.MissingSummary()
	}
	return text
}

func (m *Model) draftPreview() app.DraftPreview {
	return app.BuildDraftPreview(m.draftInput())
}

func (m *Model) draftInput() app.DraftInput {
	return app.DraftInput{
		FromName: m.fromName.Value(),
		ToName:   m.toName.Value(),
		Address:  m.address.Value(),
		Body:     m.body.Value(),
	}
}

func (m *Model) buildSendReview() app.SendReview {
	return m.checkoutService.BuildReview(m.draftInput())
}

func (m *Model) reviewText() string {
	review := m.sendReview
	if review.Preview.Letter.Body == "" && review.Preview.Letter.FromName == "" {
		review = m.buildSendReview()
	}

	text := fmt.Sprintf(
		"Review\n\nTo:     %s\nPages:  %d\nPrice:  %s\nHash:   %s\n\nPayment: provider checkout\n",
		review.Preview.DisplayToName(),
		review.Quote.PageCount,
		review.Quote.Total.Display(),
		shortHash(review.Preview.Artifact.ContentHash),
	)
	if m.checkoutStatus != "" {
		text += "\n" + m.checkoutStatus
	}
	return text
}

func (m *Model) sentText() string {
	intent := m.checkoutReview.PaymentIntent
	if intent.ID == "" {
		return "Payment intent unavailable.\n\nSend is still stubbed."
	}
	provider := intent.Provider
	if provider == "" {
		provider = "unknown"
	}
	text := fmt.Sprintf(
		"Payment intent ready (%s).\n\nIntent: %s\nAmount: %s\nStatus: %s\n\nSend is still stubbed.",
		provider,
		intent.ID,
		intent.Amount.Display(),
		intent.Status,
	)
	if m.checkoutReview.StoredPaymentIntent.ID != "" {
		text += fmt.Sprintf("\n\nStored: %s", m.checkoutReview.StoredPaymentIntent.ID)
	}
	if intent.CheckoutURL != "" {
		text += fmt.Sprintf("\n\nPay: %s", intent.CheckoutURL)
	}
	return text
}

func shortHash(hash string) string {
	if len(hash) <= 19 {
		return hash
	}
	return hash[:19]
}

func (m *Model) previewLineLimit(preview app.DraftPreview) int {
	if m.height <= 0 {
		return 14
	}

	addressLines := 1
	if !preview.Letter.ToAddress.Empty() {
		addressLines = len(preview.Letter.ToAddress.Lines())
	}

	fixedPreviewLines := 12 + addressLines
	if !preview.Complete() {
		fixedPreviewLines += 2
	}
	chromeLines := 8
	available := m.height - fixedPreviewLines - chromeLines
	return clamp(available, 2, 14)
}

func (m *Model) checkoutIdempotencyKey() string {
	review := m.sendReview
	if review.Preview.Artifact.ContentHash == "" {
		review = m.buildSendReview()
	}
	return app.DefaultCheckoutIdempotencyKey(m.userID, review.Preview.Artifact.ContentHash)
}

func (m *Model) movePreviewPage(delta int) {
	artifact := m.draftPreview().Artifact
	if len(artifact.Pages) == 0 {
		m.previewPage = 0
		return
	}
	m.previewPage = clamp(m.previewPage+delta, 0, len(artifact.Pages)-1)
}

func (m *Model) saveDraft() {
	if m.draftService == nil || m.userID == "" || !m.hasDraftContent() {
		return
	}

	draft, err := m.draftService.SaveDraft(context.Background(), m.userID, m.draftID, app.DraftInput{
		FromName: m.fromName.Value(),
		ToName:   m.toName.Value(),
		Address:  m.address.Value(),
		Body:     m.body.Value(),
	})
	if err != nil {
		m.autosaveStatus = "autosave failed"
		return
	}

	m.draftID = draft.ID
	m.autosaveStatus = "autosaved " + string(draft.ID)
}

func (m *Model) hasDraftContent() bool {
	return strings.TrimSpace(m.fromName.Value()) != "" ||
		strings.TrimSpace(m.toName.Value()) != "" ||
		strings.TrimSpace(m.address.Value()) != "" ||
		strings.TrimSpace(m.body.Value()) != ""
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (m *Model) back() {
	switch m.step {
	case stepTo:
		m.step = stepFrom
		m.toName.Blur()
		m.fromName.Focus()
	case stepAddress:
		m.step = stepTo
		m.address.Blur()
		m.toName.Focus()
	case stepBody:
		m.step = stepAddress
		m.body.Blur()
		m.address.Focus()
	case stepPreview:
		m.step = stepBody
		m.body.Focus()
	case stepReview:
		m.step = stepPreview
	case stepSent:
		m.step = stepReview
	default:
	}
}

func (m *Model) resize() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	// box has 2 border columns + 2 padding columns = 4; leave 2 cols margin
	boxInner := clamp(m.width-6, 20, 120)
	m.fromName.Width = boxInner
	m.toName.Width = boxInner
	m.address.SetWidth(boxInner)
	m.body.SetWidth(boxInner)

	// Estimate chrome: header (3) + blank lines (2) + footer (1) ~= 6
	contentH := clamp(m.height-6, 4, 10_000)
	// Address smaller than body.
	m.address.SetHeight(clamp(min(6, contentH), 3, 6))
	m.body.SetHeight(clamp(contentH, 6, 24))
}

func (m *Model) stepper() string {
	steps := []string{"welcome", "from", "to", "address", "body", "preview", "review", "send"}
	active := int(m.step)

	var parts []string
	for i, s := range steps {
		if i == active {
			parts = append(parts, m.r.NewStyle().Bold(true).Render("["+s+"]"))
		} else {
			parts = append(parts, m.r.NewStyle().Foreground(lipgloss.Color("242")).Render(s))
		}
	}
	return strings.Join(parts, "  ")
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
