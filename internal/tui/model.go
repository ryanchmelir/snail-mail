package tui

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/ssh"
	wishtea "github.com/charmbracelet/wish/bubbletea"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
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

type accountFocus int

const (
	accountFocusDashboard accountFocus = iota
	accountFocusOrders
	accountFocusRecipients
	accountFocusOrderDetail
	accountFocusRecipientDetail
	accountFocusReturnAddress
	accountFocusRecipientEdit
	accountFocusRecipientDeleteConfirm
)

type accountSection int

const (
	accountSectionOverview accountSection = iota
	accountSectionRecipients
	accountSectionOrders
	accountSectionAccess
	accountSectionSettings
)

const (
	senderFieldName = iota
	senderFieldReturnAddress
	senderFieldReturnStreet2
	senderFieldReturnCity
	senderFieldReturnState
	senderFieldReturnZip
	senderFieldReceipt
)

const (
	returnAddressFieldName = iota
	returnAddressFieldAddress
	returnAddressFieldStreet2
	returnAddressFieldCity
	returnAddressFieldState
	returnAddressFieldZip
	returnAddressFieldReceipt
)

const (
	recipientFieldName = iota
	recipientFieldAddress
	recipientFieldStreet2
	recipientFieldCity
	recipientFieldState
	recipientFieldZip
	recipientFieldSaved
)

const (
	contactFieldName = iota
	contactFieldAddress
	contactFieldStreet2
	contactFieldCity
	contactFieldState
	contactFieldZip
)

type tuiAction struct {
	keys    []string
	label   string
	visible bool
	run     func(*Model, string) tea.Cmd
}

const (
	accountListWindowSize   = 4
	mailPaidNotQueuedStatus = "paid, not queued yet"
)

type launchReadyMsg struct{}
type paymentStatusTickMsg struct{}
type clearTerminalSequenceMsg struct{}

type paymentStatusLoadedMsg struct {
	view app.PaymentStatusView
	err  error
}

type paymentRetryCreatedMsg struct {
	review app.CheckoutReview
	err    error
}

type fulfillmentStatusLoadedMsg struct {
	view app.FulfillmentStatusView
	err  error
}

type addressValidationReviewLoadedMsg struct {
	review app.AddressValidationReview
	err    error
	key    string
}

type addressValidatedMsg struct {
	review app.AddressValidationReview
	err    error
	key    string
}

type addressApprovedMsg struct {
	review app.AddressValidationReview
	err    error
	key    string
}

type recipientAddressContinueMsg struct {
	review app.AddressValidationReview
	err    error
	key    string
}

type returnAddressLoadedMsg struct {
	view app.ReturnAddressView
	err  error
}

type returnAddressSavedMsg struct {
	view app.ReturnAddressView
	err  error
	key  string
}

type returnAddressValidatedMsg struct {
	view app.ReturnAddressView
	err  error
	key  string
}

type returnAddressApprovedMsg struct {
	view app.ReturnAddressView
	err  error
	key  string
}

type returnAddressContinueMsg struct {
	view app.ReturnAddressView
	err  error
	key  string
}

type fulfillmentStatusReader interface {
	GetFulfillmentStatus(context.Context, domain.LetterID) (app.FulfillmentStatusView, error)
}

type Model struct {
	r     *lipgloss.Renderer
	theme tuiTheme

	width  int
	height int

	showSplash bool

	step            step
	returnStep      step
	previewPage     int
	previewScroll   int
	senderField     int
	recipientField  int
	recipientReturn int
	selectedOrder   int
	selectedContact int
	accountFocus    accountFocus
	accountSection  accountSection
	editingContact  domain.ContactID
	activeContact   domain.ContactID
	deleteContact   domain.ContactID
	contactReturn   accountFocus
	contactField    int
	returnField     int

	fromName           textinput.Model
	receiptEmail       textinput.Model
	returnName         textinput.Model
	returnReceiptEmail textinput.Model
	returnAddr         textarea.Model
	returnStreet1      textinput.Model
	returnStreet2      textinput.Model
	returnCity         textinput.Model
	returnState        textinput.Model
	returnZip          textinput.Model
	toName             textinput.Model
	address            textarea.Model
	recipientStreet1   textinput.Model
	recipientStreet2   textinput.Model
	recipientCity      textinput.Model
	recipientState     textinput.Model
	recipientZip       textinput.Model
	contactName        textinput.Model
	contactStreet1     textinput.Model
	contactStreet2     textinput.Model
	contactCity        textinput.Model
	contactState       textinput.Model
	contactZip         textinput.Model
	body               textarea.Model

	userID                 domain.UserID
	sessionLabel           string
	sessionFingerprint     string
	draftID                domain.DraftID
	draftService           *app.DraftService
	checkoutService        *app.CheckoutService
	paymentStatuses        *app.PaymentStatusService
	fulfillment            fulfillmentStatusReader
	contactService         *app.ContactService
	returnAddressService   *app.ReturnAddressService
	addressValidation      *app.AddressValidationService
	sendReview             app.SendReview
	checkoutReview         app.CheckoutReview
	paymentStatus          app.PaymentStatusView
	fulfillmentView        app.FulfillmentStatusView
	recipientValidation    app.AddressValidationReview
	accountPayments        []app.PaymentStatusView
	accountMail            map[domain.LetterID]app.FulfillmentStatusView
	accountContacts        []domain.Contact
	returnAddressView      app.ReturnAddressView
	accountStatus          string
	contactStatus          string
	returnAddressStatus    string
	addressStatus          string
	recipientValidationKey string
	returnValidationKey    string
	recipientContinueKey   string
	returnContinueKey      string
	autosaveStatus         string
	checkoutStatus         string
	fulfillStatus          string
	showRawCheckout        bool
	paymentFromAccount     bool
	terminalWrite          string
}

type Option func(*Model)

func WithSessionIdentity(identity app.SessionIdentity) Option {
	return func(m *Model) {
		m.userID = identity.User.ID
		m.sessionLabel = "signed in"
		m.sessionFingerprint = strings.TrimSpace(identity.Fingerprint)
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

func WithFulfillmentStatusService(service fulfillmentStatusReader) Option {
	return func(m *Model) {
		m.fulfillment = service
	}
}

func WithContactService(service *app.ContactService) Option {
	return func(m *Model) {
		m.contactService = service
	}
}

func WithReturnAddressService(service *app.ReturnAddressService) Option {
	return func(m *Model) {
		m.returnAddressService = service
	}
}

func WithAddressValidationService(service *app.AddressValidationService) Option {
	return func(m *Model) {
		m.addressValidation = service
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
	theme := resolveTUITheme()

	inp := func(ph string) textinput.Model {
		ti := textinput.New()
		ti.Placeholder = ph
		ti.Prompt = "> "
		ti.Width = 32
		ti.TextStyle = r.NewStyle().Foreground(theme.color(tuiRoleFieldText))
		ti.PlaceholderStyle = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
		ti.Cursor.Style = r.NewStyle().Foreground(theme.color(tuiRoleAccent))
		return ti
	}

	addr := textarea.New()
	addr.Placeholder = "example: 123 Main St\nCity, ST 12345"
	addr.Prompt = "> "
	addr.ShowLineNumbers = false
	addr.Cursor.Style = r.NewStyle().Foreground(theme.color(tuiRoleAccent))
	addr.FocusedStyle.CursorLine = r.NewStyle().Background(theme.color(tuiRoleFieldCursorLine))
	addr.FocusedStyle.Text = r.NewStyle().Foreground(theme.color(tuiRoleFieldText))
	addr.FocusedStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	addr.BlurredStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	addr.KeyMap.InsertNewline.SetEnabled(true)

	returnAddr := textarea.New()
	returnAddr.Placeholder = "example: 1 Return Way\nCity, ST 12345"
	returnAddr.Prompt = "> "
	returnAddr.ShowLineNumbers = false
	returnAddr.Cursor.Style = r.NewStyle().Foreground(theme.color(tuiRoleAccent))
	returnAddr.FocusedStyle.CursorLine = r.NewStyle().Background(theme.color(tuiRoleFieldCursorLine))
	returnAddr.FocusedStyle.Text = r.NewStyle().Foreground(theme.color(tuiRoleFieldText))
	returnAddr.FocusedStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	returnAddr.BlurredStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	returnAddr.KeyMap.InsertNewline.SetEnabled(true)

	returnStreet1 := inp("1 Return Way")
	returnStreet2 := inp("apt/suite")
	returnCity := inp("New York")
	returnState := inp("NY")
	returnState.CharLimit = 2
	returnZip := inp("10001")
	returnZip.CharLimit = 10

	recipientStreet1 := inp("123 Main St")
	recipientStreet2 := inp("apt/suite")
	recipientCity := inp("Arlington")
	recipientState := inp("VA")
	recipientState.CharLimit = 2
	recipientZip := inp("22201")
	recipientZip.CharLimit = 10

	contactStreet1 := inp("123 Main St")
	contactStreet2 := inp("apt/suite")
	contactCity := inp("Arlington")
	contactState := inp("VA")
	contactState.CharLimit = 2
	contactZip := inp("22201")
	contactZip.CharLimit = 10

	body := textarea.New()
	body.Placeholder = "start typing your letter"
	body.Prompt = ""
	body.ShowLineNumbers = false
	body.Cursor.Style = r.NewStyle().Foreground(theme.color(tuiRoleAccent))
	body.FocusedStyle.CursorLine = r.NewStyle().Background(theme.color(tuiRoleFieldCursorLine))
	body.FocusedStyle.Text = r.NewStyle().Foreground(theme.color(tuiRoleFieldText))
	body.FocusedStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	body.BlurredStyle.Placeholder = r.NewStyle().Foreground(theme.color(tuiRoleFieldPlaceholder))
	body.KeyMap.InsertNewline.SetEnabled(true)

	m := &Model{
		r:                  r,
		theme:              theme,
		step:               stepWelcome,
		returnStep:         stepWelcome,
		fromName:           inp("Ada Lovelace"),
		receiptEmail:       inp("ada@example.com"),
		returnName:         inp("Ada Lovelace"),
		returnReceiptEmail: inp("ada@example.com"),
		returnAddr:         returnAddr,
		returnStreet1:      returnStreet1,
		returnStreet2:      returnStreet2,
		returnCity:         returnCity,
		returnState:        returnState,
		returnZip:          returnZip,
		toName:             inp("Grace Hopper"),
		address:            addr,
		recipientStreet1:   recipientStreet1,
		recipientStreet2:   recipientStreet2,
		recipientCity:      recipientCity,
		recipientState:     recipientState,
		recipientZip:       recipientZip,
		contactName:        inp("Grace Hopper"),
		contactStreet1:     contactStreet1,
		contactStreet2:     contactStreet2,
		contactCity:        contactCity,
		contactState:       contactState,
		contactZip:         contactZip,
		body:               body,
		checkoutService:    app.NewCheckoutService(app.DefaultPricingPolicy(), app.NewFakePaymentProvider()),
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
	recipientValidationKeyBefore := ""
	if _, ok := msg.(tea.KeyMsg); ok && m.editing() {
		recipientValidationKeyBefore = m.currentRecipientValidationKey()
	}
	returnValidationKeyBefore := ""
	if _, ok := msg.(tea.KeyMsg); ok && m.returnAddressEditing() {
		returnValidationKeyBefore = m.currentReturnAddressValidationKey()
	}

	switch msg := msg.(type) {
	case launchReadyMsg:
		m.showSplash = false
		m.refreshAccount()
		return m, nil
	case clearTerminalSequenceMsg:
		m.terminalWrite = ""
		return m, nil
	case paymentStatusTickMsg:
		if m.step == stepSent && m.paymentStatus.Refreshable {
			return m, m.refreshPaymentStatusCmd()
		}
		return m, nil
	case paymentStatusLoadedMsg:
		if msg.err != nil {
			m.checkoutStatus = "could not refresh payment"
			return m, nil
		}
		if !m.paymentStatusBelongsToCurrentCheckout(msg.view) {
			return m, nil
		}
		m.applyPaymentStatus(msg.view)
		m.refreshAccount()
		cmds := []tea.Cmd{m.refreshFulfillmentStatusCmd()}
		if msg.view.Refreshable {
			cmds = append(cmds, m.paymentStatusTickCmd())
		}
		return m, tea.Batch(cmds...)
	case paymentRetryCreatedMsg:
		if msg.err != nil {
			m.checkoutStatus = "retry payment is not ready"
			return m, nil
		}
		m.applyCheckoutReview(msg.review)
		m.showRawCheckout = false
		m.step = stepSent
		m.checkoutStatus = "retry payment ready"
		m.accountStatus = ""
		m.refreshAccount()
		cmds := []tea.Cmd{m.refreshPaymentStatusCmd()}
		if m.paymentStatus.Refreshable {
			cmds = append(cmds, m.paymentStatusTickCmd())
		}
		return m, tea.Batch(cmds...)
	case fulfillmentStatusLoadedMsg:
		if msg.err != nil {
			m.fulfillStatus = "could not refresh mail status"
			return m, nil
		}
		m.fulfillmentView = msg.view
		m.fulfillStatus = ""
		return m, nil
	case addressValidationReviewLoadedMsg:
		m.applyRecipientValidationReview(msg.key, msg.review, msg.err)
		return m, nil
	case addressValidatedMsg:
		m.applyRecipientValidationReview(msg.key, msg.review, msg.err)
		return m, nil
	case addressApprovedMsg:
		m.applyRecipientValidationReview(msg.key, msg.review, msg.err)
		return m, nil
	case recipientAddressContinueMsg:
		m.recipientContinueKey = ""
		m.applyRecipientValidationReview(msg.key, msg.review, msg.err)
		if msg.err == nil && msg.review.CanUseForMail {
			m.advanceRecipientToBody()
		}
		return m, nil
	case returnAddressLoadedMsg:
		m.applyReturnAddressView(msg.view, msg.err, true)
		return m, nil
	case returnAddressSavedMsg:
		m.applyReturnAddressKeyedView(msg.key, msg.view, msg.err, true)
		return m, nil
	case returnAddressValidatedMsg:
		m.applyReturnAddressKeyedView(msg.key, msg.view, msg.err, false)
		return m, nil
	case returnAddressApprovedMsg:
		m.applyReturnAddressKeyedView(msg.key, msg.view, msg.err, true)
		return m, nil
	case returnAddressContinueMsg:
		m.returnContinueKey = ""
		m.applyReturnAddressKeyedView(msg.key, msg.view, msg.err, true)
		if msg.err == nil && msg.view.Ready {
			m.advanceSenderToRecipient()
		} else if msg.err == nil && m.step == stepFrom {
			m.focusSenderReturnAddress()
		}
		return m, nil
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.resize()
		m.clampPreviewScroll()
		return m, nil
	case tea.KeyMsg:
		key := normalizedKeyString(msg)
		if m.showSplash {
			if key == "ctrl+c" {
				return m, tea.Quit
			}
			m.showSplash = false
			return m, nil
		}

		if !m.fieldEditing() || !printableKey(msg) {
			if cmd, handled := m.dispatchAction(key); handled {
				return m, cmd
			}
		}
	}

	// Delegate input to the active control only (keeps rendering stable).
	switch m.step {
	case stepFrom:
		if senderReturnAddressField(m.senderField) {
			cmd = m.updateSenderReturnAddressInput(msg)
		} else if m.senderField == senderFieldReceipt {
			m.receiptEmail, cmd = m.receiptEmail.Update(msg)
		} else {
			m.fromName, cmd = m.fromName.Update(msg)
		}
	case stepTo:
		if recipientAddressField(m.recipientField) {
			cmd = m.updateRecipientAddressInput(msg)
		} else if m.recipientField == recipientFieldName {
			m.toName, cmd = m.toName.Update(msg)
		}
	case stepAddress:
		if m.recipientField == recipientFieldName || m.recipientField == recipientFieldSaved {
			m.recipientField = recipientFieldAddress
		}
		m.focusRecipientAddressInput(m.recipientField)
		cmd = m.updateRecipientAddressInput(msg)
	case stepBody:
		m.body, cmd = m.body.Update(msg)
	case stepAccount:
		if m.accountFocus == accountFocusReturnAddress {
			if m.returnField == returnAddressFieldReceipt {
				m.returnReceiptEmail, cmd = m.returnReceiptEmail.Update(msg)
			} else if accountReturnAddressField(m.returnField) {
				cmd = m.updateAccountReturnAddressInput(msg)
			} else {
				m.returnName, cmd = m.returnName.Update(msg)
			}
		} else if m.accountFocus == accountFocusRecipientEdit {
			if contactAddressField(m.contactField) {
				cmd = m.updateContactAddressInput(msg)
			} else {
				m.contactName, cmd = m.contactName.Update(msg)
			}
		}
	}
	if _, ok := msg.(tea.KeyMsg); ok && m.editing() {
		m.clearRecipientValidationIfChanged(recipientValidationKeyBefore)
		m.saveDraft()
	}
	if _, ok := msg.(tea.KeyMsg); ok && m.returnAddressEditing() {
		m.clearReturnValidationIfChanged(returnValidationKeyBefore)
	}
	return m, cmd
}

func (m *Model) View() string {
	var view string
	if m.showSplash {
		view = m.centerInTerminal(m.splashView())
	} else {
		view = m.centerInTerminal(m.appShell())
	}

	if m.terminalWrite != "" {
		view = m.terminalWrite + view
	}
	return view + "\n"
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

func (m *Model) color(role tuiRole) lipgloss.TerminalColor {
	return m.theme.color(role)
}

func (m *Model) roleStyle(role tuiRole) lipgloss.Style {
	return m.r.NewStyle().Foreground(m.color(role))
}

func (m *Model) text(value string) string {
	return m.roleStyle(tuiRoleNormal).Render(value)
}

func (m *Model) value(value string) string {
	return m.roleStyle(tuiRoleValue).Render(value)
}

func (m *Model) label(value string) string {
	return m.roleStyle(tuiRoleLabel).Render(value)
}

func (m *Model) muted(value string) string {
	return m.roleStyle(tuiRoleMuted).Render(value)
}

func (m *Model) disabled(value string) string {
	return m.roleStyle(tuiRoleDisabled).Render(value)
}

func (m *Model) divider(value string) string {
	return m.roleStyle(tuiRoleBorder).Render(value)
}

func (m *Model) title(value string) string {
	return m.roleStyle(tuiRoleSectionTitle).Bold(true).Render(value)
}

func (m *Model) shortcut(value string) string {
	return m.roleStyle(tuiRoleShortcut).Bold(true).Render(value)
}

func (m *Model) accent(value string) string {
	return m.roleStyle(tuiRoleAccent).Bold(true).Render(value)
}

func (m *Model) success(value string) string {
	return m.roleStyle(tuiRoleSuccess).Render(value)
}

func (m *Model) warning(value string) string {
	return m.roleStyle(tuiRoleWarning).Render(value)
}

func (m *Model) errorText(value string) string {
	return m.roleStyle(tuiRoleError).Render(value)
}

func (m *Model) statusText() string {
	labels := m.actionLabels()
	if len(labels) == 0 {
		return "ctrl+c quit"
	}
	return strings.Join(labels, " • ")
}

func (m *Model) qQuits() bool {
	return m.step == stepWelcome || m.step == stepPreview || m.step == stepReview || m.step == stepSent || m.step == stepAccount
}

func (m *Model) editing() bool {
	return m.step == stepFrom || m.step == stepTo || m.step == stepAddress || m.step == stepBody
}

func (m *Model) fieldEditing() bool {
	switch m.step {
	case stepFrom, stepAddress, stepBody:
		return true
	case stepTo:
		return m.recipientField == recipientFieldName || recipientAddressField(m.recipientField)
	case stepAccount:
		return m.accountFocus == accountFocusReturnAddress || m.accountFocus == accountFocusRecipientEdit
	default:
		return false
	}
}

func printableKey(msg tea.KeyMsg) bool {
	if msg.Type != tea.KeyRunes || len(msg.Runes) == 0 {
		return false
	}
	for _, r := range msg.Runes {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func normalizedKeyString(msg tea.KeyMsg) string {
	if msg.Type == tea.KeyRunes && len(msg.Runes) == 1 {
		switch msg.Runes[0] {
		case '\t':
			return "tab"
		case '\r', '\n':
			return "enter"
		}
	}
	return msg.String()
}

func action(label string, keys []string, run func(*Model, string) tea.Cmd) tuiAction {
	return tuiAction{keys: keys, label: label, visible: true, run: run}
}

func hiddenAction(keys []string, run func(*Model, string) tea.Cmd) tuiAction {
	return tuiAction{keys: keys, visible: false, run: run}
}

func (a tuiAction) matches(key string) bool {
	for _, candidate := range a.keys {
		if key == candidate {
			return true
		}
	}
	return false
}

func (a tuiAction) execute(m *Model, key string) tea.Cmd {
	if a.run == nil {
		return nil
	}
	return a.run(m, key)
}

func (m *Model) dispatchAction(key string) (tea.Cmd, bool) {
	for _, item := range m.currentActions() {
		if item.matches(key) {
			return item.execute(m, key), true
		}
	}
	return nil, false
}

func (m *Model) actionLabels() []string {
	actions := m.currentActions()
	labels := make([]string, 0, len(actions))
	for _, item := range actions {
		if item.visible && item.label != "" {
			labels = append(labels, item.label)
		}
	}
	return labels
}

func (m *Model) currentActions() []tuiAction {
	actions := []tuiAction{
		hiddenAction([]string{"ctrl+c"}, func(*Model, string) tea.Cmd {
			return tea.Quit
		}),
	}

	switch m.step {
	case stepWelcome:
		actions = append(actions,
			action("enter start", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
				m.next()
				return nil
			}),
			hiddenAction([]string{"w"}, func(m *Model, _ string) tea.Cmd {
				m.openWrite()
				return nil
			}),
			hiddenAction([]string{"a"}, func(m *Model, _ string) tea.Cmd {
				m.openAccount()
				return nil
			}),
			action("q quit", []string{"q"}, func(*Model, string) tea.Cmd {
				return tea.Quit
			}),
		)
	case stepFrom:
		actions = append(actions, m.senderActions()...)
	case stepTo:
		actions = append(actions, m.recipientActions()...)
	case stepAddress:
		actions = append(actions, m.recipientActions()...)
	case stepBody:
		actions = append(actions,
			action("tab review", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				return m.openReviewFromBodyCmd()
			}),
			action("enter newline", nil, nil),
		)
		actions = append(actions, action("esc back", []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}))
	case stepPreview:
		actions = append(actions, m.previewActions()...)
	case stepReview:
		actions = append(actions,
			action("enter payment", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
				return m.createPaymentIntentCmd()
			}),
			action("esc letter", []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
				m.back()
				return nil
			}),
			hiddenAction([]string{"w"}, func(m *Model, _ string) tea.Cmd {
				m.openWrite()
				return nil
			}),
			hiddenAction([]string{"a"}, func(m *Model, _ string) tea.Cmd {
				m.openAccount()
				return nil
			}),
			hiddenAction([]string{"q"}, func(*Model, string) tea.Cmd {
				return tea.Quit
			}),
		)
	case stepSent:
		actions = append(actions, m.paymentActions()...)
	case stepAccount:
		actions = append(actions, m.accountActions()...)
	default:
		actions = append(actions,
			action("esc back", []string{"esc"}, func(m *Model, _ string) tea.Cmd {
				m.back()
				return nil
			}),
		)
	}
	return compactActions(actions)
}

func compactActions(actions []tuiAction) []tuiAction {
	out := make([]tuiAction, 0, len(actions))
	for _, item := range actions {
		if len(item.keys) == 0 && !item.visible {
			continue
		}
		if !item.visible || item.label != "" {
			out = append(out, item)
		}
	}
	return out
}

func (m *Model) saveRecipientAction() tuiAction {
	label := "ctrl+s save recipient"
	if m.editingContact != "" {
		label = "ctrl+s update recipient"
	}
	return action(label, []string{"ctrl+s"}, func(m *Model, _ string) tea.Cmd {
		m.saveCurrentRecipient()
		return nil
	})
}

func (m *Model) enterReviewAction() tuiAction {
	return action("tab review", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
		m.advanceBodyToReview()
		return nil
	})
}

func (m *Model) senderActions() []tuiAction {
	actions := []tuiAction{}
	if senderReturnAddressField(m.senderField) && m.returnAddressDecisionActive() {
		actions = append(actions, m.returnAddressDecisionActions()...)
		if nav, ok := m.senderFieldNavigationAction(); ok {
			actions = append(actions, nav)
		}
		return compactActions(actions)
	}
	if m.senderField == senderFieldReceipt {
		actions = append(actions,
			action("tab recipient", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				return m.continueSenderCmd()
			}),
		)
	} else if senderReturnAddressField(m.senderField) {
		if m.returnAddressBlocked() {
			if m.returnAddressCanRetry() {
				actions = append(actions, action("ctrl+r retry", []string{"ctrl+r"}, func(m *Model, _ string) tea.Cmd {
					m.returnAddressStatus = "checking return address"
					return m.retryReturnAddressCmd()
				}))
			}
			actions = append(actions,
				action("edit field, then tab", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
					m.returnAddressStatus = "Edit the highlighted field, then press tab."
					return nil
				}),
			)
		} else {
			label := "tab " + senderReturnAddressLabel(m.senderField+1)
			if m.senderField == senderFieldReturnZip {
				label = "tab email"
			}
			actions = append(actions,
				action(label, []string{"tab"}, func(m *Model, _ string) tea.Cmd {
					return m.advanceSenderAddressField()
				}),
			)
		}
	} else {
		nextLabel := "tab email"
		if m.senderProfileNeedsAttention() {
			nextLabel = "tab return address"
		}
		actions = append(actions,
			action(nextLabel, []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				if strings.TrimSpace(m.fromName.Value()) == "" {
					m.returnAddressStatus = "Add sender name."
					m.focusSenderName()
					return nil
				}
				m.focusSenderNext()
				return nil
			}),
		)
	}
	if nav, ok := m.senderFieldNavigationAction(); ok {
		actions = append(actions, nav)
	}
	if senderReturnAddressField(m.senderField) || m.senderField == senderFieldReceipt {
		if m.returnAddressComplete() {
			actions = append(actions, action("ctrl+s save profile", []string{"ctrl+s"}, func(m *Model, _ string) tea.Cmd {
				m.returnAddressStatus = "saving sender profile"
				return m.saveReturnAddressCmd()
			}))
		}
	}
	backKeys := []string{"esc", "ctrl+p", "shift+tab"}
	if m.senderField == senderFieldName {
		backKeys = []string{"esc", "ctrl+p", "shift+tab"}
	}
	actions = append(actions, action("esc back", backKeys, func(m *Model, _ string) tea.Cmd {
		m.backSenderField()
		return nil
	}))
	return actions
}

