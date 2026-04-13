package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/fimstrims/fimstrims/internal/config"
	"github.com/fimstrims/fimstrims/internal/httpapi"
	"github.com/fimstrims/fimstrims/internal/presence"
	"github.com/fimstrims/fimstrims/internal/room"
	"github.com/fimstrims/fimstrims/internal/store"
	"github.com/fimstrims/fimstrims/internal/uploads"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	var st *store.Store
	if cfg.EnablePersistence {
		st, err = store.New(cfg.PostgresDSN)
		if err != nil {
			log.Fatal(err)
		}
		defer st.Close()
	} else {
		log.Printf("persistence disabled, using fully ephemeral room/chat state")
	}

	pres := presence.New(cfg.RedisAddr)
	if err := pres.Ping(context.Background()); err != nil {
		log.Printf("redis ping failed (continuing): %v", err)
	}

	up, err := uploads.New(cfg.MinIOEndpoint, cfg.MinIOAccessKey, cfg.MinIOSecretKey, cfg.MinIOBucket, cfg.MinIOUseSSL)
	if err != nil {
		log.Fatal(err)
	}
	if err := up.EnsureBucket(context.Background()); err != nil {
		log.Printf("ensure bucket failed: %v", err)
	}

	rm := room.NewManager(time.Duration(cfg.RoomDisconnectGraceS) * time.Second)
	server := httpapi.NewServer(cfg, st, rm, pres, up)

	httpServer := &http.Server{Addr: cfg.HTTPAddr, Handler: server.Router(), ReadTimeout: 20 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 120 * time.Second}

	go func() {
		log.Printf("API listening on %s", cfg.HTTPAddr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
