package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"clipnest/internal/application"
	"clipnest/internal/settings"
	"clipnest/internal/storage"
)

const ipcPort = "49049"

func main() {
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)

	// Command-line flag parsing
	popupFlag := flag.Bool("popup", false, "Trigger the clipboard history popup window")
	quitFlag := flag.Bool("quit", false, "Request the running ClipNest daemon to quit")
	flag.Parse()

	// If a command flag is set, run in IPC client mode
	if *popupFlag || *quitFlag {
		runIPCClient(*popupFlag, *quitFlag)
		return
	}

	// Daemon Mode - Start the background clipboard manager
	log.Println("Starting ClipNest background service daemon...")

	// Load configuration
	cfg, err := settings.LoadConfig()
	if err != nil {
		log.Fatalf("Fatal: Failed to load configuration settings: %v", err)
	}

	// Initialize SQLite storage
	repo, err := storage.NewSQLiteStorage(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("Fatal: Failed to initialize SQLite storage: %v", err)
	}
	defer repo.Close()

	// Run initial database pruning cleanup
	_, _ = repo.PruneHistory(cfg.HistoryLimit, cfg.RetentionDays)

	// Initialize Application controller
	appController, err := application.NewApplication(cfg, repo)
	if err != nil {
		log.Fatalf("Fatal: Failed to configure application controller: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Intercept terminate signals for graceful cleanup
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		log.Printf("Received signal %v. Initiating shutdown...", sig)
		cancel()
	}()

	// Start clipboard monitor loop in the background
	go appController.Start(ctx)

	// Initialize Local HTTP Server for Web-based UI
	httpServer := application.NewHTTPServer(appController, ipcPort, cancel)
	
	// Start HTTP Server in background
	go httpServer.Start(ctx)

	log.Println("ClipNest daemon is active and running. Press Ctrl+C to terminate.")

	// Block until context is canceled
	<-ctx.Done()

	// Cleanup on exit
	if cfg.ClearHistoryOnExit {
		log.Println("Wiping history database as requested by ClearHistoryOnExit.")
		_ = repo.ClearHistory(true)
	}

	// Allow goroutines a brief moment to finish logging
	time.Sleep(200 * time.Millisecond)
	log.Println("ClipNest daemon stopped.")
}

// runIPCClient contacts the running daemon via HTTP POST to command actions.
func runIPCClient(showPopup bool, quitService bool) {
	var url string
	if showPopup {
		url = "http://127.0.0.1:" + ipcPort + "/api/ipc/popup"
	} else if quitService {
		url = "http://127.0.0.1:" + ipcPort + "/api/ipc/quit"
	}

	resp, err := http.Post(url, "text/plain", nil)
	if err != nil {
		fmt.Printf("ERROR: Could not contact ClipNest service daemon. Is it running? (%v)\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if showPopup {
		fmt.Println("Sent popup trigger command to ClipNest daemon.")
	} else if quitService {
		fmt.Println("Sent quit command to ClipNest daemon.")
	}
}
