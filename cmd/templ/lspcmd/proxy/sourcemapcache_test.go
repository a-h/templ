package proxy

import (
	"testing"

	"github.com/a-h/templ/parser/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
)

func TestSourceMapCache(t *testing.T) {
	t.Run("can list URIs", func(t *testing.T) {
		smc := NewSourceMapCache()
		smc.Set("d", parser.NewSourceMap())
		smc.Set("c", parser.NewSourceMap())

		actual := smc.URIs()
		expected := []string{"c", "d"}
		if diff := cmp.Diff(expected, actual); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("can delete entries", func(t *testing.T) {
		smc := NewSourceMapCache()
		smc.Set("a", parser.NewSourceMap())
		smc.Set("b", parser.NewSourceMap())

		smc.Delete("a")
		actual := smc.URIs()
		expected := []string{"b"}
		if diff := cmp.Diff(expected, actual); diff != "" {
			t.Error(diff)
		}
	})
	t.Run("nil source maps", func(t *testing.T) {
		t.Run("are not cached", func(t *testing.T) {
			smc := NewSourceMapCache()

			var sm *parser.SourceMap
			smc.Set("test", sm)

			_, ok := smc.Get("test")
			assert.False(t, ok)
		})
		t.Run("delete existing cache entries", func(t *testing.T) {
			smc := NewSourceMapCache()

			sm := parser.NewSourceMap()
			smc.Set("test", sm)
			_, ok := smc.Get("test")
			assert.True(t, ok)

			sm = nil
			smc.Set("test", sm)
			existing, ok := smc.Get("test")
			assert.False(t, ok)
			assert.Nil(t, existing)
		})
	})
}
