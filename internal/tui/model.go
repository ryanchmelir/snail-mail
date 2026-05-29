package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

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
	stepAccount
)

type launchReadyMsg struct{}
type paymentStatusTickMsg struct{}

type paymentStatusLoadedMsg struct {
	view app.PaymentStatusView
	err  error
}

type Model struct {
	r *lipgloss.Renderer

	width  int
	height int

	showSplash bool

	step           step
	returnStep     step
	previewPage    int
	previewScroll  int
	senderField    int
	recipientField int

	fromName     textinput.Model
	receiptEmail textinput.Model
	toName       textinput.Model
	address      textarea.Model
	body         textarea.Model

	userID          domain.UserID
	sessionLabel    string
	draftID         domain.DraftID
	draftService    *app.DraftService
	checkoutService *app.CheckoutService
	paymentStatuses *app.PaymentStatusService
	contactService  *app.ContactService
	sendReview      app.SendReview
	checkoutReview  app.CheckoutReview
	paymentStatus   app.PaymentStatusView
	accountPayments []app.PaymentStatusView
	accountContacts []domain.Contact
	accountStatus   string
	autosaveStatus  string
	checkoutStatus  string
}

type Option func(*Model)

func WithSessionIdentity(identity app.SessionIdentity) Option {
	return func(m *Model) {
		m.userID = identity.User.ID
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

func WithPaymentStatusService(service *app.PaymentStatusService) Option {
	return func(m *Model) {
		m.paymentStatuses = service
	}
}

func WithContactService(service *app.ContactService) Option {
	return func(m *Model) {
		m.contactService = service
	}
}

func NewModel(s ssh.Session, opts ...Option) *Model {
	m := newModel(wishtea.MakeRenderer(s), opts...)
	m.showSplash = true
	return m
}

func newModel(r *lipgloss.Renderer, opts ...Option) *Model {
	if r == nil {
		r = lipgloss.DefaultRenderer()
	}

	inp := func(ph string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.Prompt = "> "
		ti.TextStyle = r.NewStyle()
		ti.PlaceholderStyle = r.NewStyle().Foreground(lipgloss.Color("241"))
		ti.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("51"))
		return ti
	}

	addr := textarea.New()
	addr.Placeholder = "123 Main St\nCity, ST 12345"
	addr.Prompt = "> "
	addr.ShowLineNumbers = false
	addr.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("51"))
	addr.FocusedStyle.CursorLine = r.NewStyle().Background(lipgloss.Color("235"))
	addr.KeyMap.InsertNewline.SetEnabled(true)

	body := textarea.New()
	body.Placeholder = "Write your letter…"
	body.Prompt = ""
	body.ShowLineNumbers = false
	body.Cursor.Style = r.NewStyle().Foreground(lipgloss.Color("51"))
	body.FocusedStyle.CursorLine = r.NewStyle().Background(lipgloss.Color("235"))
	body.KeyMap.InsertNewline.SetEnabled(true)

	m := &Model{
		r:               r,
		step:            stepWelcome,
		returnStep:      stepWelcome,
		fromName:        inp("Ada Lovelace"),
		receiptEmail:    inp("ada@example.com"),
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
	if m.showSplash {
		return tea.Tick(650*time.Millisecond, func(time.Time) tea.Msg {
			return launchReadyMsg{}
		})
	}
	return nil
}

func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd

	switch msg := msg.(type) {
	case launchReadyMsg:
		m.showSplash = false
		return m, nil
	case paymentStatusTickMsg:
		if m.step == stepSent && m.paymentStatus.Refreshable {
			return m, m.refreshPaymentStatusCmd()
		}
		return m, nil
	case paymentStatusLoadedMsg:
		if msg.err != nil {
			m.checkoutStatus = "payment status unavailable"
			return m, nil
		}
		m.applyPaymentStatus(msg.view)
		m.refreshAccount()
		if msg.view.Refreshable {
			return m, m.paymentStatusTickCmd()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		m.clampPreviewScroll()
		return m, nil
	case tea.KeyMsg:
		key := msg.String()
		switch {
		case key == "ctrl+c":
			return m, tea.Quit
		case key == "q" && m.qQuits():
			return m, tea.Quit
		}

		if m.showSplash {
			m.showSplash = false
			return m, nil
		}

		if !m.editing() {
			switch key {
			case "w":
				m.openWrite()
				return m, nil
			case "a":
				m.openAccount()
				return m, nil
			case "c":
				return m, m.openCheckout()
			}
		}

		if m.step == stepSent && key == "r" {
			return m, m.refreshPaymentStatusCmd()
		}

		if m.step == stepPreview {
			switch key {
			case "right", "l":
				m.movePreviewPage(1)
				return m, nil
			case "left", "h":
				m.movePreviewPage(-1)
				return m, nil
			case "down", "j":
				m.scrollPreview(1)
				return m, nil
			case "up", "k":
				m.scrollPreview(-1)
				return m, nil
			case "pgdown":
				m.scrollPreview(m.previewViewportHeight())
				return m, nil
			case "pgup":
				m.scrollPreview(-m.previewViewportHeight())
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
			if m.step == stepFrom || (m.step == stepTo && m.recipientField == 0) || m.step == stepWelcome || m.step == stepPreview {
				m.next()
				return m, nil
			}
		case "tab":
			m.next()
			return m, nil
		case "shift+tab":
			m.back()
			return m, nil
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
				m.returnStep = stepPreview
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
				m.applyStoredPayment(review)
				m.step = stepSent
				return m, tea.Batch(m.refreshPaymentStatusCmd(), m.paymentStatusTickCmd())
			}
		}
	}

	// Delegate input to the active control only (keeps rendering stable).
	switch m.step {
	case stepFrom:
		if m.senderField == 1 {
			m.receiptEmail, cmd = m.receiptEmail.Update(msg)
		} else {
			m.fromName, cmd = m.fromName.Update(msg)
		}
	case stepTo:
		if m.recipientField == 1 {
			m.address, cmd = m.address.Update(msg)
		} else {
			m.toName, cmd = m.toName.Update(msg)
		}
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
	if m.showSplash {
		return m.centerInTerminal(m.splashView()) + "\n"
	}

	return m.centerInTerminal(m.appShell()) + "\n"
}

func (m *Model) appShell() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.navBar(),
		m.contextBar(),
		"",
		m.fitHeight(m.viewBody(), m.contentHeight()),
		"",
		m.promoLine(),
		m.ruleLine(),
		m.footerBar(),
	)
}

