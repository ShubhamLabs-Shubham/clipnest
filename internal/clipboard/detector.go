package clipboard

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"time"
)

// WaylandClipboardMonitor watches the Wayland clipboard for changes using wl-paste --watch.
type WaylandClipboardMonitor struct {
	backend ClipboardBackend
}

// NewWaylandClipboardMonitor creates a new monitor instance.
func NewWaylandClipboardMonitor(backend ClipboardBackend) *WaylandClipboardMonitor {
	return &WaylandClipboardMonitor{
		backend: backend,
	}
}

// Start initiates the background watch process.
// It executes `wl-paste --watch echo "changed"` and reads its stdout stream.
// When a change is detected, it queries the available MIME types and sends them over the returned channel.
func (m *WaylandClipboardMonitor) Start(ctx context.Context) (<-chan []string, error) {
	outChan := make(chan []string, 10)

	// Verify that wl-paste is installed
	wlPastePath, err := exec.LookPath("wl-paste")
	if err != nil {
		return nil, fmt.Errorf("wl-paste binary not found in PATH: %w (please install wl-clipboard)", err)
	}

	// We use 'echo changed' as the command executed by wl-paste --watch when selection changes.
	// This command prints "changed" to stdout which we capture here.
	cmd := exec.CommandContext(ctx, wlPastePath, "--watch", "echo", "changed")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("failed to get stdout pipe for wl-paste watch: %w", err)
	}

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("failed to start wl-paste watch process: %w", err)
	}

	// Read output in a separate goroutine
	go func() {
		defer close(outChan)
		reader := bufio.NewReader(stdout)

		// Wait for command completion in the background to clean up process resources
		go func() {
			err := cmd.Wait()
			if err != nil {
				// The process might have been terminated due to context cancel, which is expected.
				return
			}
		}()

		// On startup, check the initial clipboard state
		m.triggerCheck(outChan)

		for {
			select {
			case <-ctx.Done():
				return
			default:
				// ReadLine is blocking
				line, err := reader.ReadString('\n')
				if err != nil {
					if err == io.EOF {
						return
					}
					// Small cool-down on error to prevent CPU thrashing
					time.Sleep(500 * time.Millisecond)
					continue
				}

				if strings.TrimSpace(line) == "changed" {
					// Add a tiny delay to allow clipboard owner to finalize the transfer
					time.Sleep(50 * time.Millisecond)
					m.triggerCheck(outChan)
				}
			}
		}
	}()

	return outChan, nil
}

// triggerCheck queries the backend for available MIME types and sends them to the channel.
func (m *WaylandClipboardMonitor) triggerCheck(outChan chan<- []string) {
	types, err := m.backend.GetTypes()
	if err != nil {
		// Log the error internally and continue monitoring
		return
	}
	if len(types) > 0 {
		outChan <- types
	}
}
