package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/d-rouge/labcontroller/internal/journal"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrBotNotOwned reports a note about a bot that is missing or belongs to another account.
var ErrBotNotOwned = errors.New("journal bot does not belong to the owner")

const entryQuery = `SELECT e.id,e.owner_id,e.revision,e.day,e.title,e.body,e.tags,COALESCE(e.bot_id,''),COALESCE(b.name,''),CASE WHEN e.bot_id IS NULL THEN '' ELSE COALESCE(e.trade_id,'') END,e.created_at,e.updated_at
	FROM %s e LEFT JOIN lab_bots b ON b.id=e.bot_id AND b.owner_id=e.owner_id`

func scanEntry(row pgx.Row) (journal.Entry, error) {
	var e journal.Entry
	err := row.Scan(&e.ID, &e.OwnerID, &e.Revision, &e.Content.Day, &e.Content.Title, &e.Content.Text, &e.Content.Tags,
		&e.Content.BotID, &e.BotName, &e.Content.TradeID, &e.CreatedAt, &e.UpdatedAt)
	var pgerr *pgconn.PgError
	if errors.As(err, &pgerr) && pgerr.ConstraintName == "lab_journal_entries_bot" {
		return journal.Entry{}, ErrBotNotOwned
	}
	return e, classify(err)
}

// Every journal query takes the owner, so a caller can only reach its own rows.

func (s *Store) CreateJournalEntry(ctx context.Context, ownerID string, c journal.Content) (journal.Entry, error) {
	id, err := newID()
	if err != nil {
		return journal.Entry{}, fmt.Errorf("generate journal entry ID: %w", err)
	}
	return scanEntry(s.pool.QueryRow(ctx, `WITH saved AS (
		INSERT INTO lab_journal_entries(id,owner_id,day,title,body,tags,bot_id,trade_id)
		VALUES ($1,$2,$3,$4,$5,$6,NULLIF($7,''),NULLIF($8,'')) RETURNING *) `+fmt.Sprintf(entryQuery, "saved"),
		id, ownerID, c.Day, c.Title, c.Text, c.Tags, c.BotID, c.TradeID))
}

func (s *Store) JournalEntry(ctx context.Context, ownerID, id string) (journal.Entry, error) {
	return scanEntry(s.pool.QueryRow(ctx, fmt.Sprintf(entryQuery, "lab_journal_entries")+` WHERE e.id=$1 AND e.owner_id=$2`, id, ownerID))
}

// ListJournalEntries returns up to limit matching notes that follow the one named by after, or the first ones when it is empty.
func (s *Store) ListJournalEntries(ctx context.Context, ownerID string, filter journal.Filter, after string, limit int) ([]journal.Summary, error) {
	rows, err := s.pool.Query(ctx, `SELECT e.id,e.day,e.title,left(e.body,280),e.tags,COALESCE(e.bot_id,''),COALESCE(b.name,''),CASE WHEN e.bot_id IS NULL THEN '' ELSE COALESCE(e.trade_id,'') END
		FROM lab_journal_entries e LEFT JOIN lab_bots b ON b.id=e.bot_id AND b.owner_id=e.owner_id
		WHERE e.owner_id=$1
		AND ($2='' OR (e.day,e.created_at,e.id) < (SELECT day,created_at,id FROM lab_journal_entries WHERE id=$2 AND owner_id=$1))
		AND ($3='' OR strpos(lower(e.title),lower($3))>0 OR strpos(lower(e.body),lower($3))>0)
		AND ($4='' OR $4=ANY(e.tags))
		AND ($5='' OR e.bot_id=$5)
		AND ($6='' OR (e.trade_id=$6 AND e.bot_id IS NOT NULL))
		AND ($7::date IS NULL OR e.day>=$7)
		AND ($8::date IS NULL OR e.day<=$8)
		ORDER BY e.day DESC,e.created_at DESC,e.id DESC LIMIT $9`,
		ownerID, after, filter.Text, filter.Tag, filter.BotID, filter.TradeID, filter.From, filter.To, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (journal.Summary, error) {
		var e journal.Summary
		err := row.Scan(&e.ID, &e.Day, &e.Title, &e.Excerpt, &e.Tags, &e.BotID, &e.BotName, &e.TradeID)
		return e, err
	})
}

// UpdateJournalEntry replaces the content if revision is still the stored one.
func (s *Store) UpdateJournalEntry(ctx context.Context, ownerID, id string, revision int64, c journal.Content) (journal.Entry, error) {
	e, err := scanEntry(s.pool.QueryRow(ctx, `WITH saved AS (
		UPDATE lab_journal_entries SET day=$4, title=$5, body=$6, tags=$7, bot_id=NULLIF($8,''), trade_id=NULLIF($9,''), revision=revision+1, updated_at=now()
		WHERE id=$1 AND owner_id=$2 AND revision=$3 RETURNING *) `+fmt.Sprintf(entryQuery, "saved"),
		id, ownerID, revision, c.Day, c.Title, c.Text, c.Tags, c.BotID, c.TradeID))
	if !errors.Is(err, ErrNotFound) {
		return e, err
	}
	if _, err := s.JournalEntry(ctx, ownerID, id); err != nil {
		return journal.Entry{}, err
	}
	return journal.Entry{}, ErrRevisionConflict
}

func (s *Store) DeleteJournalEntry(ctx context.Context, ownerID, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM lab_journal_entries WHERE id=$1 AND owner_id=$2`, id, ownerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
