package history

import "time"

// HistoryRepository defines the interface for database persistence.
type HistoryRepository interface {
	GetItemByHash(hash string) (*ClipboardItem, error)
	InsertTextItem(item *TextClipboardItem) error
	InsertImageItem(item *ImageClipboardItem) error
	UpdateItemTimestamps(id string, copiedAt time.Time, usedAt time.Time) error
	UpdatePinnedState(id string, isPinned bool) error
	DeleteItem(id string) error
	ClearHistory(clearPinned bool) error
	GetRecentItems(limit int) ([]ClipboardItem, error)
	ReadTextItemDetails(id string) (string, error)
	ReadImageItemDetails(id string) (int, int, []byte, []byte, error)
	PruneHistory(maxItems int, retentionDays int) (int64, error)
	SearchTextItems(query string) ([]ClipboardItem, error)
}
