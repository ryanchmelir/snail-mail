package postgres

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/storetest"
)

func TestStoreContractPostgres(t *testing.T) {
	databaseURL := os.Getenv("SNAILMAIL_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("set SNAILMAIL_TEST_DATABASE_URL to run Postgres storage contract tests")
	}

	ctx := context.Background()
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatalf("open postgres: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
	})

	migrationsDir := os.Getenv("SNAILMAIL_TEST_MIGRATIONS_DIR")
	if migrationsDir == "" {
		migrationsDir = filepath.Join("..", "..", "..", "migrations")
	}
	if err := RunMigrations(ctx, db, migrationsDir); err != nil {
		t.Fatalf("run migrations: %v", err)
	}

	storetest.Run(t, func(t testing.TB) storage.Store {
		t.Helper()
		if _, err := db.ExecContext(ctx, `
			TRUNCATE payment_events, payment_intents, rendered_artifacts, mail_events, drafts, contacts, address_validations, letters, ssh_identities, invites, users CASCADE
		`); err != nil {
			t.Fatalf("clean postgres test tables: %v", err)
		}
		return NewStore(db)
	})
}
