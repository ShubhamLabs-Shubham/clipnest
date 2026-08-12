package application

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os/exec"
	"runtime"
	"sync"
	"time"

	"clipnest/internal/settings"
	"clipnest/ui/webui"
)

type HTTPServer struct {
	appController *Application
	port          string
	server        *http.Server
	onQuit        func()

	// Process tracking for auto-close behavior
	mu             sync.Mutex
	browserProcess *exec.Cmd
}

func NewHTTPServer(appController *Application, port string, onQuit func()) *HTTPServer {
	return &HTTPServer{
		appController: appController,
		port:          port,
		onQuit:        onQuit,
	}
}

func (s *HTTPServer) Start(ctx context.Context) {
	mux := http.NewServeMux()

	// 1. Static file embedding serving
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := webui.Assets.ReadFile("index.html")
		if err != nil {
			http.Error(w, "Asset not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})

	// 2. API Endpoints
	mux.HandleFunc("/api/history", s.handleHistory)
	mux.HandleFunc("/api/text", s.handleText)
	mux.HandleFunc("/api/thumb", s.handleThumbnail)
	mux.HandleFunc("/api/image", s.handleImage)
	mux.HandleFunc("/api/restore", s.handleRestore)
	mux.HandleFunc("/api/pin", s.handlePin)
	mux.HandleFunc("/api/unpin", s.handleUnpin)
	mux.HandleFunc("/api/delete", s.handleDelete)
	mux.HandleFunc("/api/clear", s.handleClear)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/pause", s.handlePause)
	mux.HandleFunc("/api/resume", s.handleResume)
	mux.HandleFunc("/api/close", s.handleClose)
	mux.HandleFunc("/api/ipc/popup", func(w http.ResponseWriter, r *http.Request) {
		log.Println("IPC command: show clipboard history popup.")
		s.TriggerPopup()
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/ipc/quit", func(w http.ResponseWriter, r *http.Request) {
		log.Println("IPC command: shutdown service request received.")
		w.WriteHeader(http.StatusOK)
		if s.onQuit != nil {
			go func() {
				time.Sleep(100 * time.Millisecond)
				s.onQuit()
			}()
		}
	})

	s.server = &http.Server{
		Addr:    "127.0.0.1:" + s.port,
		Handler: mux,
	}

	go func() {
		log.Printf("Local HTTP server running on http://127.0.0.1:%s", s.port)
		if err := s.server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Printf("ERROR: HTTP server stopped: %v", err)
		}
	}()

	// Wait for context cancellation to stop server
	<-ctx.Done()
	_ = s.server.Shutdown(context.Background())
	s.KillBrowser()
}

// TriggerPopup spawns the web browser in app-mode.
func (s *HTTPServer) TriggerPopup() {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Kill existing process if any
	if s.browserProcess != nil && s.browserProcess.Process != nil {
		_ = s.browserProcess.Process.Kill()
	}

	url := "http://127.0.0.1:" + s.port

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "linux":
		// Prioritize Chromium/Chrome in --app mode (creates borderless app window)
		if path, err := exec.LookPath("google-chrome"); err == nil {
			cmd = exec.Command(path, "--app="+url)
		} else if path, err := exec.LookPath("chromium-browser"); err == nil {
			cmd = exec.Command(path, "--app="+url)
		} else if path, err := exec.LookPath("chromium"); err == nil {
			cmd = exec.Command(path, "--app="+url)
		} else {
			// Fallback to opening standard browser
			cmd = exec.Command("xdg-open", url)
		}
	case "windows":
		// Windows fallback (chrome.exe in app mode or start command)
		if path, err := exec.LookPath("chrome"); err == nil {
			cmd = exec.Command(path, "--app="+url)
		} else {
			cmd = exec.Command("cmd", "/c", "start", url)
		}
	default:
		cmd = exec.Command("xdg-open", url)
	}

	if cmd != nil {
		if err := cmd.Start(); err == nil {
			s.browserProcess = cmd
		} else {
			log.Printf("ERROR: Failed to launch browser: %v", err)
		}
	}
}

func (s *HTTPServer) KillBrowser() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.browserProcess != nil && s.browserProcess.Process != nil {
		_ = s.browserProcess.Process.Kill()
		s.browserProcess = nil
	}
}

// Handler implementations

func (s *HTTPServer) handleHistory(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	items, err := s.appController.History.Search(q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}

func (s *HTTPServer) handleText(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	item, err := s.appController.History.GetTextItem(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte(item.Text))
}

func (s *HTTPServer) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	item, err := s.appController.History.GetImageItem(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	_, _ = w.Write(item.Thumbnail)
}

func (s *HTTPServer) handleImage(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	item, err := s.appController.History.GetImageItem(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", item.MimeType)
	_, _ = w.Write(item.ImageData)
}

func (s *HTTPServer) handleRestore(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	if err := s.appController.RestoreItem(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	// Close browser automatically on copy selection
	go func() {
		time.Sleep(100 * time.Millisecond)
		s.KillBrowser()
	}()
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handlePin(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	if err := s.appController.History.PinItem(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleUnpin(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	if err := s.appController.History.UnpinItem(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id == "" {
		http.Error(w, "missing id param", http.StatusBadRequest)
		return
	}
	if err := s.appController.History.DeleteItem(id); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleClear(w http.ResponseWriter, r *http.Request) {
	allParam := r.URL.Query().Get("all")
	all := allParam == "true"
	if err := s.appController.History.ClearHistory(all); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(s.appController.Config)
		return
	}

	if r.Method == http.MethodPost {
		var newCfg settings.Config
		if err := json.NewDecoder(r.Body).Decode(&newCfg); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Save settings to config.json
		if err := settings.SaveConfig(&newCfg); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// Apply configurations to daemon controller
		*s.appController.Config = newCfg
		if newCfg.HistoryEnabled {
			s.appController.Privacy.Resume()
		} else {
			s.appController.Privacy.Pause()
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	w.WriteHeader(http.StatusMethodNotAllowed)
}

func (s *HTTPServer) handlePause(w http.ResponseWriter, r *http.Request) {
	s.appController.Privacy.Pause()
	s.appController.Config.HistoryEnabled = false
	_ = settings.SaveConfig(s.appController.Config)
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleResume(w http.ResponseWriter, r *http.Request) {
	s.appController.Privacy.Resume()
	s.appController.Config.HistoryEnabled = true
	_ = settings.SaveConfig(s.appController.Config)
	w.WriteHeader(http.StatusOK)
}

func (s *HTTPServer) handleClose(w http.ResponseWriter, r *http.Request) {
	go s.KillBrowser()
	w.WriteHeader(http.StatusOK)
}
