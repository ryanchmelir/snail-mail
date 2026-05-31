package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/activeterm"
	"github.com/charmbracelet/wish/bubbletea"
	"github.com/charmbracelet/wish/logging"
	gossh "golang.org/x/crypto/ssh"

	"github.com/ryanchmelir/snail-mail/internal/app"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/tui"
)

func main() {
	_ = runtimecfg.LoadEnv()

	host := runtimecfg.String("SNAILMAIL_HOST", "0.0.0.0")
	port := runtimecfg.Int("SNAILMAIL_PORT", 23234)

	addr := net.JoinHostPort(host, strconv.Itoa(port))

	_ = os.MkdirAll(".ssh", 0o700)

	store, err := runtimecfg.OpenStore(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	log.Printf("snail-mail storage: %s", store.Name)

	payments, paymentName, err := runtimecfg.PaymentProviderFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail payments: %s", paymentName)
	paymentReadModel, paymentReadModelName, err := runtimecfg.PaymentReadModelFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail payment read model: %s", paymentReadModelName)

	addressProvider, addressProviderName, err := runtimecfg.AddressValidationProviderFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail address validation: %s", addressProviderName)

	identityService := app.NewIdentityService(store.Store)
	draftService := app.NewDraftService(store.Store)
	contactService := app.NewContactService(store.Store)
	addressValidationService := app.NewAddressValidationService(store.Store, addressProvider)
	returnAddressService := app.NewReturnAddressService(store.Store, addressValidationService)
	checkoutLinkConfig, err := runtimecfg.CheckoutLinkConfigFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	checkoutLinkService := app.NewCheckoutLinkService(store.Store, checkoutLinkConfig)
	paymentStatusService := app.NewPaymentStatusServiceWithCheckoutLinks(store.Store, checkoutLinkService).
		WithReadModel(paymentReadModel)
	fulfillmentStatusService := app.NewFulfillmentService(store.Store, nil)
	checkoutService := app.NewPersistentCheckoutService(store.Store, app.DefaultPricingPolicy(), payments).
		WithCheckoutLinkService(checkoutLinkService).
		WithAddressValidationService(addressValidationService)
	if paymentName == app.PaymentProviderStripe {
		checkoutService.WithCheckoutCoordinator(app.NewCheckoutCoordinator(store.Store, app.DefaultPricingPolicy(), payments, checkoutLinkService, paymentName))
	}
	inviteService := app.NewInviteService(store.Store)
	if err := inviteService.BootstrapCodes(context.Background(), runtimecfg.CSV("SNAILMAIL_INVITE_CODES")); err != nil {
		log.Fatal(err)
	}
	invitePolicy := app.NewInvitePolicy(runtimecfg.Bool("SNAILMAIL_REQUIRE_INVITE", false))

	srv, err := wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath(".ssh/snailmail_ed25519"),
		ssh.PublicKeyAuth(func(ctx ssh.Context, key ssh.PublicKey) bool {
			return authorizePublicKey(ctx, store.Store, inviteService, invitePolicy, key)
		}),
		wish.WithMiddleware(
			bubbletea.Middleware(func(s ssh.Session) (tea.Model, []tea.ProgramOption) {
				opts := []tui.Option{
					tui.WithDraftService(draftService),
					tui.WithCheckoutService(checkoutService),
					tui.WithContactService(contactService),
					tui.WithReturnAddressService(returnAddressService),
					tui.WithAddressValidationService(addressValidationService),
					tui.WithPaymentStatusService(paymentStatusService),
					tui.WithFulfillmentStatusService(fulfillmentStatusService),
				}
				inviteCode := ""
				if invitePolicy.Required {
					inviteCode = app.InviteCodeFromSSHUser(s.User())
				}
				identity, err := identityService.ResolveSSHUserWithInvite(s.Context(), sshFingerprint(s), inviteCode)
				if err != nil {
					log.Printf("ssh identity unavailable: %v", err)
				} else {
					opts = append(opts, tui.WithSessionIdentity(identity))
				}
				return tui.NewModel(s, opts...), []tea.ProgramOption{tea.WithAltScreen()}
			}),
			activeterm.Middleware(),
			logging.Middleware(),
		),
	)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("snail-mail listening on ssh %s", addr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		fmt.Println("\nbye")
	case err := <-errCh:
		log.Fatal(err)
	}
}

func authorizePublicKey(ctx ssh.Context, store storage.Store, inviteService *app.InviteService, invitePolicy app.InvitePolicy, key ssh.PublicKey) bool {
	if key == nil {
		return false
	}
	if !invitePolicy.Required {
		return true
	}

	fingerprint := gossh.FingerprintSHA256(key)
	_, err := store.GetUserBySSHFingerprint(ctx, fingerprint)
	if err == nil {
		return true
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		log.Printf("ssh auth rejected after identity lookup failure: %v", err)
		return false
	}
	if invitePolicy.AllowsUser(ctx.User()) && inviteService.AvailableForSSHUser(ctx, ctx.User()) {
		return true
	}

	log.Printf("ssh auth rejected: invite required for %s", fingerprint)
	return false
}

func sshFingerprint(s ssh.Session) string {
	key := s.PublicKey()
	if key == nil {
		return ""
	}
	return gossh.FingerprintSHA256(key)
}