func (m *Model) viewBody() string {
	switch m.step {
	case stepWelcome:
		return m.welcomeView()
	case stepFrom:
		return m.senderView()
	case stepTo:
		return m.recipientView()
	case stepAddress:
		return m.recipientView()
	case stepBody:
		return m.letterView()
	case stepPreview:
		return m.previewText()
	case stepReview:
		return m.reviewText()
	case stepSent:
		return m.sentText()
	case stepAccount:
		return m.accountText()
	default:
		return ""
	}
}

func (m *Model) statusText() string {
	prefix := ""
	if m.autosaveStatus != "" && m.editing() {
		prefix = "saved • "
	}

	switch m.step {
	case stepWelcome:
		return "enter start • q quit"
	case stepFrom:
		return prefix + "enter next • ctrl+c quit • tab next field"
	case stepTo:
		if m.recipientField == 1 {
			return prefix + "tab letter • enter newline • esc back • ctrl+c quit"
		}
		return prefix + "tab address • enter address • esc back • ctrl+c quit"
	case stepAddress, stepBody:
		return prefix + "tab next • ctrl+n next • esc back • ctrl+c quit"
	case stepPreview:
		if !m.draftPreview().Complete() {
			return m.previewStatusPrefix() + " • esc edit • complete missing fields • q quit"
		}
		return m.previewStatusPrefix() + " • ctrl+s review • esc edit • q quit"
	case stepReview:
		return "ctrl+s confirm • esc preview • q quit"
	case stepSent:
		if m.paymentStatus.Refreshable {
			return "r refresh • enter close • q quit"
		}
		return "enter close • q quit"
	case stepAccount:
		return "esc back • w write • c checkout • q quit"
	default:
		return "ctrl+c quit"
	}
}

func (m *Model) qQuits() bool {
	return m.step == stepWelcome || m.step == stepPreview || m.step == stepReview || m.step == stepSent || m.step == stepAccount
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
		m.senderField = 0
		m.fromName.Focus()
	case stepFrom:
		if m.senderField == 0 {
			m.senderField = 1
			m.fromName.Blur()
			m.receiptEmail.Focus()
			return
		}
		m.step = stepTo
		m.senderField = 0
		m.receiptEmail.Blur()
		m.recipientField = 0
		m.toName.Focus()
	case stepTo:
		if m.recipientField == 0 {
			m.recipientField = 1
			m.toName.Blur()
			m.address.Focus()
			return
		}
		m.step = stepBody
		m.recipientField = 0
		m.address.Blur()
		m.body.Focus()
	case stepAddress:
		m.step = stepBody
		m.address.Blur()
		m.body.Focus()
	case stepBody:
		m.step = stepPreview
		m.previewPage = 0
		m.previewScroll = 0
		m.body.Blur()
	case stepPreview:
		// require explicit send
	case stepReview:
		// require explicit confirmation
	case stepSent:
		// handled directly by Update so the copy and behavior stay aligned.
	}
}

func (m *Model) welcomeView() string {
	review := m.buildSendReview()
	status := "empty draft"
	if m.hasDraftContent() {
		status = "draft in progress"
	}
	if review.Preview.Complete() {
		status = "ready for review"
	}
	lead := "Real mail, sent like code."
	if m.width > 0 && m.appWidth() < 58 {
		lead = "Real mail."
	}
	sub := "Preview, approve, pay from SSH."
	if m.width > 0 && m.appWidth() < 58 {
		sub = "Preview, approve, pay."
	}

	return m.joinPanels(
		m.panel("write", lipgloss.JoinVertical(
			lipgloss.Left,
			m.r.NewStyle().Bold(true).Render(lead),
			m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(sub),
			"",
			m.kv("draft", status),
			m.kv("pages", fmt.Sprintf("%d", review.Quote.PageCount)),
			m.kv("total", review.Quote.Total.Display()),
		)),
		m.panel("account", lipgloss.JoinVertical(
			lipgloss.Left,
			m.kv("identity", m.accountLabel()),
			m.kv("autosave", m.valueOr(m.autosaveStatus, "idle")),
			m.kv("draft id", m.valueOr(string(m.draftID), "none")),
		)),
	)
}

