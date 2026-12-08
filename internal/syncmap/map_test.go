package syncmap

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMap(t *testing.T) {
	t.Parallel()
	t.Run("Can Set and Get values", func(t *testing.T) {
		m := New[string, int]()
		m.Set("key1", 42)
		v, ok := m.Get("key1")
		assert.True(t, ok)
		assert.Equal(t, 42, v)
	})
	t.Run("Can Delete values", func(t *testing.T) {
		m := New[string, int]()
		m.Set("key1", 42)
		m.Delete("key1")
		_, ok := m.Get("key1")
		assert.False(t, ok)
	})
	t.Run("CompareAndSwap", func(t *testing.T) {
		t.Run("Swaps if condition is met", func(t *testing.T) {
			m := New[string, int]()
			m.Set("key1", 42)
			swapped := m.CompareAndSwap("key1", func(previous, updated int) bool {
				return updated > previous
			}, 50)
			assert.True(t, swapped)
			v, ok := m.Get("key1")
			assert.True(t, ok)
			assert.Equal(t, 50, v)
		})
		t.Run("Does not swap value if condition is not met", func(t *testing.T) {
			m := New[string, int]()
			m.Set("key1", 42)
			swapped := m.CompareAndSwap("key1", func(previous, updated int) bool {
				return updated > previous
			}, 30)
			assert.False(t, swapped)
			v, ok := m.Get("key1")
			assert.True(t, ok)
			assert.Equal(t, 42, v)
		})
		t.Run("Swaps value if it does not exist", func(t *testing.T) {
			m := New[string, int]()
			swapped := m.CompareAndSwap("key1", func(previous, updated int) bool {
				return previous < updated
			}, 50)
			assert.True(t, swapped)
			v, ok := m.Get("key1")
			assert.True(t, ok)
			assert.Equal(t, 50, v)
		})
		t.Run("UpdateIfChanged", func(t *testing.T) {
			t.Run("Swaps if the value is different", func(t *testing.T) {
				m := New[string, int]()
				m.Set("key1", 42)
				swapped := m.CompareAndSwap("key1", UpdateIfChanged, 50)
				assert.True(t, swapped)
				v, ok := m.Get("key1")
				assert.True(t, ok)
				assert.Equal(t, 50, v)
			})
			t.Run("Does not swap if the value is the same", func(t *testing.T) {
				m := New[string, int]()
				m.Set("key1", 42)
				swapped := m.CompareAndSwap("key1", UpdateIfChanged, 42)
				assert.False(t, swapped)
				v, ok := m.Get("key1")
				assert.True(t, ok)
				assert.Equal(t, 42, v)
			})
		})
	})
}