func (m *Model) recipientActions() []tuiAction {
	actions := []tuiAction{}
	if m.recipientField == recipientFieldSaved {
		actions = append(actions,
			action("up/down saved", []string{"down", "up"}, func(m *Model, key string) tea.Cmd {
				if key == "down" {
					m.moveSavedContact(1)
				} else {
					m.moveSavedContact(-1)
				}
				return nil
			}),
			action("enter use recipient", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
				m.applySelectedContact()
				return nil
			}),
			action("tab address", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				m.focusRecipientAddress()
				return nil
			}),
			action("left/esc form", []string{"left", "h", "esc", "shift+tab"}, func(m *Model, _ string) tea.Cmd {
				m.focusRecipientReturn()
				return nil
			}),
		)
	} else if recipientAddressField(m.recipientField) {
		if m.recipientAddressNeedsValidation() {
			actions = append(actions, action("tab check", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				m.addressStatus = "checking address"
				return m.retryRecipientAddressCmd()
			}))
		} else if m.recipientAddressDecisionActive() {
			actions = append(actions, m.recipientAddressDecisionActions()...)
		} else if m.recipientAddressBlocked() {
			if m.recipientAddressCanRetry() {
				actions = append(actions, action("ctrl+r retry", []string{"ctrl+r"}, func(m *Model, _ string) tea.Cmd {
					m.addressStatus = "checking address"
					return m.retryRecipientAddressCmd()
				}))
			}
			actions = append(actions,
				action("edit field, then tab", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
					m.addressStatus = "Edit the highlighted field, then press tab."
					return nil
				}),
			)
		} else {
			label := "tab " + recipientAddressLabel(m.recipientField+1)
			if m.recipientField == recipientFieldZip {
				label = "tab letter"
			}
			actions = append(actions,
				action(label, []string{"tab"}, func(m *Model, _ string) tea.Cmd {
					return m.advanceRecipientAddressField()
				}),
			)
		}
		if !m.recipientAddressDecisionActive() && m.savedRecipientPickerAvailable() {
			actions = append(actions, action("right saved", []string{"right"}, func(m *Model, _ string) tea.Cmd {
				m.focusSavedRecipients()
				return nil
			}))
		}
	} else {
		actions = append(actions,
			action("tab address", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				if strings.TrimSpace(m.toName.Value()) == "" {
					m.addressStatus = "Add recipient name."
					m.focusRecipientName()
					return nil
				}
				m.focusRecipientAddress()
				return nil
			}),
		)
		if m.savedRecipientPickerAvailable() {
			actions = append(actions,
				action("right saved", []string{"right"}, func(m *Model, _ string) tea.Cmd {
					m.focusSavedRecipients()
					return nil
				}),
			)
		}
	}
	if nav, ok := m.recipientFieldNavigationAction(); ok {
		actions = append(actions, nav)
	}
	if recipientAddressField(m.recipientField) && m.recipientAddressDecisionActive() {
		return actions
	}
	if m.recipientSaveAvailable() {
		actions = append(actions, m.saveRecipientAction())
	}
	if m.recipientField == recipientFieldName {
		actions = append(actions, action("esc back", []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}))
	} else if recipientAddressField(m.recipientField) {
		actions = append(actions, action("esc back", []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.backRecipientField()
			return nil
		}))
	} else {
		actions = append(actions, hiddenAction([]string{"ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}))
	}
	return actions
}

func (m *Model) senderFieldNavigationAction() (tuiAction, bool) {
	if m.senderField != senderFieldName && !senderReturnAddressField(m.senderField) && m.senderField != senderFieldReceipt {
		return tuiAction{}, false
	}
	if senderReturnAddressField(m.senderField) && (m.returnAddressDecisionActive() || m.returnAddressBlocked()) {
		return action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
			if key == "down" && m.senderField < senderFieldReturnZip {
				m.focusSenderReturnAddressField(m.senderField + 1)
			} else if key == "up" && m.senderField > senderFieldReturnAddress {
				m.focusSenderReturnAddressField(m.senderField - 1)
			}
			return nil
		}), true
	}
	return action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
		if key == "down" {
			return m.moveSenderFieldForward()
		}
		m.moveSenderFieldBackward()
		return nil
	}), true
}

func (m *Model) moveSenderFieldForward() tea.Cmd {
	switch {
	case m.senderField == senderFieldName:
		if strings.TrimSpace(m.fromName.Value()) == "" {
			m.returnAddressStatus = "Add sender name."
			m.focusSenderName()
			return nil
		}
		m.focusSenderNext()
		return nil
	case senderReturnAddressField(m.senderField):
		return m.advanceSenderAddressField()
	case m.senderField == senderFieldReceipt:
		return m.continueSenderCmd()
	default:
		return nil
	}
}

func (m *Model) moveSenderFieldBackward() {
	if m.senderField == senderFieldName {
		return
	}
	m.backSenderField()
}

func (m *Model) recipientFieldNavigationAction() (tuiAction, bool) {
	if m.recipientField != recipientFieldName && !recipientAddressField(m.recipientField) {
		return tuiAction{}, false
	}
	if recipientAddressField(m.recipientField) && (m.recipientAddressDecisionActive() || m.recipientAddressBlocked()) {
		return action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
			if key == "down" && m.recipientField < recipientFieldZip {
				m.focusRecipientAddressField(m.recipientField + 1)
			} else if key == "up" && m.recipientField > recipientFieldAddress {
				m.focusRecipientAddressField(m.recipientField - 1)
			}
			return nil
		}), true
	}
	return action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
		if key == "down" {
			return m.moveRecipientFieldForward()
		}
		m.moveRecipientFieldBackward()
		return nil
	}), true
}

func (m *Model) moveRecipientFieldForward() tea.Cmd {
	switch {
	case m.recipientField == recipientFieldName:
		if strings.TrimSpace(m.toName.Value()) == "" {
			m.addressStatus = "Add recipient name."
			m.focusRecipientName()
			return nil
		}
		m.focusRecipientAddress()
		return nil
	case recipientAddressField(m.recipientField):
		return m.advanceRecipientAddressField()
	default:
		return nil
	}
}

func (m *Model) moveRecipientFieldBackward() {
	if m.recipientField == recipientFieldName {
		return
	}
	m.backRecipientField()
}

func (m *Model) recipientAddressDecisionActions() []tuiAction {
	actions := []tuiAction{}
	if m.recipientAddressNeedsDecision() {
		actions = append(actions, action("enter use suggested", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
			m.addressStatus = "using suggested address"
			return m.useSuggestedRecipientAddressCmd()
		}))
	}
	if m.recipientAddressCanRetry() {
		actions = append(actions, action("ctrl+r retry", []string{"ctrl+r"}, func(m *Model, _ string) tea.Cmd {
			m.addressStatus = "checking address"
			return m.continueRecipientAddressCmd()
		}))
	}
	actions = append(actions,
		action("esc back", []string{"esc", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}),
	)
	return actions
}

func (m *Model) previewActions() []tuiAction {
	actions := []tuiAction{
		action("left/right page", []string{"right", "l", "left", "h"}, func(m *Model, key string) tea.Cmd {
			switch key {
			case "right", "l":
				m.movePreviewPage(1)
			default:
				m.movePreviewPage(-1)
			}
			return nil
		}),
	}
	if m.previewScrollable() {
		actions = append(actions,
			action("up/down scroll", []string{"down", "j", "up", "k", "pgdown", "pgup"}, func(m *Model, key string) tea.Cmd {
				switch key {
				case "down", "j":
					m.scrollPreview(1)
				case "up", "k":
					m.scrollPreview(-1)
				case "pgdown":
					m.scrollPreview(m.previewViewportHeight())
				default:
					m.scrollPreview(-m.previewViewportHeight())
				}
				return nil
			}),
		)
	}
	if m.draftPreview().Complete() {
		if m.returnAddressRequired() && !m.returnAddressView.Ready {
			// Unresolved sender work should be handled in write / sender, not Preview.
		} else if m.recipientAddressValidationRequired() {
			if m.recipientAddressValidationReady() {
				actions = append(actions, m.enterReviewAction())
			}
		} else {
			actions = append(actions, m.enterReviewAction())
		}
	}
	actions = append(actions,
		action("esc edit", []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}),
		hiddenAction([]string{"w"}, func(m *Model, _ string) tea.Cmd {
			m.openWrite()
			return nil
		}),
		hiddenAction([]string{"a"}, func(m *Model, _ string) tea.Cmd {
			m.openAccount()
			return nil
		}),
		hiddenAction([]string{"q"}, func(*Model, string) tea.Cmd {
			return tea.Quit
		}),
	)
	return actions
}

func (m *Model) paymentActions() []tuiAction {
	actions := []tuiAction{}
	if m.copyCheckoutURL() != "" {
		actions = append(actions,
			action("y copy", []string{"y"}, func(m *Model, _ string) tea.Cmd {
				return m.copyCheckoutLinkCmd()
			}),
		)
	}
	if m.retryPaymentAvailable() {
		actions = append(actions,
			action("p retry payment", []string{"p"}, func(m *Model, _ string) tea.Cmd {
				m.checkoutStatus = "creating retry payment"
				return m.retryPaymentCmd()
			}),
		)
	} else if !m.currentPaymentPaid() {
		actions = append(actions,
			hiddenAction([]string{"p"}, func(m *Model, _ string) tea.Cmd {
				m.checkoutStatus = "retry payment is not ready"
				return nil
			}),
		)
	}
	if m.rawCheckoutURL() != "" {
		actions = append(actions,
			action("R backup link", []string{"R"}, func(m *Model, _ string) tea.Cmd {
				m.showRawCheckout = !m.showRawCheckout
				if m.showRawCheckout {
					m.checkoutStatus = "backup payment link shown"
				} else {
					m.checkoutStatus = ""
				}
				return nil
			}),
		)
	} else if !m.currentPaymentPaid() {
		actions = append(actions,
			hiddenAction([]string{"R"}, func(m *Model, _ string) tea.Cmd {
				m.checkoutStatus = "no backup payment link available"
				return nil
			}),
		)
	}
	if m.currentStoredPaymentID() != "" && (m.paymentStatuses != nil || m.fulfillment != nil) {
		actions = append(actions,
			action("r refresh", []string{"r"}, func(m *Model, _ string) tea.Cmd {
				return tea.Batch(m.refreshPaymentStatusCmd(), m.refreshFulfillmentStatusCmd())
			}),
		)
	}
	actions = append(actions,
		action("esc "+m.paymentBackLabel(), []string{"esc", "shift+tab", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}),
		hiddenAction([]string{"w"}, func(m *Model, _ string) tea.Cmd {
			m.openWrite()
			return nil
		}),
		hiddenAction([]string{"a"}, func(m *Model, _ string) tea.Cmd {
			m.openAccount()
			return nil
		}),
		hiddenAction([]string{"q"}, func(*Model, string) tea.Cmd {
			return tea.Quit
		}),
	)
	return actions
}

func (m *Model) paymentBackLabel() string {
	if m.paymentFromAccount {
		return "account"
	}
	return "review"
}

func (m *Model) paymentBackHelp() string {
	if m.currentPaymentPaid() {
		if m.paymentFromAccount {
			return "Esc returns to Account. Paid mail is locked."
		}
		return "Esc returns to Review. Paid mail is locked."
	}
	if m.paymentFromAccount {
		return "Esc returns to Account. Editing this letter from Write creates a fresh payment link."
	}
	return "Esc returns to Review. You can edit there; changes require a fresh payment link."
}

func (m *Model) accountActions() []tuiAction {
	actions := []tuiAction{}
	switch m.accountFocus {
	case accountFocusDashboard:
		actions = append(actions,
			action("up/down menu", []string{"down", "j", "tab", "up", "k", "shift+tab"}, func(m *Model, key string) tea.Cmd {
				switch key {
				case "up", "k", "shift+tab":
					m.moveAccountMenu(-1)
				default:
					m.moveAccountMenu(1)
				}
				return nil
			}),
		)
		if m.accountSectionOpenable() {
			actions = append(actions, action("enter/right open", []string{"enter", "right", "l"}, func(m *Model, _ string) tea.Cmd {
				m.enterAccountSection()
				return nil
			}))
		}
	case accountFocusRecipients:
		if len(m.accountContacts) > 0 {
			actions = append(actions,
				action("up/down recipients", []string{"down", "j", "up", "k"}, func(m *Model, key string) tea.Cmd {
					if key == "down" || key == "j" {
						m.moveSavedContact(1)
					} else {
						m.moveSavedContact(-1)
					}
					return nil
				}),
				action("enter details", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
					m.openAccountSelectionDetail()
					return nil
				}),
				action("u use", []string{"u"}, func(m *Model, _ string) tea.Cmd {
					m.useSelectedContactForDraft()
					return nil
				}),
				action("e edit", []string{"e"}, func(m *Model, _ string) tea.Cmd {
					m.editSelectedContact()
					return nil
				}),
				action("x delete", []string{"x", "delete", "backspace"}, func(m *Model, _ string) tea.Cmd {
					m.startSelectedContactDelete()
					return nil
				}),
			)
		}
		actions = append(actions, m.accountMenuReturnAction())
	case accountFocusRecipientDetail:
		actions = append(actions,
			m.accountDetailSelectionAction("recipients"),
			action("left/esc recipients", []string{"left", "h", "esc"}, func(m *Model, _ string) tea.Cmd {
				m.accountFocus = accountFocusRecipients
				return nil
			}),
		)
		if len(m.accountContacts) > 0 {
			actions = append(actions,
				action("u use", []string{"u"}, func(m *Model, _ string) tea.Cmd {
					m.useSelectedContactForDraft()
					return nil
				}),
				action("e edit", []string{"e"}, func(m *Model, _ string) tea.Cmd {
					m.editSelectedContact()
					return nil
				}),
				action("x delete", []string{"x", "delete", "backspace"}, func(m *Model, _ string) tea.Cmd {
					m.startSelectedContactDelete()
					return nil
				}),
			)
		}
	case accountFocusRecipientEdit:
		actions = append(actions, m.contactEditActions()...)
	case accountFocusRecipientDeleteConfirm:
		actions = append(actions,
			action("enter delete", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
				m.confirmSelectedContactDelete()
				return nil
			}),
			action("esc cancel", []string{"esc", "left", "h"}, func(m *Model, _ string) tea.Cmd {
				m.cancelSelectedContactDelete()
				return nil
			}),
		)
	case accountFocusOrderDetail:
		actions = append(actions,
			m.accountDetailSelectionAction("orders"),
			action("left/esc orders", []string{"left", "h", "esc"}, func(m *Model, _ string) tea.Cmd {
				m.accountFocus = accountFocusOrders
				return nil
			}),
		)
		if label := m.selectedAccountPaymentActionLabel(); label != "" {
			actions = append(actions, action("p "+label, []string{"p"}, func(m *Model, _ string) tea.Cmd {
				return m.runSelectedAccountPaymentAction()
			}))
		}
	default:
		if len(m.accountPayments) > 0 {
			actions = append(actions,
				action("up/down orders", []string{"down", "j", "up", "k"}, func(m *Model, key string) tea.Cmd {
					if key == "down" || key == "j" {
						m.moveAccountOrder(1)
					} else {
						m.moveAccountOrder(-1)
					}
					return nil
				}),
				action("enter details", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
					m.openAccountSelectionDetail()
					return nil
				}),
			)
		}
		if label := m.selectedAccountPaymentActionLabel(); label != "" {
			actions = append(actions, action("p "+label, []string{"p"}, func(m *Model, _ string) tea.Cmd {
				return m.runSelectedAccountPaymentAction()
			}))
		}
		actions = append(actions, m.accountMenuReturnAction())
	case accountFocusReturnAddress:
		actions = append(actions, m.returnAddressActions()...)
	}
	if m.accountFocus == accountFocusDashboard {
		actions = append(actions, action("esc back", []string{"esc"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}))
	}
	if m.accountFocus != accountFocusReturnAddress {
		actions = append(actions,
			hiddenAction([]string{"w"}, func(m *Model, _ string) tea.Cmd {
				m.openWrite()
				return nil
			}),
			hiddenAction([]string{"q"}, func(*Model, string) tea.Cmd {
				return tea.Quit
			}),
		)
	}
	return actions
}

func (m *Model) returnAddressActions() []tuiAction {
	actions := []tuiAction{}
	actions = append(actions, m.returnAddressFieldNavigationAction())
	if m.returnField == returnAddressFieldReceipt {
		actions = append(actions,
			action("shift+tab address", []string{"shift+tab"}, func(m *Model, _ string) tea.Cmd {
				m.focusReturnAddressAddressField(returnAddressFieldZip)
				return nil
			}),
		)
	} else if accountReturnAddressField(m.returnField) {
		nextLabel := "tab " + returnAddressLabel(m.returnField+1)
		if m.returnField == returnAddressFieldZip {
			nextLabel = "tab email"
		}
		actions = append(actions,
			action(nextLabel, []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				m.advanceAccountReturnAddressField()
				return nil
			}),
			action("shift+tab back", []string{"shift+tab"}, func(m *Model, _ string) tea.Cmd {
				m.backAccountReturnAddressField()
				return nil
			}),
		)
	} else {
		actions = append(actions,
			action("tab address", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
				if strings.TrimSpace(m.returnName.Value()) == "" {
					m.returnAddressStatus = "Add sender name."
					m.focusReturnAddressName()
					return nil
				}
				m.focusReturnAddressAddress()
				return nil
			}),
		)
	}
	actions = append(actions, m.returnAddressPersistenceActions()...)
	actions = append(actions, action("left/esc menu", []string{"left", "h", "esc"}, func(m *Model, _ string) tea.Cmd {
		m.accountFocus = accountFocusDashboard
		m.blurInputs()
		return nil
	}))
	return actions
}

func (m *Model) returnAddressFieldNavigationAction() tuiAction {
	return action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
		if key == "down" {
			return m.moveAccountReturnAddressFieldForward()
		}
		m.moveAccountReturnAddressFieldBackward()
		return nil
	})
}

func (m *Model) moveAccountReturnAddressFieldForward() tea.Cmd {
	switch {
	case m.returnField == returnAddressFieldName:
		if strings.TrimSpace(m.returnName.Value()) == "" {
			m.returnAddressStatus = "Add sender name."
			m.focusReturnAddressName()
			return nil
		}
		m.focusReturnAddressAddress()
		return nil
	case accountReturnAddressField(m.returnField):
		m.advanceAccountReturnAddressField()
		return nil
	case m.returnField == returnAddressFieldReceipt:
		return nil
	default:
		return nil
	}
}

func (m *Model) moveAccountReturnAddressFieldBackward() {
	if m.returnField == returnAddressFieldName {
		return
	}
	m.backAccountReturnAddressField()
}

func (m *Model) returnAddressPersistenceActions() []tuiAction {
	actions := []tuiAction{}
	if m.returnAddressComplete() {
		actions = append(actions,
			action("ctrl+s save profile", []string{"ctrl+s"}, func(m *Model, _ string) tea.Cmd {
				m.returnAddressStatus = "saving sender profile"
				return m.saveReturnAddressCmd()
			}),
			action("ctrl+v check address", []string{"ctrl+v"}, func(m *Model, _ string) tea.Cmd {
				m.returnAddressStatus = "checking return address"
				return m.validateReturnAddressCmd()
			}),
		)
	}
	if m.returnValidationMatchesCurrent() && m.returnAddressView.Validation.CanApprove {
		actions = append(actions, action("ctrl+y use address", []string{"ctrl+y"}, func(m *Model, _ string) tea.Cmd {
			m.returnAddressStatus = "saving checked return address"
			return m.approveReturnAddressCmd()
		}))
	}
	return actions
}

func (m *Model) returnAddressDecisionActions() []tuiAction {
	actions := []tuiAction{}
	if m.returnAddressNeedsDecision() {
		actions = append(actions, action("enter use suggested", []string{"enter"}, func(m *Model, _ string) tea.Cmd {
			m.returnAddressStatus = "using suggested return address"
			return m.useSuggestedReturnAddressCmd()
		}))
	}
	if m.returnAddressCanRetry() {
		actions = append(actions, action("ctrl+r retry", []string{"ctrl+r"}, func(m *Model, _ string) tea.Cmd {
			m.returnAddressStatus = "checking return address"
			return m.continueReturnAddressCmd()
		}))
	}
	actions = append(actions,
		action("esc back", []string{"esc", "ctrl+p"}, func(m *Model, _ string) tea.Cmd {
			m.back()
			return nil
		}),
	)
	return actions
}

func (m *Model) accountMenuReturnAction() tuiAction {
	return action("left/esc menu", []string{"left", "h", "esc", "shift+tab"}, func(m *Model, _ string) tea.Cmd {
		m.accountFocus = accountFocusDashboard
		return nil
	})
}

func (m *Model) accountDetailSelectionAction(label string) tuiAction {
	return action("up/down "+label, []string{"down", "j", "up", "k"}, func(m *Model, key string) tea.Cmd {
		if key == "down" || key == "j" {
			m.moveAccountSelection(1)
		} else {
			m.moveAccountSelection(-1)
		}
		return nil
	})
}

func (m *Model) createPaymentIntentCmd() tea.Cmd {
	if m.returnAddressRequired() && !m.returnAddressView.Ready {
		m.returnAddressStatus = m.returnAddressValidationSummary()
		m.checkoutStatus = "check sender profile before payment"
		m.step = stepFrom
		m.focusSenderReturnAddress()
		return nil
	}
	if m.recipientAddressValidationRequired() && !m.recipientAddressValidationReady() {
		m.addressStatus = m.recipientAddressValidationBlockMessage()
		m.checkoutStatus = "check recipient address before payment"
		m.step = stepTo
		if field, _, missing := m.missingRecipientRequiredField(); missing {
			m.focusMissingRecipientField(field)
		} else {
			m.focusRecipientAddressField(recipientFieldZip)
		}
		return m.refreshRecipientAddressValidationCmd()
	}

	review, err := m.checkoutService.CreatePaymentIntentForUser(
		context.Background(),
		m.userID,
		m.checkoutIdempotencyKey(),
		m.draftInput(),
	)
	if err != nil {
		m.applyCheckoutCreateError(err)
		return nil
	}
	m.applyCheckoutReview(review)
	m.checkoutStatus = ""
	m.showRawCheckout = false
	m.paymentFromAccount = false
	m.step = stepSent
	return tea.Batch(m.refreshPaymentStatusCmd(), m.paymentStatusTickCmd())
}

func (m *Model) applyCheckoutCreateError(err error) {
	var gate app.AddressValidationGateError
	if errors.As(err, &gate) {
		switch gate.Purpose {
		case domain.AddressValidationPurposeRecipient:
			m.checkoutStatus = "check recipient address before payment"
			m.addressStatus = checkoutAddressGateMessage(gate)
			m.step = stepTo
			m.focusRecipientAddressField(recipientFieldZip)
		case domain.AddressValidationPurposeReturn:
			m.checkoutStatus = "check sender profile before payment"
			m.returnAddressStatus = returnAddressCheckMessage(checkoutAddressGateMessage(gate))
			m.step = stepFrom
			m.focusSenderReturnAddress()
		default:
			m.checkoutStatus = "check address before payment"
		}
		return
	}
	if errors.Is(err, app.ErrIncompleteDraft) {
		m.checkoutStatus = "complete letter before payment"
		m.step = stepPreview
		return
	}
	m.checkoutStatus = "payment failed"
}

