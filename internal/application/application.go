package application

import (
	"context"
	"fmt"
	"log"
	"strings"

	"clipnest/internal/clipboard"
	"clipnest/internal/history"
	"clipnest/internal/privacy"
	"clipnest/internal/settings"
)

// Application orchestrates all components: clipboard interface, history DB, privacy states, and settings.
type Application struct {
	Backend clipboard.ClipboardBackend
	Monitor clipboard.ClipboardMonitor
	History *history.HistoryManager
	Privacy *privacy.PrivacyManager
	Config  *settings.Config
}

// NewApplication instantiates and configures the Application controller.
func NewApplication(cfg *settings.Config, repo history.HistoryRepository) (*Application, error) {
	var backend clipboard.ClipboardBackend
	var monitor clipboard.ClipboardMonitor

	// Initialize the Wayland backend. Fallback to Mock if unavailable.
	wlBackend, err := clipboard.NewWaylandClipboardBackend()
	if err != nil {
		log.Printf("Wayland environment not available: %v", err)
		log.Println("WARNING: Falling back to Mock Clipboard system for evaluation/testing.")
		backend = clipboard.NewMockClipboardBackend()
		monitor = clipboard.NewMockClipboardMonitor(backend)
	} else {
		backend = wlBackend
		monitor = clipboard.NewWaylandClipboardMonitor(backend)
	}

	historyMgr := history.NewHistoryManager(repo, cfg)
	privacyMgr := privacy.NewPrivacyManager(!cfg.HistoryEnabled)

	return &Application{
		Backend: backend,
		Monitor: monitor,
		History: historyMgr,
		Privacy: privacyMgr,
		Config:  cfg,
	}, nil
}

// Start runs the background clipboard monitoring loop.
func (app *Application) Start(ctx context.Context) {
	changeChan, err := app.Monitor.Start(ctx)
	if err != nil {
		log.Printf("ERROR: Failed to start clipboard monitor: %v", err)
		return
	}

	log.Println("Clipboard monitoring loop started.")

	for {
		select {
		case <-ctx.Done():
			log.Println("Clipboard monitoring loop stopped.")
			return
		case mimeTypes, ok := <-changeChan:
			if !ok {
				log.Println("Warning: Monitor channel closed. Exiting loop.")
				return
			}

			// If privacy mode is paused, skip saving history
			if app.Privacy.IsPaused() {
				continue
			}

			app.ProcessClipboardChange(mimeTypes)
		}
	}
}

// ProcessClipboardChange detects and registers clipboard content updates.
func (app *Application) ProcessClipboardChange(mimeTypes []string) {
	// 1. Look for image content (prioritized)
	var imageType string
	for _, mt := range mimeTypes {
		if strings.HasPrefix(mt, "image/") {
			imageType = mt
			break
		}
	}

	if imageType != "" {
		data, err := app.Backend.Read(imageType)
		if err != nil {
			log.Printf("ERROR: Failed to read image payload: %v", err)
			return
		}
		_, err = app.History.AddImageItem(data, imageType)
		if err != nil {
			log.Printf("ERROR: Failed to save image to history: %v", err)
		} else {
			log.Printf("INFO clipboard changed; detected %s, size = %d bytes", imageType, len(data))
		}
		return
	}

	// 2. Look for text content
	var textType string
	for _, mt := range mimeTypes {
		if strings.HasPrefix(mt, "text/plain") || mt == "UTF8_STRING" || mt == "TEXT" || mt == "STRING" {
			textType = mt
			break
		}
	}

	if textType != "" {
		data, err := app.Backend.Read(textType)
		if err != nil {
			log.Printf("ERROR: Failed to read text payload: %v", err)
			return
		}

		textStr := string(data)
		_, err = app.History.AddTextItem(textStr, textType)
		if err != nil {
			log.Printf("ERROR: Failed to save text to history: %v", err)
		} else {
			log.Printf("INFO clipboard changed; detected %s, size = %d bytes, chars = %d", textType, len(data), len([]rune(textStr)))
		}
		return
	}
}

// RestoreItem sets a history item back to the active operating system clipboard.
func (app *Application) RestoreItem(id string) error {
	recent, err := app.History.GetRecentItems()
	if err != nil {
		return err
	}

	var target *history.ClipboardItem
	for _, it := range recent {
		if it.ID == id {
			target = &it
			break
		}
	}
	if target == nil {
		return fmt.Errorf("item with ID %s not found", id)
	}

	// Read raw content from DB
	var data []byte
	if target.Type == "text" {
		txt, err := app.History.GetTextItem(id)
		if err != nil {
			return err
		}
		data = []byte(txt.Text)
	} else {
		img, err := app.History.GetImageItem(id)
		if err != nil {
			return err
		}
		data = img.ImageData
	}

	// Write back to backend clipboard
	if err := app.Backend.Write(target.MimeType, data); err != nil {
		return fmt.Errorf("failed to restore to OS clipboard: %w", err)
	}

	// Update last copied/used timestamp
	_ = app.History.MoveToTop(id)

	return nil
}
