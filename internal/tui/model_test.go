package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	addressvalidation "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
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

func TestTUIThemeLightRendersReadableSemanticColors(t *testing.T) {
	view := renderThemeProof(t, tuiThemeLight, false)
	for _, want := range []string{
		trueColorFG(17, 24, 39),    // title/value text
		trueColorFG(95, 102, 112),  // muted/help text
		trueColorFG(75, 85, 99),    // labels/inactive nav
		trueColorFG(229, 72, 62),   // stamps.sh accent
		trueColorFG(185, 192, 201), // borders/dividers
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("light theme render missing semantic color %q in %q", want, view)
		}
	}
	for _, forbidden := range []string{
		trueColorFG(255, 255, 255),
		trueColorFG(242, 242, 242),
		trueColorFG(184, 184, 184),
		trueColorFG(166, 166, 166),
		trueColorBG(244, 233, 232),
	} {
		if strings.Contains(view, forbidden) {
			t.Fatalf("light theme render leaked dark/near-white color %q in %q", forbidden, view)
		}
	}
}

func TestTUIThemeDarkRendersSemanticColors(t *testing.T) {
	view := renderThemeProof(t, tuiThemeDark, true)
	for _, want := range []string{
		trueColorFG(242, 242, 242), // normal text
		trueColorFG(255, 255, 255), // value/title text
		trueColorFG(166, 166, 166), // muted/help text
		trueColorFG(229, 72, 62),   // stamps.sh accent
		trueColorFG(107, 107, 107), // borders/dividers
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("dark theme render missing semantic color %q in %q", want, view)
		}
	}
	if strings.Contains(view, trueColorBG(38, 38, 38)) {
		t.Fatalf("dark theme render leaked textarea cursor-line background in %q", view)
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
	if view := m.View(); !strings.Contains(view, "account") || !strings.Contains(view, "letters") || !strings.Contains(view, "address book") || !strings.Contains(view, "profile") {
		t.Fatalf("account view missing dashboard panels: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepPreview {
		t.Fatalf("step after esc from account = %v, want %v", m.step, stepPreview)
	}
}

func TestAccountLocalSessionStatesAreIntentional(t *testing.T) {
	m := newTestModel()

	updateForTest(t, m, runeKey('a'))
	view := m.View()
	for _, want := range []string{"profile", "address book", "letters", "identity", "name: not set", "return address: not set"} {
		if !strings.Contains(view, want) {
			t.Fatalf("local account view missing %q: %q", want, view)
		}
	}
	focusAccountMenuSection(t, m, accountSectionAccess)
	if view := m.View(); !strings.Contains(view, "identity: local session") || !strings.Contains(view, "signed in: no") || strings.Contains(view, "not editable yet") {
		t.Fatalf("local identity view should be useful and launch-ready: %q", view)
	}
	for _, leak := range []string{"draft", "autosave"} {
		if strings.Contains(view, leak) {
			t.Fatalf("local account view should keep draft recovery quiet %q: %q", leak, view)
		}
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

func TestEnterOnSentDoesNotQuit(t *testing.T) {
	m := newTestModel()
	m.step = stepSent

	cmd := updateForTest(t, m, controlKey(tea.KeyEnter))
	if isQuitCmd(cmd) {
		t.Fatal("enter on sent/payment screen should not quit")
	}
	if m.step != stepSent {
		t.Fatalf("step after enter = %v, want sent/payment", m.step)
	}
}

func TestWriteAfterSentStartsFreshDraft(t *testing.T) {
	m := newTestModel()
	fillCompleteDraft(m)
	m.step = stepSent
	m.returnStep = stepPreview
	m.draftID = "draft_old"
	m.checkoutReview.PaymentIntent = app.PaymentIntent{
		ID:     "pi_old",
		Amount: app.Money{Currency: "USD", Cents: 299},
		Status: app.PaymentIntentRequiresAction,
	}
	m.paymentStatus = app.PaymentStatusView{State: app.PaymentStatusWaiting}

	updateForTest(t, m, runeKey('w'))
	if m.step != stepWelcome {
		t.Fatalf("w from sent should return to fresh write welcome, got step %v", m.step)
	}
	for label, value := range map[string]string{
		"from":    m.fromName.Value(),
		"to":      m.toName.Value(),
		"address": m.address.Value(),
		"body":    m.body.Value(),
	} {
		if strings.TrimSpace(value) != "" {
			t.Fatalf("%s should be cleared for a fresh letter, got %q", label, value)
		}
	}
	if m.draftID != "" || m.checkoutReview.PaymentIntent.ID != "" || m.paymentStatus.State != "" {
		t.Fatalf("sent checkout/draft state should be cleared, draft=%q checkout=%q payment=%q", m.draftID, m.checkoutReview.PaymentIntent.ID, m.paymentStatus.State)
	}
}

func TestViewRendersStatusForCurrentStep(t *testing.T) {
	m := newTestModel()

	if view := m.View(); !strings.Contains(view, "enter start • q quit") {
		t.Fatalf("welcome view missing current status: %q", view)
	}

	m.next()
	if view := m.View(); !strings.Contains(view, "tab email") || strings.Contains(view, "ctrl+n") || strings.Contains(view, "ctrl+c quit") {
		t.Fatalf("from view missing current status: %q", view)
	}
}

func TestSenderBackNavigationMovesThroughSenderFields(t *testing.T) {
	m := newTestModel()
	m.step = stepFrom
	m.focusSenderName()
	m.fromName.SetValue("Ada Lovelace")

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepFrom || m.senderField != senderFieldReceipt {
		t.Fatalf("tab from sender name = step %v field %d, want receipt field", m.step, m.senderField)
	}

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepFrom || m.senderField != senderFieldName {
		t.Fatalf("esc from receipt = step %v field %d, want sender name", m.step, m.senderField)
	}

	updateForTest(t, m, controlKey(tea.KeyTab))
	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo || m.recipientField != recipientFieldName {
		t.Fatalf("tab from receipt = step %v recipient field %d, want recipient name", m.step, m.recipientField)
	}

	m.step = stepFrom
	m.focusSenderName()
	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepWelcome {
		t.Fatalf("esc from sender name = step %v, want welcome", m.step)
	}

	m.step = stepFrom
	m.focusSenderName()
	m.fromName.SetValue("Ada Lovelace")
	if status := m.statusText(); strings.Contains(status, "ctrl+n") || strings.Contains(status, "enter/tab") || strings.Contains(status, "shift+tab") {
		t.Fatalf("sender footer should advertise one forward path and esc back: %q", status)
	}
}

func TestBodyUsesTabForReviewAndHidesCtrlN(t *testing.T) {
	m := newTestModel()
	m.step = stepBody
	m.body.Focus()
	fillCompleteDraft(m)

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab from body = %v, want review", m.step)
	}

	m.step = stepBody
	m.body.Focus()
	if status := m.statusText(); !strings.Contains(status, "tab review") || strings.Contains(status, "ctrl+n") || strings.Contains(status, "ctrl+s") {
		t.Fatalf("body footer should use tab review without progress/save duplicates: %q", status)
	}
}

func TestWritePlaceholdersAreClearlyExamples(t *testing.T) {
	m := newTestModel()
	m.step = stepAddress
	m.focusForStep()

	if view := m.View(); !strings.Contains(view, "street 1") || !strings.Contains(view, "123 Main St") || !strings.Contains(view, "street 2 opt") {
		t.Fatalf("recipient address form should show compact structured placeholders: %q", view)
	}
	updateForTest(t, m, runeKey('4'))
	if got := m.address.Value(); got != "4" {
		t.Fatalf("recipient address value = %q, want typed text only", got)
	}
	if view := m.View(); strings.Contains(view, "123 Main St") {
		t.Fatalf("recipient street placeholder should disappear after typing: %q", view)
	}

	m = newTestModel()
	m.step = stepBody
	m.focusForStep()
	if view := m.View(); !strings.Contains(view, "start typing your letter") {
		t.Fatalf("letter placeholder should describe typing: %q", view)
	}
	updateForTest(t, m, runeKey('H'))
	if got := m.body.Value(); got != "H" {
		t.Fatalf("letter value = %q, want typed text only", got)
	}
	if view := m.View(); strings.Contains(view, "start typing your letter") {
		t.Fatalf("letter placeholder should disappear after typing: %q", view)
	}
}

func TestPaymentFooterOmitsEnterClose(t *testing.T) {
	m := newTestModel()
	m.step = stepSent
	m.checkoutReview.PaymentIntent = app.PaymentIntent{
		ID:     "pay_test_footer",
		Amount: app.Money{Currency: "USD", Cents: 299},
		Status: app.PaymentIntentRequiresAction,
	}

	view := m.View()
	if strings.Contains(view, "enter close") {
		t.Fatalf("payment footer should not advertise enter close: %q", view)
	}
	if strings.Contains(view, "q quit") {
		t.Fatalf("payment footer should keep global quit hidden: %q", view)
	}
	if !strings.Contains(view, "esc review") {
		t.Fatalf("review-origin payment should keep review back action: %q", view)
	}
	if !strings.Contains(view, "Esc returns to Review.") || !strings.Contains(view, "You can edit there") || !strings.Contains(view, "changes require a fresh payment") || !strings.Contains(view, "link.") {
		t.Fatalf("payment screen should explain edit/back consequence: %q", view)
	}
}

func TestGlobalQuitIsHiddenFromLocalFooters(t *testing.T) {
	tests := []struct {
		name  string
		setup func(*Model)
	}{
		{
			name: "preview",
			setup: func(m *Model) {
				m.step = stepPreview
				fillCompleteDraft(m)
			},
		},
		{
			name: "review",
			setup: func(m *Model) {
				m.step = stepReview
				fillCompleteDraft(m)
				m.sendReview = m.buildSendReview()
			},
		},
		{
			name: "payment",
			setup: func(m *Model) {
				m.step = stepSent
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			tt.setup(m)

			status := m.statusText()
			if strings.Contains(status, "q quit") {
				t.Fatalf("%s footer should keep global quit hidden: %q", tt.name, status)
			}
			cmd := updateForTest(t, m, runeKey('q'))
			if !isQuitCmd(cmd) {
				t.Fatalf("%s should still support q as hidden global quit", tt.name)
			}
		})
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
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldAddress)

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepAddress || m.recipientField != recipientFieldAddress || !strings.Contains(m.addressStatus, "street 1") {
		t.Fatalf("tab from empty structured address should stay on street 1, step=%v field=%d status=%q", m.step, m.recipientField, m.addressStatus)
	}
}

func TestWriteProgressionUsesTabOnlyForOrdinarySteps(t *testing.T) {
	m := newTestModel()
	m.step = stepTo
	m.recipientField = recipientFieldName
	m.focusRecipientName()

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepTo || m.recipientField != recipientFieldName {
		t.Fatalf("enter from recipient name = step %v field %d, want name field", m.step, m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyCtrlN))
	if m.step != stepTo || m.recipientField != recipientFieldName {
		t.Fatalf("ctrl+n from recipient name = step %v field %d, want name field", m.step, m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo || m.recipientField != recipientFieldName || !strings.Contains(m.addressStatus, "recipient name") {
		t.Fatalf("tab from empty recipient name = step %v field %d status %q, want missing-name state", m.step, m.recipientField, m.addressStatus)
	}
	m.toName.SetValue("Grace Hopper")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo || m.recipientField != recipientFieldAddress {
		t.Fatalf("tab from recipient name = step %v field %d, want address field", m.step, m.recipientField)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepTo || m.recipientField != recipientFieldAddress || strings.Contains(m.address.Value(), "\n") {
		t.Fatalf("enter in structured recipient address should stay on street 1 without newline, step=%v field=%d value=%q", m.step, m.recipientField, m.address.Value())
	}
	updateForTest(t, m, controlKey(tea.KeyCtrlN))
	if m.step != stepTo || m.recipientField != recipientFieldAddress {
		t.Fatalf("ctrl+n from recipient address = step %v field %d, want address field", m.step, m.recipientField)
	}
	m.recipientStreet1.SetValue("123 Main St")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldStreet2 {
		t.Fatalf("tab from street 1 = field %d, want street 2", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldCity {
		t.Fatalf("tab from optional street 2 = field %d, want city", m.recipientField)
	}
	m.recipientCity.SetValue("Arlington")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldState {
		t.Fatalf("tab from city = field %d, want state", m.recipientField)
	}
	m.recipientState.SetValue("VA")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldZip {
		t.Fatalf("tab from state = field %d, want ZIP", m.recipientField)
	}
	m.recipientZip.SetValue("22201")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepBody {
		t.Fatalf("tab from complete structured address = step %v, want letter body", m.step)
	}

	m.body.Focus()
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepBody || !strings.Contains(m.body.Value(), "\n") {
		t.Fatalf("enter in letter body should insert newline and stay on body, step=%v value=%q", m.step, m.body.Value())
	}
	updateForTest(t, m, controlKey(tea.KeyCtrlN))
	if m.step != stepBody {
		t.Fatalf("ctrl+n from letter body = step %v, want body", m.step)
	}
	m.body.SetValue("Hello from the terminal.")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab from letter body = step %v, want review", m.step)
	}

	updateForTest(t, m, controlKey(tea.KeyCtrlN))
	if m.step != stepReview {
		t.Fatalf("ctrl+n from review = step %v, want review", m.step)
	}
}

func TestSenderStructuredFieldsUseArrowNavigation(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)
	m.next()

	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.step != stepFrom || m.senderField != senderFieldName {
		t.Fatalf("up from sender name = step %v field %d, want sender name", m.step, m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.step != stepFrom || m.senderField != senderFieldName || !strings.Contains(m.returnAddressStatus, "sender name") {
		t.Fatalf("down from empty sender name = step %v field %d status %q, want missing-name state", m.step, m.senderField, m.returnAddressStatus)
	}
	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnAddress {
		t.Fatalf("down from sender name = field %d, want street 1", m.senderField)
	}
	if status := m.statusText(); !strings.Contains(status, "up/down fields") || strings.Contains(status, "ctrl+n") {
		t.Fatalf("sender structured footer should expose arrows without ctrl+n: %q", status)
	}

	m.returnStreet1.SetValue("1 Return Way")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnStreet2 {
		t.Fatalf("down from sender street 1 = field %d, want street 2", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.senderField != senderFieldReturnAddress {
		t.Fatalf("up from sender street 2 = field %d, want street 1", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnCity {
		t.Fatalf("down from optional sender street 2 = field %d, want city", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnCity || !strings.Contains(m.returnAddressStatus, "city") {
		t.Fatalf("down from empty sender city = field %d status %q, want missing-city state", m.senderField, m.returnAddressStatus)
	}
	m.returnCity.SetValue("New York")
	updateForTest(t, m, controlKey(tea.KeyDown))
	m.returnState.SetValue("NY")
	updateForTest(t, m, controlKey(tea.KeyDown))
	m.returnZip.SetValue("10001")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReceipt {
		t.Fatalf("down from sender ZIP = field %d, want email", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.senderField != senderFieldReturnZip {
		t.Fatalf("up from email = field %d, want ZIP", m.senderField)
	}
}

func TestControlRunesDispatchAsNavigationNotText(t *testing.T) {
	m := newModel(lipgloss.DefaultRenderer())

	m.step = stepTo
	m.focusRecipientName()
	m.toName.SetValue("Grace Hopper")
	updateForTest(t, m, tea.KeyMsg(tea.Key{Type: tea.KeyRunes, Runes: []rune{'\t'}}))
	if m.step != stepTo || m.recipientField != recipientFieldAddress {
		t.Fatalf("literal tab rune from recipient name = step %v field %d, want recipient street 1", m.step, m.recipientField)
	}

	m.step = stepBody
	m.body.Focus()
	fillCompleteDraft(m)
	updateForTest(t, m, tea.KeyMsg(tea.Key{Type: tea.KeyRunes, Runes: []rune{'\t'}}))
	if m.step != stepReview {
		t.Fatalf("literal tab rune from body = step %v, want review", m.step)
	}
}

func TestAccountSenderProfileFieldsUseArrowNavigation(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)
	openAccountMenuSection(t, m, accountSectionSettings)
	if m.step != stepAccount || m.accountFocus != accountFocusReturnAddress || m.returnField != returnAddressFieldName {
		t.Fatalf("account sender profile focus = step %v focus %v field %d, want name field", m.step, m.accountFocus, m.returnField)
	}

	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.returnField != returnAddressFieldName || !strings.Contains(m.returnAddressStatus, "sender name") {
		t.Fatalf("down from empty account sender name = field %d status %q, want missing-name state", m.returnField, m.returnAddressStatus)
	}
	m.returnName.SetValue("QA Sender")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.returnField != returnAddressFieldAddress {
		t.Fatalf("down from account sender name = field %d, want street 1", m.returnField)
	}
	if status := m.statusText(); !strings.Contains(status, "up/down fields") {
		t.Fatalf("account sender profile footer should expose arrow field movement: %q", status)
	}

	updateForTest(t, m, runeKey('q'))
	if got := m.returnStreet1.Value(); got != "q" {
		t.Fatalf("printable q in account sender street 1 = %q, want typed text", got)
	}
	m.returnStreet1.SetValue("1 Return Way")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.returnField != returnAddressFieldStreet2 {
		t.Fatalf("down from account sender street 1 = field %d, want street 2", m.returnField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.returnField != returnAddressFieldAddress {
		t.Fatalf("up from account sender street 2 = field %d, want street 1", m.returnField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.returnField != returnAddressFieldName {
		t.Fatalf("up from account sender street 1 = field %d, want name", m.returnField)
	}
}

func TestRecipientStructuredFieldsUseArrowNavigation(t *testing.T) {
	m := newTestModel()
	m.step = stepTo
	m.focusRecipientName()

	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.step != stepTo || m.recipientField != recipientFieldName {
		t.Fatalf("up from recipient name = step %v field %d, want recipient name", m.step, m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.step != stepTo || m.recipientField != recipientFieldName || !strings.Contains(m.addressStatus, "recipient name") {
		t.Fatalf("down from empty recipient name = step %v field %d status %q, want missing-name state", m.step, m.recipientField, m.addressStatus)
	}
	m.toName.SetValue("Grace Hopper")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("down from recipient name = field %d, want street 1", m.recipientField)
	}
	if status := m.statusText(); !strings.Contains(status, "up/down fields") || strings.Contains(status, "ctrl+n") || strings.Contains(status, "shift+tab") {
		t.Fatalf("recipient structured footer should expose arrows without duplicate progress keys: %q", status)
	}

	updateForTest(t, m, runeKey('l'))
	if got := m.recipientStreet1.Value(); got != "l" {
		t.Fatalf("printable l in recipient street 1 = %q, want typed text", got)
	}
	m.recipientStreet1.SetValue("123 Main St")
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldStreet2 {
		t.Fatalf("down from recipient street 1 = field %d, want street 2", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("up from recipient street 2 = field %d, want street 1", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldCity {
		t.Fatalf("down from optional recipient street 2 = field %d, want city", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldCity || !strings.Contains(m.addressStatus, "city") {
		t.Fatalf("down from empty recipient city = field %d status %q, want missing-city state", m.recipientField, m.addressStatus)
	}
}

func TestArrowsKeepExistingEditorAndListBehavior(t *testing.T) {
	m := newTestModel()
	m.step = stepBody
	m.body.Focus()
	m.body.SetValue("line one\nline two")

	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.step != stepBody || strings.Contains(m.statusText(), "up/down fields") {
		t.Fatalf("down in letter body should stay in body editor, step=%v status=%q", m.step, m.statusText())
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.step != stepBody {
		t.Fatalf("up in letter body should stay in body editor, got step %v", m.step)
	}

	m.accountContacts = []domain.Contact{
		{ID: "c1", Name: "One", Address: domain.NewAddress("1 Main St\nArlington, VA 22201")},
		{ID: "c2", Name: "Two", Address: domain.NewAddress("2 Main St\nArlington, VA 22201")},
	}
	m.step = stepTo
	m.recipientField = recipientFieldSaved
	m.selectedContact = 0
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.selectedContact != 1 || m.recipientField != recipientFieldSaved {
		t.Fatalf("down in saved-recipient picker should move selection, selected=%d field=%d", m.selectedContact, m.recipientField)
	}
}

func TestTabFromLetterTransitionsToCompactReview(t *testing.T) {
	m := newTestModel()
	m.step = stepBody
	m.body.Focus()
	fillCompleteDraft(m)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if isQuitCmd(cmd) {
		t.Fatal("tab should transition to review without quitting")
	}
	if m.step != stepReview {
		t.Fatalf("step after tab = %v, want %v", m.step, stepReview)
	}
	if view := m.View(); !strings.Contains(view, "write / review") || !strings.Contains(view, "order review") || !strings.Contains(view, "Confirm these mail details before payment.") || !strings.Contains(view, "Sender:") || !strings.Contains(view, "Return:") || !strings.Contains(view, "Recipient:") || !strings.Contains(view, "Mailing:") || !strings.Contains(view, "Address check:") || !strings.Contains(view, "Pages:") || !strings.Contains(view, "Price:") || !strings.Contains(view, "Reference: mail_") || !strings.Contains(view, "Next: enter payment") || strings.Contains(view, "Print preview:") || strings.Contains(view, "Exact PDF preview") || strings.Contains(view, "write / payment") {
		t.Fatalf("review view missing summary: %q", view)
	}
}

func TestRecipientTabChecksAndContinuesSafeAddress(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo {
		t.Fatalf("recipient should wait for address result, got step %v", m.step)
	}
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("tab from recipient address provider calls = %d, want 1", provider.calls)
	}
	if m.step != stepBody {
		t.Fatalf("safe checked address should continue to letter, got %v", m.step)
	}
	if !m.recipientAddressValidationReady() {
		t.Fatal("safe checked address should be ready for mail")
	}

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab from letter body = %v, want review", m.step)
	}
	if view := m.View(); !strings.Contains(view, "Address check: Address standardized") || !strings.Contains(view, "for mailing") || !strings.Contains(view, "enter payment") || strings.Contains(view, "Suggested address") || strings.Contains(view, "enter use suggested") || strings.Contains(view, "v check address") || strings.Contains(view, "y use address") || strings.Contains(view, "Print preview:") {
		t.Fatalf("review should confirm resolved standardized address without validation work: %q", view)
	}
}

func TestRecipientTabPassesStructuredAddressToValidation(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	request := provider.lastRequest
	if !request.StructuredAddress.ValidUS() {
		t.Fatalf("validation request should include structured address: %#v", request.StructuredAddress)
	}
	if request.StructuredAddress.Street1 != "123 Main St" ||
		request.StructuredAddress.City != "Arlington" ||
		request.StructuredAddress.State != "VA" ||
		request.StructuredAddress.PostalCode != "22201" {
		t.Fatalf("structured validation address = %#v", request.StructuredAddress)
	}
	if got := request.Address.String(); got != "123 Main St\nArlington, VA 22201" {
		t.Fatalf("mailing address = %q", got)
	}
}

func TestRecipientTabShowsMaterialCorrectionInPlace(t *testing.T) {
	m := newAddressValidationTestModel(t)
	fillCompleteDraft(m)
	m.setRecipientAddressString("123 Needs-Correction St\nArlington, VA 22201")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if m.step != stepTo || m.recipientField != recipientFieldZip {
		t.Fatalf("material correction should stay on recipient address, step=%v field=%d", m.step, m.recipientField)
	}
	view := m.View()
	if !strings.Contains(view, "Address needs a choice.") || !strings.Contains(view, "Suggested address: 123 NEEDS-") || !strings.Contains(view, "CORRECTION ST / ARLINGTON, VA 22201") || !strings.Contains(view, "enter use suggested") || strings.Contains(view, "e edit") || strings.Contains(view, "y use address") || strings.Contains(view, "v check address") {
		t.Fatalf("corrected address view missing in-place decision: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.recipientField != recipientFieldState {
		t.Fatalf("up during material decision = field %d, want state", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldZip || !m.recipientAddressDecisionActive() {
		t.Fatalf("down during material decision = field %d active=%v, want ZIP with decision", m.recipientField, m.recipientAddressDecisionActive())
	}
	updateForTest(t, m, runeKey('e'))
	if !strings.Contains(m.recipientZip.Value(), "e") {
		t.Fatalf("typing e during material decision should edit focused field, ZIP=%q", m.recipientZip.Value())
	}
	if m.recipientAddressDecisionActive() || m.recipientValidationKey != "" {
		t.Fatalf("typing during material decision should clear pending decision, key=%q review=%#v", m.recipientValidationKey, m.recipientValidation)
	}
}

func TestRecipientRepeatedTabWhileCheckingDoesNotStartDuplicateCheck(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if cmd == nil {
		t.Fatal("first tab should start address check")
	}
	second := updateForTest(t, m, controlKey(tea.KeyTab))
	if second != nil {
		t.Fatal("second tab while checking should not start another command")
	}
	if provider.calls != 0 {
		t.Fatalf("provider should not be called before command runs, got %d", provider.calls)
	}
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("provider calls after single command = %d, want 1", provider.calls)
	}
}

func TestRecipientUnavailableSnapshotDoesNotRetryProviderOnTab(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.setRecipientAddressString("123 Provider-Error St\nArlington, VA 22201")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	if provider.calls != 1 {
		t.Fatalf("initial provider-unavailable check calls = %d, want 1", provider.calls)
	}
	if m.step != stepTo || !m.recipientAddressCanRetry() {
		t.Fatalf("provider-unavailable address should stay retryable on recipient, step=%v review=%#v", m.step, m.recipientValidation)
	}

	second := updateForTest(t, m, controlKey(tea.KeyTab))
	if second != nil {
		t.Fatal("tab should not retry a provider-unavailable address while retry/edit actions are visible")
	}
	if provider.calls != 1 {
		t.Fatalf("tab after provider-unavailable snapshot calls = %d, want still 1", provider.calls)
	}
}

func TestUsingSuggestedRecipientAddressCanonicalizesAndContinues(t *testing.T) {
	m := newAddressValidationTestModel(t)
	fillCompleteDraft(m)
	m.setRecipientAddressString("123 Needs-Correction St\nArlington, VA 22201")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyEnter))))

	if got := m.address.Value(); got != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("address after approval = %q, want canonical normalized address", got)
	}
	if !m.recipientAddressValidationReady() {
		t.Fatal("canonicalized address should remain ready for mail")
	}
	if m.step != stepBody {
		t.Fatalf("using suggested address should continue to body, got %v", m.step)
	}

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab after canonicalized address = %v, want review", m.step)
	}
	if view := m.View(); !strings.Contains(view, "Mailing: 123 NEEDS-CORRECTION ST") || !strings.Contains(view, "Address check: Address updated") || !strings.Contains(view, "this letter") || !strings.Contains(view, "enter payment") || strings.Contains(view, "Suggested address") || strings.Contains(view, "enter use suggested") || strings.Contains(view, "Print preview:") {
		t.Fatalf("review should use canonical address without unresolved suggestion: %q", view)
	}
	if m.sendReview.Preview.DisplayAddressBlock() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("review address = %q, want canonical normalized address", m.sendReview.Preview.DisplayAddressBlock())
	}
}

func TestBodyTabResolvesAddressBeforeReview(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.step = stepBody
	m.body.Focus()

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo || m.recipientField != recipientFieldZip {
		t.Fatalf("body tab with unresolved address should return to recipient ZIP, step=%v field=%d", m.step, m.recipientField)
	}
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("body guard recipient continue provider calls = %d, want 1", provider.calls)
	}
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("resolved body guard should return to body with ready validation, step=%v review=%#v", m.step, m.recipientValidation)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab after resolved body guard = step %v, want review", m.step)
	}
	_ = m.View()
	if provider.calls != 1 {
		t.Fatalf("review render provider calls = %d, want still 1", provider.calls)
	}
}

func TestSavedRecipientMaterialApprovalUpdatesActiveSavedRecord(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	addressValidation := app.NewAddressValidationService(store, provider)
	contact, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Needs-Correction St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
	)
	m.refreshContacts()
	if provider.calls != 0 {
		t.Fatalf("loading contacts should passively review saved recipients without provider calls, got %d", provider.calls)
	}
	if status := m.contactAddressCheckLabel(contact); status != "not checked yet" {
		t.Fatalf("initial contact check status = %q, want not checked yet", status)
	}

	m.step = stepTo
	m.recipientField = recipientFieldName
	m.focusRecipientName()
	updateForTest(t, m, controlKey(tea.KeyRight))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if provider.calls != 0 {
		t.Fatalf("using a saved recipient should not call provider, got %d", provider.calls)
	}
	m.fromName.SetValue("Ada Lovelace")
	m.body.SetValue("Please reuse this checked recipient.")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	if provider.calls != 1 {
		t.Fatalf("recipient continue provider calls = %d, want 1", provider.calls)
	}
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyEnter))))
	if provider.calls != 1 {
		t.Fatalf("using checked address should not call provider again, got %d", provider.calls)
	}
	if !m.recipientAddressValidationReady() {
		t.Fatal("approved saved-recipient address should be ready")
	}
	m.refreshContacts()
	updated, err := store.GetContact(context.Background(), contact.ID)
	if err != nil {
		t.Fatalf("get updated contact: %v", err)
	}
	if updated.Address.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("saved recipient address = %q, want selected material-correction address", updated.Address.String())
	}
	if updated.AddressValidationID == "" || !updated.HasReusableRecipientAddressValidation() {
		t.Fatalf("saved recipient validation metadata = %#v, want reusable checked state", updated)
	}
	if status := m.contactAddressCheckLabel(updated); status != "checked" {
		t.Fatalf("saved recipient check status = %q, want checked", status)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if view := m.View(); !strings.Contains(view, "Address check: Address updated") || !strings.Contains(view, "this letter") || strings.Contains(view, "Suggested address") || strings.Contains(view, "enter use suggested") {
		t.Fatalf("preview should show current-letter address update only: %q", view)
	}

	next := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
	)
	next.refreshContacts()
	if provider.calls != 1 {
		t.Fatalf("fresh contact load should reuse approved validation without provider calls, got %d", provider.calls)
	}
	next.step = stepTo
	next.recipientField = recipientFieldName
	next.focusRecipientName()
	updateForTest(t, next, controlKey(tea.KeyRight))
	updateForTest(t, next, controlKey(tea.KeyEnter))
	if provider.calls != 1 {
		t.Fatalf("using an unchanged saved recipient should not call provider before continue, got %d", provider.calls)
	}
	if !next.recipientAddressValidationReady() {
		t.Fatalf("saved recipient should reuse accepted approval: %#v", next.recipientValidation)
	}
	if view := next.View(); !strings.Contains(view, "checked") {
		t.Fatalf("saved-recipient picker should show checked state after accepted approval: %q", view)
	}
}

func TestAddressCheckPreservesRecipientNameCasing(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: uppercaseNameTUIAddressProvider{}}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.toName.SetValue("Ada McTest")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))

	if got := m.toName.Value(); got != "Ada McTest" {
		t.Fatalf("recipient name after address check = %q, want user-entered casing", got)
	}
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("address check should still auto-continue, step=%v ready=%v", m.step, m.recipientAddressValidationReady())
	}
}

func TestSavedRecipientCreatedThenSafeStandardizedShowsChecked(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	addressValidation := app.NewAddressValidationService(store, provider)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
	)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.toName.SetValue("Grace Hopper")
	m.setRecipientAddressString("123 Deliverable St\nArlington, VA 22201")
	m.focusRecipientAddressField(recipientFieldZip)

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	saved, err := contacts.ListContacts(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(saved) != 1 || m.activeContact != saved[0].ID {
		t.Fatalf("saved recipient active source = %q contacts=%#v", m.activeContact, saved)
	}

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	if provider.calls != 1 {
		t.Fatalf("safe standardization provider calls = %d, want 1", provider.calls)
	}
	updated, err := store.GetContact(context.Background(), saved[0].ID)
	if err != nil {
		t.Fatalf("get updated contact: %v", err)
	}
	if !updated.HasReusableRecipientAddressValidation() || m.contactAddressCheckLabel(updated) != "checked" {
		t.Fatalf("saved recipient after address check = %#v, want checked reusable state", updated)
	}
	m.openAccount()
	openAccountMenuSection(t, m, accountSectionRecipients)
	if view := m.View(); !strings.Contains(view, "address check: checked") || strings.Contains(view, "needs check") {
		t.Fatalf("address book should show checked saved recipient: %q", view)
	}
}

func TestManualEditAfterSavedRecipientApplyPreventsSavedMutation(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	addressValidation := app.NewAddressValidationService(store, provider)
	contact, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Deliverable St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
	)
	m.refreshContacts()
	m.step = stepTo
	m.recipientField = recipientFieldName
	m.focusRecipientName()
	updateForTest(t, m, controlKey(tea.KeyRight))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.activeContact != contact.ID {
		t.Fatalf("active contact after apply = %q, want %q", m.activeContact, contact.ID)
	}

	m.focusRecipientAddressField(recipientFieldAddress)
	updateForTest(t, m, runeKey('x'))
	if m.activeContact != "" {
		t.Fatalf("manual recipient edit should clear saved-recipient source, got %q", m.activeContact)
	}
	m.focusRecipientAddressField(recipientFieldZip)
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	unchanged, err := store.GetContact(context.Background(), contact.ID)
	if err != nil {
		t.Fatalf("get contact: %v", err)
	}
	if unchanged.HasReusableRecipientAddressValidation() {
		t.Fatalf("manual edit should prevent saved-recipient mutation: %#v", unchanged)
	}
}

func TestCustomerCopyHidesReceiptEmailAndRawAddressCheckLabels(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Needs Copy",
		Address: "123 Main St\nArlington, VA 22201",
	}); err != nil {
		t.Fatalf("save contact: %v", err)
	}
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	m.step = stepFrom
	senderView := m.View()
	m.openAccount()
	openAccountMenuSection(t, m, accountSectionRecipients)
	addressBookView := m.View()
	openAccountMenuSection(t, m, accountSectionSettings)
	settingsView := m.View()

	for name, view := range map[string]string{
		"sender":       senderView,
		"address book": addressBookView,
		"settings":     settingsView,
	} {
		for _, forbidden := range []string{"receipt email", "needs check", "Address check: ready", "address check: ready"} {
			if strings.Contains(view, forbidden) {
				t.Fatalf("%s view should not contain %q: %q", name, forbidden, view)
			}
		}
	}
	if !strings.Contains(addressBookView, "address check: not checked yet") {
		t.Fatalf("address book should use customer not-checked copy: %q", addressBookView)
	}
}

func TestAccountReturnAddressValidationCanonicalizesAccount(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)

	openAccountMenuSection(t, m, accountSectionSettings)
	if provider.calls != 0 {
		t.Fatalf("opening account settings provider calls = %d, want 0", provider.calls)
	}
	if m.accountFocus != accountFocusReturnAddress {
		t.Fatalf("account focus = %v, want return address editor", m.accountFocus)
	}
	m.returnName.SetValue("Ada Lovelace")
	m.setReturnAddressString("1 Needs-Correction Way\nNew York, NY 10001")
	if view := m.View(); !strings.Contains(view, "ctrl+s save profile") || !strings.Contains(view, "ctrl+v check address") {
		t.Fatalf("return address editor missing save/check actions: %q", view)
	}

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlS))))
	if provider.calls != 0 {
		t.Fatalf("saving return address provider calls = %d, want 0", provider.calls)
	}
	saved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get saved return address: %v", err)
	}
	if saved.AddressValidationID != "" {
		t.Fatalf("plain save should not attach validation id, got %s", saved.AddressValidationID)
	}

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlV))))
	if provider.calls != 1 {
		t.Fatalf("explicit return validation provider calls = %d, want 1", provider.calls)
	}
	if view := m.View(); !strings.Contains(view, "review suggested return address") || !strings.Contains(view, "Suggested address: 1 NEEDS-CORRECTION WAY /") || !strings.Contains(view, "ctrl+y use address") {
		t.Fatalf("checked return address view missing use-address affordance: %q", view)
	}

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlY))))
	if provider.calls != 1 {
		t.Fatalf("return approval provider calls = %d, want still 1", provider.calls)
	}
	if got := m.returnAddr.Value(); got != "1 NEEDS-CORRECTION WAY\nNEW YORK, NY 10001" {
		t.Fatalf("return address after approval = %q, want canonical normalized address", got)
	}
	if !m.returnAddressView.Ready {
		t.Fatal("approved return address should be ready")
	}
	approved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get approved return address: %v", err)
	}
	if approved.Address.String() != "1 NEEDS-CORRECTION WAY\nNEW YORK, NY 10001" || approved.AddressValidationID == "" {
		t.Fatalf("stored approved return address = %#v", approved)
	}
}

