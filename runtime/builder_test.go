package runtime

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetBuilder(t *testing.T) {
	sb := GetBuilder()
	sb.WriteString("test")
	assert.Equal(t, "test", sb.String())
}
