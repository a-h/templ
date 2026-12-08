package runtime

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGeneratedTemplate(t *testing.T) {
	f := func(input GeneratedComponentInput) error {
		_, err := input.Writer.Write([]byte("Hello, World!"))
		return err
	}
	sb := new(strings.Builder)
	err := GeneratedTemplate(f).Render(context.Background(), sb)
	assert.NoError(t, err)
	assert.Equal(t, "Hello, World!", sb.String())
}