func TestAccountReturnAddressPassiveReviewDoesNotCallProvider(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	if _, err := app.NewReturnAddressService(store, addressValidation).SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Return Way\nNew York, NY 10001",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)

	updateForTest(t, m, runeKey('a'))
	if provider.calls != 0 {
		t.Fatalf("account refresh provider calls = %d, want 0", provider.calls)
	}
	openAccountMenuSection(t, m, accountSectionSettings)
	if provider.calls != 0 {
		t.Fatalf("opening return settings provider calls = %d, want 0", provider.calls)
	}
	updateForTest(t, m, runeKey('v'))
	if provider.calls != 0 {
		t.Fatalf("typing v in return editor provider calls = %d, want 0", provider.calls)
	}
	if got := m.returnName.Value(); !strings.HasSuffix(got, "v") {
		t.Fatalf("typing v should edit the focused return name, got %q", got)
	}
}

func TestWriteWelcomeShowsSenderProfileInsteadOfAccountStatus(t *testing.T) {
	m := newTestModel()

	view := m.View()
	for _, want := range []string{"Real mail, sent like code.", "sender", "return address", "contact email", "draft: no draft yet", "starts at $2.99"} {
		if !strings.Contains(view, want) {
			t.Fatalf("welcome should show launch copy %q: %q", want, view)
		}
	}
	for _, leak := range []string{"letter: empty", "pages: 1", "total: $2.99", "autosave"} {
		if strings.Contains(view, leak) {
			t.Fatalf("welcome should avoid diagnostic order summary %q: %q", leak, view)
		}
	}
	for _, leak := range []string{"saved recipients", "recent mail", "identity:"} {
		if strings.Contains(view, leak) {
			t.Fatalf("welcome should not show account status %q: %q", leak, view)
		}
	}
	if !strings.Contains(view, "write") || strings.Contains(view, "write / sender / recipient") {
		t.Fatalf("welcome breadcrumb should not render future write steps: %q", view)
	}
}

