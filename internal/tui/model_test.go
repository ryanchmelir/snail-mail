package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestQIsTextWhenEditing(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Model)
		value func(*Model) string
	}{
		{
			name: "from name",
			setup: func(m *Model) {
				m.step = stepFrom
				m.fromName.Focus()
			},
			value: func(m *Model) string {
				return m.fromName.Value()
			},
		},
		{
			name: "to name",
			setup: func(m *Model) {
				m.step = stepTo
				m.toName.Focus()
			},
			value: func(m *Model) string {
				return m.toName.Value()
			},
		},
		{
			name: "address",
			setup: func(m *Model) {
				m.step = stepAddress
				m.address.Focus()
			},
			value: func(m *Model) string {
				return m.address.Value()
			},
		},
		{
			name: "body",
			setup: func(m *Model) {
				m.step = stepBody
				m.body.Focus()
			},
			value: func(m *Model) string {
				return m.body.Value()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			tt.setup(m)

			cmd := updateForTest(t, m, runeKey('q'))
			if isQuitCmd(cmd) {
				t.Fatal("q should be entered as text while editing, not quit")
			}
			if got := tt.value(m); got != "q" {
				t.Fatalf("value after q = %q, want %q", got, "q")
			}
		})
	}
}

func TestQQuitsOnNonEditingScreens(t *testing.T) {
	tests := []struct {
		name string
		step step
	}{
		{name: "welcome", step: stepWelcome},
		{name: "preview", step: stepPreview},
		{name: "review", step: stepReview},
		{name: "sent", step: stepSent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			m.step = tt.step

			cmd := updateForTest(t, m, runeKey('q'))
			if !isQuitCmd(cmd) {
				t.Fatal("q should quit on non-editing screens")
			}
		})
	}
}

func TestTopLevelTabsDoNotCaptureEditingText(t *testing.T) {
	m := newTestModel()
	m.step = stepFrom
	m.fromName.Focus()

	cmd := updateForTest(t, m, runeKey('a'))
	if isQuitCmd(cmd) {
		t.Fatal("account shortcut should not quit while editing")
	}
	if m.step != stepFrom {
		t.Fatalf("step after typing a = %v, want %v", m.step, stepFrom)
	}
	if got := m.fromName.Value(); got != "a" {
		t.Fatalf("from name after typing a = %q, want a", got)
	}
}

