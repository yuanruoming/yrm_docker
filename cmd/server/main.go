package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"yrm_home/internal/api"
	"yrm_home/internal/auth"
	"yrm_home/internal/compose"
	"yrm_home/internal/db"
	"yrm_home/internal/docker"
	"yrm_home/internal/version"
	"yrm_home/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	addr := envOr("LISTEN_ADDR", ":10443")
	dataDir := envOr("DATA_DIR", "./data")

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer store.Close()

	authMgr := auth.NewManager(store)
	dockerClient := docker.NewClient()
	if os.Getenv("DOCKER_HOST") == "" {
		if pub, err := store.GetPublicSettings(); err == nil && pub["docker_host"] != "" {
			dockerClient.SetHost(pub["docker_host"])
		}
	}
	composeMgr := compose.NewManager()
	webDist, err := web.DistFS()
	if err != nil {
		log.Fatalf("load embedded frontend failed: %v", err)
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           api.NewRouter(store, authMgr, dockerClient, composeMgr, webDist),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("yrm_home %s listening on %s (data=%s)", version.Short(), addr, dataDir)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