func TestLaunchHydratesSenderProfileOnWelcome(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	returnAddresses := app.NewReturnAddressService(store, addressValidation)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:         "QA Sender",
		Address:      "deliverable\nTest, CA 11111",
		Country:      "US",
		ReceiptEmail: "qa-launch@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	checked, err := returnAddresses.ValidateReturnAddressForReview(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("check return address: %v", err)
	}
	if _, err := returnAddresses.ApproveReturnAddressValidationForReview(context.Background(), user.ID, checked.Validation.ValidationID); err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	provider.calls = 0

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(returnAddresses),
	)
	m.showSplash = true

	updateForTest(t, m, launchReadyMsg{})
	if provider.calls != 0 {
		t.Fatalf("launch hydration should not call provider, calls=%d", provider.calls)
	}
	view := m.View()
	for _, want := range []string{"name:", "QA Sender", "return address:", "Address checked", "contact email:", "qa-", "launch@example.test"} {
		if !strings.Contains(view, want) {
			t.Fatalf("welcome did not hydrate sender profile %q: %q", want, view)
		}
	}
}

func TestWriteSenderPromotesMissingReturnAddressProfile(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	nonce := 0
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("launch-path-nonce-%d", nonce), nil
		},
	})
	checkoutProvider := tuiCheckoutProvider{id: "cs_test_launch_path"}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithCheckoutLinkService(checkoutLinks).
		WithAddressValidationService(addressValidation).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), checkoutProvider, checkoutLinks, app.PaymentProviderStripe).WithAddressValidationService(addressValidation))
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
		WithCheckoutService(checkout),
	)

	m.next()
	if m.step != stepFrom || m.senderField != senderFieldName {
		t.Fatalf("start write = step %v sender field %d", m.step, m.senderField)
	}
	view := m.View()
	if !strings.Contains(view, "write / sender") || strings.Contains(view, "write / sender / recipient") {
		t.Fatalf("sender breadcrumb should show only current step: %q", view)
	}
	if !strings.Contains(view, "tab return address") || !strings.Contains(view, "return address not") || !strings.Contains(view, "Sender profile: saved sender; US return address.") || !strings.Contains(view, "street 1") || !strings.Contains(view, "street 2 opt") || !strings.Contains(view, "email") {
		t.Fatalf("missing return address should be promoted in sender: %q", view)
	}

	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReturnAddress {
		t.Fatalf("tab from sender name should focus return address, got %d", m.senderField)
	}
	m.setReturnAddressString("1 Return Way\nNew York, NY 10001")
	m.focusSenderReceipt()
	m.receiptEmail.SetValue("ada@example.test")

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlS))))
	if provider.calls != 0 {
		t.Fatalf("saving sender profile should not call provider, calls=%d", provider.calls)
	}
	saved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get return address: %v", err)
	}
	if saved.Name != "Ada Lovelace" || saved.ReceiptEmail != "ada@example.test" || saved.Address.String() != "1 Return Way\nNew York, NY 10001" {
		t.Fatalf("saved sender profile = %#v", saved)
	}
	if !saved.StructuredAddress.ValidUS() || saved.StructuredAddress.Street1 != "1 Return Way" || saved.StructuredAddress.City != "New York" || saved.StructuredAddress.State != "NY" || saved.StructuredAddress.PostalCode != "10001" {
		t.Fatalf("saved sender profile should preserve structured address, got %#v", saved.StructuredAddress)
	}

	if status := m.statusText(); !strings.Contains(status, "ctrl+s save profile") {
		t.Fatalf("receipt field should still expose save profile action: %q", status)
	}
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	if provider.calls != 1 {
		t.Fatalf("continuing sender profile should call provider once, calls=%d", provider.calls)
	}
	if !provider.lastRequest.StructuredAddress.ValidUS() || provider.lastRequest.StructuredAddress.Street1 != "1 Return Way" {
		t.Fatalf("sender validation should use structured return address, got %#v", provider.lastRequest.StructuredAddress)
	}
	if !m.returnAddressView.Ready {
		t.Fatal("approved sender profile should be ready")
	}
	if m.step != stepTo {
		t.Fatalf("ready sender profile should continue to recipient, got %v", m.step)
	}
	approved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get approved return address: %v", err)
	}
	if approved.ReceiptEmail != "ada@example.test" {
		t.Fatalf("approval should preserve receipt email, got %q", approved.ReceiptEmail)
	}
}

func TestLaunchPathTabsThroughStructuredAddressesWithDeliverableFixtures(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	nonce := 0
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("launch-path-nonce-%d", nonce), nil
		},
	})
	checkoutProvider := tuiCheckoutProvider{id: "cs_test_launch_path"}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithCheckoutLinkService(checkoutLinks).
		WithAddressValidationService(addressValidation).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), checkoutProvider, checkoutLinks, app.PaymentProviderStripe).WithAddressValidationService(addressValidation))
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
		WithCheckoutService(checkout),
	)
	updateForTest(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})

	m.next()
	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReturnAddress {
		t.Fatalf("sender name tab should focus street 1, got %d", m.senderField)
	}
	m.returnStreet1.SetValue("1 Return Way")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReturnStreet2 {
		t.Fatalf("sender street 1 tab should focus optional street 2, got %d", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReturnCity {
		t.Fatalf("sender street 2 tab should focus city, got %d", m.senderField)
	}
	m.returnCity.SetValue("New York")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.returnState.SetValue("NY")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.returnZip.SetValue("10001")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReceipt {
		t.Fatalf("sender ZIP tab should focus email, got %d", m.senderField)
	}
	m.receiptEmail.SetValue("first-send@example.test")
	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("sender return-address fixture calls = %d, want 1", provider.calls)
	}
	if m.step != stepTo || !m.returnAddressView.Ready {
		t.Fatalf("deliverable sender fixture should continue to recipient, step=%v ready=%v", m.step, m.returnAddressView.Ready)
	}
	saved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get saved return address: %v", err)
	}
	if saved.ReceiptEmail != "first-send@example.test" {
		t.Fatalf("visible sender receipt was not saved, got %q", saved.ReceiptEmail)
	}

	m.toName.SetValue("Grace Hopper")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("recipient name tab should focus street 1, got %d", m.recipientField)
	}
	m.recipientStreet1.SetValue("123 Deliverable St")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldStreet2 {
		t.Fatalf("recipient street 1 tab should focus optional street 2, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.recipientCity.SetValue("Arlington")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.recipientState.SetValue("VA")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.recipientZip.SetValue("22201")
	cmd = updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 2 {
		t.Fatalf("recipient fixture calls = %d, want 2", provider.calls)
	}
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("deliverable recipient fixture should continue to body, step=%v ready=%v", m.step, m.recipientAddressValidationReady())
	}
	if view := m.View(); strings.Contains(view, "use suggested") || strings.Contains(view, "check address") {
		t.Fatalf("deliverable launch path should not expose extra address actions: %q", view)
	}

	m.body.SetValue("QA launch checkout proof.")
	cmd = updateForTest(t, m, controlKey(tea.KeyTab))
	if cmd != nil {
		updateForTest(t, m, runCmdForTest(t, cmd))
	}
	if m.step != stepReview {
		t.Fatalf("letter body tab should advance to review, got step %v", m.step)
	}
	if view := m.View(); strings.Contains(view, "Suggested address") || strings.Contains(view, "use suggested") || strings.Contains(view, "Print preview:") {
		t.Fatalf("review should show only resolved address state: %q", view)
	}
	cmd = updateForTest(t, m, controlKey(tea.KeyEnter))
	if cmd != nil {
		updateForTest(t, m, runCmdForTest(t, cmd))
	}
	if m.step != stepSent {
		t.Fatalf("checkout should reach payment, step=%v status=%q", m.step, m.checkoutStatus)
	}
	view := m.View()
	if !strings.Contains(view, "Payment link:") ||
		!strings.Contains(view, "https://stamps.sh/pay/") ||
		strings.Contains(view, "Exact PDF preview") ||
		strings.Contains(view, "/preview") ||
		strings.Contains(view, "top gap") ||
		strings.Contains(view, "mailing window") {
		t.Fatalf("payment screen should show first-party payment only: %q", view)
	}
}

func TestSenderTabShowsMaterialReturnAddressDecisionInPlace(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)

	m.next()
	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.setReturnAddressString("1 Needs-Correction Way\nNew York, NY 10001")
	m.focusSenderReceipt()
	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))

	if provider.calls != 1 {
		t.Fatalf("sender continue provider calls = %d, want 1", provider.calls)
	}
	if m.step != stepFrom || m.senderField != senderFieldReturnAddress {
		t.Fatalf("material return-address correction should stay on sender return address, step=%v field=%d", m.step, m.senderField)
	}
	view := m.View()
	if !strings.Contains(view, "Return address needs a choice.") || !strings.Contains(view, "Suggested address: 1 NEEDS-CORRECTION WAY /") || !strings.Contains(view, "enter use suggested") || strings.Contains(view, "ctrl+y use address") || strings.Contains(view, "ctrl+v check address") {
		t.Fatalf("sender correction should use in-place decision copy: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnStreet2 {
		t.Fatalf("down during return-address decision = field %d, want street 2", m.senderField)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.senderField != senderFieldReturnAddress || !m.returnAddressDecisionActive() {
		t.Fatalf("up during return-address decision = field %d active=%v, want street 1 with decision", m.senderField, m.returnAddressDecisionActive())
	}

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyEnter))))
	if m.step != stepTo || !m.returnAddressView.Ready {
		t.Fatalf("using suggested return address should continue to recipient with ready profile, step=%v ready=%v", m.step, m.returnAddressView.Ready)
	}
}

