package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/d-rouge/labcontroller/internal/bots"
	"github.com/jackc/pgx/v5"
)

// ErrRevisionConflict reports an update based on an outdated copy.
var ErrRevisionConflict = errors.New("resource changed since it was read")

const botColumns = `id,owner_id,revision,name,mode,market,capital_usd::text,strategy,risk,exchange_account_id,exchange_key_id,created_at,updated_at`

func scanBot(row pgx.Row) (bots.Bot, error) {
	var b bots.Bot
	var accountID, keyID *string
	err := row.Scan(&b.ID, &b.OwnerID, &b.Revision, &b.Settings.Name, &b.Settings.Mode, &b.Settings.Market,
		&b.Settings.CapitalUSD, &b.Settings.Strategy, &b.Settings.Risk, &accountID, &keyID, &b.CreatedAt, &b.UpdatedAt)
	if accountID != nil && keyID != nil {
		b.Settings.Exchange = &bots.Exchange{AccountID: *accountID, KeyID: *keyID}
	}
	return b, classify(err)
}

// exchangeColumns are null for paper bots.
func exchangeColumns(exchange *bots.Exchange) (accountID, keyID *string) {
	if exchange == nil {
		return nil, nil
	}
	return &exchange.AccountID, &exchange.KeyID
}

// Every bot query takes the owner, so a caller can only reach its own rows.

func (s *Store) CreateBot(ctx context.Context, ownerID string, settings bots.Settings) (bots.Bot, error) {
	id, err := newID()
	if err != nil {
		return bots.Bot{}, fmt.Errorf("generate bot ID: %w", err)
	}
	accountID, keyID := exchangeColumns(settings.Exchange)
	return scanBot(s.pool.QueryRow(ctx, `INSERT INTO lab_bots(id,owner_id,name,mode,market,capital_usd,strategy,risk,exchange_account_id,exchange_key_id)
		VALUES ($1,$2,$3,$4,$5,$6::text::numeric,$7,$8,$9,$10) RETURNING `+botColumns,
		id, ownerID, settings.Name, settings.Mode, settings.Market, settings.CapitalUSD, settings.Strategy, settings.Risk, accountID, keyID))
}

func (s *Store) Bot(ctx context.Context, ownerID, id string) (bots.Bot, error) {
	return scanBot(s.pool.QueryRow(ctx, `SELECT `+botColumns+` FROM lab_bots WHERE id=$1 AND owner_id=$2`, id, ownerID))
}

// ListBots returns up to limit bots that follow the bot named by after, or the first ones when it is empty.
func (s *Store) ListBots(ctx context.Context, ownerID, after string, limit int) ([]bots.Bot, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+botColumns+` FROM lab_bots
		WHERE owner_id=$1 AND ($2='' OR (created_at,id) > (SELECT created_at,id FROM lab_bots WHERE id=$2 AND owner_id=$1))
		ORDER BY created_at,id LIMIT $3`, ownerID, after, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (bots.Bot, error) { return scanBot(row) })
}

// UpdateBot replaces the settings if revision is still the stored one.
func (s *Store) UpdateBot(ctx context.Context, ownerID, id string, revision int64, settings bots.Settings) (bots.Bot, error) {
	accountID, keyID := exchangeColumns(settings.Exchange)
	b, err := scanBot(s.pool.QueryRow(ctx, `UPDATE lab_bots
		SET name=$4, mode=$5, market=$6, capital_usd=$7::text::numeric, strategy=$8, risk=$9,
			exchange_account_id=$10, exchange_key_id=$11, revision=revision+1, updated_at=now()
		WHERE id=$1 AND owner_id=$2 AND revision=$3 RETURNING `+botColumns,
		id, ownerID, revision, settings.Name, settings.Mode, settings.Market, settings.CapitalUSD, settings.Strategy, settings.Risk, accountID, keyID))
	if !errors.Is(err, ErrNotFound) {
		return b, err
	}
	if _, err := s.Bot(ctx, ownerID, id); err != nil {
		return bots.Bot{}, err
	}
	return bots.Bot{}, ErrRevisionConflict
}
