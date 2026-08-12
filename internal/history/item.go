package history

import "time"

// ClipboardItem is the base model representing a generic item copied to the clipboard.
type ClipboardItem struct {
	ID           string    `json:"id"`
	Type         string    `json:"type"` // "text" or "image"
	MimeType     string    `json:"mime_type"`
	ContentHash  string    `json:"content_hash"`
	CreatedAt    time.Time `json:"created_at"`
	LastCopiedAt time.Time `json:"last_copied_at"`
	LastUsedAt   time.Time `json:"last_used_at"`
	IsPinned     bool      `json:"is_pinned"`
	Size         int64     `json:"size"`
}

// TextClipboardItem represents a textual clipboard item.
type TextClipboardItem struct {
	ClipboardItem
	Text           string `json:"text"`
	CharacterCount int    `json:"character_count"`
}

// ImageClipboardItem represents a graphical clipboard item.
type ImageClipboardItem struct {
	ClipboardItem
	ImageData []byte `json:"image_data"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Thumbnail []byte `json:"thumbnail"`
}