func TestAccountTabReturnsToPreviousScreen(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	updateForTest(t, m, runeKey('a'))
	if m.step != stepAccount {
		t.Fatalf("step after account shortcut = %v, want %v", m.step, stepAccount)
	}
	if view := m.View(); !strings.Contains(view, "mail history") {
		t.Fatalf("account view missing history panel: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepPreview {
		t.Fatalf("step after esc from account = %v, want %v", m.step, stepPreview)
	}
}

func TestCtrlCAlwaysQuits(t *testing.T) {
	m := newTestModel()
	m.step = stepBody
	m.body.Focus()

	cmd := updateForTest(t, m, controlKey(tea.KeyCtrlC))
	if !isQuitCmd(cmd) {
		t.Fatal("ctrl+c should quit even while editing")
	}
}

func TestEnterOnSentQuits(t *testing.T) {
	m := newTestModel()
	m.step = stepSent

	cmd := updateForTest(t, m, controlKey(tea.KeyEnter))
	if !isQuitCmd(cmd) {
		t.Fatal("enter on sent screen should quit")
	}
}

func TestViewRendersStatusForCurrentStep(t *testing.T) {
	m := newTestModel()

	if view := m.View(); !strings.Contains(view, "enter start • q quit") {
		t.Fatalf("welcome view missing current status: %q", view)
	}

	m.next()
	if view := m.View(); !strings.Contains(view, "enter next • ctrl+c quit") {
		t.Fatalf("from view missing current status: %q", view)
	}
}

func TestViewDoesNotChangeStep(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview

	_ = m.View()
	if m.step != stepPreview {
		t.Fatalf("view changed step to %v, want %v", m.step, stepPreview)
	}
}

func TestSplashLaunchLifecycle(t *testing.T) {
	m := newTestModel()
	m.showSplash = true
	m.width = 80
	m.height = 24

	if cmd := m.Init(); cmd == nil {
		t.Fatal("splash should schedule launch transition")
	}
	if view := m.View(); !strings.Contains(view, "stamps.sh") || strings.Contains(view, "w write") {
		t.Fatalf("splash view should show only centered brand: %q", view)
	}

	updateForTest(t, m, launchReadyMsg{})
	if m.showSplash {
		t.Fatal("launch ready message should hide splash")
	}
	if view := m.View(); !strings.Contains(view, "w write") {
		t.Fatalf("app view should render after splash: %q", view)
	}
}

func TestAppShellHeightIsStableAcrossTabs(t *testing.T) {
	m := newTestModel()
	m.width = 80
	m.height = 24
	fillCompleteDraft(m)

	m.step = stepWelcome
	welcomeLines := renderedLines(m.View())

	m.step = stepAccount
	accountLines := renderedLines(m.View())

	m.step = stepPreview
	previewLines := renderedLines(m.View())

	if len(welcomeLines) != m.height || len(accountLines) != m.height || len(previewLines) != m.height {
		t.Fatalf("rendered heights = welcome %d, account %d, preview %d; want %d", len(welcomeLines), len(accountLines), len(previewLines), m.height)
	}
	if firstContentLine(welcomeLines) != firstContentLine(accountLines) || firstContentLine(welcomeLines) != firstContentLine(previewLines) {
		t.Fatalf("app shell shifted between tabs:\nwelcome=%d account=%d preview=%d", firstContentLine(welcomeLines), firstContentLine(accountLines), firstContentLine(previewLines))
	}
}

func TestTabAdvancesFromTextareaSteps(t *testing.T) {
	m := newTestModel()
	m.step = stepAddress
	m.address.Focus()

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepBody {
		t.Fatalf("step after tab from address = %v, want %v", m.step, stepBody)
	}
}

func TestCtrlSFromPreviewTransitionsToReview(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	cmd := updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if isQuitCmd(cmd) {
		t.Fatal("ctrl+s should transition to review without quitting")
	}
	if m.step != stepReview {
		t.Fatalf("step after ctrl+s = %v, want %v", m.step, stepReview)
	}
	if view := m.View(); !strings.Contains(view, "Review") || !strings.Contains(view, "Price:") {
		t.Fatalf("review view missing summary: %q", view)
	}
}

func TestCheckoutTabOpensReviewForCompleteDraft(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	updateForTest(t, m, runeKey('c'))
	if m.step != stepReview {
		t.Fatalf("step after checkout shortcut = %v, want %v", m.step, stepReview)
	}
	if view := m.View(); !strings.Contains(view, "Review") || !strings.Contains(view, "Payment: provider checkout") {
		t.Fatalf("checkout tab view missing review details: %q", view)
	}
}

func TestCheckoutTabResumesOpenHostedPayment(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "resume-nonce", nil
		},
	})
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_resume"}).
		WithCheckoutLinkService(checkoutLinks)
	created, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, "checkout-resume", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Resume this checkout.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)),
	)
	m.step = stepWelcome

	cmd := updateForTest(t, m, runeKey('c'))
	if m.step != stepSent {
		t.Fatalf("step after checkout shortcut = %v, want %v", m.step, stepSent)
	}
	if m.paymentStatus.PaymentIntent.ID != created.StoredPaymentIntent.ID {
		t.Fatalf("resumed payment = %s, want %s", m.paymentStatus.PaymentIntent.ID, created.StoredPaymentIntent.ID)
	}
	if cmd == nil {
		t.Fatal("resume should request a payment status refresh")
	}
	if view := m.View(); !strings.Contains(view, "Waiting for payment") || !strings.Contains(view, created.Presentation.ShortCheckoutURL) || strings.Contains(view, "https://checkout.stripe.test/pay/cs_test_resume") {
		t.Fatalf("resumed checkout view missing payment details: %q", view)
	}
}

func TestCtrlSFromReviewCreatesPaymentIntentAndTransitionsToSent(t *testing.T) {
	m := newTestModel()
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	cmd := updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if isQuitCmd(cmd) {
		t.Fatal("ctrl+s should transition to sent without quitting")
	}
	if m.step != stepSent {
		t.Fatalf("step after ctrl+s = %v, want %v", m.step, stepSent)
	}
	if m.checkoutReview.PaymentIntent.ID == "" {
		t.Fatal("payment intent should be created")
	}
	if view := m.View(); !strings.Contains(view, "Waiting for payment (fake).") {
		t.Fatalf("sent view missing payment intent summary: %q", view)
	}
}

