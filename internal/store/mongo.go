package store

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	"github.com/yourorg/url-shortener/internal/apierrors"
)

// MongoDatastore is a MongoDB-backed implementation of Datastore.
type MongoDatastore struct {
	collection *mongo.Collection
}

// NewMongoDatastore returns a new MongoDatastore backed by the given collection.
func NewMongoDatastore(collection *mongo.Collection) Datastore {
	return &MongoDatastore{collection: collection}
}

// FindByURL returns the mapping for a given original URL, or nil if not found.
func (s *MongoDatastore) FindByURL(ctx context.Context, url string) (*Mapping, error) {
	var m Mapping
	err := s.collection.FindOne(ctx, bson.M{"original_url": url}).Decode(&m)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, &apierrors.StorageError{Cause: err}
	}
	return &m, nil
}

// FindByCode returns the mapping for a given short code, or nil if not found.
func (s *MongoDatastore) FindByCode(ctx context.Context, code string) (*Mapping, error) {
	var m Mapping
	err := s.collection.FindOne(ctx, bson.M{"short_code": code}).Decode(&m)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return nil, nil
		}
		return nil, &apierrors.StorageError{Cause: err}
	}
	return &m, nil
}

// Insert persists a new mapping.
// Returns *apierrors.StorageError on any persistence failure, including duplicate-key errors.
func (s *MongoDatastore) Insert(ctx context.Context, mapping *Mapping) error {
	_, err := s.collection.InsertOne(ctx, mapping)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return &apierrors.StorageError{Cause: err}
		}
		return &apierrors.StorageError{Cause: err}
	}
	return nil
}

// IsCodeAvailable returns true iff no mapping uses the given short code.
func (s *MongoDatastore) IsCodeAvailable(ctx context.Context, code string) (bool, error) {
	count, err := s.collection.CountDocuments(ctx, bson.M{"short_code": code})
	if err != nil {
		return false, &apierrors.StorageError{Cause: err}
	}
	return count == 0, nil
}
