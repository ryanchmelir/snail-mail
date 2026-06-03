package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/api"
	"github.com/ryanchmelir/snail-mail/internal/app"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
)

func main() {
	_ = runtimecfg.LoadEnv()

	host := runtimecfg.String("SNAILMAIL_API_HOST", "127.0.0.1")
	port := runtimecfg.Int("SNAILMAIL_API_PORT", 23235)
	addr := net.JoinHostPort(host, strconv.Itoa(port))

	store, err := runtimecfg.OpenStore(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	log.Printf("snail-mail api storage: %s", store.Name)

	checkoutLinkConfig, err := runtimecfg.CheckoutLinkConfigFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	checkoutLinkService := app.NewCheckoutLinkService(store.Store, checkoutLinkConfig)
	paymentReadModel, paymentReadModelName, err := runtimecfg.PaymentReadModelFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail payment read model: %s", paymentReadModelName)
	fulfillmentProvider, fulfillmentProviderName, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail fulfillment queue provider: %s", fulfillmentProviderName)
	srv := &http.Server{
		Addr: addr,
		Handler: api.NewHandler(store.Store, api.Options{
			StripeWebhookSecret:          runtimecfg.String("STRIPE_WEBHOOK_SECRET", ""),
			LobWebhookSecret:             runtimecfg.String("LOB_WEBHOOK_SECRET", ""),
			CheckoutLinks:                checkoutLinkService,
			PaymentReadModel:             paymentReadModel,
			FulfillmentProvider:          fulfillmentProvider,
			FulfillmentAlertWebhookToken: runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN", ""),
		}),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("snail-mail api listening on http://%s", addr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		fmt.Println("\napi bye")
	case err := <-errCh:
		log.Fatal(err)
	}
}