func (m *Model) splashView() string {
	return lipgloss.JoinVertical(
		lipgloss.Center,
		m.r.NewStyle().Bold(true).Render("stamps.sh"),
		m.r.NewStyle().Foreground(lipgloss.Color("244")).Render("real mail, sent like code"),
	)
}

func (m *Model) centerInTerminal(content string) string {
	if m.width <= 0 || m.height <= 0 {
		return content
	}

	content = strings.TrimRight(content, "\n")
	lines := strings.Split(content, "\n")
	contentWidth := 0
	for _, line := range lines {
		contentWidth = max(contentWidth, lipgloss.Width(line))
	}

	leftPad := 0
	if contentWidth < m.width {
		leftPad = (m.width - contentWidth) / 2
	}
	topPad := 0
	if len(lines) < m.height {
		topPad = (m.height - len(lines)) / 2
	}

	padded := make([]string, 0, topPad+len(lines))
	for i := 0; i < topPad; i++ {
		padded = append(padded, "")
	}
	prefix := strings.Repeat(" ", leftPad)
	for _, line := range lines {
		padded = append(padded, prefix+line)
	}
	for len(padded) < m.height {
		padded = append(padded, "")
	}
	return strings.Join(padded, "\n")
}

func (m *Model) senderView() string {
	left := m.panel("sender", lipgloss.JoinVertical(
		lipgloss.Left,
		m.fieldView("name", m.fromName.View(), m.senderField == 0),
		"",
		m.fieldView("receipt email", m.receiptEmail.View(), m.senderField == 1),
	))
	right := m.panel("return", lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("address", "not set"),
		m.kv("archive", "draft autosave"),
		m.kv("receipt", m.valueOr(m.receiptEmail.Value(), "optional")),
	))
	return m.joinPanels(left, right)
}

func (m *Model) recipientView() string {
	left := m.panel("recipient", lipgloss.JoinVertical(
		lipgloss.Left,
		m.fieldView("name", m.toName.View(), m.recipientField == 0 && m.step != stepAddress),
		"",
		m.fieldView("address", m.address.View(), m.recipientField == 1 || m.step == stepAddress),
	))
	right := m.panel("mail", lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("country", "US"),
		m.kv("service", "USPS-compatible"),
		m.kv("validation", "before payment"),
	))
	return m.joinPanels(left, right)
}

func (m *Model) letterView() string {
	editor := m.r.NewStyle().
		Border(lipgloss.Border{Left: "│"}).
		BorderForeground(lipgloss.Color("51")).
		PaddingLeft(1).
		Width(m.appWidth() - 2).
		Render(m.body.View())
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.r.NewStyle().Bold(true).Render("letter"),
		m.r.NewStyle().Foreground(lipgloss.Color("244")).Render("plain text rendered to an immutable print preview"),
		"",
		editor,
	)
}

func (m *Model) fieldView(label, control string, focused bool) string {
	borderColor := lipgloss.Color("238")
	labelStyle := m.r.NewStyle().Foreground(lipgloss.Color("244"))
	if focused {
		borderColor = lipgloss.Color("51")
		labelStyle = labelStyle.Foreground(lipgloss.Color("15")).Bold(true)
	}
	return m.r.NewStyle().
		Border(lipgloss.Border{Left: "│"}).
		BorderForeground(borderColor).
		PaddingLeft(1).
		Render(lipgloss.JoinVertical(
			lipgloss.Left,
			labelStyle.Render(label),
			m.r.NewStyle().Foreground(lipgloss.Color("15")).Render(control),
		))
}

func (m *Model) previewText() string {
	review := m.buildSendReview()
	preview := review.Preview
	artifact := preview.Artifact
	summaryLines := m.previewSummaryLines(preview, artifact, review.Quote.Total.Display())
	summary := lipgloss.JoinVertical(lipgloss.Left, summaryLines...)
	stacked := m.previewStacked()
	previewLines := m.previewViewportLines(artifact, renderedLineCount(summaryLines), stacked)
	previewTitle := "Print preview: " + m.previewPageLabel(artifact)
	if label := m.previewScrollLabel(artifact, len(previewLines)); label != "" {
		previewTitle += " • " + label
	}

	text := lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.panel("approval", summary),
		m.gap(),
		m.panel(previewTitle, strings.Join(previewLines, "\n")),
	)
	if stacked {
		text = lipgloss.JoinVertical(
			lipgloss.Left,
			m.widePanel("approval", summary),
			"",
			m.widePanel(previewTitle, strings.Join(previewLines, "\n")),
		)
	}
	if !preview.Complete() && !m.compactPreview() {
		text += "\n\nMissing: " + preview.MissingSummary()
	}
	return text
}

func (m *Model) previewSummaryLines(preview app.DraftPreview, artifact render.Artifact, price string) []string {
	lines := []string{
		m.kv("From", preview.DisplayFromName()),
		m.kv("To", preview.DisplayToName()),
		m.kv("Addr", preview.DisplayAddressBlock()),
		"",
		"Artifact:",
		m.kv("Format", artifact.Format),
		m.kv("Pages", fmt.Sprintf("%d", artifact.PageCount)),
		m.kv("Words", fmt.Sprintf("%d", artifact.WordCount)),
		m.kv("Bytes", fmt.Sprintf("%d", artifact.ByteCount)),
		m.kv("Hash", shortHash(artifact.ContentHash)),
		m.kv("Price", price),
	}
	if !m.compactPreview() {
		return lines
	}

	lines = []string{
		m.kv("To", preview.DisplayToName()),
		m.kv("Addr", preview.DisplayAddressBlock()),
		m.kv("Pages", fmt.Sprintf("%d", artifact.PageCount)),
		m.kv("Price", price),
		m.kv("Hash", shortHash(artifact.ContentHash)),
	}
	if !preview.Complete() {
		lines = append(lines, m.kv("Missing", preview.MissingSummary()))
	}
	return lines
}

