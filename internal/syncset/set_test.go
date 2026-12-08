package syncset

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSet(t *testing.T) {
	t.Parallel()
	t.Run("Get", func(t *testing.T) {
		t.Run("Returns false for non-existent items", func(t *testing.T) {
			s := New[string]()
			assert.False(t, s.Get("foo"))
		})
	})
	t.Run("Set", func(t *testing.T) {
		s := New[string]()
		t.Run("Can set new item", func(t *testing.T) {
			s.Set("foo")
			assert.True(t, s.Get("foo"))
		})
	})
	t.Run("Delete", func(t *testing.T) {
		s := New[string]()
		t.Run("Returns false for non-existent items", func(t *testing.T) {
			assert.False(t, s.Delete("foo"))
		})
		t.Run("Returns true for existing items", func(t *testing.T) {
			s.Set("foo")
			assert.True(t, s.Delete("foo"))
			assert.False(t, s.Get("foo"))
		})
	})
	t.Run("Count", func(t *testing.T) {
		t.Run("Returns 0 for empty set", func(t *testing.T) {
			s := New[string]()
			assert.Zero(t, s.Count())
		})
		t.Run("Returns correct count for non-empty set", func(t *testing.T) {
			s := New[string]()
			s.Set("foo")
			s.Set("bar")
			assert.Equal(t, 2, s.Count())
		})
		t.Run("Returns correct count after deletions", func(t *testing.T) {
			s := New[string]()
			s.Set("foo")
			s.Set("bar")
			s.Delete("foo")
			assert.Equal(t, 1, s.Count())
		})
		t.Run("Returns correct count after multiple deletions", func(t *testing.T) {
			s := New[string]()
			s.Set("foo")
			s.Set("bar")
			s.Set("baz")
			s.Delete("foo")
			s.Delete("bar")
			assert.Equal(t, 1, s.Count())
		})
	})
}
