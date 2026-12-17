package store

import (
	"bytes"
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type indexDefinition struct {
	collection *mongo.Collection
	name       string
	keys       bson.D
	unique     bool
	ttl        bool
}

// authIndexesV2 defines the indexes for the local-account authentication schema.
func (s *Store) authIndexesV2() []indexDefinition {
	return []indexDefinition{
		{collection: s.accounts, name: "username", keys: bson.D{{Key: "username", Value: 1}}, unique: true},
		{collection: s.sessions, name: "session_digest", keys: bson.D{{Key: "digest", Value: 1}}, unique: true},
		{collection: s.sessions, name: "session_expiration", keys: bson.D{{Key: "idleExpiresAt", Value: 1}}, ttl: true},
	}
}

func (s *Store) Migrate(ctx context.Context) error {
	for _, index := range s.authIndexesV2() {
		opts := options.Index().SetName(index.name).SetUnique(index.unique)
		if index.ttl {
			opts.SetExpireAfterSeconds(0)
		}
		if _, err := index.collection.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: index.keys, Options: opts}); err != nil {
			return fmt.Errorf("create authentication index %s: %w", index.name, err)
		}
	}
	return nil
}

func (s *Store) CheckSchema(ctx context.Context) error {
	for _, index := range s.authIndexesV2() {
		specs, err := index.collection.Indexes().ListSpecifications(ctx)
		if err != nil {
			return fmt.Errorf("read authentication indexes for %s: %w", index.collection.Name(), err)
		}
		keys, err := bson.Marshal(index.keys)
		if err != nil {
			return fmt.Errorf("encode authentication index %s: %w", index.name, err)
		}
		valid := false
		for _, spec := range specs {
			unique := spec.Unique != nil && *spec.Unique
			ttl := spec.ExpireAfterSeconds
			if spec.Name == index.name && bytes.Equal(spec.KeysDocument, keys) && unique == index.unique &&
				((index.ttl && ttl != nil && *ttl == 0) || (!index.ttl && ttl == nil)) {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("missing or incompatible authentication index %s", index.name)
		}
	}
	return nil
}