func TestSenderProviderUnavailableKeepsReturnAddressEditable(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)

	m.next()
	m.fromName.SetValue("Ada Lovelace")
	updateForTest(t, m, controlKey(tea.KeyTab))
	m.setReturnAddressString("1 Provider-Error Way\nNew York, NY 10001")
	m.focusSenderReceipt()
	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("initial return-address provider-unavailable check calls = %d, want 1", provider.calls)
	}
	if m.step != stepFrom || m.senderField != senderFieldReturnAddress {
		t.Fatalf("provider-unavailable return address should refocus return address, step=%v field=%d", m.step, m.senderField)
	}
	view := m.View()
	if !strings.Contains(view, "Address check: Address check") || !strings.Contains(view, "unavailable; keep editing or retry") || !strings.Contains(view, "ctrl+r retry") || !strings.Contains(view, "edit field, then tab") || strings.Contains(view, "e edit") {
		t.Fatalf("sender provider-unavailable view should keep retry visible without modal edit trap: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.senderField != senderFieldReturnStreet2 || provider.calls != 1 {
		t.Fatalf("down during blocked return address = field %d calls=%d, want street 2 without retry", m.senderField, provider.calls)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.senderField != senderFieldReturnAddress {
		t.Fatalf("up during blocked return address = field %d, want street 1", m.senderField)
	}

	cmd = updateForTest(t, m, controlKey(tea.KeyCtrlR))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 2 {
		t.Fatalf("ctrl+r return-address retry provider calls = %d, want 2", provider.calls)
	}

	updateForTest(t, m, runeKey('x'))
	if !strings.Contains(m.returnAddr.Value(), "x") {
		t.Fatalf("blocked return address should remain editable, got %q", m.returnAddr.Value())
	}
	if m.returnValidationKey != "" || m.returnAddressView.Validation.State != "" {
		t.Fatalf("typing after blocked return-address check should clear validation, key=%q review=%#v", m.returnValidationKey, m.returnAddressView.Validation)
	}
}

func TestSenderReturnAddressVisibleAtDefaultTerminalSize(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)
	updateForTest(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m.next()

	view := m.View()
	for _, want := range []string{"write / sender", "return address", "street 1", "1 Return Way", "street 2 opt", "email", "tab return address"} {
		if !strings.Contains(view, want) {
			t.Fatalf("default-size sender view missing %q: %q", want, view)
		}
	}
	m.focusSenderReceipt()
	if view := m.View(); !strings.Contains(view, "› email") {
		t.Fatalf("default-size sender view should show focused email: %q", view)
	}
}

func TestRecipientAddressVisibleAtDefaultTerminalSize(t *testing.T) {
	m := newTestModel()
	updateForTest(t, m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m.step = stepTo
	m.focusRecipientName()

	view := m.View()
	for _, want := range []string{"write / recipient", "mailing address", "street 1", "123 Main St", "street 2 opt", "city", "state", "ZIP"} {
		if !strings.Contains(view, want) {
			t.Fatalf("default-size recipient view missing %q: %q", want, view)
		}
	}
}

func TestWriteSenderUsesReadySenderProfileDefaults(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	returnAddresses := app.NewReturnAddressService(store, addressValidation)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Return Way\nNew York, NY 10001",
		Country:      "US",
		ReceiptEmail: "ada@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	checked, err := returnAddresses.ValidateReturnAddressForReview(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("check return address: %v", err)
	}
	if _, err := returnAddresses.ApproveReturnAddressValidationForReview(context.Background(), user.ID, checked.Validation.ValidationID); err != nil {
		t.Fatalf("approve return address: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(returnAddresses),
	)
	m.next()
	if got := m.fromName.Value(); got != "Ada Lovelace" {
		t.Fatalf("sender name default = %q", got)
	}
	if got := m.receiptEmail.Value(); got != "ada@example.test" {
		t.Fatalf("receipt email default = %q", got)
	}
	if !m.returnAddressView.Ready {
		t.Fatal("return address should be ready")
	}
	if view := m.View(); strings.Contains(view, "tab return address") || strings.Contains(view, "ctrl+v check address") {
		t.Fatalf("ready sender profile should not force return-address setup: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.senderField != senderFieldReceipt {
		t.Fatalf("tab from sender name should skip ready return address and focus receipt, got %d", m.senderField)
	}
}

func TestAccountSettingsShowsProfileReceiptNotDraftReceipt(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	returnAddresses := app.NewReturnAddressService(store, nil)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Return Way\nNew York, NY 10001",
		Country:      "US",
		ReceiptEmail: "profile@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(returnAddresses),
	)
	fillCompleteDraft(m)
	m.receiptEmail.SetValue("draft-only@example.test")
	m.step = stepPreview

	focusAccountMenuSection(t, m, accountSectionSettings)
	view := m.View()
	if !strings.Contains(view, "profile@example.test") || strings.Contains(view, "draft-only@example.test") {
		t.Fatalf("account settings summary should show profile receipt, not draft receipt: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.returnReceiptEmail.Value() != "profile@example.test" {
		t.Fatalf("settings receipt field = %q, want saved profile", m.returnReceiptEmail.Value())
	}
	if m.receiptEmail.Value() != "draft-only@example.test" {
		t.Fatalf("opening settings should not mutate draft receipt, got %q", m.receiptEmail.Value())
	}
	if view := m.View(); !strings.Contains(view, "profile@example.test") || strings.Contains(view, "draft-only@example.test") {
		t.Fatalf("account settings editor should show profile receipt, not draft receipt: %q", view)
	}
}

func TestSavingAccountSettingsDoesNotPersistDraftReceipt(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	returnAddresses := app.NewReturnAddressService(store, nil)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Return Way\nNew York, NY 10001",
		Country:      "US",
		ReceiptEmail: "profile@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(returnAddresses),
	)
	fillCompleteDraft(m)
	m.receiptEmail.SetValue("draft-only@example.test")
	m.step = stepPreview
	openAccountMenuSection(t, m, accountSectionSettings)

	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlS))))
	saved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get return address: %v", err)
	}
	if saved.ReceiptEmail != "profile@example.test" {
		t.Fatalf("account settings saved draft receipt into profile, got %q", saved.ReceiptEmail)
	}
	if m.receiptEmail.Value() != "draft-only@example.test" {
		t.Fatalf("settings save should not mutate draft receipt, got %q", m.receiptEmail.Value())
	}
}

func TestEditingProfileReceiptDoesNotMutateActiveDraftReceipt(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	returnAddresses := app.NewReturnAddressService(store, nil)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Return Way\nNew York, NY 10001",
		Country:      "US",
		ReceiptEmail: "profile@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(returnAddresses),
	)
	fillCompleteDraft(m)
	m.receiptEmail.SetValue("draft-only@example.test")
	m.step = stepPreview
	openAccountMenuSection(t, m, accountSectionSettings)

	m.focusReturnAddressReceipt()
	m.returnReceiptEmail.SetValue("new-profile@example.test")
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyCtrlS))))

	if m.receiptEmail.Value() != "draft-only@example.test" {
		t.Fatalf("editing profile receipt should not mutate draft receipt, got %q", m.receiptEmail.Value())
	}
	saved, err := store.GetReturnAddress(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("get return address: %v", err)
	}
	if saved.ReceiptEmail != "new-profile@example.test" {
		t.Fatalf("profile receipt was not saved, got %q", saved.ReceiptEmail)
	}
}

func TestPreviewRequiresSenderProfileBeforePayment(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithReturnAddressService(app.NewReturnAddressService(store, addressValidation)),
	)
	fillCompleteDraft(m)
	m.step = stepPreview
	m.refreshReturnAddress()

	view := m.View()
	if !strings.Contains(view, "Sender profile: return address not") || !strings.Contains(view, "esc edit") || strings.Contains(view, "e edit sender") || strings.Contains(view, "enter sender profile") || strings.Contains(view, "tab sender profile") || strings.Contains(view, "tab review") {
		t.Fatalf("preview should not offer review or modal edit for missing sender profile: %q", view)
	}

	m.step = stepBody
	m.body.Focus()
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepFrom || m.senderField != senderFieldReturnAddress {
		t.Fatalf("tab from body with missing sender profile should return to sender field, step=%v sender=%d", m.step, m.senderField)
	}
}

func TestPreviewAddressValidationBlocksUndeliverable(t *testing.T) {
	m := newAddressValidationTestModel(t)
	fillCompleteDraft(m)
	m.setRecipientAddressString("123 Undeliverable St\nArlington, VA 22201")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	view := m.View()
	if m.step != stepTo || !strings.Contains(view, "Address check: Address could not be") || !strings.Contains(view, "verified; edit before payment") || !strings.Contains(view, "edit field, then tab") || strings.Contains(view, "e edit") || strings.Contains(view, "tab review") || strings.Contains(view, "enter review") || strings.Contains(view, "use suggested") {
		t.Fatalf("undeliverable address check should block in recipient: %q", view)
	}

	updateForTest(t, m, runeKey('x'))
	if !strings.Contains(m.address.Value(), "x") {
		t.Fatalf("blocked recipient address should remain editable, got %q", m.address.Value())
	}
	if m.recipientValidationKey != "" || m.recipientValidation.State != "" {
		t.Fatalf("typing after blocked check should clear recipient validation, key=%q review=%#v", m.recipientValidationKey, m.recipientValidation)
	}
}

func TestRecipientProviderUnavailableBlocksWithRetryAndEdit(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	m := newAddressValidationTestModelWithProvider(t, provider)
	fillCompleteDraft(m)
	m.setRecipientAddressString("123 Provider-Error St\nArlington, VA 22201")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("initial provider-unavailable check calls = %d, want 1", provider.calls)
	}
	view := m.View()
	if m.step != stepTo || !strings.Contains(view, "Address check: Address check") || !strings.Contains(view, "unavailable; keep editing or retry") || !strings.Contains(view, "ctrl+r retry") || !strings.Contains(view, "edit field, then tab") || strings.Contains(view, "e edit") || strings.Contains(view, "tab review") || strings.Contains(view, "use suggested") {
		t.Fatalf("provider-unavailable address should block with retry/edit: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.recipientField != recipientFieldState || provider.calls != 1 {
		t.Fatalf("up during blocked recipient address = field %d calls=%d, want state without retry", m.recipientField, provider.calls)
	}
	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.recipientField != recipientFieldZip {
		t.Fatalf("down during blocked recipient address = field %d, want ZIP", m.recipientField)
	}

	cmd = updateForTest(t, m, controlKey(tea.KeyCtrlR))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 2 {
		t.Fatalf("ctrl+r retry provider calls = %d, want 2", provider.calls)
	}

	updateForTest(t, m, runeKey('x'))
	if !strings.Contains(m.address.Value(), "x") {
		t.Fatalf("provider-unavailable recipient address should remain editable, got %q", m.address.Value())
	}
	if m.recipientValidationKey != "" || m.recipientValidation.State != "" {
		t.Fatalf("typing after provider-unavailable check should clear recipient validation, key=%q review=%#v", m.recipientValidationKey, m.recipientValidation)
	}
}

func TestRecipientEditClearsApprovedAddressValidation(t *testing.T) {
	m := newAddressValidationTestModel(t)
	fillCompleteDraft(m)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)
	updateForTest(t, m, runCmdForTest(t, updateForTest(t, m, controlKey(tea.KeyTab))))
	if !m.recipientAddressValidationReady() {
		t.Fatal("test setup should have approved the current recipient address")
	}

	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldAddress)
	updateForTest(t, m, runeKey('x'))
	if m.recipientValidationKey != "" || m.recipientValidation.Ready {
		t.Fatalf("editing recipient address should clear approved validation, key=%q review=%#v", m.recipientValidationKey, m.recipientValidation)
	}

	m.step = stepPreview
	view := m.View()
	if !strings.Contains(view, "Address check: not checked yet") || strings.Contains(view, "e edit recipient") || strings.Contains(view, "v check address") || strings.Contains(view, "y use address") || strings.Contains(view, "tab review") || strings.Contains(view, "enter review") || strings.Contains(view, "Suggested address") {
		t.Fatalf("edited address should not expose preview review or unresolved suggestion: %q", view)
	}

	m.step = stepBody
	m.body.Focus()
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepTo || m.recipientField != recipientFieldZip {
		t.Fatalf("tab from body with edited recipient should return to recipient ZIP, step=%v field=%d", m.step, m.recipientField)
	}
}

func TestCtrlSFromPreviewDoesNotProgress(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if m.step != stepPreview {
		t.Fatalf("ctrl+s should not leave preview, got %v", m.step)
	}
	if view := m.View(); strings.Contains(view, "ctrl+s review") || strings.Contains(view, "ctrl+n") || strings.Contains(view, "enter review") || !strings.Contains(view, "tab review") {
		t.Fatalf("preview footer should use tab review without save/ctrl+n/enter duplicates: %q", view)
	}
}

func TestAmbientCheckoutShortcutDoesNotOpenReviewForCompleteDraft(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	updateForTest(t, m, runeKey('c'))
	if m.step != stepPreview {
		t.Fatalf("step after ambient checkout key = %v, want %v", m.step, stepPreview)
	}
	if view := m.View(); strings.Contains(view, "c checkout") {
		t.Fatalf("ambient checkout affordance should not render: %q", view)
	}
}

func TestAccountContinuePaymentResumesOpenHostedPayment(t *testing.T) {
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

	updateForTest(t, m, runeKey('c'))
	if m.step != stepWelcome {
		t.Fatalf("ambient checkout key should not leave welcome, got %v", m.step)
	}

	openAccountMenuSection(t, m, accountSectionOrders)
	if view := m.View(); !strings.Contains(view, "p continue payment") {
		t.Fatalf("open order should expose contextual payment action: %q", view)
	}

	cmd := updateForTest(t, m, runeKey('p'))
	if m.step != stepSent {
		t.Fatalf("step after continue payment action = %v, want %v", m.step, stepSent)
	}
	if m.paymentStatus.PaymentIntent.ID != created.StoredPaymentIntent.ID {
		t.Fatalf("resumed payment = %s, want %s", m.paymentStatus.PaymentIntent.ID, created.StoredPaymentIntent.ID)
	}
	if cmd == nil {
		t.Fatal("resume should request a payment status refresh")
	}
	if view := m.View(); !strings.Contains(view, "Waiting for payment") || !strings.Contains(view, "Open the payment link, then press r to refresh status.") || !strings.Contains(view, "Esc returns to Account.") || !strings.Contains(view, "Editing this letter from Write creates a fresh") || !strings.Contains(view, "payment link.") || !strings.Contains(view, created.Presentation.ShortCheckoutURL) || strings.Contains(view, "Exact PDF preview:") || strings.Contains(view, created.Presentation.ShortCheckoutURL+"/preview") || strings.Contains(view, "top gap") || strings.Contains(view, "mailing window") || strings.Contains(view, "https://checkout.stripe.test/pay/cs_test_resume") {
		t.Fatalf("resumed payment view missing payment details: %q", view)
	}
	if view := m.View(); !strings.Contains(view, "esc account") || strings.Contains(view, "esc review") {
		t.Fatalf("account-origin payment should return to account: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepAccount || m.accountFocus != accountFocusOrders {
		t.Fatalf("esc from account-origin payment = step %v focus %v, want account orders", m.step, m.accountFocus)
	}
}

func TestEnterFromReviewCreatesPaymentIntentAndTransitionsToSent(t *testing.T) {
	m := newTestModel()
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	cmd := updateForTest(t, m, controlKey(tea.KeyEnter))
	if isQuitCmd(cmd) {
		t.Fatal("enter should transition to sent without quitting")
	}
	if m.step != stepSent {
		t.Fatalf("step after enter = %v, want %v", m.step, stepSent)
	}
	if m.checkoutReview.PaymentIntent.ID == "" {
		t.Fatal("payment intent should be created")
	}
	if view := m.View(); !strings.Contains(view, "write / payment") || !strings.Contains(view, "Waiting for payment.") || !strings.Contains(view, "Reference: mail_") || strings.Contains(view, "Provider:") || strings.Contains(view, "Status:") || strings.Contains(view, "Exact PDF preview") || strings.Contains(view, "mailing window") {
		t.Fatalf("sent view missing payment intent summary: %q", view)
	}
}

func TestNewHostedPaymentDoesNotReuseStalePaidStatus(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "waiting-nonce", nil
		},
	})
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_waiting"}).
		WithCheckoutLinkService(checkoutLinks)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithCheckoutService(checkout),
		WithPaymentStatusService(app.NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)),
	)

	stalePaid := app.PaymentStatusView{
		State: app.PaymentStatusPaid,
		Paid:  true,
		PaymentIntent: domain.PaymentIntent{
			ID:          domain.PaymentIntentID("pay_stale"),
			LetterID:    domain.LetterID("letter_stale"),
			Status:      domain.PaymentIntentSucceeded,
			Currency:    "USD",
			AmountCents: 299,
		},
		Letter: domain.Letter{ID: domain.LetterID("letter_stale")},
	}
	m.paymentStatus = stalePaid
	m.checkoutReview.StoredPaymentIntent = stalePaid.PaymentIntent
	m.checkoutReview.PaymentIntent = app.PaymentIntentFromDomain(stalePaid.PaymentIntent)
	m.fulfillStatus = "queued for mailing"
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.paymentStatus.PaymentIntent.ID == stalePaid.PaymentIntent.ID {
		t.Fatalf("new checkout kept stale payment status %q", m.paymentStatus.PaymentIntent.ID)
	}
	updateForTest(t, m, paymentStatusLoadedMsg{view: stalePaid})

	view := m.View()
	if !strings.Contains(view, "Waiting for payment") || !strings.Contains(view, "Open the payment link, then press r to refresh status.") {
		t.Fatalf("waiting hosted payment view missing expected copy: %q", view)
	}
	if strings.Contains(view, "Payment received") || strings.Contains(strings.ToLower(view), "paid mail") || strings.Contains(view, "Mail:") {
		t.Fatalf("waiting hosted payment should not show stale paid/mail copy: %q", view)
	}
}

