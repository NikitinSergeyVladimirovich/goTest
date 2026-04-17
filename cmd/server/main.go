package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"test-backend-NikitinSergeyVladimirovich/internal/config"
	"test-backend-NikitinSergeyVladimirovich/internal/httpserver"
	"test-backend-NikitinSergeyVladimirovich/internal/service"
	"test-backend-NikitinSergeyVladimirovich/internal/store"
)

func main() {
	cfg := config.Load()
	if cfg.DatabaseURL == "" {
		log.Fatal("DATABASE_URL is required")
	}
	ctx := context.Background()
	pool, err := store.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer pool.Close()
	if err := store.Migrate(ctx, pool); err != nil {
		log.Fatalf("migrate: %v", err)
	}

	st := store.New(pool)
	slotSvc, err := service.NewSlotService(st, cfg.SlotNamespaceUUID)
	if err != nil {
		log.Fatalf("slot service: %v", err)
	}
	conf := &service.ConferenceMock{Mode: cfg.ConferenceMockMode}
	bookingSvc := service.NewBookingService(st, conf)

	r := httpserver.NewRouter(cfg, st, slotSvc, bookingSvc)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