func (m *Model) previewStacked() bool {
	return m.appWidth() < 76
}

func (m *Model) previewViewportLines(artifact render.Artifact, summaryLineCount int, stacked bool) []string {
	lines := m.previewFullPageLines(artifact)
	if len(lines) == 0 {
		return nil
	}
	limit := m.previewViewportHeightFor(summaryLineCount, stacked)
	maxScroll := max(0, len(lines)-limit)
	start := clamp(m.previewScroll, 0, maxScroll)
	end := clamp(start+limit, start, len(lines))
	return lines[start:end]
}

func (m *Model) previewFullPageLines(artifact render.Artifact) []string {
	if len(artifact.Pages) == 0 {
		return nil
	}
	pageIndex := clamp(m.previewPage, 0, len(artifact.Pages)-1)
	page := artifact.Pages[pageIndex]
	lines := []string{fmt.Sprintf("--- page %d/%d ---", page.Number, artifact.PageCount)}
	for _, line := range page.Lines {
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	return lines
}

func (m *Model) previewViewportHeightFor(summaryLineCount int, stacked bool) int {
	if stacked {
		return clamp(m.contentHeight()-summaryLineCount-3, 1, m.contentHeight())
	}
	return clamp(m.contentHeight()-1, 1, m.contentHeight())
}

func (m *Model) previewViewportHeight() int {
	review := m.buildSendReview()
	summaryLines := m.previewSummaryLines(review.Preview, review.Preview.Artifact, review.Quote.Total.Display())
	return m.previewViewportHeightFor(renderedLineCount(summaryLines), m.previewStacked())
}

func (m *Model) previewScrollLabel(artifact render.Artifact, visible int) string {
	lines := m.previewFullPageLines(artifact)
	if len(lines) == 0 || len(lines) <= visible {
		return ""
	}
	scroll := clamp(m.previewScroll, 0, max(0, len(lines)-visible))
	start := scroll + 1
	end := clamp(scroll+visible, start, len(lines))
	return fmt.Sprintf("lines %d-%d/%d", start, end, len(lines))
}

func (m *Model) previewPageLabel(artifact render.Artifact) string {
	if len(artifact.Pages) == 0 {
		return "page 1/1"
	}
	pageIndex := clamp(m.previewPage, 0, len(artifact.Pages)-1)
	return fmt.Sprintf("page %d/%d", artifact.Pages[pageIndex].Number, artifact.PageCount)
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

	text := m.widePanel("Review", lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("To", review.Preview.DisplayToName()),
		m.kv("Pages", fmt.Sprintf("%d", review.Quote.PageCount)),
		m.kv("Price", review.Quote.Total.Display()),
		m.kv("Hash", shortHash(review.Preview.Artifact.ContentHash)),
		"",
		m.kv("Payment", "provider checkout"),
		m.r.NewStyle().Foreground(lipgloss.Color("244")).Render("Hosted payment keeps card data outside the SSH session."),
	),
	)
	if m.checkoutStatus != "" {
		text += "\n" + m.checkoutStatus
	}
	return text
}

func (m *Model) sentText() string {
	intent := m.currentPaymentIntent()
	statusView := m.paymentStatus
	if intent.ID == "" && statusView.PaymentIntent.ID == "" {
		return "Payment intent unavailable.\n\nSend is still stubbed."
	}
	provider := intent.Provider
	if provider == "" {
		provider = "unknown"
	}
	status := string(intent.Status)
	if statusView.PaymentIntent.ID != "" {
		status = string(statusView.PaymentIntent.Status)
	}
	lines := []string{
		m.paymentHeadline(),
		"",
		m.kv("Intent", intent.ID),
		m.kv("Amount", intent.Amount.Display()),
		m.kv("Provider", provider),
		m.kv("Status", status),
		"",
		m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(m.paymentNextStep()),
	}
	if statusView.PaymentIntent.ID != "" {
		lines = append(lines, "", m.kv("Stored", string(statusView.PaymentIntent.ID)))
	} else if m.checkoutReview.StoredPaymentIntent.ID != "" {
		lines = append(lines, "", m.kv("Stored", string(m.checkoutReview.StoredPaymentIntent.ID)))
	}
	if checkoutURL := m.displayCheckoutURL(); checkoutURL != "" {
		lines = append(lines, "", "Pay:")
		lines = append(lines, m.wrapHard(checkoutURL, m.appWidth()-4)...)
	}
	if m.checkoutStatus != "" {
		lines = append(lines, "", m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(m.checkoutStatus))
	}
	return m.widePanel("checkout", lipgloss.JoinVertical(
		lipgloss.Left,
		lines...,
	))
}