func TestCtrlSFromReviewDoesNotCreatePaymentIntent(t *testing.T) {
	m := newTestModel()
	m.step = stepReview
	fillCompleteDraft(m)
	m.sendReview = m.buildSendReview()

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	if m.step != stepReview {
		t.Fatalf("ctrl+s should not leave review, got %v", m.step)
	}
	if m.checkoutReview.PaymentIntent.ID != "" {
		t.Fatalf("ctrl+s should not create payment intent, got %q", m.checkoutReview.PaymentIntent.ID)
	}
	if view := m.View(); strings.Contains(view, "ctrl+s confirm") || !strings.Contains(view, "enter payment") {
		t.Fatalf("review footer should use enter payment, not ctrl+s: %q", view)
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

	updateForTest(t, m, controlKey(tea.KeyEnter))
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
	view := m.View()
	if !strings.Contains(view, "Payment received.") || !strings.Contains(view, "Payment complete, but mailing has not started.") || strings.Contains(view, "Send is still stubbed") {
		t.Fatalf("paid checkout view did not reflect refreshed status: %q", view)
	}
	if strings.Contains(view, "Payment link:") || strings.Contains(view, "Backup payment link") {
		t.Fatalf("paid checkout should hide checkout links: %q", view)
	}
	if status := m.statusText(); strings.Contains(status, "p retry payment") || strings.Contains(status, "p continue payment") || strings.Contains(status, "y copy") || strings.Contains(status, "R backup link") {
		t.Fatalf("paid checkout footer should not expose payment/link actions: %q", status)
	}
	updateForTest(t, m, runeKey('p'))
	updateForTest(t, m, runeKey('R'))
	if m.checkoutStatus != "" {
		t.Fatalf("paid checkout should ignore retry/backup keys, got status %q", m.checkoutStatus)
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
	m.draftID = "draft_customer_hidden"
	m.autosaveStatus = "saved"

	updateForTest(t, m, runeKey('a'))
	view := m.View()
	for _, want := range []string{"account", "profile", "address book", "letters", "identity"} {
		if !strings.Contains(view, want) {
			t.Fatalf("account view missing %q: %q", want, view)
		}
	}
	if strings.Contains(view, "selected detail") || strings.Contains(view, "Grace Hopper") {
		t.Fatalf("account overview should not render other section content: %q", view)
	}
	for _, leak := range []string{string(user.ID), string(m.draftID), "draft id", "autosave"} {
		if strings.Contains(view, leak) {
			t.Fatalf("account overview should hide internal account/draft copy %q: %q", leak, view)
		}
	}
	if strings.Contains(view, "s save current recipient") {
		t.Fatalf("account should not offer save action without a complete current recipient: %q", view)
	}
	if status := m.statusText(); !strings.Contains(status, "up/down menu") || !strings.Contains(status, "enter/right open") || strings.Contains(status, "w write") || strings.Contains(status, "q quit") {
		t.Fatalf("account profile footer should stay menu-local: %q", status)
	}

	focusAccountMenuSection(t, m, accountSectionRecipients)
	if status := m.statusText(); !strings.Contains(status, "enter/right open") {
		t.Fatalf("address-book menu focus should expose open action: %q", status)
	}
	if view := m.View(); !strings.Contains(view, "Grace Hopper") || strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("address-book content should be visible but not row-focused from menu: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if view := m.View(); !strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("address book section should render saved recipient: %q", view)
	}
}

func TestAccountAddressBookCanUseSavedRecipient(t *testing.T) {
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

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(app.NewContactService(store)),
	)

	openAccountMenuSection(t, m, accountSectionRecipients)
	if m.accountFocus != accountFocusRecipients {
		t.Fatalf("account focus = %v, want recipients after opening address book", m.accountFocus)
	}
	if view := m.View(); !strings.Contains(view, "u use") || !strings.Contains(view, "Grace Hopper") {
		t.Fatalf("account address book should expose use action: %q", view)
	}

	updateForTest(t, m, runeKey('u'))
	if m.step != stepTo {
		t.Fatalf("using saved recipient should return to recipient compose, got %v", m.step)
	}
	if got := m.toName.Value(); got != "Grace Hopper" {
		t.Fatalf("recipient name = %q, want Grace Hopper", got)
	}
	if got := m.address.Value(); !strings.Contains(got, "Arlington, VA 22201") {
		t.Fatalf("recipient address = %q", got)
	}
}

func TestAccountAddressBookUseHydratesSenderAndRecipientCanValidate(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	contacts := app.NewContactService(store)
	returnAddresses := app.NewReturnAddressService(store, addressValidation)
	if _, err := returnAddresses.SaveReturnAddress(context.Background(), user.ID, app.ReturnAddressInput{
		Name:              "Ryan Chmelir",
		StructuredAddress: domain.NewStructuredAddress("1 Return Way", "", "Jacksonville", "FL", "32217", "US"),
		Country:           "US",
		ReceiptEmail:      "ryan@example.test",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	contact, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:              "Charles Chmelir",
		StructuredAddress: domain.NewStructuredAddress("196 Ocean Hammock Loop", "Apt 1", "Daytona Beach", "FL", "32124", "US"),
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(returnAddresses),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	updateForTest(t, m, runeKey('u'))
	if m.step != stepTo || m.recipientField != recipientFieldZip {
		t.Fatalf("use recipient = step %v field %d, want recipient ZIP", m.step, m.recipientField)
	}
	if got := m.fromName.Value(); got != "Ryan Chmelir" {
		t.Fatalf("sender name after account use = %q, want profile default", got)
	}
	if got := m.receiptEmail.Value(); got != "ryan@example.test" {
		t.Fatalf("sender email after account use = %q, want profile default", got)
	}
	if provider.calls != 0 {
		t.Fatalf("using unchecked saved recipient provider calls = %d, want 0 before tab", provider.calls)
	}

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("recipient tab provider calls = %d, want 1", provider.calls)
	}
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("recipient tab should validate and advance, step=%v review=%#v", m.step, m.recipientValidation)
	}
	updated, err := store.GetContact(context.Background(), contact.ID)
	if err != nil {
		t.Fatalf("get updated contact: %v", err)
	}
	if !updated.HasReusableRecipientAddressValidation() {
		t.Fatalf("saved recipient should be updated with checked validation: %#v", updated)
	}
}

func TestRecipientStaleReviewCanValidateAgain(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
	)
	m.step = stepTo
	m.toName.SetValue("Charles Chmelir")
	m.setRecipientAddressString("196 Ocean Hammock Loop\nDaytona Beach, FL 32124")
	m.focusRecipientAddressField(recipientFieldZip)
	key := m.currentRecipientValidationKey()
	input, ok := m.currentRecipientValidationInput()
	if !ok {
		t.Fatal("recipient validation input should be complete")
	}
	m.recipientValidationKey = key
	m.recipientContinueKey = key
	m.recipientValidation = app.AddressValidationReview{
		Purpose:      domain.AddressValidationPurposeRecipient,
		InputName:    "Charles Chmelir",
		InputAddress: input.Address,
		Country:      "US",
		Reason:       app.AddressValidationGateStale,
		State:        app.AddressValidationReviewNeedsValidate,
		CanValidate:  true,
		Message:      "address changed; validate again",
	}

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if cmd == nil {
		t.Fatal("tab from stale review should start a fresh validation command")
	}
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 1 {
		t.Fatalf("fresh validation calls = %d, want 1", provider.calls)
	}
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("stale review retry should advance, step=%v review=%#v", m.step, m.recipientValidation)
	}
}

func TestRecipientStaleReviewTabForcesFreshValidation(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	input := app.AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Charles Chmelir",
		Address: domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"),
		Country: "US",
	}
	review, err := addressValidation.ContinueAddress(context.Background(), input)
	if err != nil {
		t.Fatalf("continue initial correction: %v", err)
	}
	if review.State != app.AddressValidationReviewNeedsReview {
		t.Fatalf("initial correction review = %#v, want needs review", review)
	}
	if _, err := addressValidation.ApproveAddressValidationForReview(context.Background(), user.ID, review.ValidationID); err != nil {
		t.Fatalf("approve initial correction: %v", err)
	}
	stale, err := addressValidation.ReviewAddressValidation(context.Background(), input)
	if err != nil {
		t.Fatalf("review original address after correction approval: %v", err)
	}
	if stale.State != app.AddressValidationReviewNeedsValidate || stale.Reason != app.AddressValidationGateStale || !stale.CanValidate {
		t.Fatalf("stale review = %#v, want validateable stale", stale)
	}
	if provider.calls != 1 {
		t.Fatalf("setup provider calls = %d, want 1", provider.calls)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
	)
	m.step = stepTo
	m.toName.SetValue(input.Name)
	m.setRecipientAddressString(input.Address.String())
	m.focusRecipientAddressField(recipientFieldZip)
	m.recipientValidation = stale
	m.recipientValidationKey = m.currentRecipientValidationKey()
	m.addressStatus = recipientAddressReviewStatus(stale)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	if cmd == nil {
		t.Fatal("tab from stale review should force a fresh validation command")
	}
	updateForTest(t, m, runCmdForTest(t, cmd))
	if provider.calls != 2 {
		t.Fatalf("provider calls after forced stale retry = %d, want 2", provider.calls)
	}
	if m.recipientValidation.Reason == app.AddressValidationGateStale || strings.Contains(m.addressStatus, "changed") {
		t.Fatalf("stale retry should not leave user trapped, status=%q review=%#v", m.addressStatus, m.recipientValidation)
	}
	if m.recipientValidation.State != app.AddressValidationReviewNeedsReview {
		t.Fatalf("fresh correction review = %#v, want suggested-address decision", m.recipientValidation)
	}
}

func TestAccountAddressBookReusesCheckedSavedRecipient(t *testing.T) {
	provider := &countingTUIAddressProvider{delegate: addressvalidation.NewFakeProvider()}
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, provider)
	contacts := app.NewContactService(store)

	validation, err := addressValidation.ValidateRecipientAddress(context.Background(), user.ID, "Checked Recipient", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = addressValidation.ApproveAddressValidation(context.Background(), user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	canonical, ok := app.ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatal("approved validation should produce canonical address")
	}
	if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:                canonical.Name,
		Address:             canonical.Address.String(),
		AddressValidationID: validation.ID,
	}); err != nil {
		t.Fatalf("save checked contact: %v", err)
	}
	if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Needs Check",
		Address: "456 New St\nArlington, VA 22201",
	}); err != nil {
		t.Fatalf("save unchecked contact: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("setup provider calls = %d, want 1 explicit validation", provider.calls)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
		WithAddressValidationService(addressValidation),
	)

	openAccountMenuSection(t, m, accountSectionRecipients)
	view := m.View()
	if !strings.Contains(view, "address check: checked") || !strings.Contains(view, "address check: not checked yet") {
		t.Fatalf("address book should show checked and not-checked states: %q", view)
	}
	if strings.Contains(view, "· checked") {
		t.Fatalf("address book should show checked state only in metadata copy: %q", view)
	}
	if provider.calls != 1 {
		t.Fatalf("rendering saved recipients provider calls = %d, want no passive calls", provider.calls)
	}

	updateForTest(t, m, runeKey('u'))
	if provider.calls != 1 {
		t.Fatalf("using checked saved recipient provider calls = %d, want no new calls", provider.calls)
	}
	if !m.recipientAddressValidationReady() {
		t.Fatalf("checked saved recipient should reuse approved validation: %#v", m.recipientValidation)
	}
	if m.recipientValidation.ValidationID != validation.ID {
		t.Fatalf("reused validation id = %s, want %s", m.recipientValidation.ValidationID, validation.ID)
	}
}

