package store

import (
	"context"
	"errors"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	Accounts = "local_accounts"
	Sessions = "sessions"
)

var (
	ErrNotFound      = errors.New("authentication record not found")
	ErrAccountExists = errors.New("local account already exists")
)

type Store struct {
	accounts *mongo.Collection
	sessions *mongo.Collection
}

func New(db *mongo.Database) *Store {
	return &Store{
		accounts: db.Collection(Accounts),
		sessions: db.Collection(Sessions),
	}
}

type Account struct {
	ID       bson.ObjectID `bson:"_id"`
	Username string        `bson:"username"`
	Password PasswordHash  `bson:"password"`
}

type PasswordHash struct {
	Version int    `bson:"version"`
	Salt    []byte `bson:"salt"`
	Key     []byte `bson:"hash"`
}

type Session struct {
	Digest            []byte        `bson:"digest"`
	AccountID         bson.ObjectID `bson:"accountId"`
	Scope             string        `bson:"scope"`
	IdleExpiresAt     time.Time     `bson:"idleExpiresAt"`
	AbsoluteExpiresAt time.Time     `bson:"absoluteExpiresAt"`
}

func (s *Store) CreateAccount(ctx context.Context, username string, password PasswordHash) error {
	_, err := s.accounts.InsertOne(ctx, Account{
		ID: bson.NewObjectID(), Username: username, Password: password,
	})
	if mongo.IsDuplicateKeyError(err) {
		return ErrAccountExists
	}
	return err
}

func (s *Store) AccountByUsername(ctx context.Context, username string) (Account, error) {
	var account Account
	err := s.accounts.FindOne(ctx, bson.M{"username": username}).Decode(&account)
	return account, classify(err)
}

func (s *Store) AccountUsername(ctx context.Context, id bson.ObjectID) (string, error) {
	var account Account
	err := s.accounts.FindOne(ctx, bson.M{"_id": id},
		options.FindOne().SetProjection(bson.M{"username": 1})).Decode(&account)
	return account.Username, classify(err)
}

func (s *Store) RotateSession(ctx context.Context, previous []byte, session Session) error {
	if previous != nil {
		// Replacing the document switches the bearer digest and identity in a single write.
		result, err := s.sessions.ReplaceOne(ctx, bson.M{"digest": previous}, session)
		if err != nil || result.MatchedCount > 0 {
			return err
		}
	}
	_, err := s.sessions.InsertOne(ctx, session)
	return err
}

func (s *Store) TouchSession(ctx context.Context, digest []byte, idle time.Duration) (Session, error) {
	filter := bson.M{
		"digest":    digest,
		"accountId": bson.M{"$type": "objectId"},
		"$expr": bson.M{"$and": bson.A{
			bson.M{"$gt": bson.A{"$idleExpiresAt", "$$NOW"}},
			bson.M{"$gt": bson.A{"$absoluteExpiresAt", "$$NOW"}},
		}},
	}
	nextIdle := bson.M{"$add": bson.A{"$$NOW", idle.Milliseconds()}}
	update := mongo.Pipeline{bson.D{{Key: "$set", Value: bson.M{
		"idleExpiresAt": bson.M{"$min": bson.A{"$absoluteExpiresAt", nextIdle}},
	}}}}
	var session Session
	err := s.sessions.FindOneAndUpdate(ctx, filter, update,
		options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&session)
	return session, classify(err)
}

func (s *Store) DeleteSession(ctx context.Context, digest []byte) error {
	_, err := s.sessions.DeleteOne(ctx, bson.M{"digest": digest})
	return err
}

func classify(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return ErrNotFound
	}
	return err
}
