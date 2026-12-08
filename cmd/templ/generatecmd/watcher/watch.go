package watcher

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
	"time"

	"github.com/a-h/templ/internal/skipdir"
	"github.com/fsnotify/fsnotify"
)

func Recursive(
	ctx context.Context,
	watchPattern *regexp.Regexp,
	ignorePattern *regexp.Regexp,
	shouldSkip func(string) bool,
	out chan fsnotify.Event,
	errors chan error,
) (w *RecursiveWatcher, err error) {
	fsnw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	w = &RecursiveWatcher{
		ctx:           ctx,
		cancel:        cancel,
		w:             fsnw,
		WatchPattern:  watchPattern,
		IgnorePattern: ignorePattern,
		ShouldSkip:    shouldSkip,
		Events:        out,
		Errors:        errors,
		timers:        make(map[timerKey]*time.Timer),
		loopComplete:  sync.WaitGroup{},
	}
	w.loopComplete.Go(func() {
		w.loop()
	})
	return w, nil
}

// WalkFiles walks the file tree rooted at path, sending a Create event for each
// file it encounters.
func WalkFiles(ctx context.Context, rootPath string, watchPattern, ignorePattern *regexp.Regexp, shouldSkip func(string) bool, out chan fsnotify.Event) (err error) {
	return fs.WalkDir(os.DirFS(rootPath), ".", func(path string, info os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		absPath, err := filepath.Abs(filepath.Join(rootPath, path))
		if err != nil {
			return nil
		}
		if info.IsDir() && skipdir.ShouldSkip(absPath) {
			return filepath.SkipDir
		}
		if shouldSkip != nil && shouldSkip(path) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !watchPattern.MatchString(absPath) {
			return nil
		}
		if ignorePattern != nil && ignorePattern.MatchString(absPath) {
			return nil
		}
		out <- fsnotify.Event{
			Name: absPath,
			Op:   fsnotify.Create,
		}
		return nil
	})
}

type RecursiveWatcher struct {
	ctx           context.Context
	cancel        context.CancelFunc
	w             *fsnotify.Watcher
	WatchPattern  *regexp.Regexp
	IgnorePattern *regexp.Regexp
	ShouldSkip    func(string) bool
	Events        chan fsnotify.Event
	Errors        chan error
	sendMu        sync.RWMutex
	timers        map[timerKey]*time.Timer
	loopComplete  sync.WaitGroup
}

type timerKey struct {
	name string
	op   fsnotify.Op
}

func timerKeyFromEvent(event fsnotify.Event) timerKey {
	return timerKey{
		name: event.Name,
		op:   event.Op,
	}
}

// Close stops the watcher and waits for sends to Events and Errors to finish.
func (w *RecursiveWatcher) Close() error {
	w.cancel()
	w.loopComplete.Wait()

	// A timer callback can still be running when Stop returns.
	w.sendMu.Lock()
	defer w.sendMu.Unlock()
	for _, timer := range w.timers {
		timer.Stop()
	}
	return w.w.Close()
}

func (w *RecursiveWatcher) loop() {
	for {
		select {
		case <-w.ctx.Done():
			return
		case event, ok := <-w.w.Events:
			if !ok {
				return
			}
			if event.Has(fsnotify.Create) {
				if err := w.Add(event.Name); err != nil {
					w.sendError(err)
				}
			}
			// Only notify on templ related files.
			if !w.WatchPattern.MatchString(event.Name) {
				continue
			}
			// Skip files that match the ignore pattern.
			if w.IgnorePattern != nil && w.IgnorePattern.MatchString(event.Name) {
				continue
			}
			tk := timerKeyFromEvent(event)
			t, ok := w.timers[tk]
			if !ok {
				t = time.AfterFunc(100*time.Millisecond, func() {
					w.sendMu.RLock()
					defer w.sendMu.RUnlock()
					if w.ctx.Err() != nil {
						return
					}
					select {
					case w.Events <- event:
					case <-w.ctx.Done():
					}
				})
				w.timers[tk] = t
				continue
			}
			t.Reset(100 * time.Millisecond)
		case err, ok := <-w.w.Errors:
			if !ok {
				return
			}
			w.sendError(err)
		}
	}
}

func (w *RecursiveWatcher) sendError(err error) {
	select {
	case w.Errors <- err:
	case <-w.ctx.Done():
	}
}

func (w *RecursiveWatcher) Add(dir string) error {
	return filepath.WalkDir(dir, func(currentPath string, info os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !info.IsDir() {
			return nil
		}
		if skipdir.ShouldSkip(currentPath) {
			return filepath.SkipDir
		}
		return w.w.Add(currentPath)
	})
}
