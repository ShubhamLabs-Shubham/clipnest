package clipboard

import "context"

// ClipboardBackend represents the low-level operating system clipboard interface.
type ClipboardBackend interface {
	// Read retrieves the raw data for the specified MIME type from the clipboard.
	Read(mimeType string) ([]byte, error)

	// Write writes the raw data with the specified MIME type to the clipboard.
	Write(mimeType string, data []byte) error

	// Clear clears the system clipboard contents.
	Clear() error

	// GetTypes returns a list of MIME types currently available on the system clipboard.
	GetTypes() ([]string, error)
}

// ClipboardMonitor continuously monitors the system clipboard for changes.
type ClipboardMonitor interface {
	// Start starts watching the clipboard. It returns a channel that receives the
	// available MIME types of the clipboard whenever a change is detected.
	Start(ctx context.Context) (<-chan []string, error)
}
