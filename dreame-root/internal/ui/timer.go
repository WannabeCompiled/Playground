package ui

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/fatih/color"
)

// Timer displays an elapsed timer on stderr, used during the flash watchdog window.
type Timer struct {
	limit   time.Duration
	stopCh  chan struct{}
	stopped sync.WaitGroup
}

// NewTimer creates a timer that counts up to the given limit.
func NewTimer(limit time.Duration) *Timer {
	return &Timer{
		limit:  limit,
		stopCh: make(chan struct{}),
	}
}

// Start begins printing the elapsed timer to stderr every second.
func (t *Timer) Start() {
	t.stopped.Add(1)
	go func() {
		defer t.stopped.Done()
		start := time.Now()
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-t.stopCh:
				// Clear the timer line
				fmt.Fprintf(os.Stderr, "\r%80s\r", "")
				return
			case <-ticker.C:
				elapsed := time.Since(start)
				secs := int(elapsed.Seconds())
				limitSecs := int(t.limit.Seconds())

				var c *color.Color
				switch {
				case secs >= 150:
					c = color.New(color.FgRed, color.Bold)
				case secs >= 120:
					c = color.New(color.FgYellow, color.Bold)
				default:
					c = color.New(color.FgWhite)
				}

				msg := fmt.Sprintf("\r⏱ Elapsed: %ds / %ds", secs, limitSecs)
				c.Fprint(os.Stderr, msg)
			}
		}
	}()
}

// Stop halts the timer display.
func (t *Timer) Stop() {
	close(t.stopCh)
	t.stopped.Wait()
}