func (m *Model) accountText() string {
	return m.joinPanels(
		m.panel("mail history", m.mailHistoryText()),
		m.panel("account", lipgloss.JoinVertical(
			lipgloss.Left,
			m.kv("identity", m.accountLabel()),
			m.kv("saved addresses", m.savedAddressSummary()),
			m.kv("autosave", m.valueOr(m.autosaveStatus, "idle")),
			m.kv("draft id", m.valueOr(string(m.draftID), "none")),
			m.valueOr(m.accountStatus, ""),
		)),
	)
}

func (m *Model) currentPaymentIntent() app.PaymentIntent {
	if m.paymentStatus.PaymentIntent.ID != "" {
		return app.PaymentIntentFromDomain(m.paymentStatus.PaymentIntent)
	}
	return m.checkoutReview.PaymentIntent
}

func (m *Model) displayCheckoutURL() string {
	switch m.paymentStatus.State {
	case app.PaymentStatusPaid, app.PaymentStatusFailed, app.PaymentStatusCanceled, app.PaymentStatusExpired:
		return ""
	}
	if m.paymentStatus.ShortCheckoutURL != "" {
		return m.paymentStatus.ShortCheckoutURL
	}
	if m.checkoutReview.Presentation.ShortCheckoutURL != "" {
		return m.checkoutReview.Presentation.ShortCheckoutURL
	}
	if m.checkoutReview.PaymentIntent.ShortCheckoutURL != "" {
		return m.checkoutReview.PaymentIntent.ShortCheckoutURL
	}
	return m.currentPaymentIntent().CheckoutURL
}

func (m *Model) paymentHeadline() string {
	switch m.paymentStatus.State {
	case app.PaymentStatusPaid:
		return "Payment received."
	case app.PaymentStatusProcessing:
		return "Payment processing."
	case app.PaymentStatusFailed:
		return "Payment failed."
	case app.PaymentStatusCanceled:
		return "Payment canceled."
	case app.PaymentStatusExpired:
		return "Checkout link expired."
	default:
		provider := m.currentPaymentIntent().Provider
		if provider == "" {
			provider = "provider"
		}
		return fmt.Sprintf("Waiting for payment (%s).", provider)
	}
}

func (m *Model) paymentNextStep() string {
	switch m.paymentStatus.State {
	case app.PaymentStatusPaid:
		return "Ready for the mailing queue. Lob fulfillment is the next backend slice."
	case app.PaymentStatusProcessing:
		return "We will keep checking until the provider settles this payment."
	case app.PaymentStatusFailed:
		return "Retry can create a fresh checkout attempt, but the terminal action is not wired yet."
	case app.PaymentStatusCanceled:
		return "Retry can create a fresh checkout attempt, but the terminal action is not wired yet."
	case app.PaymentStatusExpired:
		return "Retry can create a fresh checkout attempt, but the terminal action is not wired yet."
	default:
		if m.displayCheckoutURL() != "" {
			return "Open the Checkout URL, then press r here to refresh."
		}
		return "Payment is waiting for provider confirmation."
	}
}

