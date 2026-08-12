package history

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"clipnest/internal/settings"
	"github.com/google/uuid"
)

// HistoryManager coordinates all database operations and clipboard business logic.
type HistoryManager struct {
	repo HistoryRepository
	cfg  *settings.Config
}

// NewHistoryManager creates an instance of HistoryManager.
func NewHistoryManager(repo HistoryRepository, cfg *settings.Config) *HistoryManager {
	return &HistoryManager{
		repo: repo,
		cfg:  cfg,
	}
}

// AddTextItem handles writing a text item to the history database.
func (h *HistoryManager) AddTextItem(text string, mimeType string) (*TextClipboardItem, error) {
	if !h.cfg.HistoryEnabled {
		return nil, nil
	}

	// Compute SHA-256 content hash (preserving whitespace exactly)
	hasher := sha256.New()
	hasher.Write([]byte(text))
	hashStr := hex.EncodeToString(hasher.Sum(nil))

	// Duplicate detection: check if hash already exists
	existing, err := h.repo.GetItemByHash(hashStr)
	if err != nil {
		return nil, fmt.Errorf("failed to search duplicates: %w", err)
	}

	if existing != nil {
		// Update copied and used timestamps to move to top
		now := time.Now()
		if err := h.repo.UpdateItemTimestamps(existing.ID, now, now); err != nil {
			return nil, fmt.Errorf("failed to move item to top: %w", err)
		}
		// Fetch full details of updated item
		return h.GetTextItem(existing.ID)
	}

	// Create new text clipboard item
	now := time.Now()
	charCount := len([]rune(text))
	item := &TextClipboardItem{
		ClipboardItem: ClipboardItem{
			ID:           uuid.New().String(),
			Type:         "text",
			MimeType:     mimeType,
			ContentHash:  hashStr,
			CreatedAt:    now,
			LastCopiedAt: now,
			LastUsedAt:   now,
			IsPinned:     false,
			Size:         int64(len([]byte(text))),
		},
		Text:           text,
		CharacterCount: charCount,
	}

	if err := h.repo.InsertTextItem(item); err != nil {
		return nil, fmt.Errorf("failed to persist text item: %w", err)
	}

	// Prune history size in background
	go h.Prune()

	return item, nil
}

// AddImageItem handles writing an image item to the database.
func (h *HistoryManager) AddImageItem(data []byte, mimeType string) (*ImageClipboardItem, error) {
	if !h.cfg.HistoryEnabled {
		return nil, nil
	}

	// Max image size validation
	maxSize := int64(h.cfg.MaxImageSizeMB) * 1024 * 1024
	if maxSize > 0 && int64(len(data)) > maxSize {
		log.Printf("WARN: Image exceeds maximum size of %dMB (size: %d bytes). Skipping save.", h.cfg.MaxImageSizeMB, len(data))
		return nil, nil
	}

	// Compute SHA-256 content hash
	hasher := sha256.New()
	hasher.Write(data)
	hashStr := hex.EncodeToString(hasher.Sum(nil))

	// Duplicate detection: check if hash already exists
	existing, err := h.repo.GetItemByHash(hashStr)
	if err != nil {
		return nil, fmt.Errorf("failed to search image duplicates: %w", err)
	}

	if existing != nil {
		now := time.Now()
		if err := h.repo.UpdateItemTimestamps(existing.ID, now, now); err != nil {
			return nil, fmt.Errorf("failed to move image item to top: %w", err)
		}
		return h.GetImageItem(existing.ID)
	}

	// Create new image clipboard item
	now := time.Now()
	item := &ImageClipboardItem{
		ClipboardItem: ClipboardItem{
			ID:           uuid.New().String(),
			Type:         "image",
			MimeType:     mimeType,
			ContentHash:  hashStr,
			CreatedAt:    now,
			LastCopiedAt: now,
			LastUsedAt:   now,
			IsPinned:     false,
			Size:         int64(len(data)),
		},
		ImageData: data,
	}

	if err := h.repo.InsertImageItem(item); err != nil {
		return nil, fmt.Errorf("failed to persist image item: %w", err)
	}

	// Prune history size in background
	go h.Prune()

	return item, nil
}

// GetRecentItems returns all items sorted by is_pinned and last_copied_at.
func (h *HistoryManager) GetRecentItems() ([]ClipboardItem, error) {
	return h.repo.GetRecentItems(0) // 0 fetches all items
}

// GetPinnedItems returns only pinned items.
func (h *HistoryManager) GetPinnedItems() ([]ClipboardItem, error) {
	items, err := h.repo.GetRecentItems(0)
	if err != nil {
		return nil, err
	}
	var pinned []ClipboardItem
	for _, it := range items {
		if it.IsPinned {
			pinned = append(pinned, it)
		}
	}
	return pinned, nil
}

// GetTextItem retrieves a full text item.
func (h *HistoryManager) GetTextItem(id string) (*TextClipboardItem, error) {
	items, err := h.repo.GetRecentItems(0)
	if err != nil {
		return nil, err
	}

	var base *ClipboardItem
	for _, it := range items {
		if it.ID == id {
			base = &it
			break
		}
	}
	if base == nil {
		return nil, fmt.Errorf("item %s not found", id)
	}

	text, err := h.repo.ReadTextItemDetails(id)
	if err != nil {
		return nil, err
	}

	return &TextClipboardItem{
		ClipboardItem: *base,
		Text:           text,
		CharacterCount: len([]rune(text)),
	}, nil
}

// GetImageItem retrieves a full image item.
func (h *HistoryManager) GetImageItem(id string) (*ImageClipboardItem, error) {
	items, err := h.repo.GetRecentItems(0)
	if err != nil {
		return nil, err
	}

	var base *ClipboardItem
	for _, it := range items {
		if it.ID == id {
			base = &it
			break
		}
	}
	if base == nil {
		return nil, fmt.Errorf("image item %s not found", id)
	}

	w, height, thumb, data, err := h.repo.ReadImageItemDetails(id)
	if err != nil {
		return nil, err
	}

	return &ImageClipboardItem{
		ClipboardItem: *base,
		ImageData:     data,
		Width:         w,
		Height:        height,
		Thumbnail:     thumb,
	}, nil
}

// Search queries items filtering text items matching query case-insensitively.
func (h *HistoryManager) Search(query string) ([]ClipboardItem, error) {
	if query == "" {
		return h.GetRecentItems()
	}
	return h.repo.SearchTextItems(query)
}

// DeleteItem removes a single item.
func (h *HistoryManager) DeleteItem(id string) error {
	return h.repo.DeleteItem(id)
}

// ClearHistory clears the history records.
func (h *HistoryManager) ClearHistory(clearPinned bool) error {
	return h.repo.ClearHistory(clearPinned)
}

// PinItem sets is_pinned status to true.
func (h *HistoryManager) PinItem(id string) error {
	return h.repo.UpdatePinnedState(id, true)
}

// UnpinItem sets is_pinned status to false.
func (h *HistoryManager) UnpinItem(id string) error {
	return h.repo.UpdatePinnedState(id, false)
}

// Prune triggers DB retention check and limits check.
func (h *HistoryManager) Prune() {
	_, err := h.repo.PruneHistory(h.cfg.HistoryLimit, h.cfg.RetentionDays)
	if err != nil {
		log.Printf("ERROR: Failed to prune database history: %v", err)
	}
}

// MoveToTop updates the timestamps of the given item to bring it to the top.
func (h *HistoryManager) MoveToTop(id string) error {
	now := time.Now()
	return h.repo.UpdateItemTimestamps(id, now, now)
}
