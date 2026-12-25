package main

import (
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"yrm_docker/internal/api"
	"yrm_docker/internal/auth"
	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/version"
	"yrm_docker/web"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// healthcheck is run by Docker's HEALTHCHECK inside the container (`yrm_docker healthcheck`):
// it asks the running server's /api/health and exits 0 (healthy) or 1.
func healthcheck(addr string) int {
	_, port, err := net.SplitHostPort(addr)
	if err != nil || port == "" {
		port = strings.TrimPrefix(addr, ":")
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Get("http://127.0.0.1:" + port + "/api/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, "unhealthy:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "unhealthy:", resp.Status)
		return 1
	}
	return 0
}

func main() {
	addr := envOr("LISTEN_ADDR", ":10443")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(addr))
	}
	if len(os.Args) > 1 && os.Args[1] == "restore" {
		if err := backup.RunStages(os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	dataDir := envOr("DATA_DIR", "./data")

	store, err := db.Open(dataDir)
	if err != nil {
		log.Fatalf("database init failed: %v", err)
	}
	defer store.Close()

	authMgr := auth.NewManager(store)
	dockerClient := docker.NewClient()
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
		log.Printf("yrm_docker %s listening on %s (data=%s)", version.Short(), addr, dataDir)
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