func checkoutAddressGateMessage(gate app.AddressValidationGateError) string {
	switch gate.Reason {
	case app.AddressValidationGateMissing:
		return "check address before payment"
	case app.AddressValidationGateStale:
		return "address changed; check again"
	case app.AddressValidationGateUnapproved:
		return "review suggested address"
	case app.AddressValidationGateUndeliverable:
		return "address could not be verified; edit before payment"
	case app.AddressValidationGateProviderUnavailable:
		return "address check unavailable; keep editing or retry"
	default:
		return "check address before payment"
	}
}

func (m *Model) focusSenderName() {
	m.senderField = senderFieldName
	m.receiptEmail.Blur()
	m.returnReceiptEmail.Blur()
	m.returnAddr.Blur()
	m.blurReturnAddressInputs()
	m.fromName.Focus()
}

func (m *Model) focusSenderReturnAddress() {
	m.focusSenderReturnAddressField(senderFieldReturnAddress)
}

func (m *Model) focusSenderReturnAddressField(field int) {
	m.ensureReturnStructuredFromBacking()
	if !senderReturnAddressField(field) {
		field = senderFieldReturnAddress
	}
	m.senderField = field
	m.fromName.Blur()
	m.receiptEmail.Blur()
	m.returnReceiptEmail.Blur()
	m.returnAddr.Blur()
	m.focusReturnAddressInputForSender(field)
}

func (m *Model) focusSenderReceipt() {
	m.senderField = senderFieldReceipt
	m.fromName.Blur()
	m.returnAddr.Blur()
	m.returnReceiptEmail.Blur()
	m.blurReturnAddressInputs()
	m.receiptEmail.Focus()
}

func (m *Model) focusSenderNext() {
	if m.senderProfileNeedsAttention() {
		m.focusSenderReturnAddress()
		return
	}
	m.focusSenderReceipt()
}

func (m *Model) focusSenderPrevious() {
	if m.senderProfileNeedsAttention() {
		m.focusSenderReturnAddress()
		return
	}
	m.focusSenderName()
}

func (m *Model) advanceSenderAddressField() tea.Cmd {
	m.ensureReturnStructuredFromBacking()
	if senderReturnAddressFieldRequired(m.senderField) && strings.TrimSpace(m.senderReturnAddressFieldValue(m.senderField)) == "" {
		m.returnAddressStatus = "Add " + senderReturnAddressLabel(m.senderField) + "."
		m.focusSenderReturnAddressField(m.senderField)
		return nil
	}
	switch m.senderField {
	case senderFieldReturnAddress:
		m.focusSenderReturnAddressField(senderFieldReturnStreet2)
	case senderFieldReturnStreet2:
		m.focusSenderReturnAddressField(senderFieldReturnCity)
	case senderFieldReturnCity:
		m.focusSenderReturnAddressField(senderFieldReturnState)
	case senderFieldReturnState:
		m.focusSenderReturnAddressField(senderFieldReturnZip)
	default:
		if field, label, missing := m.missingSenderRequiredField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingSenderField(field)
			return nil
		}
		m.focusSenderReceipt()
	}
	return nil
}

func (m *Model) backSenderField() {
	switch m.senderField {
	case senderFieldReceipt:
		if m.senderProfileNeedsAttention() {
			m.focusSenderReturnAddressField(senderFieldReturnZip)
			return
		}
		m.focusSenderName()
	case senderFieldReturnZip:
		m.focusSenderReturnAddressField(senderFieldReturnState)
	case senderFieldReturnState:
		m.focusSenderReturnAddressField(senderFieldReturnCity)
	case senderFieldReturnCity:
		m.focusSenderReturnAddressField(senderFieldReturnStreet2)
	case senderFieldReturnStreet2:
		m.focusSenderReturnAddressField(senderFieldReturnAddress)
	case senderFieldReturnAddress:
		m.focusSenderName()
	default:
		m.back()
	}
}

func (m *Model) focusReturnAddressName() {
	m.returnField = returnAddressFieldName
	m.returnAddr.Blur()
	m.returnReceiptEmail.Blur()
	m.blurReturnAddressInputs()
	m.returnName.Focus()
}

func (m *Model) focusReturnAddressAddress() {
	m.focusReturnAddressAddressField(returnAddressFieldAddress)
}

func (m *Model) focusReturnAddressAddressField(field int) {
	m.ensureReturnStructuredFromBacking()
	if !accountReturnAddressField(field) {
		field = returnAddressFieldAddress
	}
	m.returnField = field
	m.returnName.Blur()
	m.returnReceiptEmail.Blur()
	m.returnAddr.Focus()
	m.focusReturnAddressInputForAccount(field)
}

func (m *Model) focusReturnAddressReceipt() {
	m.returnField = returnAddressFieldReceipt
	m.returnName.Blur()
	m.returnAddr.Blur()
	m.blurReturnAddressInputs()
	m.returnReceiptEmail.Focus()
}

func (m *Model) advanceAccountReturnAddressField() {
	m.ensureReturnStructuredFromBacking()
	if returnAddressFieldRequired(m.returnField) && strings.TrimSpace(m.returnAddressFieldValue(m.returnField)) == "" {
		m.returnAddressStatus = "Add " + returnAddressLabel(m.returnField) + "."
		m.focusReturnAddressAddressField(m.returnField)
		return
	}
	switch m.returnField {
	case returnAddressFieldAddress:
		m.focusReturnAddressAddressField(returnAddressFieldStreet2)
	case returnAddressFieldStreet2:
		m.focusReturnAddressAddressField(returnAddressFieldCity)
	case returnAddressFieldCity:
		m.focusReturnAddressAddressField(returnAddressFieldState)
	case returnAddressFieldState:
		m.focusReturnAddressAddressField(returnAddressFieldZip)
	default:
		if field, label, missing := m.missingAccountReturnAddressField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingReturnAddressField(field)
			return
		}
		m.focusReturnAddressReceipt()
	}
}

func (m *Model) backAccountReturnAddressField() {
	switch m.returnField {
	case returnAddressFieldReceipt:
		m.focusReturnAddressAddressField(returnAddressFieldZip)
	case returnAddressFieldZip:
		m.focusReturnAddressAddressField(returnAddressFieldState)
	case returnAddressFieldState:
		m.focusReturnAddressAddressField(returnAddressFieldCity)
	case returnAddressFieldCity:
		m.focusReturnAddressAddressField(returnAddressFieldStreet2)
	case returnAddressFieldStreet2:
		m.focusReturnAddressAddressField(returnAddressFieldAddress)
	case returnAddressFieldAddress:
		m.focusReturnAddressName()
	default:
		m.accountFocus = accountFocusDashboard
		m.blurInputs()
	}
}

func (m *Model) focusRecipientName() {
	m.recipientField = recipientFieldName
	m.address.Blur()
	m.blurRecipientAddressInputs()
	m.toName.Focus()
}

func (m *Model) focusRecipientAddress() {
	m.focusRecipientAddressField(recipientFieldAddress)
}

func (m *Model) focusRecipientAddressField(field int) {
	m.ensureRecipientStructuredFromBacking()
	if !recipientAddressField(field) {
		field = recipientFieldAddress
	}
	m.recipientField = field
	m.toName.Blur()
	m.address.Blur()
	m.focusRecipientAddressInput(field)
}

func (m *Model) focusSavedRecipients() {
	if m.recipientField == recipientFieldName || recipientAddressField(m.recipientField) {
		m.recipientReturn = m.recipientField
	}
	m.recipientField = recipientFieldSaved
	m.toName.Blur()
	m.address.Blur()
	m.blurRecipientAddressInputs()
}

func (m *Model) focusRecipientReturn() {
	if recipientAddressField(m.recipientReturn) {
		m.focusRecipientAddressField(m.recipientReturn)
		return
	}
	m.focusRecipientName()
}

func (m *Model) advanceRecipientAddressField() tea.Cmd {
	m.ensureRecipientStructuredFromBacking()
	if recipientAddressFieldRequired(m.recipientField) && strings.TrimSpace(m.recipientAddressFieldValue(m.recipientField)) == "" {
		m.addressStatus = "Add " + recipientAddressLabel(m.recipientField) + "."
		m.focusRecipientAddressField(m.recipientField)
		return nil
	}
	switch m.recipientField {
	case recipientFieldAddress:
		m.focusRecipientAddressField(recipientFieldStreet2)
	case recipientFieldStreet2:
		m.focusRecipientAddressField(recipientFieldCity)
	case recipientFieldCity:
		m.focusRecipientAddressField(recipientFieldState)
	case recipientFieldState:
		m.focusRecipientAddressField(recipientFieldZip)
	default:
		if field, label, missing := m.missingRecipientRequiredField(); missing {
			m.addressStatus = "Add " + label + "."
			m.focusMissingRecipientField(field)
			return nil
		}
		return m.continueRecipientAddressCmd()
	}
	return nil
}

func (m *Model) backRecipientField() {
	switch m.recipientField {
	case recipientFieldZip:
		m.focusRecipientAddressField(recipientFieldState)
	case recipientFieldState:
		m.focusRecipientAddressField(recipientFieldCity)
	case recipientFieldCity:
		m.focusRecipientAddressField(recipientFieldStreet2)
	case recipientFieldStreet2:
		m.focusRecipientAddressField(recipientFieldAddress)
	case recipientFieldAddress:
		m.focusRecipientName()
	default:
		m.back()
	}
}

func senderReturnAddressField(field int) bool {
	return field >= senderFieldReturnAddress && field <= senderFieldReturnZip
}

func accountReturnAddressField(field int) bool {
	return field >= returnAddressFieldAddress && field <= returnAddressFieldZip
}

func recipientAddressField(field int) bool {
	return field >= recipientFieldAddress && field <= recipientFieldZip
}

func senderReturnAddressLabel(field int) string {
	switch field {
	case senderFieldReturnStreet2:
		return "street 2"
	case senderFieldReturnCity:
		return "city"
	case senderFieldReturnState:
		return "state"
	case senderFieldReturnZip:
		return "ZIP"
	default:
		return "street 1"
	}
}

func recipientAddressLabel(field int) string {
	switch field {
	case recipientFieldStreet2:
		return "street 2"
	case recipientFieldCity:
		return "city"
	case recipientFieldState:
		return "state"
	case recipientFieldZip:
		return "ZIP"
	default:
		return "street 1"
	}
}

func returnAddressLabel(field int) string {
	switch field {
	case returnAddressFieldStreet2:
		return "street 2"
	case returnAddressFieldCity:
		return "city"
	case returnAddressFieldState:
		return "state"
	case returnAddressFieldZip:
		return "ZIP"
	default:
		return "street 1"
	}
}

func (m *Model) senderReturnAddressFieldValue(field int) string {
	switch field {
	case senderFieldReturnStreet2:
		return m.returnStreet2.Value()
	case senderFieldReturnCity:
		return m.returnCity.Value()
	case senderFieldReturnState:
		return m.returnState.Value()
	case senderFieldReturnZip:
		return m.returnZip.Value()
	default:
		return m.returnStreet1.Value()
	}
}

func (m *Model) recipientAddressFieldValue(field int) string {
	switch field {
	case recipientFieldStreet2:
		return m.recipientStreet2.Value()
	case recipientFieldCity:
		return m.recipientCity.Value()
	case recipientFieldState:
		return m.recipientState.Value()
	case recipientFieldZip:
		return m.recipientZip.Value()
	default:
		return m.recipientStreet1.Value()
	}
}

func (m *Model) returnAddressFieldValue(field int) string {
	switch field {
	case returnAddressFieldStreet2:
		return m.returnStreet2.Value()
	case returnAddressFieldCity:
		return m.returnCity.Value()
	case returnAddressFieldState:
		return m.returnState.Value()
	case returnAddressFieldZip:
		return m.returnZip.Value()
	default:
		return m.returnStreet1.Value()
	}
}

func senderReturnAddressFieldRequired(field int) bool {
	return field != senderFieldReturnStreet2
}

func recipientAddressFieldRequired(field int) bool {
	return field != recipientFieldStreet2
}

func returnAddressFieldRequired(field int) bool {
	return field != returnAddressFieldStreet2
}

func contactAddressField(field int) bool {
	return field >= contactFieldAddress && field <= contactFieldZip
}

func contactAddressLabel(field int) string {
	switch field {
	case contactFieldStreet2:
		return "street 2"
	case contactFieldCity:
		return "city"
	case contactFieldState:
		return "state"
	case contactFieldZip:
		return "ZIP"
	default:
		return "street 1"
	}
}

func (m *Model) contactAddressFieldValue(field int) string {
	switch field {
	case contactFieldStreet2:
		return m.contactStreet2.Value()
	case contactFieldCity:
		return m.contactCity.Value()
	case contactFieldState:
		return m.contactState.Value()
	case contactFieldZip:
		return m.contactZip.Value()
	default:
		return m.contactStreet1.Value()
	}
}

func (m *Model) missingSenderRequiredField() (int, string, bool) {
	if strings.TrimSpace(m.fromName.Value()) == "" {
		return senderFieldName, "sender name", true
	}
	parts := m.returnAddressParts()
	if !m.returnStructuredAddressPresent() && strings.TrimSpace(m.returnAddr.Value()) != "" {
		parts = parseStructuredAddress(m.returnAddr.Value())
	}
	required := []struct {
		field int
		value string
	}{
		{senderFieldReturnAddress, parts.street1},
		{senderFieldReturnCity, parts.city},
		{senderFieldReturnState, parts.state},
		{senderFieldReturnZip, parts.zip},
	}
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			return item.field, senderReturnAddressLabel(item.field), true
		}
	}
	return 0, "", false
}

func (m *Model) missingRecipientRequiredField() (int, string, bool) {
	if strings.TrimSpace(m.toName.Value()) == "" {
		return recipientFieldName, "recipient name", true
	}
	parts := m.recipientAddressParts()
	if !m.recipientStructuredAddressPresent() && strings.TrimSpace(m.address.Value()) != "" {
		parts = parseStructuredAddress(m.address.Value())
	}
	required := []struct {
		field int
		value string
	}{
		{recipientFieldAddress, parts.street1},
		{recipientFieldCity, parts.city},
		{recipientFieldState, parts.state},
		{recipientFieldZip, parts.zip},
	}
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			return item.field, recipientAddressLabel(item.field), true
		}
	}
	return 0, "", false
}

func (m *Model) missingAccountReturnAddressField() (int, string, bool) {
	if strings.TrimSpace(m.returnName.Value()) == "" {
		return returnAddressFieldName, "sender name", true
	}
	parts := m.returnAddressParts()
	if !m.returnStructuredAddressPresent() && strings.TrimSpace(m.returnAddr.Value()) != "" {
		parts = parseStructuredAddress(m.returnAddr.Value())
	}
	required := []struct {
		field int
		value string
	}{
		{returnAddressFieldAddress, parts.street1},
		{returnAddressFieldCity, parts.city},
		{returnAddressFieldState, parts.state},
		{returnAddressFieldZip, parts.zip},
	}
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			return item.field, returnAddressLabel(item.field), true
		}
	}
	return 0, "", false
}

func (m *Model) missingContactRequiredField() (int, string, bool) {
	if strings.TrimSpace(m.contactName.Value()) == "" {
		return contactFieldName, "recipient name", true
	}
	parts := m.contactAddressParts()
	required := []struct {
		field int
		value string
	}{
		{contactFieldAddress, parts.street1},
		{contactFieldCity, parts.city},
		{contactFieldState, parts.state},
		{contactFieldZip, parts.zip},
	}
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			return item.field, contactAddressLabel(item.field), true
		}
	}
	return 0, "", false
}

func (m *Model) focusMissingSenderField(field int) {
	if field == senderFieldName {
		m.focusSenderName()
		return
	}
	m.focusSenderReturnAddressField(field)
}

func (m *Model) focusMissingRecipientField(field int) {
	if field == recipientFieldName {
		m.focusRecipientName()
		return
	}
	m.focusRecipientAddressField(field)
}

func (m *Model) focusMissingReturnAddressField(field int) {
	if field == returnAddressFieldName {
		m.focusReturnAddressName()
		return
	}
	m.focusReturnAddressAddressField(field)
}

func (m *Model) focusMissingContactField(field int) {
	if field == contactFieldName {
		m.focusContactName()
		return
	}
	m.focusContactAddressField(field)
}

func (m *Model) blurReturnAddressInputs() {
	m.returnStreet1.Blur()
	m.returnStreet2.Blur()
	m.returnCity.Blur()
	m.returnState.Blur()
	m.returnZip.Blur()
}

func (m *Model) blurRecipientAddressInputs() {
	m.recipientStreet1.Blur()
	m.recipientStreet2.Blur()
	m.recipientCity.Blur()
	m.recipientState.Blur()
	m.recipientZip.Blur()
}

func (m *Model) blurContactAddressInputs() {
	m.contactStreet1.Blur()
	m.contactStreet2.Blur()
	m.contactCity.Blur()
	m.contactState.Blur()
	m.contactZip.Blur()
}

func (m *Model) focusReturnAddressInputForSender(field int) {
	m.blurReturnAddressInputs()
	switch field {
	case senderFieldReturnStreet2:
		m.returnStreet2.Focus()
	case senderFieldReturnCity:
		m.returnCity.Focus()
	case senderFieldReturnState:
		m.returnState.Focus()
	case senderFieldReturnZip:
		m.returnZip.Focus()
	default:
		m.returnStreet1.Focus()
	}
}

func (m *Model) focusReturnAddressInputForAccount(field int) {
	m.blurReturnAddressInputs()
	switch field {
	case returnAddressFieldStreet2:
		m.returnStreet2.Focus()
	case returnAddressFieldCity:
		m.returnCity.Focus()
	case returnAddressFieldState:
		m.returnState.Focus()
	case returnAddressFieldZip:
		m.returnZip.Focus()
	default:
		m.returnStreet1.Focus()
	}
}

func (m *Model) focusRecipientAddressInput(field int) {
	m.blurRecipientAddressInputs()
	switch field {
	case recipientFieldStreet2:
		m.recipientStreet2.Focus()
	case recipientFieldCity:
		m.recipientCity.Focus()
	case recipientFieldState:
		m.recipientState.Focus()
	case recipientFieldZip:
		m.recipientZip.Focus()
	default:
		m.recipientStreet1.Focus()
	}
}

func (m *Model) focusContactAddressField(field int) {
	m.contactField = field
	m.contactName.Blur()
	m.blurContactAddressInputs()
	switch field {
	case contactFieldStreet2:
		m.contactStreet2.Focus()
	case contactFieldCity:
		m.contactCity.Focus()
	case contactFieldState:
		m.contactState.Focus()
	case contactFieldZip:
		m.contactZip.Focus()
	default:
		m.contactStreet1.Focus()
	}
}

func (m *Model) focusContactName() {
	m.contactField = contactFieldName
	m.blurContactAddressInputs()
	m.contactName.Focus()
}

func (m *Model) updateSenderReturnAddressInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.senderField {
	case senderFieldReturnStreet2:
		m.returnStreet2, cmd = m.returnStreet2.Update(msg)
	case senderFieldReturnCity:
		m.returnCity, cmd = m.returnCity.Update(msg)
	case senderFieldReturnState:
		m.returnState, cmd = m.returnState.Update(msg)
	case senderFieldReturnZip:
		m.returnZip, cmd = m.returnZip.Update(msg)
	default:
		m.returnStreet1, cmd = m.returnStreet1.Update(msg)
	}
	m.syncReturnAddressBacking()
	return cmd
}

func (m *Model) updateAccountReturnAddressInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.returnField {
	case returnAddressFieldStreet2:
		m.returnStreet2, cmd = m.returnStreet2.Update(msg)
	case returnAddressFieldCity:
		m.returnCity, cmd = m.returnCity.Update(msg)
	case returnAddressFieldState:
		m.returnState, cmd = m.returnState.Update(msg)
	case returnAddressFieldZip:
		m.returnZip, cmd = m.returnZip.Update(msg)
	default:
		m.returnStreet1, cmd = m.returnStreet1.Update(msg)
	}
	m.syncReturnAddressBacking()
	return cmd
}

func (m *Model) updateRecipientAddressInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.recipientField {
	case recipientFieldStreet2:
		m.recipientStreet2, cmd = m.recipientStreet2.Update(msg)
	case recipientFieldCity:
		m.recipientCity, cmd = m.recipientCity.Update(msg)
	case recipientFieldState:
		m.recipientState, cmd = m.recipientState.Update(msg)
	case recipientFieldZip:
		m.recipientZip, cmd = m.recipientZip.Update(msg)
	default:
		m.recipientStreet1, cmd = m.recipientStreet1.Update(msg)
	}
	m.syncRecipientAddressBacking()
	return cmd
}

func (m *Model) updateContactAddressInput(msg tea.Msg) tea.Cmd {
	var cmd tea.Cmd
	switch m.contactField {
	case contactFieldStreet2:
		m.contactStreet2, cmd = m.contactStreet2.Update(msg)
	case contactFieldCity:
		m.contactCity, cmd = m.contactCity.Update(msg)
	case contactFieldState:
		m.contactState, cmd = m.contactState.Update(msg)
	case contactFieldZip:
		m.contactZip, cmd = m.contactZip.Update(msg)
	default:
		m.contactStreet1, cmd = m.contactStreet1.Update(msg)
	}
	return cmd
}

func (m *Model) savedRecipientPickerAvailable() bool {
	return m.editingContact == "" && len(m.accountContacts) > 0
}

func (m *Model) sessionText() string {
	return m.accountLabel()
}

func (m *Model) next() {
	switch m.step {
	case stepWelcome:
		m.step = stepFrom
		m.refreshReturnAddress()
		m.focusSenderName()
	case stepFrom:
		if m.senderField == senderFieldName {
			m.focusSenderNext()
			return
		}
		if senderReturnAddressField(m.senderField) {
			_ = m.advanceSenderAddressField()
			return
		}
		m.step = stepTo
		m.senderField = senderFieldName
		m.blurInputs()
		m.recipientField = recipientFieldName
		m.recipientReturn = recipientFieldName
		m.refreshContacts()
		m.toName.Focus()
	case stepTo:
		switch m.recipientField {
		case recipientFieldName, recipientFieldSaved:
			m.focusRecipientAddress()
			return
		default:
			if recipientAddressField(m.recipientField) {
				_ = m.advanceRecipientAddressField()
			}
		}
	case stepAddress:
		m.step = stepBody
		m.address.Blur()
		m.body.Focus()
	case stepBody:
		m.advanceBodyToReview()
	case stepPreview:
		// require explicit send
	case stepReview:
		// require explicit confirmation
	case stepSent:
		// handled directly by Update so the copy and behavior stay aligned.
	}
}

func (m *Model) advanceSenderToRecipient() {
	m.step = stepTo
	m.senderField = senderFieldName
	m.blurInputs()
	m.recipientField = recipientFieldName
	m.recipientReturn = recipientFieldName
	m.refreshContacts()
	m.toName.Focus()
}

func (m *Model) advanceRecipientToBody() {
	m.editingContact = ""
	m.step = stepBody
	m.recipientField = recipientFieldName
	m.recipientReturn = recipientFieldName
	m.address.Blur()
	m.blurRecipientAddressInputs()
	m.body.Focus()
	m.saveDraft()
}

func (m *Model) advanceBodyToReview() {
	m.body.Blur()
	m.sendReview = m.buildSendReview()
	m.checkoutStatus = ""
	m.returnStep = stepBody
	m.step = stepReview
}

func (m *Model) openReviewFromBodyCmd() tea.Cmd {
	if m.returnAddressRequired() && !m.returnAddressView.Ready {
		m.step = stepFrom
		if field, _, missing := m.missingSenderRequiredField(); missing {
			m.focusMissingSenderField(field)
			return m.continueSenderCmd()
		}
		m.focusSenderReturnAddress()
		if m.returnAddressDecisionActive() || m.returnAddressBlocked() {
			m.returnAddressStatus = m.returnAddressValidationSummary()
			return nil
		}
		return m.continueSenderCmd()
	}
	if m.recipientAddressValidationRequired() && !m.recipientAddressValidationReady() {
		m.step = stepTo
		if field, _, missing := m.missingRecipientRequiredField(); missing {
			m.focusMissingRecipientField(field)
			return m.continueRecipientAddressCmd()
		}
		m.focusRecipientAddressField(recipientFieldZip)
		if m.recipientAddressDecisionActive() || m.recipientAddressBlocked() {
			m.addressStatus = m.recipientAddressValidationBlockMessage()
			return nil
		}
		return m.continueRecipientAddressCmd()
	}
	m.advanceBodyToReview()
	return nil
}