func TestPaymentStatusRefreshUpdatesCheckoutPanel(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithCheckoutService(app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_refresh"})),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if m.checkoutReview.StoredPaymentIntent.ID == "" {
		t.Fatal("stored payment intent should be populated")
	}
	paid, err := store.UpdatePaymentIntentStatus(context.Background(), m.checkoutReview.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded)
	if err != nil {
		t.Fatalf("mark payment paid: %v", err)
	}
	letter, err := store.GetLetter(context.Background(), paid.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}

	updateForTest(t, m, paymentStatusLoadedMsg{
		view: app.BuildPaymentStatusView(paid, letter),
	})
	if view := m.View(); !strings.Contains(view, "Payment received.") || strings.Contains(view, "Send is still stubbed") {
		t.Fatalf("paid checkout view did not reflect refreshed status: %q", view)
	}
}

func TestAccountTabShowsPaymentHistoryAndSavedAddresses(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := app.NewContactService(store).SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	}); err != nil {
		t.Fatalf("save contact: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_history"})
	if _, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, "checkout-history", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "History should show this.",
	}); err != nil {
		t.Fatalf("create checkout: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(app.NewContactService(store)),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)

	updateForTest(t, m, runeKey('a'))
	view := m.View()
	if !strings.Contains(view, "Grace Hopper") || !strings.Contains(view, "saved addresses: Grace Hopper") {
		t.Fatalf("account view missing history/contact data: %q", view)
	}
}

func TestCheckoutURLDoesNotOverflowTerminalWidth(t *testing.T) {
	m := newTestModel()
	m.width = 80
	m.height = 24
	m.step = stepSent
	m.checkoutReview.PaymentIntent = app.PaymentIntent{
		ID:          "pi_test_long",
		Provider:    "stripe",
		Amount:      app.Money{Currency: "USD", Cents: 299},
		Status:      app.PaymentIntentRequiresPaymentMethod,
		CheckoutURL: "https://checkout.stripe.com/c/pay/cs_test_this_is_a_very_long_checkout_session_url_that_should_wrap_before_it_breaks_the_terminal_width",
	}

	for i, line := range renderedLines(m.View()) {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("line %d width = %d, want <= %d: %q", i, got, m.width, line)
		}
	}
}

func TestCtrlSFromReviewPersistsPaymentIntentForIdentifiedUser(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithCheckoutService(app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider())),
	)
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if m.step != stepSent {
		t.Fatalf("step after ctrl+s = %v, want %v", m.step, stepSent)
	}
	if m.checkoutReview.StoredPaymentIntent.ID == "" {
		t.Fatal("stored payment intent should be populated")
	}

	got, err := store.GetPaymentIntent(context.Background(), m.checkoutReview.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if got.UserID != user.ID {
		t.Fatalf("payment user = %s, want %s", got.UserID, user.ID)
	}
	if view := m.View(); !strings.Contains(view, "Stored:") {
		t.Fatalf("sent view missing stored payment id: %q", view)
	}
}

func TestPreviewUsesRenderArtifactMetadata(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	view := m.View()
	for _, want := range []string{"Artifact:", "Format: application/pdf", "Pages:", "Words:", "Bytes:", "Hash:", "Price:", "Print preview:"} {
		if !strings.Contains(view, want) {
			t.Fatalf("preview missing %q: %q", want, view)
		}
	}
}

func TestPreviewShowsAddressAndBodyInWideTerminal(t *testing.T) {
	m := newTestModel()
	m.width = 132
	m.height = 36
	m.step = stepPreview
	fillCompleteDraft(m)

	view := m.View()
	for _, want := range []string{"Arlington, VA 22201", "Hello from the terminal."} {
		if !strings.Contains(view, want) {
			t.Fatalf("wide preview missing %q: %q", want, view)
		}
	}
}

func TestPreviewScrollsWithinSingleRenderedPage(t *testing.T) {
	m := newTestModel()
	m.width = 80
	m.height = 24
	m.step = stepPreview
	fillCompleteDraft(m)

	if got := m.draftPreview().Artifact.PageCount; got != 1 {
		t.Fatalf("test draft page count = %d, want 1", got)
	}
	if view := m.View(); strings.Contains(view, "Hello from the terminal.") {
		t.Fatalf("short terminal preview should start clipped before scroll: %q", view)
	}

	for range 8 {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}
	view := m.View()
	if !strings.Contains(view, "Hello from the terminal.") || !strings.Contains(view, "page 1/1") {
		t.Fatalf("preview scroll did not reveal current page content: %q", view)
	}
}