func (m *Model) mailHistoryText() string {
	if m.userID == "" {
		return "connect with an SSH key to keep account history"
	}
	if len(m.accountPayments) == 0 {
		return "no sent mail yet"
	}

	lines := make([]string, 0, min(len(m.accountPayments), 4))
	for i, payment := range m.accountPayments {
		if i >= 4 {
			break
		}
		lines = append(lines, lipgloss.JoinVertical(
			lipgloss.Left,
			m.kv(payment.Letter.ToName, m.paymentStatusLabel(payment)),
			m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(m.paymentSummary(payment)),
		))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) paymentStatusLabel(payment app.PaymentStatusView) string {
	switch payment.State {
	case app.PaymentStatusPaid:
		return "paid"
	case app.PaymentStatusProcessing:
		return "processing"
	case app.PaymentStatusFailed:
		return "failed"
	case app.PaymentStatusCanceled:
		return "canceled"
	default:
		return "waiting"
	}
}

func (m *Model) paymentSummary(payment app.PaymentStatusView) string {
	amount := app.Money{Currency: payment.PaymentIntent.Currency, Cents: payment.PaymentIntent.AmountCents}
	if amount.Currency == "" {
		return string(payment.PaymentIntent.ID)
	}
	return amount.Display() + " • " + string(payment.PaymentIntent.ID)
}

func (m *Model) savedAddressSummary() string {
	if m.userID == "" {
		return "local only"
	}
	if len(m.accountContacts) == 0 {
		return "none"
	}
	names := make([]string, 0, min(len(m.accountContacts), 3))
	for i, contact := range m.accountContacts {
		if i >= 3 {
			break
		}
		names = append(names, contact.Name)
	}
	if len(m.accountContacts) > len(names) {
		names = append(names, fmt.Sprintf("+%d", len(m.accountContacts)-len(names)))
	}
	return strings.Join(names, ", ")
}

func (m *Model) navBar() string {
	active := m.activeTab()
	labels := []struct {
		tab   string
		label string
	}{
		{tab: "brand", label: "stamps.sh"},
		{tab: "write", label: "w write"},
		{tab: "account", label: "a account"},
		{tab: "checkout", label: m.checkoutTabLabel()},
	}

	widths := distribute(m.appWidth()-5, len(labels))
	top := "┌" + strings.Join(repeatRunes("─", widths), "┬") + "┐"
	bottom := "└" + strings.Join(repeatRunes("─", widths), "┴") + "┘"

	cells := make([]string, 0, len(labels))
	for i, item := range labels {
		isActive := item.tab == active
		style := m.r.NewStyle().Width(widths[i]).Align(lipgloss.Center)
		textStyle := m.r.NewStyle().Foreground(lipgloss.Color("244"))
		if item.tab == "brand" {
			textStyle = textStyle.Bold(true).Foreground(lipgloss.Color("15"))
		}
		if isActive {
			textStyle = textStyle.Bold(true).Foreground(lipgloss.Color("51"))
		}
		cells = append(cells, style.Render(textStyle.Render(item.label)))
	}

	border := m.r.NewStyle().Foreground(lipgloss.Color("238"))
	return lipgloss.JoinVertical(
		lipgloss.Left,
		border.Render(top),
		"│"+strings.Join(cells, "│")+"│",
		border.Render(bottom),
	)
}

func (m *Model) contextBar() string {
	left := m.breadcrumbs()
	if session := m.sessionText(); session != "" {
		if lipgloss.Width(left)+lipgloss.Width(session)+4 > m.appWidth() {
			left = m.compactBreadcrumbs()
		}
		if lipgloss.Width(left)+lipgloss.Width(session)+2 <= m.appWidth() {
			spaces := m.appWidth() - lipgloss.Width(left) - lipgloss.Width(session)
			left += strings.Repeat(" ", spaces) + session
		}
	}
	return m.r.NewStyle().
		Width(m.appWidth()).
		Foreground(lipgloss.Color("244")).
		Render(left)
}

func (m *Model) breadcrumbs() string {
	if m.step == stepAccount {
		return strings.Join([]string{"account", "history", "addresses"}, " / ")
	}
	if m.step == stepReview {
		return strings.Join([]string{"write", "preview", "payment", "confirmation"}, " / ")
	}
	if m.step == stepSent {
		return strings.Join([]string{"write", "preview", "payment", "confirmation"}, " / ")
	}

	return strings.Join([]string{"write", "sender", "recipient", "address", "letter", "preview", "payment"}, " / ")
}

func (m *Model) compactBreadcrumbs() string {
	switch m.step {
	case stepAccount:
		return "account"
	case stepReview:
		return "write / payment"
	case stepSent:
		return "write / confirmation"
	}

	switch m.step {
	case stepFrom:
		return "write / sender"
	case stepTo:
		return "write / recipient"
	case stepAddress:
		return "write / address"
	case stepBody:
		return "write / letter"
	case stepPreview:
		return "write / preview"
	default:
		return "write"
	}
}

func (m *Model) promoLine() string {
	return m.r.NewStyle().
		Width(m.appWidth()).
		Align(lipgloss.Center).
		Foreground(lipgloss.Color("244")).
		Render("USPS-compatible mail • rendered before payment")
}

func (m *Model) ruleLine() string {
	return m.r.NewStyle().
		Width(m.appWidth()).
		Foreground(lipgloss.Color("238")).
		Render(strings.Repeat("─", m.appWidth()))
}

func (m *Model) footerBar() string {
	return m.r.NewStyle().
		Width(m.appWidth()).
		Align(lipgloss.Center).
		Foreground(lipgloss.Color("244")).
		Render(m.shortcutText(m.statusText()))
}

func (m *Model) panel(title, body string) string {
	return m.panelWithWidth(title, body, m.panelWidth())
}

func (m *Model) widePanel(title, body string) string {
	return m.panelWithWidth(title, body, clamp(m.appWidth()-4, 36, 108))
}

func (m *Model) panelWithWidth(title, body string, width int) string {
	header := m.r.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Render(title)
	return m.r.NewStyle().
		Width(width).
		Render(lipgloss.JoinVertical(lipgloss.Left, header, body))
}

func (m *Model) shortcutText(text string) string {
	parts := strings.Split(text, " • ")
	for i, part := range parts {
		fields := strings.Fields(part)
		if len(fields) == 0 {
			continue
		}
		key := fields[0]
		label := strings.TrimSpace(strings.TrimPrefix(part, key))
		parts[i] = m.r.NewStyle().Bold(true).Foreground(lipgloss.Color("15")).Render(key)
		if label != "" {
			parts[i] += " " + m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(label)
		}
	}
	return strings.Join(parts, m.r.NewStyle().Foreground(lipgloss.Color("238")).Render(" • "))
}

func (m *Model) joinPanels(left, right string) string {
	if m.appWidth() < 62 {
		return lipgloss.JoinVertical(lipgloss.Left, left, "", right)
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, left, m.gap(), right)
}

func (m *Model) draftSummaryPanel() string {
	review := m.buildSendReview()
	status := "incomplete"
	if review.Preview.Complete() {
		status = "ready"
	}
	return m.panel("draft", lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("status", status),
		m.kv("from", review.Preview.DisplayFromName()),
		m.kv("to", review.Preview.DisplayToName()),
		m.kv("pages", fmt.Sprintf("%d", review.Quote.PageCount)),
		m.kv("total", review.Quote.Total.Display()),
	))
}

func (m *Model) kv(label, value string) string {
	if strings.TrimSpace(value) == "" {
		value = "-"
	}
	key := m.r.NewStyle().Foreground(lipgloss.Color("244")).Render(label + ":")
	return key + " " + value
}

