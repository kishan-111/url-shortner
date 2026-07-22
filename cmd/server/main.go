package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/yourorg/url-shortener/internal/api"
	"github.com/yourorg/url-shortener/internal/codegen"
	"github.com/yourorg/url-shortener/internal/service"
	"github.com/yourorg/url-shortener/internal/store"
	"github.com/yourorg/url-shortener/internal/validator"
)

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	mongoURI := getEnv("MONGO_URI", "mongodb://localhost:27017")
	mongoDB := getEnv("MONGO_DB", "urlshortener")
	mongoCollection := getEnv("MONGO_COLLECTION", "mappings")
	baseURL := getEnv("BASE_URL", "http://localhost:8080")
	port := getEnv("PORT", "8080")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Connect to MongoDB.
	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		slog.Error("failed to connect to MongoDB", "error", err)
		os.Exit(1)
	}
	defer func() {
		disconnectCtx, disconnectCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer disconnectCancel()
		if err := client.Disconnect(disconnectCtx); err != nil {
			slog.Error("error disconnecting from MongoDB", "error", err)
		}
	}()

	// Ping to verify connection.
	if err := client.Ping(ctx, nil); err != nil {
		slog.Error("failed to ping MongoDB", "error", err)
		os.Exit(1)
	}

	collection := client.Database(mongoDB).Collection(mongoCollection)

	// Ensure indexes.
	if err := store.EnsureIndexes(ctx, collection); err != nil {
		slog.Error("failed to ensure indexes", "error", err)
		os.Exit(1)
	}

	// Wire dependencies.
	datastore := store.NewMongoDatastore(collection)
	gen := codegen.New(10)
	svc := service.New(datastore, gen)
	val := validator.New()

	h := &api.Handlers{
		Service:   svc,
		Validator: val,
		BaseURL:   baseURL,
	}

	router := api.NewRouter(h)

	slog.Info("starting url-shortener", "port", port, "base_url", baseURL)
	if err := http.ListenAndServe(":"+port, router); err != nil {
		slog.Error("server error", "error", err)
		os.Exit(1)
	}
}
