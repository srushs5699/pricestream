package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/cors"

	"github.com/srushti/pricestream/internal/consumer"
	"github.com/srushti/pricestream/internal/dynamo"
	gql "github.com/srushti/pricestream/internal/graphql"
	"github.com/srushti/pricestream/internal/graphql/store"
	"github.com/srushti/pricestream/internal/ingestor"
)

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// ── Redis ──────────────────────────────────────────────────────────────────
	redisAddr := os.Getenv("REDIS_URL")
	if redisAddr == "" {
		redisAddr = "redis:6379"
	}
	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	if err := waitForRedis(ctx, rdb); err != nil {
		fmt.Printf("[main] Redis not ready: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("[main] Redis connected")

	// ── DynamoDB ───────────────────────────────────────────────────────────────
	db, err := dynamo.New()
	if err != nil {
		fmt.Printf("[main] DynamoDB client error: %v\n", err)
		os.Exit(1)
	}
	if err := db.EnsureTables(ctx); err != nil {
		fmt.Printf("[main] DynamoDB table init warning: %v\n", err)
	}
	fmt.Println("[main] DynamoDB tables ready")

	// ── In-memory store ────────────────────────────────────────────────────────
	st := store.New()

	// Try to load PySpark seed file
	seedPath := os.Getenv("SEED_PATH")
	if seedPath == "" {
		seedPath = "/app/data/signals_seed.json"
	}
	if err := st.LoadSeed(seedPath); err != nil {
		fmt.Printf("[main] Seed not loaded (%v) — will bootstrap from CSV\n", err)
	}

	// ── Price ingestor ─────────────────────────────────────────────────────────
	ing := ingestor.New(rdb)
	csvPath := os.Getenv("CSV_PATH")
	if csvPath == "" {
		csvPath = "/app/data/amazon_products.csv"
	}
	if err := ing.LoadCSV(csvPath); err != nil {
		fmt.Printf("[main] CSV load warning: %v\n", err)
	}

	// ── Consumer ───────────────────────────────────────────────────────────────
	cons := consumer.New(rdb, db, st)

	// ── GraphQL resolver & server ──────────────────────────────────────────────
	resolver := &gql.Resolver{Store: st, DB: db}

	// ── Start goroutines ───────────────────────────────────────────────────────
	go ing.Run(ctx)
	go cons.Run(ctx)

	// ── HTTP server ────────────────────────────────────────────────────────────
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	c := cors.New(cors.Options{
		AllowedOrigins:   []string{"*"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"*"},
		AllowCredentials: true,
	})

	mux := http.NewServeMux()
	mux.Handle("/graphql", resolver.Handler())
	mux.Handle("/ws", resolver.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	})

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: c.Handler(mux),
	}

	go func() {
		fmt.Printf("[main] Server listening on :%s\n", port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			fmt.Printf("[main] Server error: %v\n", err)
		}
	}()

	// ── Graceful shutdown ──────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	fmt.Println("[main] Shutting down...")
	cancel()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	srv.Shutdown(shutCtx)
}

func waitForRedis(ctx context.Context, rdb *redis.Client) error {
	for i := 0; i < 20; i++ {
		if err := rdb.Ping(ctx).Err(); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	return fmt.Errorf("redis not ready after 10s")
}