func (m *Model) gap() string {
	return "  "
}

func (m *Model) appWidth() int {
	if m.width <= 0 {
		return 78
	}
	return clamp(m.width-12, 44, 96)
}

func (m *Model) appHeight() int {
	if m.height <= 0 {
		return 40
	}
	target := m.height - 4
	if target < 12 {
		return m.height
	}
	return clamp(target, 18, 28)
}

func (m *Model) contentHeight() int {
	// Navigation, context, spacing, promo, divider, and footer consume 9 rows.
	return clamp(m.appHeight()-9, 1, 24)
}

func (m *Model) panelWidth() int {
	return clamp((m.appWidth()-6)/2, 18, 52)
}

func (m *Model) fitHeight(content string, height int) string {
	content = strings.TrimRight(content, "\n")
	lines := []string{}
	if content != "" {
		lines = strings.Split(content, "\n")
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	for len(lines) < height {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func (m *Model) activeTab() string {
	switch m.step {
	case stepAccount:
		return "account"
	case stepReview, stepSent:
		return "checkout"
	default:
		return "write"
	}
}

func (m *Model) checkoutTabLabel() string {
	intent := m.checkoutReview.PaymentIntent
	if intent.ID != "" {
		if m.appWidth() < 92 {
			return "c checkout [1]"
		}
		return fmt.Sprintf("c checkout %s [1]", intent.Amount.Display())
	}
	if m.sendReview.Preview.Artifact.ContentHash != "" {
		if m.appWidth() < 92 {
			return "c checkout [1]"
		}
		return fmt.Sprintf("c checkout %s [1]", m.sendReview.Quote.Total.Display())
	}
	if m.editing() || !m.draftFieldsComplete() {
		return "c checkout"
	}
	review := m.buildSendReview()
	if m.appWidth() < 92 {
		return "c checkout [1]"
	}
	return fmt.Sprintf("c checkout %s [1]", review.Quote.Total.Display())
}

func (m *Model) accountLabel() string {
	if m.sessionLabel != "" {
		return m.sessionLabel
	}
	return "local session"
}

func (m *Model) valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (m *Model) wrapHard(text string, width int) []string {
	width = clamp(width, 12, 120)
	var lines []string
	for len(text) > width {
		lines = append(lines, text[:width])
		text = text[width:]
	}
	if text != "" {
		lines = append(lines, text)
	}
	return lines
}

func (m *Model) applyStoredPayment(review app.CheckoutReview) {
	if review.StoredPaymentIntent.ID == "" {
		return
	}
	m.applyPaymentStatus(app.BuildPaymentStatusView(review.StoredPaymentIntent, review.Letter))
}

func (m *Model) applyPaymentStatus(view app.PaymentStatusView) {
	m.paymentStatus = view
	m.checkoutReview.StoredPaymentIntent = view.PaymentIntent
	m.checkoutReview.PaymentIntent = app.PaymentIntentFromDomain(view.PaymentIntent)
	m.checkoutReview.Presentation = view.Presentation
	m.checkoutStatus = ""
}

func (m *Model) refreshPaymentStatusCmd() tea.Cmd {
	if m.paymentStatuses == nil {
		return nil
	}
	id := m.currentStoredPaymentID()
	if id == "" {
		return nil
	}
	return func() tea.Msg {
		view, err := m.paymentStatuses.GetPayment(context.Background(), id)
		return paymentStatusLoadedMsg{view: view, err: err}
	}
}

func (m *Model) paymentStatusTickCmd() tea.Cmd {
	if !m.paymentStatus.Refreshable {
		return nil
	}
	return tea.Tick(2*time.Second, func(time.Time) tea.Msg {
		return paymentStatusTickMsg{}
	})
}

func (m *Model) currentStoredPaymentID() domain.PaymentIntentID {
	if m.paymentStatus.PaymentIntent.ID != "" {
		return m.paymentStatus.PaymentIntent.ID
	}
	return m.checkoutReview.StoredPaymentIntent.ID
}

func (m *Model) resumeLatestOpenPayment() bool {
	if m.paymentStatuses == nil || m.userID == "" {
		return false
	}
	view, err := m.paymentStatuses.GetLatestOpenPayment(context.Background(), m.userID)
	if err != nil {
		return false
	}
	m.applyPaymentStatus(view)
	m.checkoutStatus = "resumed active checkout"
	return true
}

func (m *Model) refreshAccount() {
	if m.userID == "" {
		m.accountPayments = nil
		m.accountContacts = nil
		m.accountStatus = "local session"
		return
	}

	m.accountStatus = ""
	if m.paymentStatuses != nil {
		payments, err := m.paymentStatuses.ListPayments(context.Background(), m.userID)
		if err != nil {
			m.accountStatus = "history unavailable"
		} else {
			m.accountPayments = payments
		}
	}
	if m.contactService != nil {
		contacts, err := m.contactService.ListContacts(context.Background(), m.userID)
		if err != nil {
			if m.accountStatus == "" {
				m.accountStatus = "addresses unavailable"
			}
		} else {
			m.accountContacts = contacts
		}
	}
}

func (m *Model) openAccount() {
	if m.step != stepAccount {
		m.returnStep = m.step
	}
	m.blurInputs()
	m.refreshAccount()
	m.step = stepAccount
}

func (m *Model) openWrite() {
	target := m.returnStep
	if !isWriteStep(target) {
		target = stepWelcome
	}
	m.step = target
	m.focusForStep()
}

func (m *Model) openCheckout() tea.Cmd {
	if isWriteStep(m.step) {
		m.returnStep = m.step
	}
	m.blurInputs()
	if m.checkoutReview.PaymentIntent.ID != "" {
		m.step = stepSent
		return m.refreshPaymentStatusCmd()
	}
	if m.hasDraftContent() && m.draftPreview().Complete() {
		m.sendReview = m.buildSendReview()
		m.step = stepReview
		return nil
	}
	if m.resumeLatestOpenPayment() {
		m.step = stepSent
		return tea.Batch(m.refreshPaymentStatusCmd(), m.paymentStatusTickCmd())
	}
	m.step = stepPreview
	m.previewScroll = 0
	return nil
}

func (m *Model) blurInputs() {
	m.fromName.Blur()
	m.receiptEmail.Blur()
	m.toName.Blur()
	m.address.Blur()
	m.body.Blur()
}

func (m *Model) focusForStep() {
	m.blurInputs()
	switch m.step {
	case stepFrom:
		if m.senderField == 1 {
			m.receiptEmail.Focus()
		} else {
			m.fromName.Focus()
		}
	case stepTo:
		if m.recipientField == 1 {
			m.address.Focus()
		} else {
			m.toName.Focus()
		}
	case stepAddress:
		m.address.Focus()
	case stepBody:
		m.body.Focus()
	}
}

func isWriteStep(s step) bool {
	return s == stepWelcome ||
		s == stepFrom ||
		s == stepTo ||
		s == stepAddress ||
		s == stepBody ||
		s == stepPreview
}

func shortHash(hash string) string {
	if len(hash) <= 19 {
		return hash
	}
	return hash[:19]
}

func (m *Model) compactPreview() bool {
	return m.height > 0 && m.height < 28
}

func (m *Model) previewStatusPrefix() string {
	if m.previewScrollable() {
		return "left/right page • up/down scroll"
	}
	return "left/right page"
}

func (m *Model) previewScrollable() bool {
	review := m.buildSendReview()
	lines := m.previewFullPageLines(review.Preview.Artifact)
	return len(lines) > m.previewViewportHeight()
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
		m.previewScroll = 0
		return
	}
	m.previewPage = clamp(m.previewPage+delta, 0, len(artifact.Pages)-1)
	m.previewScroll = 0
}

func (m *Model) scrollPreview(delta int) {
	m.previewScroll += delta
	m.clampPreviewScroll()
}

func (m *Model) clampPreviewScroll() {
	if m.step != stepPreview {
		return
	}
	review := m.buildSendReview()
	lines := m.previewFullPageLines(review.Preview.Artifact)
	maxScroll := max(0, len(lines)-m.previewViewportHeight())
	m.previewScroll = clamp(m.previewScroll, 0, maxScroll)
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

func (m *Model) draftFieldsComplete() bool {
	return strings.TrimSpace(m.fromName.Value()) != "" &&
		strings.TrimSpace(m.toName.Value()) != "" &&
		strings.TrimSpace(m.address.Value()) != "" &&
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

func distribute(total, count int) []int {
	if count <= 0 {
		return nil
	}
	base := total / count
	remainder := total % count
	widths := make([]int, count)
	for i := range widths {
		widths[i] = base
		if i < remainder {
			widths[i]++
		}
	}
	return widths
}

func repeatRunes(s string, counts []int) []string {
	out := make([]string, 0, len(counts))
	for _, count := range counts {
		out = append(out, strings.Repeat(s, count))
	}
	return out
}

func renderedLineCount(lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	count := 0
	for _, line := range lines {
		count += len(strings.Split(line, "\n"))
	}
	return count
}

func (m *Model) back() {
	switch m.step {
	case stepTo:
		if m.recipientField == 1 {
			m.recipientField = 0
			m.address.Blur()
			m.toName.Focus()
			return
		}
		m.step = stepFrom
		m.senderField = 1
		m.toName.Blur()
		m.receiptEmail.Focus()
	case stepAddress:
		m.step = stepTo
		m.recipientField = 1
		m.address.Focus()
	case stepBody:
		m.step = stepTo
		m.recipientField = 1
		m.body.Blur()
		m.address.Focus()
	case stepPreview:
		m.step = stepBody
		m.body.Focus()
	case stepReview:
		m.step = stepPreview
	case stepSent:
		m.step = stepReview
	case stepAccount:
		target := m.returnStep
		if target == stepAccount {
			target = stepWelcome
		}
		m.step = target
		m.focusForStep()
	default:
	}
}

func (m *Model) resize() {
	if m.width <= 0 || m.height <= 0 {
		return
	}

	inputWidth := clamp(m.panelWidth()-4, 14, 48)
	m.fromName.Width = inputWidth
	m.receiptEmail.Width = inputWidth
	m.toName.Width = inputWidth
	m.address.SetWidth(inputWidth)
	m.body.SetWidth(clamp(m.appWidth()-4, 24, 92))

	contentH := clamp(m.contentHeight(), 4, 10_000)
	// Address smaller than body.
	m.address.SetHeight(clamp(min(6, contentH), 3, 6))
	m.body.SetHeight(clamp(contentH, 6, 24))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
