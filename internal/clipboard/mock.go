package clipboard

import (
	"context"
	"fmt"
	"time"
)

// MockClipboardBackend simulates a clipboard backend for testing or non-Wayland hosts.
type MockClipboardBackend struct {
	types []string
	data  map[string][]byte
}

// NewMockClipboardBackend creates a mock clipboard backend.
func NewMockClipboardBackend() *MockClipboardBackend {
	return &MockClipboardBackend{
		types: []string{"text/plain", "text/plain;charset=utf-8"},
		data: map[string][]byte{
			"text/plain": []byte("Mock clipboard content (Hello World)"),
		},
	}
}

func (m *MockClipboardBackend) Read(mimeType string) ([]byte, error) {
	if val, ok := m.data[mimeType]; ok {
		return val, nil
	}
	return nil, fmt.Errorf("mime type %s not found on mock clipboard", mimeType)
}

func (m *MockClipboardBackend) Write(mimeType string, data []byte) error {
	m.data[mimeType] = data
	// Update active types list if not present
	found := false
	for _, t := range m.types {
		if t == mimeType {
			found = true
			break
		}
	}
	if !found {
		m.types = append(m.types, mimeType)
	}
	return nil
}

func (m *MockClipboardBackend) Clear() error {
	m.data = make(map[string][]byte)
	m.types = nil
	return nil
}

func (m *MockClipboardBackend) GetTypes() ([]string, error) {
	return m.types, nil
}

// MockClipboardMonitor simulates clipboard changes by firing events periodically.
type MockClipboardMonitor struct {
	backend ClipboardBackend
}

func NewMockClipboardMonitor(backend ClipboardBackend) *MockClipboardMonitor {
	return &MockClipboardMonitor{
		backend: backend,
	}
}

func (m *MockClipboardMonitor) Start(ctx context.Context) (<-chan []string, error) {
	outChan := make(chan []string, 5)

	go func() {
		defer close(outChan)
		ticker := time.NewTicker(6 * time.Second)
		defer ticker.Stop()

		// Trigger initial state
		if types, err := m.backend.GetTypes(); err == nil && len(types) > 0 {
			outChan <- types
		}

		mockState := 0

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				mockState++
				switch mockState % 3 {
				case 0:
					// Simulate text copy
					text := fmt.Sprintf("Mock copied text at %s", time.Now().Format("15:04:05"))
					_ = m.backend.Write("text/plain", []byte(text))
				case 1:
					// Simulate HTML/Rich text copy
					_ = m.backend.Write("text/html", []byte("<p>Mock rich text HTML</p>"))
				case 2:
					// Simulate Image copy
					_ = m.backend.Write("image/png", []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4, 0x89, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x44, 0x41, 0x54, 0x78, 0xDA, 0x63, 0x60, 0x18, 0x05, 0xA3, 0x00, 0x14, 0x30, 0x00, 0x02, 0x69, 0xD4, 0x25, 0xBD, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE, 0x42, 0x60, 0x82})
				}

				if types, err := m.backend.GetTypes(); err == nil && len(types) > 0 {
					outChan <- types
				}
			}
		}
	}()

	return outChan, nil
}