func TestPreviewPageNavigation(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)
	m.body.SetValue(strings.Repeat("line\n", 80))

	if view := m.View(); !strings.Contains(view, "--- page 1/") {
		t.Fatalf("initial preview should show first page: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyRight))
	if view := m.View(); !strings.Contains(view, "--- page 2/") {
		t.Fatalf("right key should advance preview page: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyLeft))
	if view := m.View(); !strings.Contains(view, "--- page 1/") {
		t.Fatalf("left key should go back to first preview page: %q", view)
	}
}

func TestPreviewViewportHeightRespondsToTerminalSize(t *testing.T) {
	m := newTestModel()
	fillCompleteDraft(m)

	m.width = 132
	m.height = 36
	if got := m.previewViewportHeight(); got != 18 {
		t.Fatalf("wide preview viewport height = %d, want 18", got)
	}

	m.width = 80
	m.height = 24
	if got := m.previewViewportHeight(); got != 2 {
		t.Fatalf("stacked preview viewport height = %d, want 2", got)
	}
}

func TestCtrlSFromPreviewRequiresCompleteDraft(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview

	cmd := updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if isQuitCmd(cmd) {
		t.Fatal("ctrl+s with missing fields should not quit")
	}
	if m.step != stepPreview {
		t.Fatalf("step after ctrl+s = %v, want %v", m.step, stepPreview)
	}
	if view := m.View(); !strings.Contains(view, "Missing: from name, recipient name, recipient address, letter body") {
		t.Fatalf("preview missing required field summary: %q", view)
	}
	if view := m.View(); !strings.Contains(view, "complete missing fields") {
		t.Fatalf("preview missing incomplete status: %q", view)
	}
}

func TestAutosavesDraftWhileEditing(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithDraftService(app.NewDraftService(store)),
	)
	m.step = stepFrom
	m.fromName.Focus()

	cmd := updateForTest(t, m, runeKey('q'))
	if isQuitCmd(cmd) {
		t.Fatal("editing should not quit")
	}
	if m.draftID == "" {
		t.Fatal("draft id should be assigned after editing")
	}
	if !strings.Contains(m.autosaveStatus, "autosaved") {
		t.Fatalf("autosave status = %q", m.autosaveStatus)
	}

	draft, err := store.GetDraft(context.Background(), m.draftID)
	if err != nil {
		t.Fatalf("get draft: %v", err)
	}
	if draft.UserID != user.ID {
		t.Fatalf("draft user = %s, want %s", draft.UserID, user.ID)
	}
	if draft.Letter.FromName != "q" {
		t.Fatalf("draft from name = %q, want q", draft.Letter.FromName)
	}
}

func newTestModel() *Model {
	return newModel(lipgloss.DefaultRenderer())
}

func fillCompleteDraft(m *Model) {
	m.fromName.SetValue("Ada Lovelace")
	m.toName.SetValue("Grace Hopper")
	m.address.SetValue("123 Main St\nArlington, VA 22201")
	m.body.SetValue("Hello from the terminal.")
}

func updateForTest(t *testing.T, m *Model, msg tea.Msg) tea.Cmd {
	t.Helper()

	got, cmd := m.Update(msg)
	if got != m {
		t.Fatalf("update returned model %T, want original model pointer", got)
	}
	return cmd
}

func runeKey(r rune) tea.KeyMsg {
	return tea.KeyMsg(tea.Key{Type: tea.KeyRunes, Runes: []rune{r}})
}

func controlKey(key tea.KeyType) tea.KeyMsg {
	return tea.KeyMsg(tea.Key{Type: key})
}

func isQuitCmd(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	_, ok := cmd().(tea.QuitMsg)
	return ok
}

func renderedLines(view string) []string {
	return strings.Split(strings.TrimSuffix(view, "\n"), "\n")
}

func firstContentLine(lines []string) int {
	for i, line := range lines {
		if strings.TrimSpace(line) != "" {
			return i
		}
	}
	return -1
}

type tuiCheckoutProvider struct {
	id string
}

func (p tuiCheckoutProvider) CreatePaymentIntent(_ context.Context, request app.PaymentIntentRequest) (app.PaymentIntent, error) {
	return app.PaymentIntent{
		ID:                        p.id,
		Provider:                  app.PaymentProviderStripe,
		ProviderCheckoutSessionID: p.id,
		CheckoutURL:               "https://checkout.stripe.test/pay/" + p.id,
		Amount:                    request.Amount,
		Status:                    app.PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}
