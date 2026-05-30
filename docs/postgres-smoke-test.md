# Postgres Smoke Test

Use this to exercise the durable storage path locally.

## Start Postgres

```bash
docker compose up -d postgres
```

The local database URL is:

```text
postgres://snailmail:snailmail@localhost:54329/snailmail?sslmode=disable
```

## Run Storage Contract Tests

These tests run the same storage behavior suite used by the memory store. They
truncate the application tables in the configured test database, so use a local
or disposable database only.

```bash
SNAILMAIL_TEST_DATABASE_URL='postgres://snailmail:snailmail@localhost:54329/snailmail?sslmode=disable' \
  go test ./internal/storage/postgres
```

## Run The SSH App Against Postgres

```bash
SNAILMAIL_STORAGE=postgres \
SNAILMAIL_DATABASE_URL='postgres://snailmail:snailmail@localhost:54329/snailmail?sslmode=disable' \
SNAILMAIL_REQUIRE_INVITE=true \
SNAILMAIL_INVITE_CODES=abc123 \
  go run .
```

Then connect:

```bash
ssh -p 23234 invite-abc123@localhost
```

After the first successful login, the access code is claimed and that SSH key
can reconnect without the code username.