func (m *Model) welcomeView() string {
	review := m.buildSendReview()
	draft := "no draft yet"
	if m.hasDraftContent() {
		draft = "draft in progress"
	}
	if review.Preview.Complete() {
		draft = "ready for review"
	}
	lead := "Real mail, sent like code."
	if m.width > 0 && m.appWidth() < 58 {
		lead = "Real mail."
	}
	sub := "Compose a letter, confirm the mailing details, then pay."
	if m.width > 0 && m.appWidth() < 58 {
		sub = "Write. Confirm. Pay."
	}
	price := "starts at " + app.Money{Currency: "USD", Cents: 299}.Display()

	return m.joinPanels(
		m.panel("start", lipgloss.JoinVertical(
			lipgloss.Left,
			m.title(lead),
			m.muted(sub),
			"",
			m.kv("draft", draft),
			m.muted(price),
		)),
		m.panel("sender", lipgloss.JoinVertical(
			lipgloss.Left,
			m.kv("name", m.senderProfileNameSummary()),
			m.kv("return address", m.returnAddressValidationSummary()),
			m.kv("contact email", m.senderProfileReceiptSummary()),
		)),
	)
}

func (m *Model) splashView() string {
	return lipgloss.JoinVertical(
		lipgloss.Center,
		m.title("stamps.sh"),
		m.muted("real mail, sent like code"),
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
	if m.senderProfileNeedsAttention() {
		lines := []string{
			m.muted("Sender profile: saved sender; US return address."),
			m.compactInputView("name", m.fromName.View(), m.senderField == senderFieldName),
			m.muted("return address"),
		}
		lines = append(lines, m.senderReturnAddressFormLines()...)
		lines = append(lines,
			m.compactInputView("email", m.receiptEmail.View(), m.senderField == senderFieldReceipt),
		)
		lines = append(lines, m.returnValidationSummaryLines()...)
		return m.widePanel("sender", lipgloss.JoinVertical(lipgloss.Left, lines...))
	}

	lines := []string{
		m.fieldView("name", m.fromName.View(), m.senderField == senderFieldName),
	}
	lines = append(lines,
		"",
		m.fieldView("email", m.receiptEmail.View(), m.senderField == senderFieldReceipt),
	)
	left := m.panel("sender", lipgloss.JoinVertical(lipgloss.Left, lines...))
	right := m.senderProfilePanel()
	return m.joinPanels(left, right)
}

func (m *Model) senderProfilePanel() string {
	lines := []string{
		m.muted("One saved sender profile for outgoing mail."),
		m.muted("Save stores defaults; check verifies return address."),
		"",
		m.kv("sender", m.valueOr(m.fromName.Value(), m.senderProfileNameSummary())),
		m.kv("contact email", m.senderProfileReceiptSummary()),
	}
	lines = append(lines,
		m.kv("return address", m.returnAddressSummary()),
		m.statusKV("address check", m.returnAddressValidationSummary()),
	)
	return m.panel("sender profile", lipgloss.JoinVertical(lipgloss.Left, lines...))
}

func (m *Model) recipientView() string {
	lines := []string{
		m.compactInputView("name", m.toName.View(), m.recipientField == recipientFieldName && m.step != stepAddress),
		"",
		m.muted("mailing address"),
	}
	lines = append(lines, m.recipientAddressFormLines()...)
	if m.addressStatus != "" || m.recipientValidationMatchesCurrent() {
		lines = append(lines, "")
		lines = append(lines, m.recipientValidationSummaryLines()...)
	}
	left := m.panel("recipient", lipgloss.JoinVertical(lipgloss.Left, lines...))
	right := m.recipientSidePanel()
	return m.joinPanels(left, right)
}

func (m *Model) recipientSidePanel() string {
	if m.userID != "" && m.contactService != nil {
		title := "saved recipients"
		if m.recipientField == recipientFieldSaved {
			title = "› saved recipients"
		}
		return m.panel(title, m.savedContactListText())
	}
	return m.panel("mail", lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("country", "US"),
		m.kv("letter", "real mail"),
		m.kv("address", "checked before payment"),
	))
}

func (m *Model) savedContactListText() string {
	lines := []string{}
	if len(m.accountContacts) > 0 {
		if m.recipientField == recipientFieldSaved {
			lines = append(lines,
				m.muted("enter use recipient"),
				m.muted("up/down choose"),
				m.muted("left returns to form"),
			)
		} else {
			lines = append(lines, m.muted("right to choose saved recipient"))
		}
	}
	if m.recipientSaveAvailable() {
		label := "ctrl+s save current"
		if m.editingContact != "" {
			label = "ctrl+s update current"
		}
		lines = append(lines, m.muted(label))
	}
	if m.contactStatus != "" {
		lines = append(lines, m.muted(m.contactStatus))
	}
	lines = append(lines, "")
	if len(m.accountContacts) == 0 {
		lines = append(lines, m.text("No saved recipients yet."))
		if !m.currentRecipientComplete() {
			lines = append(lines, m.muted("Add a name and address, then save."))
		}
		return lipgloss.JoinVertical(lipgloss.Left, lines...)
	}
	selected := m.selectedContactIndex()
	start, end := visibleWindow(len(m.accountContacts), selected, accountListWindowSize)
	if start > 0 {
		lines = append(lines, m.muted(fmt.Sprintf("↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		contact := m.accountContacts[i]
		prefix := "  "
		style := m.roleStyle(tuiRoleMuted)
		if i == selected && m.recipientField == recipientFieldSaved {
			prefix = "› "
			style = m.roleStyle(tuiRoleAccent).Bold(true)
		}
		lines = append(lines, style.Render(prefix+contact.Name))
		if firstLine := contactAddressFirstLine(contact); firstLine != "" {
			lines = append(lines, m.muted("  "+firstLine))
		}
		lines = append(lines, "  "+m.statusLine("address check: ", contactAddressCheckLabel(contact)))
	}
	if end < len(m.accountContacts) {
		lines = append(lines, m.muted(fmt.Sprintf("↓ %d more", len(m.accountContacts)-end)))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) letterView() string {
	editor := m.r.NewStyle().
		Border(lipgloss.Border{Left: "│"}).
		BorderForeground(m.color(tuiRoleAccent)).
		PaddingLeft(1).
		Width(m.appWidth() - 2).
		Render(m.body.View())
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.title("letter"),
		m.muted("Plain text becomes a print-ready letter."),
		"",
		editor,
	)
}

func (m *Model) fieldView(label, control string, focused bool) string {
	labelStyle := m.roleStyle(tuiRoleLabel)
	fieldStyle := m.r.NewStyle().
		Border(lipgloss.Border{Left: "│"}).
		BorderForeground(m.color(tuiRoleBorder))
	if focused {
		fieldStyle = fieldStyle.BorderForeground(m.color(tuiRoleAccent))
		labelStyle = labelStyle.Foreground(m.color(tuiRoleAccent)).Bold(true)
	}
	return fieldStyle.
		PaddingLeft(1).
		Render(lipgloss.JoinVertical(
			lipgloss.Left,
			labelStyle.Render(label),
			control,
		))
}

func (m *Model) compactInputView(label, control string, focused bool) string {
	marker := "  "
	labelStyle := m.roleStyle(tuiRoleLabel)
	if focused {
		marker = "› "
		labelStyle = labelStyle.Foreground(m.color(tuiRoleAccent)).Bold(true)
	}
	return marker + labelStyle.Width(13).Render(label) + " " + control
}

func (m *Model) senderReturnAddressFormLines() []string {
	return []string{
		m.compactInputView("street 1", m.returnStreet1.View(), m.senderField == senderFieldReturnAddress && !m.returnAddressDecisionActive()),
		m.compactInputView("street 2 opt", m.returnStreet2.View(), m.senderField == senderFieldReturnStreet2 && !m.returnAddressDecisionActive()),
		m.compactInputView("city", m.returnCity.View(), m.senderField == senderFieldReturnCity && !m.returnAddressDecisionActive()),
		m.compactInputView("state", m.returnState.View(), m.senderField == senderFieldReturnState && !m.returnAddressDecisionActive()),
		m.compactInputView("ZIP", m.returnZip.View(), m.senderField == senderFieldReturnZip && !m.returnAddressDecisionActive()),
	}
}

func (m *Model) recipientAddressFormLines() []string {
	return []string{
		m.compactInputView("street 1", m.recipientStreet1.View(), m.recipientField == recipientFieldAddress && !m.recipientAddressDecisionActive()),
		m.compactInputView("street 2 opt", m.recipientStreet2.View(), m.recipientField == recipientFieldStreet2 && !m.recipientAddressDecisionActive()),
		m.compactInputView("city", m.recipientCity.View(), m.recipientField == recipientFieldCity && !m.recipientAddressDecisionActive()),
		m.compactInputView("state", m.recipientState.View(), m.recipientField == recipientFieldState && !m.recipientAddressDecisionActive()),
		m.compactInputView("ZIP", m.recipientZip.View(), m.recipientField == recipientFieldZip && !m.recipientAddressDecisionActive()),
	}
}

func (m *Model) accountReturnAddressFormLines() []string {
	return []string{
		m.compactInputView("street 1", m.returnStreet1.View(), m.returnField == returnAddressFieldAddress),
		m.compactInputView("street 2 opt", m.returnStreet2.View(), m.returnField == returnAddressFieldStreet2),
		m.compactInputView("city", m.returnCity.View(), m.returnField == returnAddressFieldCity),
		m.compactInputView("state", m.returnState.View(), m.returnField == returnAddressFieldState),
		m.compactInputView("ZIP", m.returnZip.View(), m.returnField == returnAddressFieldZip),
	}
}

func (m *Model) contactAddressFormLines() []string {
	return []string{
		m.compactInputView("street 1", m.contactStreet1.View(), m.contactField == contactFieldAddress),
		m.compactInputView("street 2 opt", m.contactStreet2.View(), m.contactField == contactFieldStreet2),
		m.compactInputView("city", m.contactCity.View(), m.contactField == contactFieldCity),
		m.compactInputView("state", m.contactState.View(), m.contactField == contactFieldState),
		m.compactInputView("ZIP", m.contactZip.View(), m.contactField == contactFieldZip),
	}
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
	}
	if m.returnAddressRequired() && !m.returnAddressView.Ready {
		lines = append(lines, m.kv("Sender profile", m.returnAddressPaymentBlockMessage()))
	}
	if validationLines := m.recipientValidationSummaryLines(); len(validationLines) > 0 {
		lines = append(lines, validationLines...)
	}
	lines = append(lines,
		"",
		"Letter:",
		m.kv("Pages", fmt.Sprintf("%d", render.CustomerPageCount(artifact))),
		m.kv("Words", fmt.Sprintf("%d", artifact.WordCount)),
		m.kv("Price", price),
		m.kv("Reference", previewMailReference(artifact)),
	)
	if !m.compactPreview() {
		return lines
	}

	lines = []string{
		m.kv("To", preview.DisplayToName()),
		m.kv("Addr", preview.DisplayAddressBlock()),
	}
	if m.returnAddressRequired() && !m.returnAddressView.Ready {
		lines = append(lines, m.kv("Sender profile", m.returnAddressPaymentBlockMessage()))
	}
	if validationLines := m.recipientValidationSummaryLines(); len(validationLines) > 0 {
		lines = append(lines, validationLines...)
	}
	lines = append(lines,
		m.kv("Pages", fmt.Sprintf("%d", render.CustomerPageCount(artifact))),
		m.kv("Price", price),
		m.kv("Reference", previewMailReference(artifact)),
	)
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
	pages := customerPreviewPages(artifact)
	if len(pages) == 0 {
		return nil
	}
	pageIndex := clamp(m.previewPage, 0, len(pages)-1)
	page := pages[pageIndex]
	lines := []string{fmt.Sprintf("--- page %d/%d ---", page.Number, len(pages))}
	for _, line := range page.Lines {
		lines = append(lines, strings.TrimRight(line, " \t"))
	}
	return lines
}

func customerPreviewPages(artifact render.Artifact) []render.Page {
	if len(artifact.Pages) == 0 {
		return nil
	}
	writtenPageCount := render.CustomerPageCount(artifact)
	if writtenPageCount <= 0 || writtenPageCount >= len(artifact.Pages) {
		return artifact.Pages
	}
	source := artifact.Pages[len(artifact.Pages)-writtenPageCount:]
	pages := make([]render.Page, len(source))
	for i, page := range source {
		pages[i] = page
		pages[i].Number = i + 1
	}
	return pages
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
	pages := customerPreviewPages(artifact)
	if len(pages) == 0 {
		return "page 1/1"
	}
	pageIndex := clamp(m.previewPage, 0, len(pages)-1)
	return fmt.Sprintf("page %d/%d", pages[pageIndex].Number, len(pages))
}

func (m *Model) draftPreview() app.DraftPreview {
	return app.BuildDraftPreview(m.draftInput())
}

func (m *Model) draftInput() app.DraftInput {
	return app.DraftInput{
		FromName:     m.fromName.Value(),
		ContactEmail: m.returnAddressReceiptValue(),
		ToName:       m.toName.Value(),
		Address:      m.recipientAddressString(),
		Body:         m.body.Value(),
	}
}

func (m *Model) currentRecipientValidationInput() (app.AddressValidationInput, bool) {
	if m.addressValidation == nil || m.userID == "" {
		return app.AddressValidationInput{}, false
	}
	name := strings.TrimSpace(m.toName.Value())
	structured := m.recipientStructuredAddress()
	address := domain.NewAddress(m.recipientAddressString())
	if structured.ValidUS() {
		address = structured.MailingAddress()
	}
	if name == "" || address.Empty() {
		return app.AddressValidationInput{}, false
	}
	return app.AddressValidationInput{
		UserID:            m.userID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              name,
		Address:           address,
		StructuredAddress: structured,
		Country:           "US",
	}, true
}

func (m *Model) currentRecipientValidationKey() string {
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		return ""
	}
	return recipientValidationKey(input)
}

func recipientValidationKey(input app.AddressValidationInput) string {
	if input.StructuredAddress.ValidUS() {
		input.Address = input.StructuredAddress.MailingAddress()
		input.Country = input.StructuredAddress.Country
	}
	parts := []string{
		string(input.UserID),
		string(input.Purpose),
		strings.TrimSpace(input.Name),
		strings.ToUpper(strings.TrimSpace(input.Country)),
	}
	parts = append(parts, input.Address.Lines()...)
	return strings.Join(parts, "\x00")
}

type structuredAddressParts struct {
	street1 string
	street2 string
	city    string
	state   string
	zip     string
}

func structuredAddressString(parts structuredAddressParts) string {
	lines := []string{}
	if street1 := strings.TrimSpace(parts.street1); street1 != "" {
		lines = append(lines, street1)
	}
	if street2 := strings.TrimSpace(parts.street2); street2 != "" {
		lines = append(lines, street2)
	}
	city := strings.TrimSpace(parts.city)
	state := strings.ToUpper(strings.TrimSpace(parts.state))
	zip := strings.TrimSpace(parts.zip)
	cityLine := city
	if cityLine != "" && (state != "" || zip != "") {
		cityLine += ","
	}
	tail := strings.TrimSpace(strings.Join(nonEmptyStrings(state, zip), " "))
	if tail != "" {
		cityLine = strings.TrimSpace(cityLine + " " + tail)
	}
	if cityLine != "" {
		lines = append(lines, cityLine)
	}
	return strings.Join(lines, "\n")
}

func parseStructuredAddress(value string) structuredAddressParts {
	lines := addressLines(value)
	if len(lines) == 0 {
		return structuredAddressParts{}
	}
	parts := structuredAddressParts{street1: lines[0]}
	if len(lines) == 1 {
		return parts
	}
	last := lines[len(lines)-1]
	if len(lines) > 2 {
		parts.street2 = strings.Join(lines[1:len(lines)-1], " ")
	}
	parts.city, parts.state, parts.zip = parseCityStateZip(last)
	return parts
}

func parseCityStateZip(value string) (string, string, string) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", "", ""
	}
	if before, after, ok := strings.Cut(value, ","); ok {
		fields := strings.Fields(after)
		state, zip := splitStateZip(fields)
		return strings.TrimSpace(before), state, zip
	}
	fields := strings.Fields(value)
	if len(fields) >= 3 {
		city := strings.Join(fields[:len(fields)-2], " ")
		return city, fields[len(fields)-2], fields[len(fields)-1]
	}
	if len(fields) == 2 {
		return "", fields[0], fields[1]
	}
	return value, "", ""
}

func splitStateZip(fields []string) (string, string) {
	switch len(fields) {
	case 0:
		return "", ""
	case 1:
		return fields[0], ""
	default:
		return fields[0], strings.Join(fields[1:], " ")
	}
}

func addressLines(value string) []string {
	raw := strings.Split(strings.TrimSpace(value), "\n")
	lines := make([]string, 0, len(raw))
	for _, line := range raw {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func nonEmptyStrings(values ...string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}

func structuredAddressRequiredComplete(parts structuredAddressParts) bool {
	return strings.TrimSpace(parts.street1) != "" &&
		strings.TrimSpace(parts.city) != "" &&
		strings.TrimSpace(parts.state) != "" &&
		strings.TrimSpace(parts.zip) != ""
}

func structuredAddressFromParts(parts structuredAddressParts) domain.StructuredAddress {
	return domain.NewStructuredAddress(parts.street1, parts.street2, parts.city, parts.state, parts.zip, "US")
}

func (m *Model) recipientAddressParts() structuredAddressParts {
	return structuredAddressParts{
		street1: m.recipientStreet1.Value(),
		street2: m.recipientStreet2.Value(),
		city:    m.recipientCity.Value(),
		state:   m.recipientState.Value(),
		zip:     m.recipientZip.Value(),
	}
}

func (m *Model) recipientStructuredAddressPresent() bool {
	parts := m.recipientAddressParts()
	return strings.TrimSpace(parts.street1) != "" ||
		strings.TrimSpace(parts.street2) != "" ||
		strings.TrimSpace(parts.city) != "" ||
		strings.TrimSpace(parts.state) != "" ||
		strings.TrimSpace(parts.zip) != ""
}

func (m *Model) recipientAddressString() string {
	if m.recipientStructuredAddressPresent() {
		return structuredAddressString(m.recipientAddressParts())
	}
	return strings.TrimSpace(m.address.Value())
}

func (m *Model) recipientStructuredAddress() domain.StructuredAddress {
	if m.recipientStructuredAddressPresent() {
		return structuredAddressFromParts(m.recipientAddressParts())
	}
	return structuredAddressFromParts(parseStructuredAddress(m.address.Value()))
}

func (m *Model) setRecipientAddressString(value string) {
	value = strings.TrimSpace(value)
	m.address.SetValue(value)
	parts := parseStructuredAddress(value)
	m.recipientStreet1.SetValue(parts.street1)
	m.recipientStreet2.SetValue(parts.street2)
	m.recipientCity.SetValue(parts.city)
	m.recipientState.SetValue(strings.ToUpper(strings.TrimSpace(parts.state)))
	m.recipientZip.SetValue(parts.zip)
}

func (m *Model) syncRecipientAddressBacking() {
	m.address.SetValue(structuredAddressString(m.recipientAddressParts()))
}

func (m *Model) ensureRecipientStructuredFromBacking() {
	if !m.recipientStructuredAddressPresent() && strings.TrimSpace(m.address.Value()) != "" {
		m.setRecipientAddressString(m.address.Value())
	}
}

func (m *Model) contactAddressParts() structuredAddressParts {
	return structuredAddressParts{
		street1: m.contactStreet1.Value(),
		street2: m.contactStreet2.Value(),
		city:    m.contactCity.Value(),
		state:   m.contactState.Value(),
		zip:     m.contactZip.Value(),
	}
}

func (m *Model) contactAddressString() string {
	return structuredAddressString(m.contactAddressParts())
}

func (m *Model) contactStructuredAddress() domain.StructuredAddress {
	return structuredAddressFromParts(m.contactAddressParts())
}

func (m *Model) setContactFromContact(contact domain.Contact) {
	m.contactName.SetValue(contact.Name)
	address := contact.MailingAddress().String()
	if !contact.StructuredAddress.Empty() {
		address = structuredAddressString(structuredAddressParts{
			street1: contact.StructuredAddress.Street1,
			street2: contact.StructuredAddress.Street2,
			city:    contact.StructuredAddress.City,
			state:   contact.StructuredAddress.State,
			zip:     contact.StructuredAddress.PostalCode,
		})
	}
	parts := parseStructuredAddress(address)
	m.contactStreet1.SetValue(parts.street1)
	m.contactStreet2.SetValue(parts.street2)
	m.contactCity.SetValue(parts.city)
	m.contactState.SetValue(strings.ToUpper(strings.TrimSpace(parts.state)))
	m.contactZip.SetValue(parts.zip)
}

func (m *Model) returnAddressParts() structuredAddressParts {
	return structuredAddressParts{
		street1: m.returnStreet1.Value(),
		street2: m.returnStreet2.Value(),
		city:    m.returnCity.Value(),
		state:   m.returnState.Value(),
		zip:     m.returnZip.Value(),
	}
}

func (m *Model) returnStructuredAddressPresent() bool {
	parts := m.returnAddressParts()
	return strings.TrimSpace(parts.street1) != "" ||
		strings.TrimSpace(parts.street2) != "" ||
		strings.TrimSpace(parts.city) != "" ||
		strings.TrimSpace(parts.state) != "" ||
		strings.TrimSpace(parts.zip) != ""
}

func (m *Model) returnAddressString() string {
	if m.returnStructuredAddressPresent() {
		return structuredAddressString(m.returnAddressParts())
	}
	return strings.TrimSpace(m.returnAddr.Value())
}

func (m *Model) returnStructuredAddress() domain.StructuredAddress {
	if m.returnStructuredAddressPresent() {
		return structuredAddressFromParts(m.returnAddressParts())
	}
	return structuredAddressFromParts(parseStructuredAddress(m.returnAddr.Value()))
}

func (m *Model) setReturnAddressString(value string) {
	value = strings.TrimSpace(value)
	m.returnAddr.SetValue(value)
	parts := parseStructuredAddress(value)
	m.returnStreet1.SetValue(parts.street1)
	m.returnStreet2.SetValue(parts.street2)
	m.returnCity.SetValue(parts.city)
	m.returnState.SetValue(strings.ToUpper(strings.TrimSpace(parts.state)))
	m.returnZip.SetValue(parts.zip)
}

func (m *Model) syncReturnAddressBacking() {
	m.returnAddr.SetValue(structuredAddressString(m.returnAddressParts()))
}

func (m *Model) ensureReturnStructuredFromBacking() {
	if !m.returnStructuredAddressPresent() && strings.TrimSpace(m.returnAddr.Value()) != "" {
		m.setReturnAddressString(m.returnAddr.Value())
	}
}

func (m *Model) recipientAddressValidationRequired() bool {
	if m.addressValidation == nil || m.userID == "" {
		return false
	}
	return m.currentRecipientComplete()
}

func (m *Model) recipientValidationMatchesCurrent() bool {
	key := m.currentRecipientValidationKey()
	return key != "" && key == m.recipientValidationKey
}

func (m *Model) currentRecipientValidation() app.AddressValidationReview {
	if m.recipientValidationMatchesCurrent() {
		return m.recipientValidation
	}
	return app.AddressValidationReview{}
}

func (m *Model) recipientAddressValidationReady() bool {
	return m.recipientValidationMatchesCurrent() && m.recipientValidation.CanUseForMail
}

func (m *Model) recipientAddressNeedsDecision() bool {
	return m.recipientValidationMatchesCurrent() && addressReviewNeedsDecision(m.recipientValidation)
}

func (m *Model) recipientAddressCanRetry() bool {
	return m.recipientValidationMatchesCurrent() &&
		m.recipientValidation.State == app.AddressValidationReviewBlocked &&
		m.recipientValidation.CanValidate
}

func (m *Model) recipientAddressNeedsValidation() bool {
	return m.recipientValidationMatchesCurrent() &&
		m.recipientValidation.State == app.AddressValidationReviewNeedsValidate &&
		m.recipientValidation.CanValidate
}

func (m *Model) recipientAddressBlocked() bool {
	return m.recipientValidationMatchesCurrent() &&
		m.recipientValidation.State == app.AddressValidationReviewBlocked
}

func (m *Model) recipientAddressDecisionActive() bool {
	if !m.recipientValidationMatchesCurrent() {
		return false
	}
	return addressReviewNeedsDecision(m.recipientValidation)
}

func addressReviewNeedsDecision(review app.AddressValidationReview) bool {
	return review.State == app.AddressValidationReviewNeedsReview && review.CanApprove && !review.CanUseForMail
}

func (m *Model) recipientAddressValidationBlockMessage() string {
	if m.recipientValidationMatchesCurrent() && m.recipientValidation.Message != "" {
		return addressCheckMessage(m.recipientValidation.Message)
	}
	return "check address before payment"
}

func (m *Model) clearRecipientValidation() {
	m.recipientValidation = app.AddressValidationReview{}
	m.recipientValidationKey = ""
	m.recipientContinueKey = ""
	m.addressStatus = ""
	m.activeContact = ""
}

func (m *Model) clearRecipientValidationIfChanged(beforeKey string) {
	afterKey := m.currentRecipientValidationKey()
	if afterKey == "" {
		m.clearRecipientValidation()
		return
	}
	if beforeKey != "" && beforeKey != afterKey {
		m.clearRecipientValidation()
	}
}

func (m *Model) applyRecipientValidationReview(key string, review app.AddressValidationReview, err error) {
	if key == "" || key != m.currentRecipientValidationKey() {
		return
	}
	if m.recipientContinueKey == key {
		m.recipientContinueKey = ""
	}
	if err != nil {
		m.recipientValidation = app.AddressValidationReview{}
		m.recipientValidationKey = ""
		m.addressStatus = "address check unavailable"
		return
	}
	if review.CanUseForMail {
		m.applyCanonicalRecipientAddress(review)
	}
	m.recipientValidation = review
	m.recipientValidationKey = m.currentRecipientValidationKey()
	m.addressStatus = recipientAddressReviewStatus(review)
	if review.CanUseForMail {
		m.attachActiveContactValidation(key, review)
		m.saveDraft()
	}
}

func (m *Model) continueRecipientAddressCmd() tea.Cmd {
	if field, label, missing := m.missingRecipientRequiredField(); missing {
		m.addressStatus = "Add " + label + "."
		m.focusMissingRecipientField(field)
		return nil
	}
	if !m.recipientAddressValidationRequired() {
		m.advanceRecipientToBody()
		return nil
	}
	if m.recipientAddressValidationReady() {
		m.advanceRecipientToBody()
		return nil
	}
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		m.addressStatus = "Add recipient name and address."
		if field, _, missing := m.missingRecipientRequiredField(); missing {
			m.focusMissingRecipientField(field)
		} else {
			m.focusRecipientAddress()
		}
		return nil
	}
	key := recipientValidationKey(input)
	if m.recipientContinueInFlight(key) {
		m.addressStatus = "checking address"
		return nil
	}
	service := m.addressValidation
	m.recipientContinueKey = key
	m.addressStatus = "checking address"
	return func() tea.Msg {
		review, err := service.ContinueAddress(context.Background(), input)
		return recipientAddressContinueMsg{review: review, err: err, key: key}
	}
}

func (m *Model) retryRecipientAddressCmd() tea.Cmd {
	if field, label, missing := m.missingRecipientRequiredField(); missing {
		m.addressStatus = "Add " + label + "."
		m.focusMissingRecipientField(field)
		return nil
	}
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		m.addressStatus = "Add recipient name and address."
		m.focusRecipientAddress()
		return nil
	}
	key := recipientValidationKey(input)
	if m.recipientContinueInFlight(key) {
		m.addressStatus = "checking address"
		return nil
	}
	service := m.addressValidation
	m.recipientContinueKey = key
	m.addressStatus = "checking address"
	return func() tea.Msg {
		if _, err := service.ValidateAddressForReview(context.Background(), input); err != nil {
			return recipientAddressContinueMsg{err: err, key: key}
		}
		review, err := service.ContinueAddress(context.Background(), input)
		return recipientAddressContinueMsg{review: review, err: err, key: key}
	}
}

