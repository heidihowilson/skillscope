package scan

import (
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/heidihowilson/skillscope/internal/harness"
)

// Watch installs a filesystem watcher on every scope dir resolved from
// ctx for the given harnesses. Each time fsnotify reports a relevant
// change, a single event is debounced (~200ms) and pushed on the returned
// channel. The caller is expected to drain the channel and trigger a
// rescan on each tick.
//
// Errors opening the underlying watcher are returned; per-scope Add
// failures (e.g. a scope dir that doesn't exist yet) are swallowed —
// missing dirs are normal and shouldn't prevent watching the ones that
// do exist.
//
// The returned stop func tears down the watcher; safe to call once.
func Watch(harnesses []harness.Harness, ctx harness.Context) (<-chan struct{}, func() error, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, nil, err
	}
	for _, h := range harnesses {
		for _, sc := range h.Scopes(ctx) {
			_ = w.Add(sc.Path)
		}
	}

	out := make(chan struct{}, 1)
	// timerFired routes debounce-timer firings from the AfterFunc
	// goroutine back into the main select. Keeping every send-to-out (and
	// the eventual close) inside the one main goroutine eliminates the
	// race between a still-pending timer callback and our shutdown path.
	timerFired := make(chan struct{}, 1)
	fire := func() {
		select {
		case timerFired <- struct{}{}:
		default:
		}
	}
	go func() {
		defer close(out)
		var timer *time.Timer
		for {
			select {
			case _, ok := <-w.Events:
				if !ok {
					if timer != nil {
						timer.Stop()
					}
					return
				}
				if timer != nil {
					timer.Stop()
				}
				timer = time.AfterFunc(200*time.Millisecond, fire)
			case <-timerFired:
				select {
				case out <- struct{}{}:
				default: // already pending — collapse
				}
			case _, ok := <-w.Errors:
				if !ok {
					if timer != nil {
						timer.Stop()
					}
					return
				}
			}
		}
	}()
	return out, w.Close, nil
}
