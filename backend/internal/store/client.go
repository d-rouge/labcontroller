package store

import (
	"context"
	"errors"
	"regexp"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

var databaseName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

func ValidDatabaseName(name string) bool {
	return databaseName.MatchString(name) && name != "admin" && name != "config" && name != "local"
}

func Connect(ctx context.Context, uri string, requireSecure bool) (*mongo.Client, error) {
	if uri == "" {
		return nil, errors.New("MONGODB_URI is required")
	}
	cfg := options.Client().ApplyURI(uri).
		SetAppName("LabController").
		SetMaxPoolSize(8).
		SetMinPoolSize(0).
		SetMaxConnIdleTime(30 * time.Second).
		SetServerSelectionTimeout(3 * time.Second).
		SetConnectTimeout(3 * time.Second).
		SetTimeout(3 * time.Second).
		SetReadPreference(readpref.Primary()).
		SetWriteConcern(writeconcern.Majority())
	if err := cfg.Validate(); err != nil {
		return nil, errors.New("invalid MongoDB connection configuration")
	}
	if requireSecure && (cfg.Auth == nil || cfg.Auth.Username == "" ||
		cfg.TLSConfig == nil || cfg.TLSConfig.InsecureSkipVerify) {
		return nil, errors.New("production MongoDB requires authentication and verified TLS")
	}
	client, err := mongo.Connect(cfg)
	if err != nil {
		return nil, errors.New("initialize MongoDB client")
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		disconnect, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
		defer cancel()
		return nil, errors.Join(errors.New("MongoDB primary unavailable"), Close(disconnect, client))
	}
	return client, nil
}

func Close(ctx context.Context, client *mongo.Client) error {
	if err := client.Disconnect(ctx); err != nil {
		return errors.New("disconnect MongoDB client")
	}
	return nil
}