func (m *Model) recipientContinueInFlight(key string) bool {
	if key == "" || m.recipientContinueKey != key {
		return false
	}
	if m.recipientValidationMatchesCurrent() && m.recipientValidation.CanValidate && !m.recipientValidation.CanUseForMail {
		return false
	}
	return true
}

func (m *Model) useSuggestedRecipientAddressCmd() tea.Cmd {
	if !m.recipientValidationMatchesCurrent() || m.recipientValidation.ValidationID == "" {
		m.addressStatus = "check address before using it"
		return m.continueRecipientAddressCmd()
	}
	service := m.addressValidation
	userID := m.userID
	key := m.recipientValidationKey
	validationID := m.recipientValidation.ValidationID
	return func() tea.Msg {
		review, err := service.ApproveAddressValidationForReview(context.Background(), userID, validationID)
		return recipientAddressContinueMsg{review: review, err: err, key: key}
	}
}

func (m *Model) applyCanonicalRecipientAddress(review app.AddressValidationReview) {
	address := review.CanonicalAddress
	if address.Empty() {
		address = review.InputAddress
	}
	if !address.Empty() {
		m.setRecipientAddressString(address.String())
	}
}

func (m *Model) attachActiveContactValidation(validationKey string, review app.AddressValidationReview) {
	if m.activeContact == "" || m.contactService == nil || m.userID == "" || !review.CanUseForMail || review.ValidationID == "" {
		return
	}
	contact, ok := m.contactByID(m.activeContact)
	if !ok {
		m.activeContact = ""
		return
	}
	if validationKey != "" && recipientValidationKeyForContact(contact) != validationKey {
		return
	}

	updated, err := m.contactService.AttachApprovedAddressValidation(context.Background(), m.userID, contact.ID, review.ValidationID)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			if updated, ok := m.saveActiveContactWithApprovedSelection(contact, review); ok {
				m.refreshContacts()
				m.selectContact(updated.ID)
				m.activeContact = updated.ID
				m.contactStatus = "Saved checked address for " + updated.Name + "."
				return
			}
		}
		m.activeContact = ""
		m.contactStatus = "Address checked for this letter."
		return
	}
	m.refreshContacts()
	m.selectContact(updated.ID)
	m.activeContact = updated.ID
	m.contactStatus = "Saved checked address for " + updated.Name + "."
}

func (m *Model) saveActiveContactWithApprovedSelection(contact domain.Contact, review app.AddressValidationReview) (domain.Contact, bool) {
	if m.contactService == nil || m.userID == "" || contact.ID == "" || review.ValidationID == "" {
		return domain.Contact{}, false
	}
	updated, err := m.contactService.SaveContact(context.Background(), m.userID, contact.ID, app.ContactInput{
		Name:                m.toName.Value(),
		Address:             strings.TrimSpace(m.recipientAddressString()),
		StructuredAddress:   m.recipientStructuredAddress(),
		AddressValidationID: review.ValidationID,
	})
	if err != nil {
		return domain.Contact{}, false
	}
	return updated, true
}

func recipientValidationKeyForContact(contact domain.Contact) string {
	if contact.UserID == "" || strings.TrimSpace(contact.Name) == "" || contact.MailingAddress().Empty() {
		return ""
	}
	return recipientValidationKey(app.AddressValidationInput{
		UserID:            contact.UserID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              contact.Name,
		Address:           contact.MailingAddress(),
		StructuredAddress: contact.StructuredAddress,
		Country:           contact.Country(),
	})
}

func (m *Model) contactByID(id domain.ContactID) (domain.Contact, bool) {
	if id == "" {
		return domain.Contact{}, false
	}
	for _, contact := range m.accountContacts {
		if contact.ID == id {
			return contact, true
		}
	}
	return domain.Contact{}, false
}

func (m *Model) refreshRecipientAddressValidationCmd() tea.Cmd {
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		m.clearRecipientValidation()
		return nil
	}
	service := m.addressValidation
	key := recipientValidationKey(input)
	return func() tea.Msg {
		review, err := service.ReviewAddressValidation(context.Background(), input)
		return addressValidationReviewLoadedMsg{review: review, err: err, key: key}
	}
}

func (m *Model) validateRecipientAddressCmd() tea.Cmd {
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		m.clearRecipientValidation()
		return nil
	}
	service := m.addressValidation
	key := recipientValidationKey(input)
	return func() tea.Msg {
		review, err := service.ValidateAddressForReview(context.Background(), input)
		return addressValidatedMsg{review: review, err: err, key: key}
	}
}

func (m *Model) approveRecipientAddressCmd() tea.Cmd {
	if !m.recipientValidationMatchesCurrent() || m.recipientValidation.ValidationID == "" {
		m.addressStatus = "check address before using it"
		return m.refreshRecipientAddressValidationCmd()
	}
	service := m.addressValidation
	userID := m.userID
	key := m.recipientValidationKey
	validationID := m.recipientValidation.ValidationID
	return func() tea.Msg {
		review, err := service.ApproveAddressValidationForReview(context.Background(), userID, validationID)
		return addressApprovedMsg{review: review, err: err, key: key}
	}
}

func (m *Model) recipientValidationSummaryLines() []string {
	if !m.recipientAddressValidationRequired() {
		return nil
	}

	status := "not checked"
	if m.addressStatus != "" {
		status = m.addressStatus
	}
	if m.recipientValidationMatchesCurrent() {
		status = recipientAddressReviewStatus(m.recipientValidation)
	}

	lines := []string{m.statusKV("Address check", addressCheckMessage(status))}
	if m.recipientAddressNeedsDecision() {
		lines = append(lines,
			m.title("Address needs a choice."),
		)
	}
	if m.recipientAddressNeedsDecision() &&
		!m.recipientValidation.NormalizedAddress.Empty() &&
		!addressValuesEqual(m.recipientValidation.InputAddress, m.recipientValidation.NormalizedAddress) {
		lines = append(lines, m.kv("Suggested address", singleLineAddress(m.recipientValidation.NormalizedAddress)))
	}
	if m.recipientAddressNeedsDecision() {
		lines = append(lines, m.kv("You entered", singleLineAddress(m.recipientValidation.InputAddress)))
	}
	return lines
}

func recipientAddressReviewStatus(review app.AddressValidationReview) string {
	if review.CanUseForMail {
		if addressReviewStandardizedForMailing(review) {
			return "Address standardized for mailing"
		}
		if review.CorrectionClass == domain.AddressValidationCorrectionClassMaterialCorrection ||
			review.CorrectionClass == domain.AddressValidationCorrectionClassMaterialRisk {
			return "Address updated for this letter"
		}
		return "Address checked"
	}
	return addressCheckMessage(review.Message)
}

func returnAddressReviewStatus(review app.AddressValidationReview) string {
	if review.CanUseForMail {
		if addressReviewStandardizedForMailing(review) {
			return "Address standardized for mailing"
		}
		return "Address checked"
	}
	return returnAddressCheckMessage(review.Message)
}

func addressReviewStandardizedForMailing(review app.AddressValidationReview) bool {
	if !review.CanUseForMail {
		return false
	}
	if review.SavedRecordUpdatePolicy == app.AddressValidationSavedRecordUpdateSafeStandardization ||
		review.CorrectionClass == domain.AddressValidationCorrectionClassSafeStandardization ||
		review.ApprovalKind == domain.AddressValidationApprovalAutoStandardized {
		return true
	}
	return false
}

func addressCheckMessage(message string) string {
	message = strings.TrimSpace(message)
	switch strings.ToLower(message) {
	case "address approved":
		return "Address checked"
	case "ready", "address checked":
		return "Address checked"
	case "not checked", "needs check", "not checked yet":
		return "not checked yet"
	case "validate address before payment":
		return "check address before payment"
	case "address changed; validate again":
		return "address changed; check again"
	case "approve validated address":
		return "use checked address"
	case "review suggested correction":
		return "review suggested address"
	case "address is undeliverable; edit before payment":
		return "Address could not be verified; edit before payment"
	case "address validation unavailable; try again":
		return "Address check unavailable; keep editing or retry"
	case "lob test mode cannot verify this address":
		return "Address could not be verified; keep editing or retry"
	default:
		lower := strings.ToLower(message)
		switch {
		case strings.Contains(lower, "needs check") || strings.Contains(lower, "not checked"):
			return "not checked yet"
		case strings.Contains(lower, "standardized"):
			return "Address standardized for mailing"
		case strings.Contains(lower, "approved"):
			return "Address checked"
		case strings.Contains(lower, "canonical"):
			return "Address standardized for mailing"
		case strings.Contains(lower, "provider") || strings.Contains(lower, "validation"):
			return "Address check unavailable; keep editing or retry"
		}
		return message
	}
}

func (m *Model) returnAddressEditing() bool {
	return (m.step == stepAccount && m.accountFocus == accountFocusReturnAddress) ||
		(m.step == stepFrom && senderReturnAddressField(m.senderField))
}

func (m *Model) returnAddressComplete() bool {
	if strings.TrimSpace(m.returnAddressNameValue()) == "" {
		return false
	}
	parts := m.returnAddressParts()
	if !m.returnStructuredAddressPresent() {
		parts = parseStructuredAddress(m.returnAddr.Value())
	}
	return structuredAddressRequiredComplete(parts)
}

func (m *Model) returnAddressNameValue() string {
	if m.step == stepFrom {
		return m.fromName.Value()
	}
	return m.returnName.Value()
}

func (m *Model) currentReturnAddressValidationInput() (app.AddressValidationInput, bool) {
	if m.returnAddressService == nil || m.userID == "" {
		return app.AddressValidationInput{}, false
	}
	name := strings.TrimSpace(m.returnAddressNameValue())
	structured := m.returnStructuredAddress()
	address := domain.NewAddress(m.returnAddressString())
	if structured.ValidUS() {
		address = structured.MailingAddress()
	}
	if name == "" || address.Empty() {
		return app.AddressValidationInput{}, false
	}
	return app.AddressValidationInput{
		UserID:            m.userID,
		Purpose:           domain.AddressValidationPurposeReturn,
		Name:              name,
		Address:           address,
		StructuredAddress: structured,
		Country:           "US",
	}, true
}

func (m *Model) currentReturnAddressValidationKey() string {
	input, ok := m.currentReturnAddressValidationInput()
	if !ok {
		return ""
	}
	return recipientValidationKey(input)
}

func (m *Model) returnValidationMatchesCurrent() bool {
	key := m.currentReturnAddressValidationKey()
	return key != "" && key == m.returnValidationKey
}

func (m *Model) returnAddressNeedsDecision() bool {
	return m.returnValidationMatchesCurrent() && addressReviewNeedsDecision(m.returnAddressView.Validation)
}

func (m *Model) returnAddressCanRetry() bool {
	return m.returnValidationMatchesCurrent() &&
		m.returnAddressView.Validation.State == app.AddressValidationReviewBlocked &&
		m.returnAddressView.Validation.CanValidate
}

func (m *Model) returnAddressBlocked() bool {
	return m.returnValidationMatchesCurrent() &&
		m.returnAddressView.Validation.State == app.AddressValidationReviewBlocked
}

func (m *Model) returnAddressDecisionActive() bool {
	if !m.returnValidationMatchesCurrent() {
		return false
	}
	validation := m.returnAddressView.Validation
	return addressReviewNeedsDecision(validation)
}

func (m *Model) clearReturnValidation() {
	m.returnAddressView.Validation = app.AddressValidationReview{}
	m.returnAddressView.Ready = false
	m.returnAddressView.Message = ""
	m.returnValidationKey = ""
	m.returnContinueKey = ""
	m.returnAddressStatus = ""
}

func (m *Model) clearReturnValidationIfChanged(beforeKey string) {
	afterKey := m.currentReturnAddressValidationKey()
	if afterKey == "" {
		m.clearReturnValidation()
		return
	}
	if beforeKey != "" && beforeKey != afterKey {
		m.clearReturnValidation()
	}
}

func (m *Model) applyReturnAddressKeyedView(key string, view app.ReturnAddressView, err error, updateFields bool) {
	if key == "" || key != m.currentReturnAddressValidationKey() {
		return
	}
	m.applyReturnAddressView(view, err, updateFields)
}

func (m *Model) applyReturnAddressView(view app.ReturnAddressView, err error, updateFields bool) {
	if err != nil {
		m.returnAddressStatus = "return address unavailable"
		return
	}
	preserveEditingName := m.returnAddressEditing()
	currentReturnName := m.returnName.Value()
	currentFromName := m.fromName.Value()
	m.returnAddressView = view
	if updateFields && view.Configured {
		if !preserveEditingName {
			m.returnName.SetValue(view.ReturnAddress.Name)
		}
		m.setReturnAddressString(view.ReturnAddress.MailingAddress().String())
		m.returnReceiptEmail.SetValue(view.ReturnAddress.ReceiptEmail)
		if m.step == stepFrom && strings.TrimSpace(m.fromName.Value()) == "" {
			m.fromName.SetValue(view.ReturnAddress.Name)
		}
		if m.step == stepFrom && strings.TrimSpace(m.receiptEmail.Value()) == "" {
			m.receiptEmail.SetValue(view.ReturnAddress.ReceiptEmail)
		}
	}
	if preserveEditingName {
		m.returnName.SetValue(currentReturnName)
		if m.step == stepFrom {
			m.fromName.SetValue(currentFromName)
		}
	}
	m.returnValidationKey = m.currentReturnAddressValidationKey()
	if view.Validation.CanUseForMail {
		m.returnAddressStatus = returnAddressReviewStatus(view.Validation)
	} else if view.Message != "" {
		m.returnAddressStatus = returnAddressCheckMessage(view.Message)
	}
}

func (m *Model) saveReturnAddressCmd() tea.Cmd {
	if m.step == stepFrom {
		if field, label, missing := m.missingSenderRequiredField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingSenderField(field)
			return nil
		}
	} else {
		if field, label, missing := m.missingAccountReturnAddressField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingReturnAddressField(field)
			return nil
		}
	}
	input, ok := m.currentReturnAddressInput()
	if !ok {
		m.returnAddressStatus = "add return name and address"
		return nil
	}
	service := m.returnAddressService
	userID := m.userID
	key := m.currentReturnAddressValidationKey()
	return func() tea.Msg {
		view, err := service.SaveReturnAddress(context.Background(), userID, input)
		return returnAddressSavedMsg{view: view, err: err, key: key}
	}
}

func (m *Model) validateReturnAddressCmd() tea.Cmd {
	if m.step == stepFrom {
		if field, label, missing := m.missingSenderRequiredField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingSenderField(field)
			return nil
		}
	} else {
		if field, label, missing := m.missingAccountReturnAddressField(); missing {
			m.returnAddressStatus = "Add " + label + "."
			m.focusMissingReturnAddressField(field)
			return nil
		}
	}
	input, ok := m.currentReturnAddressInput()
	if !ok {
		m.returnAddressStatus = "add return name and address"
		return nil
	}
	service := m.returnAddressService
	userID := m.userID
	key := m.currentReturnAddressValidationKey()
	return func() tea.Msg {
		if _, err := service.SaveReturnAddress(context.Background(), userID, input); err != nil {
			return returnAddressValidatedMsg{err: err, key: key}
		}
		view, err := service.ValidateReturnAddressForReview(context.Background(), userID)
		return returnAddressValidatedMsg{view: view, err: err, key: key}
	}
}

func (m *Model) approveReturnAddressCmd() tea.Cmd {
	if !m.returnValidationMatchesCurrent() || m.returnAddressView.Validation.ValidationID == "" {
		m.returnAddressStatus = "check return address before using it"
		return nil
	}
	service := m.returnAddressService
	userID := m.userID
	key := m.returnValidationKey
	validationID := m.returnAddressView.Validation.ValidationID
	return func() tea.Msg {
		view, err := service.ApproveReturnAddressValidationForReview(context.Background(), userID, validationID)
		return returnAddressApprovedMsg{view: view, err: err, key: key}
	}
}

func (m *Model) continueSenderCmd() tea.Cmd {
	if !m.returnAddressRequired() {
		m.advanceSenderToRecipient()
		return nil
	}
	if m.returnAddressView.Ready && m.returnValidationMatchesCurrent() {
		m.advanceSenderToRecipient()
		return nil
	}
	if field, label, missing := m.missingSenderRequiredField(); missing {
		m.returnAddressStatus = "Add " + label + "."
		m.focusMissingSenderField(field)
		return nil
	}
	if !m.returnAddressComplete() {
		m.returnAddressStatus = "Add sender name and return address."
		m.focusSenderReturnAddress()
		return nil
	}
	m.returnAddressStatus = "checking return address"
	return m.continueReturnAddressCmd()
}

func (m *Model) continueReturnAddressCmd() tea.Cmd {
	if field, label, missing := m.missingSenderRequiredField(); missing {
		m.returnAddressStatus = "Add " + label + "."
		m.focusMissingSenderField(field)
		return nil
	}
	input, ok := m.currentReturnAddressInput()
	if !ok {
		m.returnAddressStatus = "Add sender name and return address."
		m.focusSenderReturnAddress()
		return nil
	}
	key := m.currentReturnAddressValidationKey()
	if key == "" {
		m.returnAddressStatus = "Add sender name and return address."
		m.focusSenderReturnAddress()
		return nil
	}
	if m.returnContinueKey == key {
		m.returnAddressStatus = "checking return address"
		return nil
	}
	service := m.returnAddressService
	validationService := m.addressValidation
	userID := m.userID
	saveFirst := !m.returnAddressInputMatchesSaved(input)
	m.returnContinueKey = key
	m.returnAddressStatus = "checking return address"
	return func() tea.Msg {
		if validationService == nil {
			return returnAddressContinueMsg{err: fmt.Errorf("address validation service unavailable"), key: key}
		}
		if saveFirst {
			if _, err := service.SaveReturnAddress(context.Background(), userID, input); err != nil {
				return returnAddressContinueMsg{err: err, key: key}
			}
		}
		review, err := validationService.ContinueStructuredReturnAddress(context.Background(), userID, input.Name, input.StructuredAddress)
		if err != nil {
			return returnAddressContinueMsg{err: err, key: key}
		}
		if review.CanUseForMail && review.ValidationID != "" {
			view, err := service.ApproveReturnAddressValidationForReview(context.Background(), userID, review.ValidationID)
			return returnAddressContinueMsg{view: view, err: err, key: key}
		}
		view, err := service.ReviewReturnAddress(context.Background(), userID)
		view.Validation = review
		view.Ready = review.CanUseForMail
		view.Message = review.Message
		return returnAddressContinueMsg{view: view, err: err, key: key}
	}
}

func (m *Model) retryReturnAddressCmd() tea.Cmd {
	if field, label, missing := m.missingSenderRequiredField(); missing {
		m.returnAddressStatus = "Add " + label + "."
		m.focusMissingSenderField(field)
		return nil
	}
	input, ok := m.currentReturnAddressInput()
	if !ok {
		m.returnAddressStatus = "Add sender name and return address."
		m.focusSenderReturnAddress()
		return nil
	}
	key := m.currentReturnAddressValidationKey()
	if key == "" {
		m.returnAddressStatus = "Add sender name and return address."
		m.focusSenderReturnAddress()
		return nil
	}
	if m.returnContinueKey == key {
		m.returnAddressStatus = "checking return address"
		return nil
	}
	service := m.returnAddressService
	validationService := m.addressValidation
	userID := m.userID
	saveFirst := !m.returnAddressInputMatchesSaved(input)
	m.returnContinueKey = key
	m.returnAddressStatus = "checking return address"
	return func() tea.Msg {
		if validationService == nil {
			return returnAddressContinueMsg{err: fmt.Errorf("address validation service unavailable"), key: key}
		}
		if saveFirst {
			if _, err := service.SaveReturnAddress(context.Background(), userID, input); err != nil {
				return returnAddressContinueMsg{err: err, key: key}
			}
		}
		if _, err := service.ValidateReturnAddressForReview(context.Background(), userID); err != nil {
			return returnAddressContinueMsg{err: err, key: key}
		}
		review, err := validationService.ContinueStructuredReturnAddress(context.Background(), userID, input.Name, input.StructuredAddress)
		if err != nil {
			return returnAddressContinueMsg{err: err, key: key}
		}
		if review.CanUseForMail && review.ValidationID != "" {
			view, err := service.ApproveReturnAddressValidationForReview(context.Background(), userID, review.ValidationID)
			return returnAddressContinueMsg{view: view, err: err, key: key}
		}
		view, err := service.ReviewReturnAddress(context.Background(), userID)
		view.Validation = review
		view.Ready = review.CanUseForMail
		view.Message = review.Message
		return returnAddressContinueMsg{view: view, err: err, key: key}
	}
}

func (m *Model) useSuggestedReturnAddressCmd() tea.Cmd {
	if !m.returnValidationMatchesCurrent() || m.returnAddressView.Validation.ValidationID == "" {
		m.returnAddressStatus = "check return address before using it"
		return m.continueReturnAddressCmd()
	}
	service := m.returnAddressService
	userID := m.userID
	key := m.returnValidationKey
	validationID := m.returnAddressView.Validation.ValidationID
	return func() tea.Msg {
		view, err := service.ApproveReturnAddressValidationForReview(context.Background(), userID, validationID)
		return returnAddressContinueMsg{view: view, err: err, key: key}
	}
}

func (m *Model) returnAddressInputMatchesSaved(input app.ReturnAddressInput) bool {
	if !m.returnAddressView.Configured {
		return false
	}
	address := m.returnAddressView.ReturnAddress
	inputAddress := domain.NewAddress(input.Address)
	if input.StructuredAddress.ValidUS() {
		inputAddress = input.StructuredAddress.MailingAddress()
	}
	return strings.TrimSpace(address.Name) == strings.TrimSpace(input.Name) &&
		strings.EqualFold(strings.TrimSpace(address.Country), strings.TrimSpace(input.Country)) &&
		strings.TrimSpace(address.ReceiptEmail) == strings.TrimSpace(input.ReceiptEmail) &&
		addressValuesEqual(address.MailingAddress(), inputAddress)
}

func (m *Model) currentReturnAddressInput() (app.ReturnAddressInput, bool) {
	if m.returnAddressService == nil || m.userID == "" || !m.returnAddressComplete() {
		return app.ReturnAddressInput{}, false
	}
	return app.ReturnAddressInput{
		Name:              m.returnAddressNameValue(),
		Address:           strings.TrimSpace(m.returnAddressString()),
		StructuredAddress: m.returnStructuredAddress(),
		Country:           "US",
		ReceiptEmail:      m.returnAddressReceiptValue(),
	}, true
}