func TestAccountRecipientDetailNavigationIsLocal(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	}); err != nil {
		t.Fatalf("save first contact: %v", err)
	}
	if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Katherine Johnson",
		Address: "456 Orbit Rd\nHampton, VA 23666",
	}); err != nil {
		t.Fatalf("save second contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.accountFocus != accountFocusRecipientDetail {
		t.Fatalf("enter should open recipient detail, got focus %v", m.accountFocus)
	}
	if status := m.statusText(); !strings.Contains(status, "up/down recipients") || !strings.Contains(status, "left/esc recipients") || strings.Contains(status, "w write") || strings.Contains(status, "q quit") {
		t.Fatalf("recipient detail footer should be local to detail focus: %q", status)
	}

	updateForTest(t, m, controlKey(tea.KeyDown))
	if m.accountFocus != accountFocusRecipientDetail {
		t.Fatalf("down in recipient detail should keep detail focus, got %v", m.accountFocus)
	}
	if view := m.View(); !strings.Contains(view, "Katherine Johnson") {
		t.Fatalf("down in recipient detail should show next recipient: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.accountFocus != accountFocusRecipients {
		t.Fatalf("left from recipient detail should return to address book, got %v", m.accountFocus)
	}
	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.accountFocus != accountFocusDashboard || m.accountSection != accountSectionRecipients {
		t.Fatalf("left from address book should return to menu on address book, focus=%v section=%v", m.accountFocus, m.accountSection)
	}
}

func TestAccountCanEditSavedRecipient(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	original, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	if view := m.View(); !strings.Contains(view, "e edit") {
		t.Fatalf("account address book should expose edit action: %q", view)
	}

	updateForTest(t, m, runeKey('e'))
	if m.step != stepAccount || m.accountFocus != accountFocusRecipientEdit || m.editingContact != original.ID {
		t.Fatalf("edit should open Account recipient edit with contact id, step=%v focus=%v edit=%q", m.step, m.accountFocus, m.editingContact)
	}
	if got := m.contactName.Value(); got != "Grace Hopper" {
		t.Fatalf("edit name = %q", got)
	}
	if view := m.View(); !strings.Contains(view, "account / address book / edit") || !strings.Contains(view, "ctrl+s save") || !strings.Contains(view, "Edit this saved recipient in Account.") {
		t.Fatalf("edit account view missing update affordance: %q", view)
	}

	m.contactName.SetValue("Grace Hopper-Murray")
	m.contactStreet1.SetValue("456 Compiler Way")
	m.contactCity.SetValue("Arlington")
	m.contactState.SetValue("VA")
	m.contactZip.SetValue("22202")
	updateForTest(t, m, controlKey(tea.KeyCtrlS))

	saved, err := contacts.ListContacts(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(saved) != 1 {
		t.Fatalf("edit should update existing contact only, got %#v", saved)
	}
	if saved[0].ID != original.ID || saved[0].Name != "Grace Hopper-Murray" || !strings.Contains(saved[0].Address.String(), "22202") {
		t.Fatalf("updated contact = %#v", saved[0])
	}
	if m.editingContact != "" {
		t.Fatalf("editing contact should clear after update, got %q", m.editingContact)
	}
	if m.step != stepAccount || m.accountFocus != accountFocusRecipients {
		t.Fatalf("save should stay in Account address book, step=%v focus=%v", m.step, m.accountFocus)
	}
	if !strings.Contains(m.contactStatus, "Updated Grace Hopper-Murray") {
		t.Fatalf("edit status = %q", m.contactStatus)
	}
}

func TestAccountRecipientEditEnterDoesNotReapplyPicker(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	original, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	updateForTest(t, m, runeKey('e'))

	m.contactName.SetValue("Grace Hopper-Murray")
	updateForTest(t, m, controlKey(tea.KeyEnter))

	if m.step != stepAccount || m.accountFocus != accountFocusRecipientEdit || m.contactField != contactFieldName {
		t.Fatalf("enter while editing should stay on name field, step=%v focus=%v field=%d", m.step, m.accountFocus, m.contactField)
	}
	if m.editingContact != original.ID {
		t.Fatalf("editing contact = %q, want %q", m.editingContact, original.ID)
	}
	if got := m.contactName.Value(); got != "Grace Hopper-Murray" {
		t.Fatalf("enter while editing reapplied saved recipient, name=%q", got)
	}
	if got := m.contactAddressString(); !strings.Contains(got, "Arlington, VA 22201") {
		t.Fatalf("editing address was not preserved: %q", got)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepAccount || m.accountFocus != accountFocusRecipientEdit || m.contactField != contactFieldAddress {
		t.Fatalf("tab while editing should advance to address field, step=%v focus=%v field=%d", m.step, m.accountFocus, m.contactField)
	}
}

func TestAccountSavedRecipientEditCancelDoesNotMutate(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	original, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	updateForTest(t, m, runeKey('e'))
	m.contactName.SetValue("Edited But Canceled")
	m.contactStreet1.SetValue("999 Cancelled Way")
	m.contactStatus = "Editing Grace Hopper; ctrl+s updates."

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepAccount || m.accountFocus != accountFocusRecipients || m.editingContact != "" {
		t.Fatalf("cancel should return to account address book and clear edit mode, step=%v focus=%v edit=%q", m.step, m.accountFocus, m.editingContact)
	}
	if strings.Contains(m.View(), "Editing Grace Hopper; ctrl+s updates.") || strings.Contains(m.statusText(), "ctrl+s") {
		t.Fatalf("cancel should clear stale edit status/actions, view=%q status=%q", m.View(), m.statusText())
	}
	unchanged, err := store.GetContact(context.Background(), original.ID)
	if err != nil {
		t.Fatalf("get contact: %v", err)
	}
	if unchanged.Name != "Grace Hopper" || unchanged.Address.String() != "123 Main St\nArlington, VA 22201" {
		t.Fatalf("contact mutated on cancel: %#v", unchanged)
	}
}

func TestAccountSavedRecipientDeleteRequiresConfirmation(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	contact, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
		Name:    "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	updateForTest(t, m, runeKey('x'))
	if m.accountFocus != accountFocusRecipientDeleteConfirm {
		t.Fatalf("delete should ask for confirmation, focus=%v", m.accountFocus)
	}
	if view := m.View(); !strings.Contains(view, "Delete Grace Hopper?") || !strings.Contains(view, "This removes the saved recipient only.") || !strings.Contains(view, "Past letters are") || !strings.Contains(view, "unchanged.") {
		t.Fatalf("delete confirmation copy missing: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.accountFocus != accountFocusRecipients || m.deleteContact != "" {
		t.Fatalf("cancel delete should return to address book, focus=%v delete=%q", m.accountFocus, m.deleteContact)
	}
	if _, err := store.GetContact(context.Background(), contact.ID); err != nil {
		t.Fatalf("delete cancel should leave contact intact: %v", err)
	}

	updateForTest(t, m, runeKey('x'))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.accountFocus != accountFocusRecipients {
		t.Fatalf("confirmed delete should return to address book, focus=%v", m.accountFocus)
	}
	if _, err := store.GetContact(context.Background(), contact.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("confirmed delete error = %v, want ErrNotFound", err)
	}
	if view := m.View(); !strings.Contains(view, "No saved recipients yet.") || strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("address book after delete = %q", view)
	}
}

func TestComposeCanSaveRecipientAndReuseInNewSession(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.toName.SetValue("Anne Chmelir")
	m.setRecipientAddressString("4218 Kings Ct.\nJacksonville, FL 32217")
	m.address.Focus()

	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	saved, err := contacts.ListContacts(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(saved) != 1 || saved[0].Name != "Anne Chmelir" {
		t.Fatalf("saved contacts = %#v", saved)
	}
	if !strings.Contains(m.contactStatus, "Saved Anne Chmelir") {
		t.Fatalf("contact save status = %q", m.contactStatus)
	}
	updateForTest(t, m, controlKey(tea.KeyCtrlS))
	savedAgain, err := contacts.ListContacts(context.Background(), user.ID)
	if err != nil {
		t.Fatalf("list contacts again: %v", err)
	}
	if len(savedAgain) != 1 {
		t.Fatalf("duplicate save created contacts = %#v", savedAgain)
	}
	if !strings.Contains(m.contactStatus, "Already saved Anne Chmelir") {
		t.Fatalf("duplicate save status = %q", m.contactStatus)
	}

	nextSession := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	nextSession.step = stepFrom
	nextSession.senderField = senderFieldReceipt
	nextSession.next()
	if view := nextSession.View(); !strings.Contains(view, "saved recipients") || !strings.Contains(view, "Anne Chmelir") {
		t.Fatalf("new session recipient compose should show saved recipient: %q", view)
	}

	updateForTest(t, nextSession, controlKey(tea.KeyRight))
	if nextSession.recipientField != recipientFieldSaved {
		t.Fatalf("right should focus saved-recipient picker, got %d", nextSession.recipientField)
	}
	updateForTest(t, nextSession, controlKey(tea.KeyEnter))
	if got := nextSession.toName.Value(); got != "Anne Chmelir" {
		t.Fatalf("applied recipient name = %q", got)
	}
	if got := nextSession.address.Value(); !strings.Contains(got, "Jacksonville, FL") {
		t.Fatalf("applied recipient address = %q", got)
	}
}

func TestSavedRecipientPickerWindowsSelectedContact(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	for i := 1; i <= 6; i++ {
		if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
			Name:    fmt.Sprintf("Recipient %02d", i),
			Address: fmt.Sprintf("%d Window St\nAustin, TX 787%02d", i, i),
		}); err != nil {
			t.Fatalf("save contact %d: %v", i, err)
		}
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	m.step = stepTo
	m.recipientField = recipientFieldName
	m.toName.Focus()
	m.refreshContacts()

	updateForTest(t, m, controlKey(tea.KeyRight))
	if m.recipientField != recipientFieldSaved {
		t.Fatalf("right should focus saved-recipient picker, got %d", m.recipientField)
	}
	for range 5 {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}
	view := m.View()
	if !strings.Contains(view, "› Recipient 06") {
		t.Fatalf("saved-recipient picker should show selected contact beyond first page: %q", view)
	}
	if strings.Contains(view, "Recipient 01") {
		t.Fatalf("saved-recipient picker should window past the first page: %q", view)
	}
	if !strings.Contains(view, "↑") {
		t.Fatalf("saved-recipient picker should show previous-page cue: %q", view)
	}
}

func TestAccountAddressBookWindowsSelectedRecipient(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	for i := 1; i <= 6; i++ {
		if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
			Name:    fmt.Sprintf("Recipient %02d", i),
			Address: fmt.Sprintf("%d Account Ave\nDenver, CO 802%02d", i, i),
		}); err != nil {
			t.Fatalf("save contact %d: %v", i, err)
		}
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	for range 5 {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}

	view := m.View()
	if !strings.Contains(view, "› Recipient 06") {
		t.Fatalf("account address book should keep selected recipient visible: %q", view)
	}
	if strings.Contains(view, "› Recipient 01") {
		t.Fatalf("account address book selected marker should move off first row: %q", view)
	}
	if !strings.Contains(view, "↑") {
		t.Fatalf("account address book should show previous-page cue: %q", view)
	}
}

func TestAccountNarrowLayoutShowsFocusedAddressBook(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	contacts := app.NewContactService(store)
	for i := 1; i <= 6; i++ {
		if _, err := contacts.SaveContact(context.Background(), user.ID, "", app.ContactInput{
			Name:    fmt.Sprintf("Recipient %02d", i),
			Address: fmt.Sprintf("%d Narrow Ln\nPortland, OR 972%02d", i, i),
		}); err != nil {
			t.Fatalf("save contact %d: %v", i, err)
		}
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(contacts),
	)
	m.width = 54
	m.height = 24
	updateForTest(t, m, runeKey('a'))
	if view := m.View(); !strings.Contains(view, "› profile") || !strings.Contains(view, "name:") {
		t.Fatalf("narrow account should open on profile menu: %q", view)
	}
	openAccountMenuSection(t, m, accountSectionRecipients)
	for range 5 {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}

	view := m.View()
	if !strings.Contains(view, "address book") || !strings.Contains(view, "› Recipient 06") {
		t.Fatalf("narrow account should show focused address book and selected row: %q", view)
	}
	if strings.Contains(view, "selected detail") {
		t.Fatalf("narrow account dashboard should avoid extra selected-detail panel: %q", view)
	}
	for i, line := range renderedLines(view) {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("line %d width = %d, want <= %d: %q", i, got, m.width, line)
		}
	}
}

func TestAccountOrderNavigationShowsSelectedOrderDetail(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	firstCheckout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_order_1"})
	if _, err := firstCheckout.CreatePaymentIntentForUser(context.Background(), user.ID, "checkout-order-1", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "First order.",
	}); err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	secondCheckout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_order_2"})
	if _, err := secondCheckout.CreatePaymentIntentForUser(context.Background(), user.ID, "checkout-order-2", app.DraftInput{
		FromName: "Ada",
		ToName:   "Katherine Johnson",
		Address:  "456 Orbit Rd\nHampton, VA 23666",
		Body:     "Second order.",
	}); err != nil {
		t.Fatalf("create second checkout: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)

	updateForTest(t, m, runeKey('a'))
	view := m.View()
	if !strings.Contains(view, "profile") || strings.Contains(view, "selected detail") || strings.Contains(view, "To: Katherine Johnson") {
		t.Fatalf("account profile should not render letters detail: %q", view)
	}

	openAccountMenuSection(t, m, accountSectionOrders)
	updateForTest(t, m, controlKey(tea.KeyDown))
	if view := m.View(); !strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("down should select the next order row: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepAccount {
		t.Fatalf("enter from account detail should stay in account, got step %v", m.step)
	}
	if m.accountFocus != accountFocusOrderDetail {
		t.Fatalf("enter should focus in-account order detail, got focus %v", m.accountFocus)
	}
	if view := m.View(); !strings.Contains(view, "order detail") || !strings.Contains(view, "To: Grace Hopper") || strings.Contains(view, "order detail stays in account") {
		t.Fatalf("account detail should be a real in-account detail surface: %q", view)
	}
	if view := m.View(); !strings.Contains(view, "Reference: mail_") || strings.Contains(view, "pay_") || strings.Contains(view, "Order:") {
		t.Fatalf("account detail should use customer reference instead of internal ids: %q", view)
	}
	if status := m.statusText(); !strings.Contains(status, "left/esc orders") || !strings.Contains(status, "up/down orders") || strings.Contains(status, "w write") || strings.Contains(status, "q quit") {
		t.Fatalf("order detail footer should be local to detail focus: %q", status)
	}

	updateForTest(t, m, controlKey(tea.KeyUp))
	if m.accountFocus != accountFocusOrderDetail {
		t.Fatalf("up in order detail should keep detail focus, got %v", m.accountFocus)
	}
	if view := m.View(); !strings.Contains(view, "To: Katherine Johnson") {
		t.Fatalf("up in order detail should show previous order: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.accountFocus != accountFocusOrders {
		t.Fatalf("left from order detail should return to recent mail, got %v", m.accountFocus)
	}
	if status := m.statusText(); strings.Contains(status, "w write") || strings.Contains(status, "q quit") {
		t.Fatalf("account section footer should not repeat global nav: %q", status)
	}

	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.accountFocus != accountFocusDashboard || m.accountSection != accountSectionOrders {
		t.Fatalf("left from recent mail should return to menu on recent mail, focus=%v section=%v", m.accountFocus, m.accountSection)
	}
	updateForTest(t, m, controlKey(tea.KeyEnter))

	updateForTest(t, m, runeKey('p'))
	if m.step != stepSent {
		t.Fatalf("explicit payment action should open checkout/payment surface, got step %v", m.step)
	}
}

func TestAccountRecentMailWindowsSelectedOrder(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	for i := 1; i <= 6; i++ {
		checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: fmt.Sprintf("cs_test_window_%02d", i)})
		if _, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, fmt.Sprintf("checkout-window-%02d", i), app.DraftInput{
			FromName: "Ada",
			ToName:   fmt.Sprintf("Recipient %02d", i),
			Address:  fmt.Sprintf("%d Mail Rd\nBoston, MA 021%02d", i, i),
			Body:     fmt.Sprintf("Windowed order %02d.", i),
		}); err != nil {
			t.Fatalf("create checkout %d: %v", i, err)
		}
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)
	openAccountMenuSection(t, m, accountSectionOrders)
	for range 5 {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}

	view := m.View()
	if !strings.Contains(view, "› Recipient 01") {
		t.Fatalf("recent mail should keep selected order visible past first page: %q", view)
	}
	if strings.Contains(view, "› Recipient 06") {
		t.Fatalf("recent mail selected marker should move off initial row: %q", view)
	}
	if !strings.Contains(view, "↑") {
		t.Fatalf("recent mail should show previous-page cue: %q", view)
	}
}

func TestAccountRetryPaymentActionUsesAppBoundary(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	nonce := 0
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("account-retry-nonce-%d", nonce), nil
		},
	})
	provider := &retryTuiCheckoutProvider{ids: []string{"cs_test_account_original", "cs_test_account_retry"}}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithCheckoutLinkService(checkoutLinks).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), provider, checkoutLinks, app.PaymentProviderStripe))
	statuses := app.NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)

	first, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "account-retry", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Retry this from account.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentFailed); err != nil {
		t.Fatalf("mark failed: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithCheckoutService(checkout),
		WithPaymentStatusService(statuses),
	)
	openAccountMenuSection(t, m, accountSectionOrders)
	if view := m.View(); !strings.Contains(view, "p retry payment") || !strings.Contains(view, "failed") {
		t.Fatalf("account failed order should expose retry action: %q", view)
	}

	cmd := updateForTest(t, m, runeKey('p'))
	if cmd == nil {
		t.Fatal("account retry should return retry command")
	}
	rawMsg := cmd()
	msg, ok := rawMsg.(paymentRetryCreatedMsg)
	if !ok {
		t.Fatalf("retry command returned %T", rawMsg)
	}
	updateForTest(t, m, msg)

	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", provider.calls)
	}
	if m.step != stepSent {
		t.Fatalf("account retry should land on payment screen, got step %v", m.step)
	}
	if m.paymentStatus.PaymentIntent.ID == first.StoredPaymentIntent.ID {
		t.Fatalf("retry reused original payment id %s", m.paymentStatus.PaymentIntent.ID)
	}
	if !strings.Contains(m.View(), "retry payment ready") {
		t.Fatalf("retry payment view missing ready status: %q", m.View())
	}
	if view := m.View(); !strings.Contains(view, "esc account") || strings.Contains(view, "esc review") {
		t.Fatalf("account retry payment should return to account: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.step != stepAccount || m.accountFocus != accountFocusOrders {
		t.Fatalf("esc from account retry payment = step %v focus %v, want account orders", m.step, m.accountFocus)
	}
}

func TestAccountDashboardDoesNotExposeAmbientCheckoutAction(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_dashboard_action"})
	if _, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, "dashboard-action", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Dashboard should stay account-shaped.",
	}); err != nil {
		t.Fatalf("create checkout: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)
	updateForTest(t, m, runeKey('a'))
	if m.accountFocus != accountFocusDashboard {
		t.Fatalf("account focus = %v, want dashboard", m.accountFocus)
	}
	assertNoCheckoutPaymentAction(t, m)
	if status := m.statusText(); strings.Contains(status, "w write") || strings.Contains(status, "q quit") {
		t.Fatalf("account dashboard footer should stay local to account focus: %q", status)
	}

	openAccountMenuSection(t, m, accountSectionOrders)
	if status := m.statusText(); !strings.Contains(status, "p continue payment") {
		t.Fatalf("order focus should expose contextual payment action, status=%q", status)
	}

	updateForTest(t, m, runeKey('w'))
	if m.step != stepWelcome {
		t.Fatalf("hidden write shortcut from account = %v, want welcome write surface", m.step)
	}

	updateForTest(t, m, runeKey('a'))
	cmd := updateForTest(t, m, runeKey('q'))
	if !isQuitCmd(cmd) {
		t.Fatal("hidden q shortcut should still quit from account")
	}
}

func TestAccountSavedRecipientsDoNotExposeCheckoutPaymentAction(t *testing.T) {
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

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(app.NewContactService(store)),
	)
	openAccountMenuSection(t, m, accountSectionRecipients)
	if m.accountFocus != accountFocusRecipients {
		t.Fatalf("account focus = %v, want recipients", m.accountFocus)
	}
	assertNoCheckoutPaymentAction(t, m)
}

