package main

import (
	"context"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"muse-multi-web/internal/api"
	"muse-multi-web/internal/auth"
	"muse-multi-web/internal/browser"
	"muse-multi-web/internal/config"
	"muse-multi-web/internal/crypto"
	"muse-multi-web/internal/db"
	"muse-multi-web/internal/muse"
	"muse-multi-web/internal/router"
)

func main() {
	hashPwFlag := flag.String("hash-password", "", "Generate an Argon2id password hash for ADMIN_PASSWORD_HASH and exit")
	hashPwB64Flag := flag.String("hash-password-b64", "", "Generate a Base64-encoded Argon2id hash (safe from Docker Compose $ interpolation) and exit")
	envFileFlag := flag.String("env-file", ".env", "Optional .env file path")
	flag.Parse()

	if *hashPwFlag != "" {
		hash, err := crypto.HashPassword(*hashPwFlag)
		if err != nil {
			log.Fatalf("hash-password error: %v", err)
		}
		fmt.Println(hash)
		return
	}
	if *hashPwB64Flag != "" {
		hash, err := crypto.HashPassword(*hashPwB64Flag)
		if err != nil {
			log.Fatalf("hash-password-b64 error: %v", err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString([]byte(hash)))
		return
	}
	if envPw := strings.TrimSpace(os.Getenv("HASH_PASSWORD_INPUT")); envPw != "" {
		hash, err := crypto.HashPassword(envPw)
		if err != nil {
			log.Fatalf("HASH_PASSWORD_INPUT error: %v", err)
		}
		fmt.Println(hash)
		return
	}

	cfg, err := config.Load(*envFileFlag)
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}

	vault, err := crypto.NewVault(cfg.VaultEncryptionKey)
	if err != nil {
		log.Fatalf("vault init error: %v", err)
	}

	store, err := db.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("sqlite open error: %v", err)
	}
	defer func() { _ = store.Close() }()

	authMgr := auth.NewManager(store, cfg.AdminUsername, cfg.AdminPasswordHash, cfg.SessionSecret, cfg.CookieSecure)
	browserMgr := browser.NewManager(store, cfg.DataDir)
	defer browserMgr.Close()
	museClient := muse.NewClient()
	syncer := muse.NewSyncer(store, vault, museClient, browserMgr, cfg.SyncIntervalSeconds)
	gateway := router.NewGateway(store, syncer, browserMgr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	syncer.Start(ctx)
	browserMgr.StartIdleWatcher(ctx, 30)

	handler := api.NewServer(cfg, store, authMgr, syncer, museClient, browserMgr, gateway)
	srv := &http.Server{
		Addr:              fmt.Sprintf(":%d", cfg.Port),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("Muse Multi Web listening on http://127.0.0.1:%d (env=%s, data=%s)", cfg.Port, cfg.AppEnv, cfg.DataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("Shutting down Muse Multi Web gracefully...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
