package clipboard

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

// WaylandClipboardBackend implements ClipboardBackend using the wl-clipboard suite (wl-copy/wl-paste).
type WaylandClipboardBackend struct {
	wlPastePath string
	wlCopyPath  string
}

// NewWaylandClipboardBackend creates and initializes a WaylandClipboardBackend.
// It verifies that wl-paste and wl-copy are available in the system PATH.
func NewWaylandClipboardBackend() (*WaylandClipboardBackend, error) {
	pastePath, err := exec.LookPath("wl-paste")
	if err != nil {
		return nil, fmt.Errorf("wl-paste binary not found in PATH: %w (please install wl-clipboard)", err)
	}

	copyPath, err := exec.LookPath("wl-copy")
	if err != nil {
		return nil, fmt.Errorf("wl-copy binary not found in PATH: %w (please install wl-clipboard)", err)
	}

	return &WaylandClipboardBackend{
		wlPastePath: pastePath,
		wlCopyPath:  copyPath,
	}, nil
}

// Read retrieves the raw data for the specified MIME type from the system clipboard.
func (w *WaylandClipboardBackend) Read(mimeType string) ([]byte, error) {
	cmd := exec.Command(w.wlPastePath, "-t", mimeType, "-n")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("failed to read clipboard for MIME %s: %v, stderr: %s", mimeType, err, stderr.String())
	}

	return stdout.Bytes(), nil
}

// Write writes the raw data with the specified MIME type to the system clipboard.
func (w *WaylandClipboardBackend) Write(mimeType string, data []byte) error {
	cmd := exec.Command(w.wlCopyPath, "-t", mimeType)
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to write to clipboard for MIME %s: %v, stderr: %s", mimeType, err, stderr.String())
	}

	return nil
}

// Clear clears the system clipboard contents.
func (w *WaylandClipboardBackend) Clear() error {
	cmd := exec.Command(w.wlCopyPath, "-c")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to clear clipboard: %v, stderr: %s", err, stderr.String())
	}

	return nil
}

// GetTypes returns a list of MIME types currently available on the system clipboard.
func (w *WaylandClipboardBackend) GetTypes() ([]string, error) {
	cmd := exec.Command(w.wlPastePath, "-l")
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		// If clipboard is empty, wl-paste returns an error code. We should check if it's empty.
		if strings.Contains(stderr.String(), "Nothing copied") || strings.Contains(stderr.String(), "empty") {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to list clipboard types: %v, stderr: %s", err, stderr.String())
	}

	rawOut := stdout.String()
	lines := strings.Split(rawOut, "\n")
	var types []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			types = append(types, trimmed)
		}
	}

	return types, nil
}