func TestAccountPaidOrdersDoNotExposeCheckoutPaymentAction(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_paid_action"})
	review, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, "paid-action", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Paid orders should not offer payment.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(context.Background(), review.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded); err != nil {
		t.Fatalf("mark payment paid: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)
	openAccountMenuSection(t, m, accountSectionOrders)
	if m.accountFocus != accountFocusOrders {
		t.Fatalf("account focus = %v, want orders", m.accountFocus)
	}
	assertNoCheckoutPaymentAction(t, m)
	view := m.View()
	if !strings.Contains(view, "paid") || !strings.Contains(view, "mailing not started") {
		t.Fatalf("paid recent mail should show paid mail state: %q", view)
	}
	if strings.Contains(view, "Payment link:") {
		t.Fatalf("paid order should not expose a payment link: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	detail := m.View()
	if !strings.Contains(detail, "Payment: paid") || !strings.Contains(detail, "Mail: mailing not started") {
		t.Fatalf("paid order detail should show payment and mail state: %q", detail)
	}
	if strings.Contains(detail, "Action: p") || strings.Contains(detail, "Payment link:") {
		t.Fatalf("paid order detail should not expose payment actions or links: %q", detail)
	}
}

func TestRecipientCanSelectSavedAddressDuringCompose(t *testing.T) {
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

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(app.NewContactService(store)),
	)
	m.step = stepFrom
	m.senderField = senderFieldReceipt
	m.next()
	if m.step != stepTo || len(m.accountContacts) != 1 {
		t.Fatalf("entering recipient should load contacts, step=%v contacts=%d", m.step, len(m.accountContacts))
	}
	if view := m.View(); !strings.Contains(view, "saved recipients") || !strings.Contains(view, "Grace Hopper") {
		t.Fatalf("recipient view missing saved contacts: %q", view)
	}
	if view := m.View(); !strings.Contains(view, "right saved") || !strings.Contains(view, "right to choose saved recipient") || strings.Contains(view, "enter use recipient") || strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("recipient view should show saved contacts without making them actionable: %q", view)
	}

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if got := m.toName.Value(); got == "Grace Hopper" {
		t.Fatalf("enter from name field should not apply saved contact, got %q", got)
	}
	if m.recipientField != recipientFieldName {
		t.Fatalf("enter from name field should stay on name, got %d", m.recipientField)
	}
	m.toName.SetValue("Ada Recipient")
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("tab from name field should focus address, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.recipientField != recipientFieldName {
		t.Fatalf("esc from address should focus name, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyRight))
	if view := m.View(); !strings.Contains(view, "› saved recipients") || !strings.Contains(view, "enter use recipient") || !strings.Contains(view, "› Grace Hopper") {
		t.Fatalf("focused saved-recipient picker should expose use action: %q", view)
	}
	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.recipientField != recipientFieldName {
		t.Fatalf("left from picker should return to previous field, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyRight))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if got := m.toName.Value(); got != "Grace Hopper" {
		t.Fatalf("selected contact name = %q, want Grace Hopper", got)
	}
	if got := m.address.Value(); !strings.Contains(got, "Arlington, VA 22201") {
		t.Fatalf("selected contact address = %q", got)
	}
	if m.recipientField != recipientFieldZip {
		t.Fatalf("recipient field after selecting contact = %d, want ZIP field", m.recipientField)
	}
}

func TestSavedAddressRequiresPickerFocusBeforeEnterApplies(t *testing.T) {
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

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithContactService(app.NewContactService(store)),
	)
	m.step = stepTo
	m.recipientField = recipientFieldName
	m.toName.Focus()
	m.refreshContacts()

	updateForTest(t, m, runeKey('x'))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if got := m.toName.Value(); got != "x" {
		t.Fatalf("enter from name should preserve typed value, got %q", got)
	}
	if got := m.address.Value(); strings.Contains(got, "123 Main St") {
		t.Fatalf("enter from name should not use selected saved address, got %q", got)
	}
	if m.recipientField != recipientFieldName {
		t.Fatalf("enter from name should stay on name, got %d", m.recipientField)
	}
	updateForTest(t, m, runeKey('l'))
	if got := m.toName.Value(); got != "xl" {
		t.Fatalf("typing l in recipient name should enter text, got %q", got)
	}
	if m.recipientField != recipientFieldName {
		t.Fatalf("typing l in recipient name should not focus saved-recipient picker, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("tab from name should focus address, got %d", m.recipientField)
	}
	updateForTest(t, m, runeKey('l'))
	if got := m.address.Value(); got != "l" {
		t.Fatalf("typing l in recipient address should enter text, got %q", got)
	}
	if m.recipientField != recipientFieldAddress {
		t.Fatalf("typing l in recipient address should not focus saved-recipient picker, got %d", m.recipientField)
	}
	if status := m.statusText(); strings.Contains(status, "ctrl+n") || strings.Contains(status, "shift+tab") || strings.Contains(status, "enter/tab") {
		t.Fatalf("recipient footer should avoid duplicate progress keys: %q", status)
	}
	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.recipientField != recipientFieldName {
		t.Fatalf("esc from address should focus name, got %d", m.recipientField)
	}

	m.focusRecipientName()
	updateForTest(t, m, controlKey(tea.KeyRight))
	if m.recipientField != recipientFieldSaved {
		t.Fatalf("right from name should focus saved-recipient picker, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyLeft))
	if m.recipientField != recipientFieldName {
		t.Fatalf("left from picker should return to name, got %d", m.recipientField)
	}
	m.focusRecipientAddressField(recipientFieldZip)
	updateForTest(t, m, controlKey(tea.KeyRight))
	if m.recipientField != recipientFieldSaved {
		t.Fatalf("right from address should focus saved-recipient picker, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyEsc))
	if m.recipientField != recipientFieldZip {
		t.Fatalf("esc from picker should return to ZIP field, got %d", m.recipientField)
	}
	updateForTest(t, m, controlKey(tea.KeyRight))
	updateForTest(t, m, controlKey(tea.KeyEnter))
	if got := m.toName.Value(); got != "Grace Hopper" {
		t.Fatalf("enter from picker should use selected saved contact, got name %q", got)
	}
	if got := m.address.Value(); !strings.Contains(got, "123 Main St") {
		t.Fatalf("enter from picker should use selected saved address, got %q", got)
	}
	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepBody {
		t.Fatalf("tab from address should continue to letter body, got %v", m.step)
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

	view := m.View()
	if strings.Contains(view, m.checkoutReview.PaymentIntent.CheckoutURL) {
		t.Fatalf("raw provider URL should be hidden by default: %q", view)
	}
	for i, line := range renderedLines(m.View()) {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("line %d width = %d, want <= %d: %q", i, got, m.width, line)
		}
	}
}

func TestCheckoutShortLinkNarrowLayoutDoesNotOverflowOrRevealRawURL(t *testing.T) {
	m := newTestModel()
	m.width = 54
	m.height = 24
	m.step = stepSent
	rawURL := "https://checkout.stripe.test/pay/cs_test_hidden_provider_url_with_extra_width"
	shortURL := "https://stamps.sh/pay/abc123"
	m.paymentStatus = app.PaymentStatusView{
		State:            app.PaymentStatusWaiting,
		ShortCheckoutURL: shortURL,
		RawProviderURL:   rawURL,
		PaymentIntent: domain.PaymentIntent{
			ID:          "pay_test_narrow",
			Provider:    "stripe",
			CheckoutURL: rawURL,
			Status:      domain.PaymentIntentRequiresAction,
			Currency:    "USD",
			AmountCents: 299,
		},
	}

	view := m.View()
	if !strings.Contains(view, "\x1b]8;;"+shortURL) || !strings.Contains(view, shortURL) {
		t.Fatalf("narrow checkout view missing OSC 8 short link: %q", view)
	}
	if strings.Contains(view, rawURL) {
		t.Fatalf("narrow checkout view should hide raw provider URL by default: %q", view)
	}
	for i, line := range renderedLines(view) {
		if got := lipgloss.Width(line); got > m.width {
			t.Fatalf("line %d width = %d, want <= %d: %q", i, got, m.width, line)
		}
	}
}

func TestCheckoutShortLinkCopyAndRawFallback(t *testing.T) {
	m := newTestModel()
	m.width = 96
	m.height = 28
	m.step = stepSent
	rawURL := "https://checkout.stripe.test/pay/cs_test_hidden_provider_url"
	shortURL := "https://stamps.sh/pay/f8M2qK9vR4pZx7Ab"
	m.paymentStatus = app.PaymentStatusView{
		State:            app.PaymentStatusWaiting,
		ShortCheckoutURL: shortURL,
		RawProviderURL:   rawURL,
		Refreshable:      true,
		PaymentIntent: domain.PaymentIntent{
			ID:          "pay_test_copy",
			Provider:    "stripe",
			CheckoutURL: rawURL,
			Status:      domain.PaymentIntentRequiresAction,
			Currency:    "USD",
			AmountCents: 299,
		},
	}

	view := m.View()
	if !strings.Contains(view, shortURL) {
		t.Fatalf("checkout view missing short link: %q", view)
	}
	if strings.Contains(view, rawURL) {
		t.Fatalf("checkout view should hide raw provider URL by default: %q", view)
	}
	if !strings.Contains(view, "y copy") || !strings.Contains(view, "R backup link") {
		t.Fatalf("checkout footer missing copy/backup actions: %q", view)
	}

	cmd := updateForTest(t, m, runeKey('y'))
	if cmd == nil {
		t.Fatal("copy action should schedule terminal sequence cleanup")
	}
	if !strings.Contains(m.checkoutStatus, "copy requested") {
		t.Fatalf("copy action status = %q", m.checkoutStatus)
	}
	if got := m.View(); !strings.HasPrefix(got, "\x1b]52;c;") || !strings.Contains(got, shortURL) {
		t.Fatalf("copy action should emit OSC 52 and preserve manual fallback link: %q", got)
	}
	updateForTest(t, m, clearTerminalSequenceMsg{})
	if m.terminalWrite != "" {
		t.Fatal("terminal sequence should clear after cleanup message")
	}

	updateForTest(t, m, runeKey('R'))
	if view := m.View(); !strings.Contains(view, rawURL) || !strings.Contains(view, "Backup payment link:") {
		t.Fatalf("backup link action should reveal provider URL on demand: %q", view)
	}
}

func TestCheckoutRefreshKeyStillWorksWithRawFallbackShortcut(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_refresh_keys"})
	review, err := checkout.CreatePaymentIntentForUser(context.Background(), user.ID, "checkout-refresh-keys", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Refresh should stay lowercase r.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithPaymentStatusService(app.NewPaymentStatusService(store)),
	)
	m.step = stepSent
	m.checkoutReview = review

	cmd := updateForTest(t, m, runeKey('r'))
	if cmd == nil {
		t.Fatal("lowercase r should refresh payment status")
	}
	if m.showRawCheckout {
		t.Fatal("lowercase r should not toggle raw provider URL")
	}

	updateForTest(t, m, runeKey('R'))
	if !m.showRawCheckout {
		t.Fatal("uppercase R should toggle raw provider URL fallback")
	}
}

func TestCheckoutRetryKeyCreatesFreshCheckoutAttempt(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	nonce := 0
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("tui-retry-nonce-%d", nonce), nil
		},
	})
	provider := &retryTuiCheckoutProvider{ids: []string{"cs_test_tui_original", "cs_test_tui_retry"}}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithCheckoutLinkService(checkoutLinks).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), provider, checkoutLinks, app.PaymentProviderStripe))
	statuses := app.NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)

	first, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-tui-retry", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Retry should create a fresh checkout from the terminal.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentFailed); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	failedView, err := statuses.GetPayment(ctx, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get failed payment: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithCheckoutService(checkout),
		WithPaymentStatusService(statuses),
	)
	m.step = stepSent
	m.applyPaymentStatus(failedView)
	if view := m.View(); !strings.Contains(view, "p retry payment") || !strings.Contains(view, "Press p to create a fresh payment link") {
		t.Fatalf("failed payment view missing retry action: %q", view)
	}

	cmd := updateForTest(t, m, runeKey('p'))
	if cmd == nil {
		t.Fatal("retry key should create a retry command")
	}
	rawMsg := cmd()
	msg, ok := rawMsg.(paymentRetryCreatedMsg)
	if !ok {
		t.Fatalf("retry command returned %T", rawMsg)
	}
	updateForTest(t, m, msg)

	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", provider.calls)
	}
	if len(provider.successURLs) != 2 || !strings.HasPrefix(provider.successURLs[1], "https://stamps.sh/pay/") || !strings.HasSuffix(provider.successURLs[1], "/success") {
		t.Fatalf("retry success url = %#v", provider.successURLs)
	}
	if m.paymentStatus.PaymentIntent.ID == first.StoredPaymentIntent.ID {
		t.Fatalf("retry reused original payment id %s", m.paymentStatus.PaymentIntent.ID)
	}
	if m.paymentStatus.PaymentIntent.ProviderCheckoutSessionID != "cs_test_tui_retry" {
		t.Fatalf("retry checkout session id = %q", m.paymentStatus.PaymentIntent.ProviderCheckoutSessionID)
	}
	if m.shortCheckoutURL() == "" || m.shortCheckoutURL() == first.Presentation.ShortCheckoutURL {
		t.Fatalf("retry short checkout url = %q, first = %q", m.shortCheckoutURL(), first.Presentation.ShortCheckoutURL)
	}
	if !strings.Contains(m.View(), "retry payment ready") {
		t.Fatalf("retry view missing ready status: %q", m.View())
	}
}

func TestCheckoutRetryStatesAreClear(t *testing.T) {
	tests := []struct {
		name     string
		state    app.PaymentStatusState
		status   domain.PaymentIntentStatus
		retry    bool
		headline string
		next     string
	}{
		{name: "failed", state: app.PaymentStatusFailed, status: domain.PaymentIntentFailed, retry: true, headline: "Payment failed.", next: "Retry is not ready in this terminal session."},
		{name: "canceled", state: app.PaymentStatusCanceled, status: domain.PaymentIntentCanceled, retry: true, headline: "Payment canceled.", next: "Retry is not ready in this terminal session."},
		{name: "expired", state: app.PaymentStatusExpired, status: domain.PaymentIntentRequiresAction, retry: true, headline: "Payment link expired.", next: "Retry is not ready in this terminal session."},
		{name: "superseded", state: app.PaymentStatusSuperseded, status: domain.PaymentIntentCanceled, headline: "Payment link superseded.", next: "A newer payment attempt exists for this letter."},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := newTestModel()
			m.step = stepSent
			m.paymentStatus = app.PaymentStatusView{
				State:     tt.state,
				Retryable: tt.retry,
				PaymentIntent: domain.PaymentIntent{
					ID:          domain.PaymentIntentID("pay_" + tt.name),
					Provider:    "stripe",
					Status:      tt.status,
					Currency:    "USD",
					AmountCents: 299,
				},
			}

			view := m.View()
			for _, want := range []string{tt.headline, tt.next} {
				if !strings.Contains(view, want) {
					t.Fatalf("%s retry state missing %q: %q", tt.name, want, view)
				}
			}
		})
	}
}

func TestCheckoutRendersFulfillmentStatusFromReadModel(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_fulfillment_status"})
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-fulfillment-status", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Fulfillment status should render.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	paid, err := store.UpdatePaymentIntentStatus(ctx, review.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded)
	if err != nil {
		t.Fatalf("mark payment paid: %v", err)
	}
	letter, err := store.GetLetter(ctx, paid.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if err := letter.TransitionTo(domain.StatePaymentAuthorized); err != nil {
		t.Fatalf("advance letter: %v", err)
	}
	if _, err := store.SaveLetter(ctx, letter); err != nil {
		t.Fatalf("save paid letter: %v", err)
	}
	fulfillment := app.NewFulfillmentService(store, app.NewFakeFulfillmentProvider())
	if _, err := fulfillment.QueuePaidLetter(ctx, letter.ID); err != nil {
		t.Fatalf("queue fulfillment: %v", err)
	}
	paymentView, err := app.NewPaymentStatusService(store).GetPayment(ctx, paid.ID)
	if err != nil {
		t.Fatalf("get payment status: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithFulfillmentStatusService(fulfillment),
	)
	m.step = stepSent
	cmd := updateForTest(t, m, paymentStatusLoadedMsg{view: paymentView})
	if cmd == nil {
		t.Fatal("payment status load should request fulfillment status")
	}
	rawMsg := cmd()
	msg, ok := rawMsg.(fulfillmentStatusLoadedMsg)
	if !ok {
		t.Fatalf("fulfillment refresh command returned %T", rawMsg)
	}
	updateForTest(t, m, msg)

	view := m.View()
	if !strings.Contains(view, "Mail: queued for mailing") {
		t.Fatalf("checkout view missing fulfillment status: %q", view)
	}
}

func TestCheckoutShowsPaidNotQueuedMailState(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), tuiCheckoutProvider{id: "cs_test_not_queued"})
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-not-queued", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace Hopper",
		Address:  "123 Main St\nArlington, VA 22201",
		Body:     "Paid but not queued.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	paid, err := store.UpdatePaymentIntentStatus(ctx, review.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded)
	if err != nil {
		t.Fatalf("mark payment paid: %v", err)
	}
	letter, err := store.GetLetter(ctx, paid.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if err := letter.TransitionTo(domain.StatePaymentAuthorized); err != nil {
		t.Fatalf("advance letter: %v", err)
	}
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}

	m := newModel(lipgloss.DefaultRenderer(), WithSessionIdentity(app.SessionIdentity{User: user}))
	m.step = stepSent
	updateForTest(t, m, paymentStatusLoadedMsg{view: app.BuildPaymentStatusView(paid, letter)})
	if view := m.View(); !strings.Contains(view, "Mail: mailing not started") || !strings.Contains(view, "Contact support") || !strings.Contains(view, "reference if it does not update") {
		t.Fatalf("paid checkout should show honest unqueued mail state: %q", view)
	}
}

