package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"graph-tag/internal/api"
	"graph-tag/internal/config"
	"graph-tag/internal/db"
	"graph-tag/internal/game"
)

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var store *db.Store
	for attempt := 1; attempt <= 10; attempt++ {
		connCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		s, err := db.Connect(connCtx, cfg.DatabaseURL)
		cancel()
		if err == nil {
			store = s
			break
		}
		log.Printf("waiting for database (attempt %d/10): %v", attempt, err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	if store == nil {
		log.Printf("warning: starting without database persistence")
	} else {
		defer store.Close()
		log.Printf("connected to PostgreSQL and migrated schema")
	}

	engine := game.NewEngine(store)
	go engine.Run(ctx)

	router := api.NewRouter(store, engine, cfg.AllowedOrigins)
	srv := &http.Server{
		Addr:    ":" + cfg.Port,
		Handler: router,
	}

	go func() {
		log.Printf("graph-tag backend listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Printf("shutting down...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}
