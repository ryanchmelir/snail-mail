package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/ssh"
	"github.com/charmbracelet/wish"
	"github.com/charmbracelet/wish/activeterm"
	"github.com/charmbracelet/wish/bubbletea"
	"github.com/charmbracelet/wish/logging"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	gossh "golang.org/x/crypto/ssh"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
	pgstore "github.com/ryanchmelir/snail-mail/internal/storage/postgres"
	"github.com/ryanchmelir/snail-mail/internal/tui"
)

func main() {
	_ = godotenv.Load()

	host := envString("SNAILMAIL_HOST", "0.0.0.0")
	port := envInt("SNAILMAIL_PORT", 23234)

	addr := net.JoinHostPort(host, strconv.Itoa(port))

	_ = os.MkdirAll(".ssh", 0o700)

	store, closeStore, storageName, err := setupStore(context.Background())
	if err != nil {
		log.Fatal(err)
	}
	defer closeStore()
	log.Printf("snail-mail storage: %s", storageName)

	identityService := app.NewIdentityService(store)
	draftService := app.NewDraftService(store)
	checkoutService := app.NewPersistentCheckoutService(store, app.DefaultPricingPolicy(), app.NewFakePaymentProvider())
	inviteService := app.NewInviteService(store)
	if err := inviteService.BootstrapCodes(context.Background(), envCSV("SNAILMAIL_INVITE_CODES")); err != nil {
		log.Fatal(err)
	}
	invitePolicy := app.NewInvitePolicy(envBool("SNAILMAIL_REQUIRE_INVITE", false))

	srv, err := wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath(".ssh/snailmail_ed25519"),
		ssh.PublicKeyAuth(func(ctx ssh.Context, key ssh.PublicKey) bool {
			return authorizePublicKey(ctx, store, inviteService, invitePolicy, key)
		}),
		wish.WithMiddleware(
			bubbletea.Middleware(func(s ssh.Session) (tea.Model, []tea.ProgramOption) {
				opts := []tui.Option{
					tui.WithDraftService(draftService),
					tui.WithCheckoutService(checkoutService),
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

func setupStore(ctx context.Context) (storage.Store, func() error, string, error) {
	backend := envString("SNAILMAIL_STORAGE", "")
	databaseURL := envString("SNAILMAIL_DATABASE_URL", envString("DATABASE_URL", ""))
	if backend == "" {
		if databaseURL != "" {
			backend = "postgres"
		} else {
			backend = "memory"
		}
	}

	switch backend {
	case "memory":
		return memory.NewStore(), func() error { return nil }, "memory", nil
	case "postgres":
		if databaseURL == "" {
			return nil, nil, "", errors.New("postgres storage requires SNAILMAIL_DATABASE_URL or DATABASE_URL")
		}
		db, err := sql.Open("pgx", databaseURL)
		if err != nil {
			return nil, nil, "", err
		}
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return nil, nil, "", err
		}
		if envBool("SNAILMAIL_RUN_MIGRATIONS", true) {
			dir := envString("SNAILMAIL_MIGRATIONS_DIR", "migrations")
			if err := pgstore.RunMigrations(ctx, db, dir); err != nil {
				_ = db.Close()
				return nil, nil, "", err
			}
		}
		return pgstore.NewStore(db), db.Close, "postgres", nil
	default:
		return nil, nil, "", fmt.Errorf("unknown SNAILMAIL_STORAGE %q", backend)
	}
}

func sshFingerprint(s ssh.Session) string {
	key := s.PublicKey()
	if key == nil {
		return ""
	}
	return gossh.FingerprintSHA256(key)
}

func envString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func envCSV(key string) []string {
	raw := envString(key, "")
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func envInt(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return fallback
}