func TestEnterFromReviewPersistsPaymentIntentForIdentifiedUser(t *testing.T) {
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
	previewReference := previewMailReference(m.sendReview.Preview.Artifact)

	updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepSent {
		t.Fatalf("step after enter = %v, want %v", m.step, stepSent)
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
	if view := m.View(); !strings.Contains(view, "Reference: mail_") || strings.Contains(view, "Stored:") || strings.Contains(view, string(m.checkoutReview.StoredPaymentIntent.ID)) {
		t.Fatalf("sent view should show a customer reference, not stored payment id: %q", view)
	}
	if got := m.currentMailReference(); got != previewReference {
		t.Fatalf("mail reference changed after checkout = %q, want preview reference %q", got, previewReference)
	}
}

func TestLaunchPathCheckoutAfterStructuredAddressAutoContinue(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressProvider := &countingTUIAddressProvider{delegate: canonicalNoCommaTUIAddressProvider{}}
	addressValidation := app.NewAddressValidationService(store, addressProvider)
	checkoutLinks := app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "launch-path-checkout-nonce", nil
		},
	})
	payments := &retryTuiCheckoutProvider{ids: []string{"cs_test_launch_path"}}
	checkout := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).
		WithAddressValidationService(addressValidation).
		WithCheckoutLinkService(checkoutLinks).
		WithCheckoutCoordinator(app.NewCheckoutCoordinator(store, app.DefaultPricingPolicy(), payments, checkoutLinks, app.PaymentProviderStripe))
	returnAddresses := app.NewReturnAddressService(store, addressValidation)
	if _, err := returnAddresses.SaveReturnAddress(ctx, user.ID, app.ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "987 Return Rd\nArlington, VA 22201",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	returnReview, err := returnAddresses.ValidateReturnAddressForReview(ctx, user.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	returnView, err := returnAddresses.ApproveReturnAddressValidationForReview(ctx, user.ID, returnReview.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}

	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithReturnAddressService(returnAddresses),
		WithCheckoutService(checkout),
		WithPaymentStatusService(app.NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)),
	)
	m.returnAddressView = returnView
	m.fromName.SetValue("Ada Lovelace")
	m.toName.SetValue("Grace Hopper")
	m.setRecipientAddressString("deliverable\nTest, CA 11111")
	m.body.SetValue("Launch path checkout should survive address auto-standardization.")
	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusRecipientAddressField(recipientFieldZip)

	cmd := updateForTest(t, m, controlKey(tea.KeyTab))
	updateForTest(t, m, runCmdForTest(t, cmd))
	if m.step != stepBody || !m.recipientAddressValidationReady() {
		t.Fatalf("recipient auto-continue = step %v ready=%v status=%q", m.step, m.recipientAddressValidationReady(), m.addressStatus)
	}
	if got := m.recipientAddressString(); got != "1 TELEGRAPH HILL BLVD\nSAN FRANCISCO, CA 94133-3106" {
		t.Fatalf("recipient address after auto-continue = %q, want canonical", got)
	}

	updateForTest(t, m, controlKey(tea.KeyTab))
	if m.step != stepReview {
		t.Fatalf("tab from body = step %v, want review", m.step)
	}
	updateForTest(t, m, controlKey(tea.KeyEnter))

	if m.checkoutStatus != "" {
		t.Fatalf("checkout status = %q, want success", m.checkoutStatus)
	}
	if m.step != stepSent {
		t.Fatalf("enter payment step = %v, want sent", m.step)
	}
	if m.checkoutReview.StoredPaymentIntent.ID == "" {
		t.Fatal("checkout did not create a stored payment intent")
	}
	if payments.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", payments.calls)
	}
	if _, err := store.GetPaymentIntent(ctx, m.checkoutReview.StoredPaymentIntent.ID); err != nil {
		t.Fatalf("get stored payment intent: %v", err)
	}
	if _, err := store.GetCheckoutLinkByPaymentIntent(ctx, m.checkoutReview.StoredPaymentIntent.ID); err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
}

func TestReviewPaymentWithUnresolvedRecipientReturnsToEditableRecipientFields(t *testing.T) {
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	addressValidation := app.NewAddressValidationService(store, addressvalidation.NewFakeProvider())
	m := newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(addressValidation),
		WithCheckoutService(app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider()).WithAddressValidationService(addressValidation)),
	)
	m.fromName.SetValue("Ada Lovelace")
	m.toName.SetValue("Grace Hopper")
	m.setRecipientAddressString("123 Changed St\nArlington, VA 22201")
	m.body.SetValue("Payment should send unresolved addresses back to the editable form.")
	m.step = stepReview
	m.sendReview = m.buildSendReview()

	cmd := updateForTest(t, m, controlKey(tea.KeyEnter))
	if m.step != stepTo || m.recipientField != recipientFieldZip {
		t.Fatalf("unresolved recipient payment gate step=%v field=%d, want recipient ZIP", m.step, m.recipientField)
	}
	if m.checkoutStatus != "check recipient address before payment" {
		t.Fatalf("checkout status = %q", m.checkoutStatus)
	}
	if !m.recipientZip.Focused() {
		t.Fatal("recipient ZIP should be focused and editable")
	}
	if cmd == nil {
		t.Fatal("unresolved recipient gate should refresh validation state")
	}
}

func TestPreviewUsesRenderArtifactMetadata(t *testing.T) {
	m := newTestModel()
	m.step = stepPreview
	fillCompleteDraft(m)

	view := m.View()
	for _, want := range []string{"Letter:", "Pages:", "Words:", "Price:", "Reference: mail_", "Print preview:"} {
		if !strings.Contains(view, want) {
			t.Fatalf("preview missing %q: %q", want, view)
		}
	}
	for _, leak := range []string{"Artifact:", "Format: application/pdf", "Bytes:", "Hash:"} {
		if strings.Contains(view, leak) {
			t.Fatalf("preview should hide technical metadata %q: %q", leak, view)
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
	m.body.SetValue(strings.Join([]string{
		"preview filler 01",
		"preview filler 02",
		"preview filler 03",
		"preview filler 04",
		"preview filler 05",
		"preview filler 06",
		"preview filler 07",
		"preview filler 08",
		"preview filler 09",
		"preview filler 10",
		"Hello from the terminal.",
	}, "\n"))

	if artifact := m.draftPreview().Artifact; artifact.PageCount != 2 || artifact.WrittenPageCount != 1 {
		t.Fatalf("test draft page counts = mailpiece %d written %d, want 2/1", artifact.PageCount, artifact.WrittenPageCount)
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
	if got := m.previewViewportHeight(); got != 4 {
		t.Fatalf("stacked preview viewport height = %d, want 4", got)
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
	if view := m.View(); strings.Contains(view, "ctrl+s review") {
		t.Fatalf("incomplete preview should not expose review action: %q", view)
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
	if m.autosaveStatus != "saved" {
		t.Fatalf("autosave status = %q", m.autosaveStatus)
	}
	if status := m.statusText(); strings.Contains(status, "ctrl+s save") || strings.Contains(status, "saved") || strings.Contains(status, "save draft") || strings.Contains(status, "draft_") || strings.Contains(status, "autosave") {
		t.Fatalf("editing footer should keep draft autosave quiet: %q", status)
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

func newAddressValidationTestModel(t *testing.T) *Model {
	return newAddressValidationTestModelWithProvider(t, nil)
}

func newAddressValidationTestModelWithProvider(t *testing.T, provider addressvalidation.AddressValidationProvider) *Model {
	t.Helper()
	store := memory.NewStore()
	user, err := store.CreateUser(context.Background())
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return newModel(
		lipgloss.DefaultRenderer(),
		WithSessionIdentity(app.SessionIdentity{User: user}),
		WithAddressValidationService(app.NewAddressValidationService(store, provider)),
	)
}

func fillCompleteDraft(m *Model) {
	m.fromName.SetValue("Ada Lovelace")
	m.toName.SetValue("Grace Hopper")
	m.setRecipientAddressString("123 Main St\nArlington, VA 22201")
	m.body.SetValue("Hello from the terminal.")
}

func runCmdForTest(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected command")
	}
	return cmd()
}

func updateForTest(t *testing.T, m *Model, msg tea.Msg) tea.Cmd {
	t.Helper()

	got, cmd := m.Update(msg)
	if got != m {
		t.Fatalf("update returned model %T, want original model pointer", got)
	}
	return cmd
}

func renderThemeProof(t *testing.T, mode tuiThemeMode, darkBackground bool) string {
	t.Helper()
	t.Setenv("SNAILMAIL_TUI_THEME", string(mode))
	renderer := lipgloss.NewRenderer(&bytes.Buffer{})
	renderer.SetColorProfile(termenv.TrueColor)
	renderer.SetHasDarkBackground(darkBackground)

	m := newModel(renderer)
	m.width = 80
	m.height = 24
	fillCompleteDraft(m)
	m.returnAddressStatus = "Address checked"
	m.addressStatus = "Address check unavailable; keep editing or retry"
	m.contactStatus = "Saved Grace Hopper. Address is checked."

	views := []string{m.View()}

	m.step = stepFrom
	m.senderField = senderFieldName
	m.focusForStep()
	views = append(views, m.View())

	m.step = stepTo
	m.recipientField = recipientFieldAddress
	m.focusForStep()
	views = append(views, m.View())

	m.step = stepBody
	m.focusForStep()
	views = append(views, m.View())

	m.sendReview = m.buildSendReview()
	m.step = stepReview
	m.blurInputs()
	views = append(views, m.View())

	m.step = stepSent
	m.paymentStatus = app.PaymentStatusView{State: app.PaymentStatusWaiting}
	views = append(views, m.View())

	m.step = stepAccount
	m.accountSection = accountSectionSettings
	m.accountFocus = accountFocusDashboard
	views = append(views, m.View())

	m.accountSection = accountSectionRecipients
	m.accountFocus = accountFocusRecipientDeleteConfirm
	views = append(views, m.View())

	return strings.Join(views, "\n")
}

func trueColorFG(r, g, b int) string {
	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm", r, g, b)
}

func trueColorBG(r, g, b int) string {
	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm", r, g, b)
}

func focusAccountMenuSection(t *testing.T, m *Model, section accountSection) {
	t.Helper()

	if m.step != stepAccount {
		updateForTest(t, m, runeKey('a'))
	}
	for i := 0; i < 3 && m.accountFocus != accountFocusDashboard; i++ {
		updateForTest(t, m, controlKey(tea.KeyLeft))
	}
	if m.accountFocus != accountFocusDashboard {
		t.Fatalf("account focus = %v, want menu", m.accountFocus)
	}
	for i := 0; i < 5 && m.accountSection != section; i++ {
		updateForTest(t, m, controlKey(tea.KeyDown))
	}
	if m.accountSection != section {
		t.Fatalf("account section = %v, want %v", m.accountSection, section)
	}
}

func openAccountMenuSection(t *testing.T, m *Model, section accountSection) {
	t.Helper()

	focusAccountMenuSection(t, m, section)
	updateForTest(t, m, controlKey(tea.KeyEnter))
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

func assertNoCheckoutPaymentAction(t *testing.T, m *Model) {
	t.Helper()

	status := m.statusText()
	for _, forbidden := range []string{"c checkout", "p payment", "p continue payment", "p retry payment"} {
		if strings.Contains(status, forbidden) {
			t.Fatalf("status should not expose %q: %q", forbidden, status)
		}
	}
	view := m.View()
	for _, forbidden := range []string{"c checkout", "Action: p"} {
		if strings.Contains(view, forbidden) {
			t.Fatalf("view should not expose %q: %q", forbidden, view)
		}
	}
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

type retryTuiCheckoutProvider struct {
	ids         []string
	calls       int
	successURLs []string
	cancelURLs  []string
}

type countingTUIAddressProvider struct {
	delegate    addressvalidation.AddressValidationProvider
	calls       int
	lastRequest addressvalidation.ValidationRequest
}

func (p *countingTUIAddressProvider) ProviderName() string {
	if p.delegate == nil {
		return addressvalidation.ProviderFake
	}
	return p.delegate.ProviderName()
}

func (p *countingTUIAddressProvider) ValidateAddress(ctx context.Context, request addressvalidation.ValidationRequest) (addressvalidation.ValidationResult, error) {
	p.calls++
	p.lastRequest = request
	if p.delegate == nil {
		p.delegate = addressvalidation.NewFakeProvider()
	}
	return p.delegate.ValidateAddress(ctx, request)
}

type canonicalNoCommaTUIAddressProvider struct{}

func (canonicalNoCommaTUIAddressProvider) ProviderName() string {
	return addressvalidation.ProviderLob
}

func (canonicalNoCommaTUIAddressProvider) ValidateAddress(_ context.Context, request addressvalidation.ValidationRequest) (addressvalidation.ValidationResult, error) {
	normalized := domain.NewAddress("1 TELEGRAPH HILL BLVD\nSAN FRANCISCO CA 94133-3106")
	return addressvalidation.ValidationResult{
		NormalizedName:      request.Name,
		NormalizedAddress:   normalized,
		Country:             "US",
		Status:              domain.AddressValidationDeliverable,
		Deliverability:      "deliverable",
		CorrectionRequired:  domain.AddressCorrectionNone,
		Provider:            addressvalidation.ProviderLob,
		ProviderRawStatus:   "deliverable",
		ProviderReferenceID: "us_ver_no_comma",
		Evidence: addressvalidation.AddressValidationEvidence{
			Provider:          addressvalidation.ProviderLob,
			ProviderMode:      "test",
			ProviderFixture:   true,
			Country:           "US",
			Deliverability:    "deliverable",
			ValidAddress:      addressvalidation.EvidenceYes,
			NormalizedName:    request.Name,
			NormalizedAddress: normalized,
		},
		Decision: addressvalidation.ValidationDecision{
			Outcome:               addressvalidation.ValidationDecisionAutoContinue,
			CorrectionClass:       addressvalidation.ValidationCorrectionSafeStandardization,
			ApprovalKind:          addressvalidation.ValidationApprovalAutoStandardized,
			SelectedAddressSource: addressvalidation.ValidationSelectedAddressProviderNormalized,
			Reasons:               []string{"lob_test_fixture_deliverable"},
			EvidenceVersion:       addressvalidation.AddressValidationEvidenceVersion,
		},
		ConfidenceScore: 0.99,
	}, nil
}

type uppercaseNameTUIAddressProvider struct{}

func (uppercaseNameTUIAddressProvider) ProviderName() string {
	return addressvalidation.ProviderLob
}

func (uppercaseNameTUIAddressProvider) ValidateAddress(_ context.Context, request addressvalidation.ValidationRequest) (addressvalidation.ValidationResult, error) {
	normalizedName := strings.ToUpper(request.Name)
	return addressvalidation.ValidationResult{
		NormalizedName:      normalizedName,
		NormalizedAddress:   request.Address,
		Country:             "US",
		Status:              domain.AddressValidationDeliverable,
		Deliverability:      "deliverable",
		CorrectionRequired:  domain.AddressCorrectionNone,
		Provider:            addressvalidation.ProviderLob,
		ProviderRawStatus:   "deliverable",
		ProviderReferenceID: "us_ver_upper_name",
		Evidence: addressvalidation.AddressValidationEvidence{
			Provider:          addressvalidation.ProviderLob,
			ProviderMode:      "test",
			ProviderFixture:   true,
			Country:           "US",
			Deliverability:    "deliverable",
			ValidAddress:      addressvalidation.EvidenceYes,
			NormalizedName:    normalizedName,
			NormalizedAddress: request.Address,
		},
		Decision: addressvalidation.ValidationDecision{
			Outcome:               addressvalidation.ValidationDecisionAutoContinue,
			CorrectionClass:       addressvalidation.ValidationCorrectionSafeStandardization,
			ApprovalKind:          addressvalidation.ValidationApprovalAutoStandardized,
			SelectedAddressSource: addressvalidation.ValidationSelectedAddressProviderNormalized,
			Reasons:               []string{"lob_test_fixture_upper_name"},
			EvidenceVersion:       addressvalidation.AddressValidationEvidenceVersion,
		},
		ConfidenceScore: 0.99,
	}, nil
}

func (p *retryTuiCheckoutProvider) CreatePaymentIntent(_ context.Context, request app.PaymentIntentRequest) (app.PaymentIntent, error) {
	p.calls++
	p.successURLs = append(p.successURLs, request.SuccessURL)
	p.cancelURLs = append(p.cancelURLs, request.CancelURL)
	id := fmt.Sprintf("cs_test_tui_%d", p.calls)
	if len(p.ids) >= p.calls {
		id = p.ids[p.calls-1]
	}
	return app.PaymentIntent{
		ID:                        id,
		Provider:                  app.PaymentProviderStripe,
		ProviderCheckoutSessionID: id,
		ProviderPaymentIntentID:   "pi_" + id,
		CheckoutURL:               "https://checkout.stripe.test/pay/" + id,
		Amount:                    request.Amount,
		Status:                    app.PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}
