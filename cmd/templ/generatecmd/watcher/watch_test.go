package watcher

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWatchDebouncesDuplicates(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan fsnotify.Event, 2)
	errors := make(chan error)
	watchPattern, err := regexp.Compile(".*")
	require.NoError(t, err, "failed to compile watch pattern")
	rw, err := Recursive(ctx, watchPattern, nil, nil, events, errors)
	require.NoError(t, err, "failed to create recursive watcher")
	go func() {
		rw.w.Events <- fsnotify.Event{Name: "test.templ"}
		rw.w.Events <- fsnotify.Event{Name: "test.templ"}
	}()
	count := 0
	exp := time.After(300 * time.Millisecond)
	for {
		select {
		case <-rw.Events:
			count++
		case <-exp:
			assert.Equal(t, 1, count)
			cancel()
			assert.NoError(t, rw.Close(), "closing watcher")
			return
		}
	}
}

func TestWatchDoesNotDebounceDifferentEvents(t *testing.T) {
	tests := []struct {
		event1 fsnotify.Event
		event2 fsnotify.Event
	}{
		// Different files
		{fsnotify.Event{Name: "test.templ"}, fsnotify.Event{Name: "test2.templ"}},
		// Different operations
		{
			fsnotify.Event{Name: "test.templ", Op: fsnotify.Create},
			fsnotify.Event{Name: "test.templ", Op: fsnotify.Write},
		},
		// Different operations and files
		{
			fsnotify.Event{Name: "test.templ", Op: fsnotify.Create},
			fsnotify.Event{Name: "test2.templ", Op: fsnotify.Write},
		},
	}
	for _, test := range tests {
		ctx, cancel := context.WithCancel(context.Background())
		events := make(chan fsnotify.Event, 2)
		errors := make(chan error)
		watchPattern, err := regexp.Compile(".*")
		require.NoError(t, err, "failed to compile watch pattern")
		rw, err := Recursive(ctx, watchPattern, nil, nil, events, errors)
		require.NoError(t, err, "failed to create recursive watcher")
		go func() {
			rw.w.Events <- test.event1
			rw.w.Events <- test.event2
		}()
		count := 0
		exp := time.After(300 * time.Millisecond)
		for {
			select {
			case <-rw.Events:
				count++
			case <-exp:
				assert.Equal(t, 2, count)
				cancel()
				assert.NoError(t, rw.Close(), "closing watcher")
				return
			}
		}
	}
}

func TestWatchDoesNotDebounceSeparateEvents(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan fsnotify.Event, 2)
	errors := make(chan error)
	watchPattern, err := regexp.Compile(".*")
	require.NoError(t, err, "failed to compile watch pattern")
	rw, err := Recursive(ctx, watchPattern, nil, nil, events, errors)
	require.NoError(t, err, "failed to create recursive watcher")
	go func() {
		rw.w.Events <- fsnotify.Event{Name: "test.templ"}
		<-time.After(200 * time.Millisecond)
		rw.w.Events <- fsnotify.Event{Name: "test.templ"}
	}()
	count := 0
	exp := time.After(500 * time.Millisecond)
	for {
		select {
		case <-rw.Events:
			count++
		case <-exp:
			assert.Equal(t, 2, count)
			cancel()
			assert.NoError(t, rw.Close(), "closing watcher")
			return
		}
	}
}

func TestWatchIgnoresFilesMatchingIgnorePattern(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	events := make(chan fsnotify.Event, 2)
	errors := make(chan error)
	watchPattern, err := regexp.Compile(".*")
	require.NoError(t, err, "failed to compile watch pattern")
	ignorePattern, err := regexp.Compile(`ignore\.templ$`)
	require.NoError(t, err, "failed to compile ignore pattern")

	rw, err := Recursive(ctx, watchPattern, ignorePattern, nil, events, errors)
	require.NoError(t, err, "failed to create recursive watcher")

	go func() {
		// This should be ignored
		rw.w.Events <- fsnotify.Event{Name: "file.ignore.templ"}
		// This should pass
		rw.w.Events <- fsnotify.Event{Name: "file.keep.templ"}
	}()

	count := 0
	exp := time.After(300 * time.Millisecond)
	for {
		select {
		case <-rw.Events:
			count++
		case <-exp:
			assert.Equal(t, 1, count)
			cancel()
			assert.NoError(t, rw.Close(), "closing watcher")
			return
		}
	}
}

func TestIgnorePatternTakesPrecedenceOverWatchPattern(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	events := make(chan fsnotify.Event, 2)
	errors := make(chan error)
	watchPattern := regexp.MustCompile(`.*\.templ$`)
	ignorePattern := regexp.MustCompile(`.*\.ignore\.templ$`)

	rw, err := Recursive(ctx, watchPattern, ignorePattern, nil, events, errors)
	require.NoError(t, err)

	go func() {
		rw.w.Events <- fsnotify.Event{Name: "file.ignore.templ"}
	}()

	exp := time.After(300 * time.Millisecond)
	select {
	case <-rw.Events:
		t.Errorf("expected no events because ignore should win")
	case <-exp:
		cancel()
		_ = rw.Close()
	}
}
