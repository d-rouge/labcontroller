package store

import (
	"context"
	"errors"
	"fmt"
)

// migrations are applied in order. The index plus one is the schema version.
// Released entries must not change: append a new one instead.
var migrations = []string{
	`CREATE TABLE lab_accounts (id text PRIMARY KEY, username text NOT NULL UNIQUE, password_version integer NOT NULL, password_salt bytea NOT NULL, password_hash bytea NOT NULL);
CREATE TABLE lab_sessions (digest bytea PRIMARY KEY, account_id text NOT NULL, scope text NOT NULL, idle_expires_at timestamptz NOT NULL, absolute_expires_at timestamptz NOT NULL);
CREATE INDEX lab_sessions_expiry ON lab_sessions (idle_expires_at)`,

	// Accounts that own bots cannot be deleted: suspend them instead.
	`ALTER TABLE lab_accounts
	ADD COLUMN role text NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
	ADD COLUMN active boolean NOT NULL DEFAULT true;
CREATE TABLE lab_bots (
	id text PRIMARY KEY,
	owner_id text NOT NULL REFERENCES lab_accounts (id) ON DELETE RESTRICT,
	revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
	name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
	mode text NOT NULL CHECK (mode IN ('paper')),
	market text NOT NULL CHECK (market <> ''),
	capital_usd numeric(14,2) NOT NULL CHECK (capital_usd > 0),
	strategy jsonb NOT NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX lab_bots_owner ON lab_bots (owner_id, created_at, id)`,

	// Bots saved before this version get cautious limits. The default is then dropped, so new bots must state theirs.
	`ALTER TABLE lab_bots ADD COLUMN risk jsonb NOT NULL
	DEFAULT '{"riskPerTrade":0.005,"maxDailyLoss":0.02,"maxDrawdown":0.05,"maxDailyTrades":4,"leverage":1}';
ALTER TABLE lab_bots ALTER COLUMN risk DROP DEFAULT`,

	// The bot reference includes the owner, so a note cannot point to another account's bot.
	// Notes outlive the bot they are about.
	`ALTER TABLE lab_bots ADD CONSTRAINT lab_bots_id_owner UNIQUE (id, owner_id);
CREATE TABLE lab_journal_entries (
	id text PRIMARY KEY,
	owner_id text NOT NULL REFERENCES lab_accounts (id) ON DELETE RESTRICT,
	revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
	day date NOT NULL,
	title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 120),
	body text NOT NULL CHECK (char_length(body) <= 10000),
	tags text[] NOT NULL CHECK (cardinality(tags) <= 10),
	bot_id text,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT lab_journal_entries_bot FOREIGN KEY (bot_id, owner_id) REFERENCES lab_bots (id, owner_id) ON DELETE SET NULL (bot_id)
);
CREATE INDEX lab_journal_entries_owner ON lab_journal_entries (owner_id, day, created_at, id)`,

	// Trades live in the execution plane, so nothing here checks that this one exists.
	// It identifies a trade only together with bot_id: queries ignore it once the bot is gone.
	`ALTER TABLE lab_journal_entries ADD COLUMN trade_id text CHECK (char_length(trade_id) BETWEEN 1 AND 128)`,

	// Each account pays with its own key, sealed with a secret that the database does not hold. The key goes away with the account.
	`CREATE TABLE lab_assistant_settings (
	owner_id text PRIMARY KEY REFERENCES lab_accounts (id) ON DELETE CASCADE,
	service text NOT NULL CHECK (service <> ''),
	model text NOT NULL CHECK (model <> ''),
	sealed_key bytea NOT NULL CHECK (octet_length(sealed_key) BETWEEN 29 AND 1024),
	daily_questions integer NOT NULL CHECK (daily_questions BETWEEN 1 AND 1000),
	updated_at timestamptz NOT NULL DEFAULT now()
)`,

	// The account and the key live in the execution plane, so these are references that nothing here can check.
	`ALTER TABLE lab_bots DROP CONSTRAINT lab_bots_mode_check;
ALTER TABLE lab_bots ADD CONSTRAINT lab_bots_mode_check CHECK (mode IN ('paper','testnet'));
ALTER TABLE lab_bots ADD COLUMN exchange_account_id text CHECK (exchange_account_id <> '');
ALTER TABLE lab_bots ADD COLUMN exchange_key_id text CHECK (exchange_key_id <> '');
ALTER TABLE lab_bots ADD CONSTRAINT lab_bots_exchange CHECK (
	(mode = 'testnet') = (exchange_account_id IS NOT NULL) AND (mode = 'testnet') = (exchange_key_id IS NOT NULL))`,
}

// Migrate applies the pending versions atomically. Call with a dedicated migration role.
func (s *Store) Migrate(ctx context.Context) error { return s.migrate(ctx, migrations) }

func (s *Store) migrate(ctx context.Context, steps []string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin migration: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(735112037)`); err != nil {
		return fmt.Errorf("lock migration: %w", err)
	}
	if _, err = tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS lab_schema_migrations (version integer PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return fmt.Errorf("create migration table: %w", err)
	}
	var current int
	if err = tx.QueryRow(ctx, `SELECT COALESCE(max(version),0) FROM lab_schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if current < 0 || current > len(steps) {
		return errors.New("database schema is newer than this application")
	}
	for i, step := range steps[current:] {
		version := current + i + 1
		if _, err = tx.Exec(ctx, step); err != nil {
			return fmt.Errorf("apply migration %d: %w", version, err)
		}
		if _, err = tx.Exec(ctx, `INSERT INTO lab_schema_migrations(version) VALUES ($1)`, version); err != nil {
			return fmt.Errorf("record migration %d: %w", version, err)
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit migration: %w", err)
	}
	return nil
}

func (s *Store) CheckSchema(ctx context.Context) error {
	var version int
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(max(version),0) FROM lab_schema_migrations`).Scan(&version); err != nil {
		return fmt.Errorf("read schema version: %w", err)
	}
	if version != len(migrations) {
		return errors.New("unsupported schema version")
	}
	var complete bool
	err := s.pool.QueryRow(ctx, `SELECT
		to_regclass('lab_accounts') IS NOT NULL AND
		to_regclass('lab_sessions') IS NOT NULL AND
		to_regclass('lab_sessions_expiry') IS NOT NULL AND
		to_regclass('lab_bots') IS NOT NULL AND
		to_regclass('lab_bots_owner') IS NOT NULL AND
		to_regclass('lab_journal_entries') IS NOT NULL AND
		to_regclass('lab_journal_entries_owner') IS NOT NULL AND
		to_regclass('lab_assistant_settings') IS NOT NULL`).Scan(&complete)
	if err != nil {
		return fmt.Errorf("check schema tables: %w", err)
	}
	if !complete {
		return errors.New("database schema is incomplete")
	}
	return nil
}