func (m *Model) returnAddressReceiptValue() string {
	if m.step == stepFrom {
		return m.receiptEmail.Value()
	}
	return m.returnReceiptEmail.Value()
}

func (m *Model) returnValidationSummaryLines() []string {
	status := m.returnAddressStatus
	if status == "" {
		status = m.returnAddressValidationSummary()
	}
	if m.returnValidationMatchesCurrent() {
		status = returnAddressReviewStatus(m.returnAddressView.Validation)
	}
	lines := []string{m.statusKV("Address check", returnAddressCheckMessage(status))}
	validation := m.returnAddressView.Validation
	if m.returnAddressNeedsDecision() {
		lines = append(lines,
			m.title("Return address needs a choice."),
		)
	}
	if m.returnAddressNeedsDecision() &&
		!validation.NormalizedAddress.Empty() &&
		!addressValuesEqual(validation.InputAddress, validation.NormalizedAddress) {
		lines = append(lines, m.kv("Suggested address", singleLineAddress(validation.NormalizedAddress)))
	}
	if m.returnAddressNeedsDecision() {
		lines = append(lines, m.kv("You entered", singleLineAddress(validation.InputAddress)))
	}
	return lines
}

func (m *Model) returnAddressSummary() string {
	if m.returnAddressView.Configured && !m.returnAddressView.ReturnAddress.MailingAddress().Empty() {
		return singleLineAddress(m.returnAddressView.ReturnAddress.MailingAddress())
	}
	return "not set"
}

func (m *Model) senderProfileNameSummary() string {
	if m.returnAddressView.Configured && strings.TrimSpace(m.returnAddressView.ReturnAddress.Name) != "" {
		return m.returnAddressView.ReturnAddress.Name
	}
	if strings.TrimSpace(m.fromName.Value()) != "" {
		return m.fromName.Value()
	}
	return "not set"
}

func (m *Model) senderProfileReceiptSummary() string {
	if m.returnAddressView.Configured && strings.TrimSpace(m.returnAddressView.ReturnAddress.ReceiptEmail) != "" {
		return m.returnAddressView.ReturnAddress.ReceiptEmail
	}
	if strings.TrimSpace(m.returnReceiptEmail.Value()) != "" {
		return m.returnReceiptEmail.Value()
	}
	return "optional"
}

func (m *Model) senderProfileNeedsAttention() bool {
	return m.userID != "" && m.returnAddressService != nil && !m.returnAddressView.Ready
}

func (m *Model) returnAddressRequired() bool {
	return m.userID != "" && m.returnAddressService != nil
}

func (m *Model) returnAddressValidationSummary() string {
	if m.returnAddressService == nil || m.userID == "" {
		return "not available"
	}
	if !m.returnAddressView.Configured {
		return "not set"
	}
	if m.returnAddressView.Ready {
		return "Address checked"
	}
	if m.returnAddressView.Message != "" {
		return returnAddressCheckMessage(m.returnAddressView.Message)
	}
	return "not checked yet"
}

func (m *Model) returnAddressPaymentBlockMessage() string {
	switch summary := m.returnAddressValidationSummary(); summary {
	case "not set":
		return "return address not set"
	case "not checked yet":
		return "check return address before payment"
	default:
		return summary
	}
}

func returnAddressCheckMessage(message string) string {
	message = strings.TrimSpace(message)
	switch strings.ToLower(message) {
	case "return address approved":
		return "Address checked"
	case "address approved", "ready", "return address checked", "address checked":
		return "Address checked"
	case "not checked", "needs check", "not checked yet":
		return "not checked yet"
	case "validate return address before mailing":
		return "check return address before mailing"
	case "validate address before payment":
		return "check return address before mailing"
	case "return address changed; validate again":
		return "return address changed; check again"
	case "address changed; validate again":
		return "return address changed; check again"
	case "approve validated return address":
		return "use checked return address"
	case "approve validated address":
		return "use checked return address"
	case "review suggested correction":
		return "review suggested return address"
	case "return address is undeliverable; edit before mailing":
		return "Address could not be verified; edit before mailing"
	case "address is undeliverable; edit before payment":
		return "Address could not be verified; edit before mailing"
	case "return address validation unavailable; try again":
		return "Address check unavailable; keep editing or retry"
	case "address validation unavailable; try again":
		return "Address check unavailable; keep editing or retry"
	case "lob test mode cannot verify this address":
		return "Address could not be verified; keep editing or retry"
	default:
		lower := strings.ToLower(message)
		switch {
		case strings.Contains(lower, "needs check") || strings.Contains(lower, "not checked"):
			return "not checked yet"
		case strings.Contains(lower, "standardized"):
			return "Address standardized for mailing"
		case strings.Contains(lower, "approved"):
			return "Address checked"
		case strings.Contains(lower, "canonical"):
			return "Address standardized for mailing"
		case strings.Contains(lower, "provider") || strings.Contains(lower, "validation"):
			return "Address check unavailable; keep editing or retry"
		}
		return message
	}
}

func addressValuesEqual(left, right domain.Address) bool {
	leftLines := left.Lines()
	rightLines := right.Lines()
	if len(leftLines) != len(rightLines) {
		return false
	}
	for i := range leftLines {
		if strings.TrimSpace(leftLines[i]) != strings.TrimSpace(rightLines[i]) {
			return false
		}
	}
	return true
}

func singleLineAddress(address domain.Address) string {
	return strings.Join(address.Lines(), " / ")
}

func (m *Model) buildSendReview() app.SendReview {
	return m.checkoutService.BuildReview(m.draftInput())
}

func (m *Model) reviewText() string {
	review := m.sendReview
	if review.Preview.Letter.Body == "" && review.Preview.Letter.FromName == "" {
		review = m.buildSendReview()
	}

	lines := []string{
		m.muted("Confirm these mail details before payment."),
		"",
		m.kv("Sender", m.reviewValue(review.Preview.DisplayFromName())),
		m.kv("Return", m.reviewValue(m.reviewReturnAddressSummary())),
		m.kv("Recipient", m.reviewValue(review.Preview.DisplayToName())),
		m.kv("Mailing", m.reviewValue(singleLineAddress(review.Preview.Letter.ToAddress))),
		m.statusKV("Address check", m.reviewRecipientAddressStatus()),
		m.kv("Pages", fmt.Sprintf("%d", review.Quote.PageCount)),
		m.kv("Price", review.Quote.Total.Display()),
		m.kv("Reference", previewMailReference(review.Preview.Artifact)),
	}
	if excerpt := m.reviewBodyExcerpt(review); excerpt != "" {
		lines = append(lines, "", m.kv("Body", excerpt))
	}
	lines = append(lines, "", m.kv("Next", "enter payment"))

	text := m.widePanel("order review", lipgloss.JoinVertical(
		lipgloss.Left,
		lines...,
	),
	)
	if m.checkoutStatus != "" {
		text += "\n" + m.checkoutStatus
	}
	return text
}

func (m *Model) reviewReturnAddressSummary() string {
	returnAddress := m.returnAddressView.ReturnAddress
	address := singleLineAddress(returnAddress.MailingAddress())
	name := strings.TrimSpace(returnAddress.Name)
	if name != "" && address != "" {
		return name + " / " + address
	}
	if address != "" {
		return address
	}
	if m.returnAddressRequired() {
		return m.returnAddressPaymentBlockMessage()
	}
	return "not set"
}

func (m *Model) reviewRecipientAddressStatus() string {
	if !m.recipientAddressValidationRequired() {
		return "not required"
	}
	if m.recipientValidationMatchesCurrent() {
		return recipientAddressReviewStatus(m.recipientValidation)
	}
	if m.addressStatus != "" {
		return addressCheckMessage(m.addressStatus)
	}
	return "not checked"
}

func (m *Model) reviewBodyExcerpt(review app.SendReview) string {
	if m.contentHeight() < 17 {
		return ""
	}
	body := strings.Join(strings.Fields(review.Preview.Letter.Body), " ")
	if body == "" {
		return ""
	}
	return m.reviewValue(body)
}

func (m *Model) reviewValue(value string) string {
	value = strings.Join(strings.Fields(value), " ")
	limit := clamp(m.appWidth()-18, 24, 72)
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	if limit <= 3 {
		return string(runes[:limit])
	}
	return string(runes[:limit-3]) + "..."
}

func (m *Model) sentText() string {
	intent := m.currentPaymentIntent()
	statusView := m.paymentStatus
	if intent.ID == "" && statusView.PaymentIntent.ID == "" {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.errorText("Payment unavailable."),
			"",
			m.text("Return to review and try again."),
		)
	}
	lines := []string{
		m.paymentHeadline(),
	}
	if mailStatus, ok := m.mailStatusSummary(); ok {
		lines = append(lines, m.statusKV("Mail", mailStatus))
	}
	if checkoutURL := m.shortCheckoutURL(); checkoutURL != "" {
		lines = append(lines, "", "Payment link:")
		lines = append(lines, m.checkoutLinkLine(checkoutURL))
	} else if m.rawCheckoutURL() != "" {
		lines = append(lines, "", m.muted("Payment link unavailable. Press R for backup link."))
	}
	if rawURL := m.rawCheckoutURL(); rawURL != "" {
		if m.showRawCheckout {
			lines = append(lines, "", "Backup payment link:", rawURL)
		} else if m.shortCheckoutURL() != "" {
			lines = append(lines, "", m.muted("Backup payment link hidden. Press R only if the payment link fails."))
		}
	}
	lines = append(lines,
		"",
		m.kv("Amount", intent.Amount.Display()),
		m.statusKV("Payment", m.currentPaymentStatusLabel()),
		m.kv("Reference", m.currentMailReference()),
	)
	if attempt := m.paymentAttemptLabel(statusView); attempt != "" {
		lines = append(lines, m.kv("Attempt", attempt))
	}
	lines = append(lines, "", m.muted(m.paymentNextStep()))
	if help := m.paymentBackHelp(); help != "" {
		lines = append(lines, m.muted(help))
	}
	if m.checkoutStatus != "" {
		lines = append(lines, "", m.muted(m.checkoutStatus))
	}
	return m.widePanel("payment", lipgloss.JoinVertical(
		lipgloss.Left,
		lines...,
	))
}

func (m *Model) accountText() string {
	title, body := m.accountContent()
	if m.compactAccount() {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.widePanel("account", m.accountCompactMenuText()),
			"",
			m.widePanel(title, body),
		)
	}

	menuWidth := clamp(m.appWidth()/4, 18, 24)
	contentWidth := clamp(m.appWidth()-menuWidth-2, 24, 80)
	return lipgloss.JoinHorizontal(
		lipgloss.Top,
		m.panelWithWidth("account", m.accountMenuText(), menuWidth),
		m.gap(),
		m.panelWithWidth(title, body, contentWidth),
	)
}

func (m *Model) accountMenuText() string {
	items := []struct {
		section accountSection
		label   string
	}{
		{accountSectionSettings, "profile"},
		{accountSectionRecipients, "address book"},
		{accountSectionOrders, "letters"},
		{accountSectionAccess, "identity"},
	}

	lines := make([]string, 0, len(items))
	for _, item := range items {
		prefix := "  "
		style := m.roleStyle(tuiRoleNavInactive)
		if m.accountSection == item.section {
			style = style.Bold(true).Foreground(m.color(tuiRoleNavActive))
			if m.accountFocus == accountFocusDashboard {
				prefix = "› "
			}
		}
		lines = append(lines, style.Render(prefix+item.label))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) accountCompactMenuText() string {
	prefix := "  "
	if m.accountFocus == accountFocusDashboard {
		prefix = "› "
	}
	return m.r.NewStyle().
		Bold(true).
		Foreground(m.color(tuiRoleNavActive)).
		Render(prefix + m.accountSectionLabel(m.accountSection))
}

func (m *Model) accountContent() (string, string) {
	switch m.accountFocus {
	case accountFocusOrderDetail:
		return "order detail", m.orderDetailText()
	case accountFocusRecipientDetail:
		return "recipient detail", m.contactDetailText()
	case accountFocusReturnAddress:
		return "sender profile", m.returnAddressEditorText()
	case accountFocusRecipientEdit:
		return "edit recipient", m.contactEditorText()
	case accountFocusRecipientDeleteConfirm:
		return "delete recipient", m.contactDeleteConfirmText()
	}

	switch m.accountSection {
	case accountSectionRecipients:
		return "address book", m.accountAddressBookText()
	case accountSectionOrders:
		return "letters", m.mailHistoryText()
	case accountSectionAccess:
		return "identity", m.accountIdentityText()
	case accountSectionSettings:
		return "profile", m.accountSettingsText()
	default:
		return "profile", m.accountSettingsText()
	}
}

func (m *Model) accountListWindowSize() int {
	if m.compactAccount() {
		return 2
	}
	return accountListWindowSize
}

func (m *Model) currentPaymentIntent() app.PaymentIntent {
	if m.paymentStatus.PaymentIntent.ID != "" {
		return app.PaymentIntentFromDomain(m.paymentStatus.PaymentIntent)
	}
	return m.checkoutReview.PaymentIntent
}

func (m *Model) checkoutLinkDisplayAllowed() bool {
	switch m.paymentStatus.State {
	case app.PaymentStatusPaid, app.PaymentStatusFailed, app.PaymentStatusCanceled, app.PaymentStatusExpired, app.PaymentStatusSuperseded:
		return false
	default:
		return true
	}
}

func (m *Model) shortCheckoutURL() string {
	if !m.checkoutLinkDisplayAllowed() {
		return ""
	}
	if m.paymentStatus.ShortCheckoutURL != "" {
		return terminalSafeURL(m.paymentStatus.ShortCheckoutURL)
	}
	if m.paymentStatus.Presentation.ShortCheckoutURL != "" {
		return terminalSafeURL(m.paymentStatus.Presentation.ShortCheckoutURL)
	}
	if m.checkoutReview.Presentation.ShortCheckoutURL != "" {
		return terminalSafeURL(m.checkoutReview.Presentation.ShortCheckoutURL)
	}
	if m.checkoutReview.PaymentIntent.ShortCheckoutURL != "" {
		return terminalSafeURL(m.checkoutReview.PaymentIntent.ShortCheckoutURL)
	}
	return ""
}

func (m *Model) rawCheckoutURL() string {
	if !m.checkoutLinkDisplayAllowed() {
		return ""
	}
	if m.paymentStatus.RawProviderURL != "" {
		return terminalSafeURL(m.paymentStatus.RawProviderURL)
	}
	if m.paymentStatus.Presentation.RawProviderURL != "" {
		return terminalSafeURL(m.paymentStatus.Presentation.RawProviderURL)
	}
	if m.checkoutReview.Presentation.RawProviderURL != "" {
		return terminalSafeURL(m.checkoutReview.Presentation.RawProviderURL)
	}
	return terminalSafeURL(m.currentPaymentIntent().CheckoutURL)
}

func (m *Model) copyCheckoutURL() string {
	if shortURL := m.shortCheckoutURL(); shortURL != "" {
		return shortURL
	}
	return m.rawCheckoutURL()
}

func (m *Model) checkoutLinkLine(url string) string {
	label := m.roleStyle(tuiRoleAccent).Bold(true).Render(url)
	return osc8Link(url, label)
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
		return "Payment link expired."
	case app.PaymentStatusSuperseded:
		return "Payment link superseded."
	default:
		return "Waiting for payment."
	}
}

func (m *Model) paymentNextStep() string {
	switch m.paymentStatus.State {
	case app.PaymentStatusPaid:
		if mailStatus, ok := m.mailStatusSummary(); ok && mailStatus == mailPaidNotQueuedStatus {
			return "Payment complete. Mail is waiting for the mailing queue."
		}
		return "Payment complete. Mailing status is shown above."
	case app.PaymentStatusProcessing:
		return "We will keep checking until payment finishes."
	case app.PaymentStatusFailed:
		if m.retryPaymentAvailable() {
			return "Press p to create a fresh payment link for this letter."
		}
		return "Retry is not ready in this terminal session."
	case app.PaymentStatusCanceled:
		if m.retryPaymentAvailable() {
			return "Press p to create a fresh payment link for this letter."
		}
		return "Retry is not ready in this terminal session."
	case app.PaymentStatusExpired:
		if m.retryPaymentAvailable() {
			return "Press p to create a fresh payment link for this letter."
		}
		return "Retry is not ready in this terminal session."
	case app.PaymentStatusSuperseded:
		return "A newer payment attempt exists for this letter."
	default:
		if m.shortCheckoutURL() != "" {
			return "Open the payment link, then press r to refresh status."
		}
		if m.rawCheckoutURL() != "" {
			return "Payment link unavailable; press R for the backup link."
		}
		return "Payment is waiting for confirmation."
	}
}

func (m *Model) mailStatusSummary() (string, bool) {
	letterID := m.currentLetterID()
	if letterID == "" || !m.currentPaymentPaid() {
		return "", false
	}
	if m.fulfillStatus != "" {
		return m.fulfillStatus, true
	}
	view := m.fulfillmentView
	if view.LetterID == letterID && (view.Status != "" || view.LetterState != "") {
		return m.fulfillmentStatusLabel(view), true
	}
	return mailPaidNotQueuedStatus, true
}

func (m *Model) fulfillmentStatusLabel(view app.FulfillmentStatusView) string {
	switch view.Status {
	case domain.FulfillmentStatusPending:
		return "queued for mailing"
	case domain.FulfillmentStatusSubmissionUnknown:
		return "mail status needs review"
	case domain.FulfillmentStatusSubmitted:
		return "submitted for mailing"
	case domain.FulfillmentStatusAccepted:
		return "accepted for mailing"
	case domain.FulfillmentStatusMailed:
		return "mailed"
	case domain.FulfillmentStatusFailed:
		return "failed"
	case domain.FulfillmentStatusCancelled:
		return "cancelled"
	}

	switch view.LetterState {
	case domain.StatePaymentAuthorized:
		return mailPaidNotQueuedStatus
	case domain.StateQueued:
		return "queued for mailing"
	case domain.StateSubmittedToProvider:
		return "submitted for mailing"
	case domain.StateAcceptedByProvider:
		return "accepted for mailing"
	case domain.StateMailed:
		return "mailed"
	case domain.StateFailed:
		return "failed"
	case domain.StateCancelled:
		return "cancelled"
	default:
		return string(view.LetterState)
	}
}

func (m *Model) accountDashboardText() string {
	if m.userID == "" {
		lines := []string{
			m.kv("identity", "local session"),
			m.kv("access", "compose only"),
			m.kv("saved recipients", "SSH key required"),
			m.kv("recent mail", "SSH key required"),
			"",
			m.muted("Write works here; connect with an SSH key to keep account data."),
		}
		return lipgloss.JoinVertical(lipgloss.Left, lines...)
	}

	lines := []string{
		m.kv("identity", m.accountLabel()),
		m.kv("access", "SSH account"),
		m.kv("return address", m.returnAddressValidationSummary()),
		m.kv("saved recipients", fmt.Sprintf("%d", len(m.accountContacts))),
		m.kv("recent mail", fmt.Sprintf("%d", len(m.accountPayments))),
	}
	if m.accountStatus != "" {
		lines = append(lines, "", m.muted(m.accountStatus))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) accountAddressBookText() string {
	lines := []string{}
	listActive := m.accountFocus == accountFocusRecipients
	switch {
	case m.userID == "":
		lines = append(lines,
			"Saved recipients need an SSH account.",
			m.muted("Use Write locally, or reconnect with an SSH key to keep an address book."),
		)
	case m.contactService == nil:
		lines = append(lines, "Address book is unavailable in this session.")
	case len(m.accountContacts) == 0:
		lines = append(lines, m.text("No saved recipients yet."))
	default:
		selected := m.selectedContactIndex()
		start, end := visibleWindow(len(m.accountContacts), selected, m.accountListWindowSize())
		if start > 0 {
			lines = append(lines, m.muted(fmt.Sprintf("↑ %d more", start)))
		}
		for i := start; i < end; i++ {
			contact := m.accountContacts[i]
			prefix := "  "
			style := m.r.NewStyle()
			if i == selected && listActive {
				prefix = "› "
				style = style.Bold(true).Foreground(m.color(tuiRoleAccent))
			}
			lines = append(lines, style.Render(prefix+contact.Name))
			if firstLine := contactAddressFirstLine(contact); firstLine != "" {
				lines = append(lines, m.muted("  "+firstLine))
			}
			lines = append(lines, "  "+m.statusLine("address check: ", contactAddressCheckLabel(contact)))
		}
		if end < len(m.accountContacts) {
			lines = append(lines, m.muted(fmt.Sprintf("↓ %d more", len(m.accountContacts)-end)))
		}
	}

	if m.recipientSaveAvailable() && m.currentRecipientComplete() {
		lines = append(lines, "", m.muted("s save current recipient"))
	} else if m.userID != "" && m.contactService != nil && len(m.accountContacts) == 0 {
		lines = append(lines, "", m.muted("Fill a recipient in Write, then ctrl+s to save."))
	}
	if len(m.accountContacts) > 0 && listActive {
		lines = append(lines, m.muted("enter details • u use • e edit • x delete"))
	} else if len(m.accountContacts) > 0 && m.accountSection == accountSectionRecipients && m.accountFocus == accountFocusDashboard {
		lines = append(lines, m.muted("press enter or right to manage saved recipients"))
	}
	if m.contactStatus != "" {
		lines = append(lines, "", m.muted(m.contactStatus))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) localSessionDetailText() string {
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("Mode", "local compose"),
		m.kv("Saved data", "not attached"),
		"",
		m.muted("Use an SSH key to keep recipients and order history across sessions."),
	)
}

func (m *Model) mailHistoryText() string {
	if m.userID == "" {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			"Recent mail needs an SSH account.",
			m.muted("Reconnect with an SSH key to save sent mail and payment attempts."),
		)
	}
	if len(m.accountPayments) == 0 {
		return m.text("No sent mail yet.")
	}

	listActive := m.accountFocus == accountFocusOrders
	selected := m.selectedOrderIndex()
	windowSize := m.accountListWindowSize()
	start, end := visibleWindow(len(m.accountPayments), selected, windowSize)
	lines := make([]string, 0, min(len(m.accountPayments), windowSize)+2)
	if start > 0 {
		lines = append(lines, m.muted(fmt.Sprintf("↑ %d more", start)))
	}
	for i := start; i < end; i++ {
		payment := m.accountPayments[i]
		name := m.valueOr(payment.Letter.ToName, "letter")
		prefix := "  "
		nameStyle := m.r.NewStyle()
		if i == selected && listActive {
			prefix = "› "
			nameStyle = nameStyle.Bold(true).Foreground(m.color(tuiRoleAccent))
		}
		lines = append(lines, lipgloss.JoinVertical(
			lipgloss.Left,
			nameStyle.Render(prefix+name+"  "+m.paymentStatusLabel(payment)),
			m.muted(m.paymentSummary(payment)),
		))
	}
	if end < len(m.accountPayments) {
		lines = append(lines, m.muted(fmt.Sprintf("↓ %d more", len(m.accountPayments)-end)))
	}
	if !listActive && m.accountSection == accountSectionOrders && m.accountFocus == accountFocusDashboard {
		lines = append(lines, m.muted("press enter or right to manage letters"))
	}
	return strings.Join(lines, "\n")
}

func (m *Model) accountIdentityText() string {
	if m.userID == "" {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.kv("identity", "local session"),
			m.kv("signed in", "no"),
			"",
			m.muted("Use an SSH key to keep saved recipients and letters."),
		)
	}
	key := m.sessionFingerprint
	if key == "" {
		key = "SSH session"
	}
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.kv("identity", "signed in with SSH"),
		m.kv("key", key),
		m.kv("account data", "available"),
	)
}

