package store

import (
	"context"
	"time"
)

// AssistantSettings are the AI service that an account uses and its own key, which is encrypted.
type AssistantSettings struct {
	Service, Model string
	DailyQuestions int
	SealedKey      []byte
	UpdatedAt      time.Time
}

// AssistantSettings returns ErrNotFound when the account has chosen no service.
func (s *Store) AssistantSettings(ctx context.Context, ownerID string) (AssistantSettings, error) {
	var settings AssistantSettings
	err := s.pool.QueryRow(ctx, `SELECT service,model,daily_questions,sealed_key,updated_at FROM lab_assistant_settings WHERE owner_id=$1`, ownerID).
		Scan(&settings.Service, &settings.Model, &settings.DailyQuestions, &settings.SealedKey, &settings.UpdatedAt)
	return settings, classify(err)
}

// SaveAssistantSettings replaces the settings. Without a sealed key it keeps the stored one,
// and returns ErrNotFound when that key is missing or belongs to another service.
func (s *Store) SaveAssistantSettings(ctx context.Context, ownerID string, settings AssistantSettings) error {
	if settings.SealedKey != nil {
		_, err := s.pool.Exec(ctx, `INSERT INTO lab_assistant_settings(owner_id,service,model,daily_questions,sealed_key) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (owner_id) DO UPDATE SET service=EXCLUDED.service, model=EXCLUDED.model,
			daily_questions=EXCLUDED.daily_questions, sealed_key=EXCLUDED.sealed_key, updated_at=now()`,
			ownerID, settings.Service, settings.Model, settings.DailyQuestions, settings.SealedKey)
		return err
	}
	tag, err := s.pool.Exec(ctx, `UPDATE lab_assistant_settings SET model=$3, daily_questions=$4, updated_at=now() WHERE owner_id=$1 AND service=$2`,
		ownerID, settings.Service, settings.Model, settings.DailyQuestions)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAssistantSettings also succeeds when there is nothing to delete.
func (s *Store) DeleteAssistantSettings(ctx context.Context, ownerID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM lab_assistant_settings WHERE owner_id=$1`, ownerID)
	return err
}