func (m *Model) accountSettingsText() string {
	lines := []string{
		m.kv("name", m.senderProfileNameSummary()),
		m.kv("return address", m.returnAddressSummary()),
		m.statusKV("address check", m.returnAddressValidationSummary()),
		m.kv("contact email", m.senderProfileReceiptSummary()),
	}
	if m.returnAddressStatus != "" {
		lines = append(lines, "", m.muted(m.returnAddressStatus))
	}
	if m.accountFocus == accountFocusDashboard {
		lines = append(lines, "", m.muted("press enter or right to edit sender profile"))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) returnAddressEditorText() string {
	lines := []string{
		m.muted("One saved sender profile for outgoing mail."),
		"",
		m.compactInputView("name", m.returnName.View(), m.returnField == returnAddressFieldName),
		"",
		m.muted("return address"),
	}
	lines = append(lines, m.accountReturnAddressFormLines()...)
	lines = append(lines,
		"",
		m.compactInputView("contact email", m.returnReceiptEmail.View(), m.returnField == returnAddressFieldReceipt),
	)
	validationLines := m.returnValidationSummaryLines()
	if len(validationLines) > 0 {
		lines = append(lines, "")
		lines = append(lines, validationLines...)
	}
	if m.returnAddressStatus != "" {
		lines = append(lines, "", m.muted(m.returnAddressStatus))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) orderDetailText() string {
	payment, ok := m.selectedAccountPayment()
	if !ok {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.text("No selected order."),
			m.muted("Sent letters and payment attempts will appear here."),
		)
	}

	amount := app.Money{Currency: payment.PaymentIntent.Currency, Cents: payment.PaymentIntent.AmountCents}
	lines := []string{
		m.kv("To", m.valueOr(payment.Letter.ToName, "letter")),
		m.kv("Amount", amount.Display()),
		m.statusKV("Payment", m.paymentStatusLabel(payment)),
	}
	if view, ok := m.accountMail[payment.Letter.ID]; ok && (view.Status != "" || view.LetterState != "") {
		lines = append(lines, m.statusKV("Mail", m.fulfillmentStatusLabel(view)))
	} else if payment.Paid {
		lines = append(lines, m.statusKV("Mail", mailPaidNotQueuedStatus))
	}
	if addr := payment.Letter.ToAddress.String(); addr != "" {
		lines = append(lines, "", m.muted("Address:"), addr)
	}
	if (m.accountFocus == accountFocusOrders || m.accountFocus == accountFocusOrderDetail) && m.paymentCheckoutAvailable(payment) && payment.ShortCheckoutURL != "" {
		lines = append(lines, "", "Payment link:", m.checkoutLinkLine(payment.ShortCheckoutURL))
	}
	if (m.accountFocus == accountFocusOrders || m.accountFocus == accountFocusOrderDetail) && m.accountPaymentActionLabel(payment) != "" {
		label := m.accountPaymentActionLabel(payment)
		lines = append(lines, m.kv("Action", "p "+label))
	}
	if attempt := m.paymentAttemptLabel(payment); attempt != "" {
		lines = append(lines, m.kv("Attempt", attempt))
	}
	lines = append(lines, "", m.kv("Reference", paymentReference(payment)))
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) contactDetailText() string {
	contact, ok := m.selectedContactEntry()
	if !ok {
		return lipgloss.JoinVertical(
			lipgloss.Left,
			m.text("No selected recipient."),
			m.muted("Saved recipients will appear after you save one from Write."),
		)
	}
	lines := []string{
		m.kv("Name", contact.Name),
		m.statusKV("address check", contactAddressCheckLabel(contact)),
		"",
		m.muted("Address:"),
		contact.MailingAddress().String(),
		"",
		m.kv("Use", "u start a letter"),
		m.kv("Edit", "e edit saved recipient"),
		m.kv("Delete", "x delete saved recipient"),
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) contactEditorText() string {
	lines := []string{
		m.muted("Edit this saved recipient in Account."),
		"",
		m.compactInputView("name", m.contactName.View(), m.contactField == contactFieldName),
		"",
		m.muted("mailing address"),
	}
	lines = append(lines, m.contactAddressFormLines()...)
	if m.contactStatus != "" {
		lines = append(lines, "", m.muted(m.contactStatus))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m *Model) contactDeleteConfirmText() string {
	name := m.selectedContactDeleteName()
	return lipgloss.JoinVertical(
		lipgloss.Left,
		m.title("Delete "+name+"?"),
		m.muted("This removes the saved recipient only. Past letters are unchanged."),
	)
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
	case app.PaymentStatusExpired:
		return "expired"
	case app.PaymentStatusSuperseded:
		return "superseded"
	default:
		return "waiting"
	}
}

func (m *Model) paymentSummary(payment app.PaymentStatusView) string {
	amount := app.Money{Currency: payment.PaymentIntent.Currency, Cents: payment.PaymentIntent.AmountCents}
	if amount.Currency == "" {
		return paymentReference(payment)
	}
	parts := []string{amount.Display(), paymentReference(payment)}
	if view, ok := m.accountMail[payment.Letter.ID]; ok && (view.Status != "" || view.LetterState != "") {
		parts = append(parts, m.fulfillmentStatusLabel(view))
	} else if payment.Paid {
		parts = append(parts, mailPaidNotQueuedStatus)
	}
	return strings.Join(parts, " • ")
}

func (m *Model) currentPaymentStatusLabel() string {
	if m.paymentStatus.State != "" {
		return m.paymentStatusLabel(m.paymentStatus)
	}
	switch m.currentPaymentIntent().Status {
	case app.PaymentIntentAuthorized, app.PaymentIntentSucceeded:
		return "paid"
	case app.PaymentIntentProcessing:
		return "processing"
	case app.PaymentIntentFailed:
		return "failed"
	case app.PaymentIntentCanceled:
		return "canceled"
	case app.PaymentIntentRequiresPaymentMethod, app.PaymentIntentRequiresConfirmation, app.PaymentIntentRequiresAction:
		return "waiting"
	default:
		return "waiting"
	}
}

func (m *Model) paymentAttemptLabel(payment app.PaymentStatusView) string {
	if payment.Attempt.AttemptCount <= 1 || payment.Attempt.AttemptNumber <= 0 {
		return ""
	}
	return fmt.Sprintf("%d of %d", payment.Attempt.AttemptNumber, payment.Attempt.AttemptCount)
}

func (m *Model) selectedOrderIndex() int {
	if len(m.accountPayments) == 0 {
		return 0
	}
	return clamp(m.selectedOrder, 0, len(m.accountPayments)-1)
}

func (m *Model) selectedAccountPayment() (app.PaymentStatusView, bool) {
	if len(m.accountPayments) == 0 {
		return app.PaymentStatusView{}, false
	}
	return m.accountPayments[m.selectedOrderIndex()], true
}

func (m *Model) moveAccountOrder(delta int) {
	if len(m.accountPayments) == 0 {
		m.selectedOrder = 0
		return
	}
	m.selectedOrder = clamp(m.selectedOrder+delta, 0, len(m.accountPayments)-1)
}

func (m *Model) moveAccountMenu(delta int) {
	sections := []accountSection{
		accountSectionSettings,
		accountSectionRecipients,
		accountSectionOrders,
		accountSectionAccess,
	}
	current := 0
	for i, section := range sections {
		if section == m.accountSection {
			current = i
			break
		}
	}
	next := (current + delta) % len(sections)
	if next < 0 {
		next += len(sections)
	}
	m.accountSection = sections[next]
}

func (m *Model) enterAccountSection() {
	switch m.accountSection {
	case accountSectionRecipients:
		m.accountFocus = accountFocusRecipients
	case accountSectionOrders:
		m.accountFocus = accountFocusOrders
	case accountSectionSettings:
		m.accountFocus = accountFocusReturnAddress
		m.focusReturnAddressName()
	default:
		m.accountFocus = accountFocusDashboard
	}
}

func (m *Model) accountSectionOpenable() bool {
	return m.accountSection == accountSectionRecipients || m.accountSection == accountSectionOrders || m.accountSection == accountSectionSettings
}

func (m *Model) moveAccountSelection(delta int) {
	switch m.accountFocus {
	case accountFocusRecipients, accountFocusRecipientDetail:
		m.moveSavedContact(delta)
	case accountFocusOrders, accountFocusOrderDetail:
		m.moveAccountOrder(delta)
	}
}

func (m *Model) openAccountSelectionDetail() {
	switch m.accountFocus {
	case accountFocusRecipients, accountFocusRecipientDetail:
		if len(m.accountContacts) > 0 {
			m.accountFocus = accountFocusRecipientDetail
		}
	case accountFocusOrders, accountFocusOrderDetail:
		if len(m.accountPayments) > 0 {
			m.accountFocus = accountFocusOrderDetail
		}
	}
}

func (m *Model) openSelectedAccountOrderPayment() bool {
	payment, ok := m.selectedAccountPayment()
	if !ok {
		return false
	}
	m.paymentFromAccount = true
	m.applyPaymentStatus(payment)
	m.checkoutStatus = ""
	m.showRawCheckout = false
	m.step = stepSent
	return true
}

func (m *Model) selectedAccountPaymentActionLabel() string {
	payment, ok := m.selectedAccountPayment()
	if !ok {
		return ""
	}
	return m.accountPaymentActionLabel(payment)
}

func (m *Model) accountPaymentActionLabel(payment app.PaymentStatusView) string {
	if m.paymentRetryAvailable(payment) {
		return "retry payment"
	}
	if m.paymentCheckoutAvailable(payment) {
		return "continue payment"
	}
	return ""
}

func (m *Model) paymentRetryAvailable(payment app.PaymentStatusView) bool {
	if m.userID == "" || m.checkoutService == nil || payment.PaymentIntent.ID == "" {
		return false
	}
	if payment.Retryable {
		return true
	}
	switch payment.State {
	case app.PaymentStatusFailed, app.PaymentStatusCanceled, app.PaymentStatusExpired:
		return true
	}
	switch payment.PaymentIntent.Status {
	case domain.PaymentIntentFailed, domain.PaymentIntentCanceled:
		return true
	default:
		return false
	}
}

func (m *Model) paymentCheckoutAvailable(payment app.PaymentStatusView) bool {
	if payment.State != app.PaymentStatusWaiting {
		return false
	}
	return payment.ShortCheckoutURL != "" ||
		payment.RawProviderURL != "" ||
		payment.CheckoutURL != "" ||
		payment.Presentation.ShortCheckoutURL != "" ||
		payment.Presentation.RawProviderURL != "" ||
		payment.PaymentIntent.CheckoutURL != ""
}

func (m *Model) runSelectedAccountPaymentAction() tea.Cmd {
	if m.accountFocus != accountFocusOrders && m.accountFocus != accountFocusOrderDetail {
		return nil
	}
	payment, ok := m.selectedAccountPayment()
	if !ok {
		m.accountStatus = "No order selected."
		return nil
	}
	if m.paymentRetryAvailable(payment) {
		m.paymentFromAccount = true
		m.accountStatus = "Creating a fresh payment link."
		return m.retryPaymentIntentCmd(payment.PaymentIntent.ID)
	}
	if m.paymentCheckoutAvailable(payment) {
		m.openSelectedAccountOrderPayment()
		return tea.Batch(m.refreshPaymentStatusCmd(), m.refreshFulfillmentStatusCmd(), m.paymentStatusTickCmd())
	}
	m.accountStatus = "No payment action for this order."
	return nil
}

func (m *Model) selectedContactIndex() int {
	if len(m.accountContacts) == 0 {
		return 0
	}
	return clamp(m.selectedContact, 0, len(m.accountContacts)-1)
}

func (m *Model) selectedContactEntry() (domain.Contact, bool) {
	if len(m.accountContacts) == 0 {
		return domain.Contact{}, false
	}
	return m.accountContacts[m.selectedContactIndex()], true
}

func (m *Model) moveSavedContact(delta int) {
	if len(m.accountContacts) == 0 {
		m.selectedContact = 0
		return
	}
	m.selectedContact = clamp(m.selectedContact+delta, 0, len(m.accountContacts)-1)
}

func (m *Model) applySelectedContact() {
	if len(m.accountContacts) == 0 {
		return
	}
	contact := m.accountContacts[m.selectedContactIndex()]
	m.toName.SetValue(contact.Name)
	m.setRecipientAddressString(contact.MailingAddress().String())
	checked := m.applySavedContactValidation(contact)
	m.activeContact = contact.ID
	if field, _, missing := m.missingRecipientRequiredField(); missing && field != recipientFieldName {
		m.focusMissingRecipientField(field)
	} else {
		m.focusRecipientAddressField(recipientFieldZip)
	}
	m.saveDraft()
	m.contactStatus = "Applied " + contact.Name + "."
	if !checked {
		m.contactStatus += " Check address before payment."
	}
}

func (m *Model) useSelectedContactForDraft() {
	if len(m.accountContacts) == 0 {
		return
	}
	if m.returnStep == stepSent {
		m.startFreshDraft()
		m.refreshContacts()
	}
	m.refreshReturnAddress()
	m.hydrateDraftSenderFromProfile()
	m.applySelectedContact()
	m.returnStep = stepTo
	m.step = stepTo
	m.focusForStep()
}

func (m *Model) hydrateDraftSenderFromProfile() {
	if !m.returnAddressView.Configured {
		return
	}
	if strings.TrimSpace(m.fromName.Value()) == "" {
		m.fromName.SetValue(m.returnAddressView.ReturnAddress.Name)
	}
	if strings.TrimSpace(m.receiptEmail.Value()) == "" {
		m.receiptEmail.SetValue(m.returnAddressView.ReturnAddress.ReceiptEmail)
	}
}

func (m *Model) editSelectedContact() {
	contact, ok := m.selectedContactEntry()
	if !ok {
		return
	}
	m.setContactFromContact(contact)
	m.editingContact = contact.ID
	m.deleteContact = ""
	m.contactReturn = m.currentContactReturnFocus()
	m.contactStatus = ""
	m.accountFocus = accountFocusRecipientEdit
	m.focusContactName()
}

func (m *Model) currentContactReturnFocus() accountFocus {
	if m.accountFocus == accountFocusRecipientDetail {
		return accountFocusRecipientDetail
	}
	return accountFocusRecipients
}

func (m *Model) startSelectedContactDelete() {
	contact, ok := m.selectedContactEntry()
	if !ok {
		return
	}
	m.deleteContact = contact.ID
	m.editingContact = ""
	m.contactReturn = m.currentContactReturnFocus()
	m.contactStatus = ""
	m.accountFocus = accountFocusRecipientDeleteConfirm
	m.blurInputs()
}

func (m *Model) cancelSelectedContactDelete() {
	m.deleteContact = ""
	m.contactStatus = ""
	if m.contactReturn == accountFocusRecipientDetail && len(m.accountContacts) > 0 {
		m.accountFocus = accountFocusRecipientDetail
	} else {
		m.accountFocus = accountFocusRecipients
	}
}

func (m *Model) confirmSelectedContactDelete() {
	if m.userID == "" || m.contactService == nil || m.deleteContact == "" {
		m.contactStatus = "Recipient was not deleted."
		m.accountFocus = accountFocusRecipients
		return
	}
	contact, ok := m.contactByID(m.deleteContact)
	name := "recipient"
	if ok {
		name = contact.Name
	}
	err := m.contactService.DeleteContact(context.Background(), m.userID, m.deleteContact)
	if err != nil {
		m.contactStatus = "Recipient was not deleted."
		m.accountFocus = m.contactReturn
		return
	}
	if m.activeContact == m.deleteContact {
		m.activeContact = ""
	}
	if m.editingContact == m.deleteContact {
		m.editingContact = ""
	}
	m.deleteContact = ""
	m.refreshContacts()
	m.selectedContact = clamp(m.selectedContact, 0, max(0, len(m.accountContacts)-1))
	m.contactStatus = "Deleted " + name + "."
	m.accountFocus = accountFocusRecipients
}

func (m *Model) cancelContactEdit() {
	m.editingContact = ""
	m.contactStatus = ""
	m.blurInputs()
	if m.contactReturn == accountFocusRecipientDetail && len(m.accountContacts) > 0 {
		m.accountFocus = accountFocusRecipientDetail
	} else {
		m.accountFocus = accountFocusRecipients
	}
}

func (m *Model) cancelAccountContactModes() {
	if m.accountFocus == accountFocusRecipientEdit || m.accountFocus == accountFocusRecipientDeleteConfirm {
		m.contactStatus = ""
	}
	m.editingContact = ""
	m.deleteContact = ""
}

func (m *Model) saveEditedContact() {
	if m.userID == "" || m.contactService == nil || m.editingContact == "" {
		m.contactStatus = "Recipient was not saved."
		return
	}
	if field, label, missing := m.missingContactRequiredField(); missing {
		m.contactStatus = "Add " + label + "."
		m.focusMissingContactField(field)
		return
	}
	m.refreshContacts()
	if contact, ok := m.findSavedRecipientExcluding(m.contactName.Value(), m.contactAddressString(), m.editingContact); ok {
		m.selectContact(contact.ID)
		if m.activeContact == m.editingContact {
			m.activeContact = ""
		}
		m.editingContact = ""
		m.contactStatus = "Already saved as " + contact.Name + "."
		m.returnToContactListOrDetail()
		return
	}
	contact, err := m.contactService.SaveContact(context.Background(), m.userID, m.editingContact, app.ContactInput{
		Name:              m.contactName.Value(),
		Address:           strings.TrimSpace(m.contactAddressString()),
		StructuredAddress: m.contactStructuredAddress(),
	})
	if err != nil {
		m.contactStatus = "Recipient update failed."
		return
	}
	if m.activeContact == m.editingContact {
		m.activeContact = ""
	}
	m.editingContact = ""
	m.refreshContacts()
	m.selectContact(contact.ID)
	m.contactStatus = "Updated " + contact.Name + "."
	m.returnToContactListOrDetail()
}

func (m *Model) returnToContactListOrDetail() {
	m.blurInputs()
	if m.contactReturn == accountFocusRecipientDetail && len(m.accountContacts) > 0 {
		m.accountFocus = accountFocusRecipientDetail
		return
	}
	m.accountFocus = accountFocusRecipients
}

func (m *Model) contactEditActions() []tuiAction {
	return []tuiAction{
		action("up/down fields", []string{"up", "down"}, func(m *Model, key string) tea.Cmd {
			if key == "down" {
				m.advanceContactField()
			} else {
				m.backContactField()
			}
			return nil
		}),
		action("tab next field", []string{"tab"}, func(m *Model, _ string) tea.Cmd {
			m.advanceContactField()
			return nil
		}),
		hiddenAction([]string{"shift+tab"}, func(m *Model, _ string) tea.Cmd {
			m.backContactField()
			return nil
		}),
		action("ctrl+s save", []string{"ctrl+s"}, func(m *Model, _ string) tea.Cmd {
			m.saveEditedContact()
			return nil
		}),
		action("esc cancel", []string{"esc", "left", "h"}, func(m *Model, _ string) tea.Cmd {
			m.cancelContactEdit()
			return nil
		}),
	}
}

func (m *Model) advanceContactField() {
	switch m.contactField {
	case contactFieldName:
		if strings.TrimSpace(m.contactName.Value()) == "" {
			m.contactStatus = "Add recipient name."
			m.focusContactName()
			return
		}
		m.focusContactAddressField(contactFieldAddress)
	case contactFieldAddress:
		m.focusContactAddressField(contactFieldStreet2)
	case contactFieldStreet2:
		m.focusContactAddressField(contactFieldCity)
	case contactFieldCity:
		m.focusContactAddressField(contactFieldState)
	case contactFieldState:
		m.focusContactAddressField(contactFieldZip)
	}
}

func (m *Model) backContactField() {
	switch m.contactField {
	case contactFieldZip:
		m.focusContactAddressField(contactFieldState)
	case contactFieldState:
		m.focusContactAddressField(contactFieldCity)
	case contactFieldCity:
		m.focusContactAddressField(contactFieldStreet2)
	case contactFieldStreet2:
		m.focusContactAddressField(contactFieldAddress)
	case contactFieldAddress:
		m.focusContactName()
	}
}

func (m *Model) selectedDeleteContact() (domain.Contact, bool) {
	if m.deleteContact != "" {
		return m.contactByID(m.deleteContact)
	}
	return m.selectedContactEntry()
}

func (m *Model) selectedContactDeleteName() string {
	contact, ok := m.selectedDeleteContact()
	if !ok || strings.TrimSpace(contact.Name) == "" {
		return "recipient"
	}
	return contact.Name
}

func (m *Model) recipientSaveAvailable() bool {
	return m.userID != "" && m.contactService != nil
}

func (m *Model) currentRecipientComplete() bool {
	if strings.TrimSpace(m.toName.Value()) == "" {
		return false
	}
	parts := m.recipientAddressParts()
	if !m.recipientStructuredAddressPresent() {
		parts = parseStructuredAddress(m.address.Value())
	}
	return structuredAddressRequiredComplete(parts)
}

func (m *Model) saveCurrentRecipient() {
	if m.userID == "" {
		m.contactStatus = "Connect with an SSH key to save recipients."
		return
	}
	if m.contactService == nil {
		m.contactStatus = "Address book is unavailable in this session."
		return
	}
	if !m.currentRecipientComplete() {
		m.contactStatus = "Add recipient name and address before saving."
		return
	}
	m.refreshContacts()
	if m.editingContact != "" {
		if contact, ok := m.findSavedRecipientExcluding(m.toName.Value(), m.recipientAddressString(), m.editingContact); ok {
			m.selectContact(contact.ID)
			m.activeContact = contact.ID
			m.editingContact = ""
			m.contactStatus = "Already saved as " + contact.Name + "."
			return
		}
		contact, err := m.contactService.SaveContact(context.Background(), m.userID, m.editingContact, app.ContactInput{
			Name:              m.toName.Value(),
			Address:           strings.TrimSpace(m.recipientAddressString()),
			StructuredAddress: m.recipientStructuredAddress(),
		})
		if err != nil {
			m.contactStatus = "Recipient update failed."
			return
		}
		m.editingContact = ""
		m.refreshContacts()
		m.selectContact(contact.ID)
		m.activeContact = contact.ID
		m.contactStatus = "Updated " + contact.Name + "."
		return
	}
	if contact, ok := m.findSavedRecipient(m.toName.Value(), m.recipientAddressString()); ok {
		if validationID := m.reusableCurrentRecipientValidationID(); validationID != "" && !contact.HasReusableRecipientAddressValidation() {
			if updated, err := m.contactService.AttachApprovedAddressValidation(context.Background(), m.userID, contact.ID, validationID); err == nil {
				contact = updated
				m.refreshContacts()
			}
		}
		m.selectContact(contact.ID)
		m.activeContact = contact.ID
		m.contactStatus = "Already saved " + contact.Name + "."
		if contact.HasReusableRecipientAddressValidation() {
			m.contactStatus += " Address is checked."
		}
		return
	}
	contact, err := m.contactService.SaveContact(context.Background(), m.userID, "", app.ContactInput{
		Name:                m.toName.Value(),
		Address:             strings.TrimSpace(m.recipientAddressString()),
		StructuredAddress:   m.recipientStructuredAddress(),
		AddressValidationID: m.reusableCurrentRecipientValidationID(),
	})
	if err != nil {
		m.contactStatus = "Recipient was not saved."
		return
	}
	m.refreshContacts()
	m.selectContact(contact.ID)
	m.activeContact = contact.ID
	m.contactStatus = "Saved " + contact.Name + "."
	if contact.HasReusableRecipientAddressValidation() {
		m.contactStatus += " Address is checked."
	}
}

func (m *Model) findSavedRecipient(name, address string) (domain.Contact, bool) {
	return m.findSavedRecipientExcluding(name, address, "")
}

func (m *Model) findSavedRecipientExcluding(name, address string, exclude domain.ContactID) (domain.Contact, bool) {
	name = strings.TrimSpace(name)
	normalizedAddress := domain.NewAddress(address).String()
	for _, contact := range m.accountContacts {
		if contact.ID == exclude {
			continue
		}
		if strings.EqualFold(strings.TrimSpace(contact.Name), name) &&
			strings.EqualFold(contact.MailingAddress().String(), normalizedAddress) {
			return contact, true
		}
	}
	return domain.Contact{}, false
}

func (m *Model) selectContact(id domain.ContactID) {
	if id == "" {
		return
	}
	for i, contact := range m.accountContacts {
		if contact.ID == id {
			m.selectedContact = i
			return
		}
	}
}

func (m *Model) reusableCurrentRecipientValidationID() domain.AddressValidationID {
	if m.recipientAddressValidationReady() {
		return m.recipientValidation.ValidationID
	}
	return ""
}

func (m *Model) applySavedContactValidation(contact domain.Contact) bool {
	m.clearRecipientValidation()
	if m.addressValidation == nil || !contact.HasReusableRecipientAddressValidation() {
		return false
	}
	review, err := m.addressValidation.ReviewSavedRecipientValidation(context.Background(), contact)
	if err != nil || !review.CanUseForMail {
		return false
	}
	m.recipientValidation = review
	m.recipientValidationKey = m.currentRecipientValidationKey()
	m.addressStatus = recipientAddressReviewStatus(review)
	return true
}

func contactAddressFirstLine(contact domain.Contact) string {
	lines := contact.MailingAddress().Lines()
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func (m *Model) contactAddressCheckLabel(contact domain.Contact) string {
	return contactAddressCheckLabel(contact)
}

func contactAddressCheckLabel(contact domain.Contact) string {
	if contact.HasReusableRecipientAddressValidation() {
		return "checked"
	}
	return "not checked yet"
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
	}

	widths := distribute(m.appWidth()-(len(labels)+1), len(labels))
	top := "┌" + strings.Join(repeatRunes("─", widths), "┬") + "┐"
	bottom := "└" + strings.Join(repeatRunes("─", widths), "┴") + "┘"

	cells := make([]string, 0, len(labels))
	for i, item := range labels {
		isActive := item.tab == active
		style := m.r.NewStyle().Width(widths[i]).Align(lipgloss.Center)
		textStyle := m.roleStyle(tuiRoleNavInactive)
		if item.tab == "brand" {
			textStyle = textStyle.Bold(true).Foreground(m.color(tuiRoleSectionTitle))
		}
		if isActive {
			textStyle = textStyle.Bold(true).Foreground(m.color(tuiRoleNavActive))
		}
		cells = append(cells, style.Render(textStyle.Render(fitNavLabel(item.label, widths[i]))))
	}

	border := m.roleStyle(tuiRoleBorder)
	return lipgloss.JoinVertical(
		lipgloss.Left,
		border.Render(top),
		"│"+strings.Join(cells, "│")+"│",
		border.Render(bottom),
	)
}

func fitNavLabel(label string, width int) string {
	label = strings.TrimSpace(label)
	if lipgloss.Width(label) <= width {
		return label
	}
	compacts := []string{
		strings.ReplaceAll(label, "checkout", "pay"),
		strings.ReplaceAll(label, "account", "acct"),
		strings.ReplaceAll(label, "stamps.sh", "stamps"),
	}
	if fields := strings.Fields(label); len(fields) > 0 {
		compacts = append(compacts, fields[0])
	}
	for _, compact := range compacts {
		if lipgloss.Width(compact) <= width {
			return compact
		}
	}
	if width <= 0 {
		return ""
	}
	runes := []rune(label)
	if len(runes) > width {
		runes = runes[:width]
	}
	return string(runes)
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
		Foreground(m.color(tuiRoleMuted)).
		Render(left)
}

func (m *Model) breadcrumbs() string {
	if m.step == stepAccount {
		switch m.accountFocus {
		case accountFocusDashboard:
			return strings.Join([]string{"account", m.accountSectionLabel(m.accountSection)}, " / ")
		case accountFocusRecipients:
			return strings.Join([]string{"account", "address book"}, " / ")
		case accountFocusOrders:
			return strings.Join([]string{"account", "letters"}, " / ")
		case accountFocusOrderDetail:
			return strings.Join([]string{"account", "order detail"}, " / ")
		case accountFocusRecipientDetail:
			return strings.Join([]string{"account", "recipient detail"}, " / ")
		case accountFocusReturnAddress:
			return strings.Join([]string{"account", "sender profile"}, " / ")
		case accountFocusRecipientEdit:
			return strings.Join([]string{"account", "address book", "edit"}, " / ")
		case accountFocusRecipientDeleteConfirm:
			return strings.Join([]string{"account", "address book", "delete"}, " / ")
		default:
			return strings.Join([]string{"account", "profile"}, " / ")
		}
	}
	if m.step == stepReview {
		return strings.Join([]string{"write", "review"}, " / ")
	}
	if m.step == stepSent {
		return strings.Join([]string{"write", "payment"}, " / ")
	}

	return m.compactBreadcrumbs()
}

func (m *Model) accountSectionLabel(section accountSection) string {
	switch section {
	case accountSectionRecipients:
		return "address book"
	case accountSectionOrders:
		return "letters"
	case accountSectionAccess:
		return "identity"
	case accountSectionSettings:
		return "profile"
	default:
		return "profile"
	}
}

func (m *Model) compactBreadcrumbs() string {
	switch m.step {
	case stepAccount:
		return "account"
	case stepReview:
		return "write / review"
	case stepSent:
		return "write / payment"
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
		Foreground(m.color(tuiRoleMuted)).
		Render("paper mail sent from your terminal")
}

func (m *Model) ruleLine() string {
	return m.r.NewStyle().
		Width(m.appWidth()).
		Foreground(m.color(tuiRoleBorder)).
		Render(strings.Repeat("─", m.appWidth()))
}

func (m *Model) footerBar() string {
	return m.r.NewStyle().
		Width(m.appWidth()).
		Align(lipgloss.Center).
		Foreground(m.color(tuiRoleMuted)).
		Render(m.shortcutText(m.statusText()))
}

func (m *Model) panel(title, body string) string {
	return m.panelWithWidth(title, body, m.panelWidth())
}

func (m *Model) widePanel(title, body string) string {
	return m.panelWithWidth(title, body, clamp(m.appWidth()-4, 36, 108))
}

func (m *Model) panelWithWidth(title, body string, width int) string {
	header := m.title(title)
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
		parts[i] = m.shortcut(key)
		if label != "" {
			parts[i] += " " + m.muted(label)
		}
	}
	return strings.Join(parts, m.divider(" • "))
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
	return m.panel("letter", lipgloss.JoinVertical(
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
	key := m.label(label + ":")
	return key + " " + m.value(value)
}

func (m *Model) statusKV(label, value string) string {
	if strings.TrimSpace(value) == "" {
		value = "-"
	}
	key := m.label(label + ":")
	return key + " " + m.statusValue(value)
}

func (m *Model) statusLine(label, value string) string {
	return m.label(label) + m.statusValue(value)
}

func (m *Model) statusValue(value string) string {
	switch statusRole(value) {
	case tuiRoleSuccess:
		return m.success(value)
	case tuiRoleWarning:
		return m.warning(value)
	case tuiRoleError:
		return m.errorText(value)
	default:
		return m.value(value)
	}
}

func statusRole(value string) tuiRole {
	lower := strings.ToLower(strings.TrimSpace(value))
	switch {
	case lower == "":
		return tuiRoleValue
	case strings.Contains(lower, "failed"),
		strings.Contains(lower, "could not"),
		strings.Contains(lower, "unavailable"),
		strings.Contains(lower, "blocked"),
		strings.Contains(lower, "undeliverable"),
		strings.Contains(lower, "not verified"),
		strings.Contains(lower, "expired"),
		strings.Contains(lower, "canceled"),
		strings.Contains(lower, "cancelled"):
		return tuiRoleError
	case strings.Contains(lower, "not checked"),
		strings.Contains(lower, "waiting"),
		strings.Contains(lower, "retry"),
		strings.Contains(lower, "changed"),
		strings.Contains(lower, "suggested"),
		strings.Contains(lower, "choice"),
		strings.Contains(lower, "processing"):
		return tuiRoleWarning
	case strings.Contains(lower, "checked"),
		strings.Contains(lower, "standardized"),
		strings.Contains(lower, "paid"),
		strings.Contains(lower, "saved"),
		strings.Contains(lower, "complete"),
		strings.Contains(lower, "ready"),
		strings.Contains(lower, "updated"),
		strings.Contains(lower, "queued"),
		strings.Contains(lower, "mailed"),
		strings.Contains(lower, "submitted"),
		strings.Contains(lower, "accepted"):
		return tuiRoleSuccess
	default:
		return tuiRoleValue
	}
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
	target := m.height - 2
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
	default:
		return "write"
	}
}

func (m *Model) accountLabel() string {
	if m.sessionLabel != "" || m.userID != "" {
		if m.sessionLabel == "" {
			return "signed in"
		}
		return m.sessionLabel
	}
	return "local session"
}

func (m *Model) accountAvailabilityLabel() string {
	if m.userID == "" {
		return "SSH key required"
	}
	return "available"
}

func (m *Model) valueOr(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func (m *Model) applyCheckoutReview(review app.CheckoutReview) {
	m.checkoutReview = review
	m.paymentStatus = app.PaymentStatusView{}
	m.fulfillmentView = app.FulfillmentStatusView{}
	m.fulfillStatus = ""
	m.applyStoredPayment(review)
}

func (m *Model) paymentStatusBelongsToCurrentCheckout(view app.PaymentStatusView) bool {
	if view.PaymentIntent.ID == "" {
		return true
	}
	if current := m.checkoutReview.StoredPaymentIntent.ID; current != "" {
		return view.PaymentIntent.ID == current
	}
	if current := m.checkoutReview.PaymentIntent.ID; current != "" {
		return string(view.PaymentIntent.ID) == current
	}
	if current := m.paymentStatus.PaymentIntent.ID; current != "" {
		return view.PaymentIntent.ID == current
	}
	return true
}

func (m *Model) applyStoredPayment(review app.CheckoutReview) {
	if review.StoredPaymentIntent.ID == "" {
		return
	}
	m.applyPaymentStatus(app.BuildPaymentStatusView(review.StoredPaymentIntent, review.Letter))
}

func (m *Model) applyPaymentStatus(view app.PaymentStatusView) {
	previousLetterID := m.currentLetterID()
	presentation := view.Presentation
	if presentation.ShortCheckoutURL == "" &&
		m.checkoutReview.Presentation.ShortCheckoutURL != "" &&
		(m.checkoutReview.Presentation.PaymentIntentID == "" || m.checkoutReview.Presentation.PaymentIntentID == view.PaymentIntent.ID) {
		presentation.ShortCheckoutURL = m.checkoutReview.Presentation.ShortCheckoutURL
		if presentation.RawProviderURL == "" {
			presentation.RawProviderURL = m.checkoutReview.Presentation.RawProviderURL
		}
		if presentation.ExpiresAt.IsZero() {
			presentation.ExpiresAt = m.checkoutReview.Presentation.ExpiresAt
		}
	}
	m.paymentStatus = view
	m.checkoutReview.StoredPaymentIntent = view.PaymentIntent
	m.checkoutReview.PaymentIntent = app.PaymentIntentFromDomain(view.PaymentIntent)
	m.checkoutReview.Presentation = presentation
	if previousLetterID != "" && previousLetterID != m.currentLetterID() {
		m.fulfillmentView = app.FulfillmentStatusView{}
		m.fulfillStatus = ""
	}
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

func (m *Model) refreshFulfillmentStatusCmd() tea.Cmd {
	if m.fulfillment == nil {
		return nil
	}
	letterID := m.currentLetterID()
	if letterID == "" || !m.currentPaymentPaid() {
		return nil
	}
	return func() tea.Msg {
		view, err := m.fulfillment.GetFulfillmentStatus(context.Background(), letterID)
		return fulfillmentStatusLoadedMsg{view: view, err: err}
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

func (m *Model) currentLetterID() domain.LetterID {
	if m.paymentStatus.Letter.ID != "" {
		return m.paymentStatus.Letter.ID
	}
	if m.paymentStatus.PaymentIntent.LetterID != "" {
		return m.paymentStatus.PaymentIntent.LetterID
	}
	if m.checkoutReview.Letter.ID != "" {
		return m.checkoutReview.Letter.ID
	}
	return m.checkoutReview.StoredPaymentIntent.LetterID
}

func (m *Model) currentPaymentPaid() bool {
	if m.paymentStatus.Paid {
		return true
	}
	switch m.paymentStatus.PaymentIntent.Status {
	case domain.PaymentIntentAuthorized, domain.PaymentIntentSucceeded:
		return true
	}
	switch m.currentPaymentIntent().Status {
	case app.PaymentIntentAuthorized, app.PaymentIntentSucceeded:
		return true
	default:
		return false
	}
}

func (m *Model) copyCheckoutLinkCmd() tea.Cmd {
	url := m.copyCheckoutURL()
	if url == "" {
		m.checkoutStatus = "no payment link to copy"
		return nil
	}
	m.terminalWrite = osc52Sequence(url)
	if m.shortCheckoutURL() != "" {
		m.checkoutStatus = "copy requested; copy the short link manually if clipboard access is blocked"
	} else {
		m.checkoutStatus = "copy requested for backup payment link; payment link unavailable"
	}
	return tea.Tick(250*time.Millisecond, func(time.Time) tea.Msg {
		return clearTerminalSequenceMsg{}
	})
}

func (m *Model) retryPaymentAvailable() bool {
	if m.userID == "" || m.checkoutService == nil || m.currentStoredPaymentID() == "" {
		return false
	}
	if m.paymentStatus.State == app.PaymentStatusSuperseded || m.paymentStatus.Attempt.State == app.CheckoutAttemptSuperseded {
		return false
	}
	if m.paymentRetryAvailable(m.paymentStatus) {
		return true
	}
	if m.userID == "" || m.checkoutService == nil || m.checkoutReview.StoredPaymentIntent.ID == "" {
		return false
	}
	switch m.checkoutReview.StoredPaymentIntent.Status {
	case domain.PaymentIntentFailed, domain.PaymentIntentCanceled:
		return true
	default:
		return false
	}
}

func (m *Model) retryPaymentCmd() tea.Cmd {
	if !m.retryPaymentAvailable() {
		m.checkoutStatus = "retry payment is not ready"
		return nil
	}
	return m.retryPaymentIntentCmd(m.currentStoredPaymentID())
}

func (m *Model) retryPaymentIntentCmd(paymentIntentID domain.PaymentIntentID) tea.Cmd {
	if paymentIntentID == "" || m.userID == "" || m.checkoutService == nil {
		m.checkoutStatus = "retry payment is not ready"
		m.accountStatus = m.checkoutStatus
		return nil
	}
	userID := m.userID
	checkoutService := m.checkoutService
	return func() tea.Msg {
		review, err := checkoutService.RetryPaymentIntentForUser(context.Background(), userID, paymentIntentID)
		return paymentRetryCreatedMsg{review: review, err: err}
	}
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
	m.checkoutStatus = "resumed active payment"
	return true
}

func (m *Model) refreshAccount() {
	if m.userID == "" {
		m.accountPayments = nil
		m.accountMail = nil
		m.accountContacts = nil
		m.returnAddressView = app.ReturnAddressView{}
		m.returnValidationKey = ""
		m.accountStatus = "local session"
		m.accountFocus = accountFocusDashboard
		m.accountSection = accountSectionSettings
		return
	}

	m.accountStatus = ""
	m.accountMail = nil
	m.refreshReturnAddress()
	if m.paymentStatuses != nil {
		payments, err := m.paymentStatuses.ListPayments(context.Background(), m.userID)
		if err != nil {
			m.accountStatus = "could not load letters"
		} else {
			m.accountPayments = payments
			m.selectedOrder = clamp(m.selectedOrder, 0, max(0, len(m.accountPayments)-1))
			if m.fulfillment != nil {
				m.accountMail = make(map[domain.LetterID]app.FulfillmentStatusView)
				for _, payment := range payments {
					if payment.Letter.ID == "" {
						continue
					}
					view, err := m.fulfillment.GetFulfillmentStatus(context.Background(), payment.Letter.ID)
					if err == nil {
						m.accountMail[payment.Letter.ID] = view
					}
				}
			}
		}
	}
	m.refreshContacts()
}

func (m *Model) refreshReturnAddress() {
	if m.userID == "" || m.returnAddressService == nil {
		m.returnAddressView = app.ReturnAddressView{}
		m.returnValidationKey = ""
		return
	}
	view, err := m.returnAddressService.ReviewReturnAddress(context.Background(), m.userID)
	if err != nil {
		if m.accountStatus == "" {
			m.accountStatus = "return address unavailable"
		}
		return
	}
	m.applyReturnAddressView(view, nil, !m.returnAddressEditing())
}

func (m *Model) refreshContacts() {
	if m.userID == "" || m.contactService == nil {
		if m.userID == "" {
			m.accountContacts = nil
		}
		return
	}
	if m.contactService != nil {
		contacts, err := m.contactService.ListContacts(context.Background(), m.userID)
		if err != nil {
			if m.accountStatus == "" {
				m.accountStatus = "could not load address book"
			}
		} else {
			m.accountContacts = contacts
			m.selectedContact = clamp(m.selectedContact, 0, max(0, len(m.accountContacts)-1))
		}
	}
}

func (m *Model) openAccount() {
	if m.step != stepAccount {
		m.returnStep = m.step
		m.accountFocus = accountFocusDashboard
		m.accountSection = accountSectionSettings
	}
	m.cancelAccountContactModes()
	m.blurInputs()
	m.step = stepAccount
	m.refreshAccount()
}

func (m *Model) openWrite() {
	m.cancelAccountContactModes()
	if m.step == stepSent || m.returnStep == stepSent {
		m.startFreshDraft()
		m.step = stepWelcome
		return
	}
	target := m.returnStep
	if !isWriteStep(target) {
		target = stepWelcome
	}
	m.step = target
	m.focusForStep()
}

func (m *Model) startFreshDraft() {
	m.blurInputs()
	m.fromName.SetValue("")
	m.receiptEmail.SetValue("")
	m.toName.SetValue("")
	m.setRecipientAddressString("")
	m.body.SetValue("")
	m.clearRecipientValidation()
	m.draftID = ""
	m.sendReview = app.SendReview{}
	m.checkoutReview = app.CheckoutReview{}
	m.paymentStatus = app.PaymentStatusView{}
	m.fulfillmentView = app.FulfillmentStatusView{}
	m.senderField = senderFieldName
	m.recipientField = recipientFieldName
	m.recipientReturn = recipientFieldName
	m.previewPage = 0
	m.previewScroll = 0
	m.showRawCheckout = false
	m.paymentFromAccount = false
	m.checkoutStatus = ""
	m.fulfillStatus = ""
	m.contactStatus = ""
	m.editingContact = ""
	m.autosaveStatus = ""
	m.returnStep = stepWelcome
}

func (m *Model) openCheckout() tea.Cmd {
	if isWriteStep(m.step) {
		m.returnStep = m.step
	}
	m.blurInputs()
	m.paymentFromAccount = false
	if m.checkoutReview.PaymentIntent.ID != "" {
		m.showRawCheckout = false
		m.step = stepSent
		return m.refreshPaymentStatusCmd()
	}
	if m.hasDraftContent() && m.draftPreview().Complete() {
		m.step = stepBody
		m.body.Focus()
		return m.openReviewFromBodyCmd()
	}
	if m.resumeLatestOpenPayment() {
		m.showRawCheckout = false
		m.step = stepSent
		return tea.Batch(m.refreshPaymentStatusCmd(), m.paymentStatusTickCmd())
	}
	m.step = stepWelcome
	return nil
}

func (m *Model) blurInputs() {
	m.fromName.Blur()
	m.receiptEmail.Blur()
	m.returnName.Blur()
	m.returnReceiptEmail.Blur()
	m.returnAddr.Blur()
	m.blurReturnAddressInputs()
	m.toName.Blur()
	m.address.Blur()
	m.blurRecipientAddressInputs()
	m.contactName.Blur()
	m.blurContactAddressInputs()
	m.body.Blur()
}

func (m *Model) focusForStep() {
	m.blurInputs()
	switch m.step {
	case stepFrom:
		if senderReturnAddressField(m.senderField) {
			m.focusReturnAddressInputForSender(m.senderField)
		} else if m.senderField == senderFieldReceipt {
			m.receiptEmail.Focus()
		} else {
			m.fromName.Focus()
		}
	case stepTo:
		if recipientAddressField(m.recipientField) {
			m.focusRecipientAddressInput(m.recipientField)
		} else if m.recipientField == recipientFieldName {
			m.toName.Focus()
		}
	case stepAddress:
		m.focusRecipientAddressInput(m.recipientField)
	case stepBody:
		m.body.Focus()
	case stepAccount:
		if m.accountFocus == accountFocusReturnAddress {
			if m.returnField == returnAddressFieldReceipt {
				m.returnReceiptEmail.Focus()
			} else if accountReturnAddressField(m.returnField) {
				m.focusReturnAddressInputForAccount(m.returnField)
			} else {
				m.returnName.Focus()
			}
		} else if m.accountFocus == accountFocusRecipientEdit {
			if contactAddressField(m.contactField) {
				m.focusContactAddressField(m.contactField)
			} else {
				m.focusContactName()
			}
		}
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

func visibleWindow(total, selected, size int) (int, int) {
	if total <= 0 || size <= 0 {
		return 0, 0
	}
	if total <= size {
		return 0, total
	}
	selected = clamp(selected, 0, total-1)
	start := selected - size/2
	if start < 0 {
		start = 0
	}
	if start+size > total {
		start = total - size
	}
	return start, start + size
}

func previewMailReference(artifact render.Artifact) string {
	return customerReference("mail", artifact.ContentHash)
}

func paymentReference(payment app.PaymentStatusView) string {
	return customerReference(
		"mail",
		payment.PaymentIntent.ArtifactHash,
		string(payment.PaymentIntent.ArtifactID),
		string(payment.Letter.ID),
		string(payment.PaymentIntent.LetterID),
		string(payment.PaymentIntent.ID),
	)
}

func (m *Model) currentMailReference() string {
	intent := m.currentPaymentIntent()
	return customerReference(
		"mail",
		intent.ArtifactHash,
		m.checkoutReview.StoredPaymentIntent.ArtifactHash,
		m.paymentStatus.PaymentIntent.ArtifactHash,
		m.checkoutReview.Artifact.ContentHash,
		m.draftPreview().Artifact.ContentHash,
		string(m.paymentStatus.Letter.ID),
		string(m.paymentStatus.PaymentIntent.LetterID),
		string(m.checkoutReview.Letter.ID),
		string(m.checkoutReview.StoredPaymentIntent.LetterID),
		string(m.checkoutReview.StoredPaymentIntent.ID),
		intent.ID,
	)
}

func customerReference(prefix string, values ...string) string {
	seed := ""
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			seed = value
			break
		}
	}
	if seed == "" {
		return prefix + "_PENDING"
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(seed))
	code := strings.ToUpper(strconv.FormatUint(uint64(hash.Sum32()), 36))
	if len(code) > 5 {
		code = code[:5]
	}
	for len(code) < 5 {
		code = "0" + code
	}
	return prefix + "_" + code
}

func terminalSafeURL(raw string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, strings.TrimSpace(raw))
}

func osc52Sequence(text string) string {
	if text == "" {
		return ""
	}
	return "\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
}

func osc8Link(url, label string) string {
	if url == "" {
		return label
	}
	return "\x1b]8;;" + terminalSafeURL(url) + "\x1b\\" + label + "\x1b]8;;\x1b\\"
}

func (m *Model) compactPreview() bool {
	return m.height > 0 && m.height < 28
}

func (m *Model) compactAccount() bool {
	return m.appWidth() < 62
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
	pages := customerPreviewPages(artifact)
	if len(pages) == 0 {
		m.previewPage = 0
		m.previewScroll = 0
		return
	}
	m.previewPage = clamp(m.previewPage+delta, 0, len(pages)-1)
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
		Address:  m.recipientAddressString(),
		Body:     m.body.Value(),
	})
	if err != nil {
		m.autosaveStatus = "save failed"
		return
	}

	m.draftID = draft.ID
	m.autosaveStatus = "saved"
}

func (m *Model) hasDraftContent() bool {
	return strings.TrimSpace(m.fromName.Value()) != "" ||
		strings.TrimSpace(m.toName.Value()) != "" ||
		strings.TrimSpace(m.recipientAddressString()) != "" ||
		strings.TrimSpace(m.body.Value()) != ""
}

func (m *Model) draftFieldsComplete() bool {
	return strings.TrimSpace(m.fromName.Value()) != "" &&
		strings.TrimSpace(m.toName.Value()) != "" &&
		strings.TrimSpace(m.recipientAddressString()) != "" &&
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
	case stepFrom:
		if m.senderField == senderFieldReceipt {
			m.backSenderField()
			return
		}
		if senderReturnAddressField(m.senderField) {
			m.backSenderField()
			return
		}
		m.step = stepWelcome
		m.senderField = senderFieldName
		m.blurInputs()
	case stepTo:
		if m.recipientField == recipientFieldSaved {
			m.focusRecipientReturn()
			return
		}
		if recipientAddressField(m.recipientField) {
			m.backRecipientField()
			return
		}
		m.step = stepFrom
		m.senderField = senderFieldReceipt
		m.editingContact = ""
		m.focusForStep()
	case stepAddress:
		m.step = stepTo
		m.recipientField = recipientFieldAddress
		m.recipientReturn = recipientFieldAddress
		m.focusForStep()
	case stepBody:
		m.step = stepTo
		m.recipientField = recipientFieldZip
		m.recipientReturn = recipientFieldZip
		m.focusForStep()
	case stepPreview:
		m.step = stepBody
		m.body.Focus()
	case stepReview:
		m.step = stepBody
		m.body.Focus()
	case stepSent:
		if m.paymentFromAccount {
			m.paymentFromAccount = false
			m.step = stepAccount
			m.refreshAccount()
			return
		}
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
	compactWidth := clamp(m.panelWidth()-16, 10, 32)
	m.fromName.Width = compactWidth
	m.receiptEmail.Width = compactWidth
	m.returnName.Width = compactWidth
	m.returnReceiptEmail.Width = compactWidth
	m.returnAddr.SetWidth(inputWidth)
	m.returnStreet1.Width = compactWidth
	m.returnStreet2.Width = compactWidth
	m.returnCity.Width = compactWidth
	m.returnState.Width = 4
	m.returnZip.Width = 10
	m.toName.Width = compactWidth
	m.address.SetWidth(inputWidth)
	m.recipientStreet1.Width = compactWidth
	m.recipientStreet2.Width = compactWidth
	m.recipientCity.Width = compactWidth
	m.recipientState.Width = 4
	m.recipientZip.Width = 10
	m.contactName.Width = compactWidth
	m.contactStreet1.Width = compactWidth
	m.contactStreet2.Width = compactWidth
	m.contactCity.Width = compactWidth
	m.contactState.Width = 4
	m.contactZip.Width = 10
	m.body.SetWidth(clamp(m.appWidth()-4, 24, 92))

	contentH := clamp(m.contentHeight(), 4, 10_000)
	// Address smaller than body.
	m.returnAddr.SetHeight(clamp(min(2, contentH), 2, 4))
	m.address.SetHeight(clamp(min(2, contentH), 2, 4))
	m.body.SetHeight(clamp(contentH, 6, 24))
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
