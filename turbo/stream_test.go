package turbo

import (
	"bytes"
	"context"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/a-h/templ"
	"github.com/a-h/templ/internal/htmlfind"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

var contentTemplate = templ.ComponentFunc(func(ctx context.Context, w io.Writer) error {
	_, err := io.WriteString(w, "content")
	return err
})

func TestStreamReplace(t *testing.T) {
	// Arrange.
	w := httptest.NewRecorder()

	require.NoError(t, Replace(w, "replaceTarget", contentTemplate))

	// Act.
	bdy := w.Body.Bytes()
	doc, err := html.Parse(bytes.NewReader(bdy))
	require.NoError(t, err)

	// Assert.
	match := htmlfind.Element("turbo-stream", htmlfind.Attr("action", "replace"), htmlfind.Attr("target", "replaceTarget"))
	var count int
	for _, node := range htmlfind.All(doc, match) {
		count++
		assert.Equalf(t, "content", strings.TrimSpace(node.FirstChild.FirstChild.Data), "response body:\n%s", bdy)
	}
	assert.Equal(t, 1, count)
}

func TestStream(t *testing.T) {
	w := httptest.NewRecorder()

	// Append.
	expectedAppends := 2
	for range expectedAppends {
		require.NoError(t, Append(w, "appendTarget", contentTemplate))
	}
	// Prepend.
	expectedPrepends := 3
	for range expectedPrepends {
		require.NoError(t, Prepend(w, "prependTarget", contentTemplate))
	}
	// Replace.
	expectedReplaces := 4
	for range expectedReplaces {
		require.NoError(t, Replace(w, "replaceTarget", contentTemplate))
	}
	// Update.
	expectedUpdates := 5
	for range expectedUpdates {
		require.NoError(t, Update(w, "updateTarget", contentTemplate))
	}
	// Remove.
	expectedRemoves := 6
	for range expectedRemoves {
		require.NoError(t, Remove(w, "removeTarget"))
	}

	doc, err := html.Parse(w.Body)
	require.NoError(t, err)

	appends := htmlfind.All(doc, htmlfind.Element("turbo-stream", htmlfind.Attr("action", "append"), htmlfind.Attr("target", "appendTarget")))
	assert.Len(t, appends, expectedAppends)
	prepends := htmlfind.All(doc, htmlfind.Element("turbo-stream", htmlfind.Attr("action", "prepend"), htmlfind.Attr("target", "prependTarget")))
	assert.Len(t, prepends, expectedPrepends)
	replaces := htmlfind.All(doc, htmlfind.Element("turbo-stream", htmlfind.Attr("action", "replace"), htmlfind.Attr("target", "replaceTarget")))
	assert.Len(t, replaces, expectedReplaces)
	updates := htmlfind.All(doc, htmlfind.Element("turbo-stream", htmlfind.Attr("action", "update"), htmlfind.Attr("target", "updateTarget")))
	assert.Len(t, updates, expectedUpdates)
	removes := htmlfind.All(doc, htmlfind.Element("turbo-stream", htmlfind.Attr("action", "remove"), htmlfind.Attr("target", "removeTarget")))
	assert.Len(t, removes, expectedRemoves)
	assert.Equal(t, "text/vnd.turbo-stream.html", w.Result().Header.Get("Content-Type"))
}

func TestIsTurboRequest(t *testing.T) {
	turboRequest := httptest.NewRequest("GET", "/", nil)
	assert.False(t, IsTurboRequest(turboRequest))
	turboRequest.Header.Add("accept", "text/vnd.turbo-stream.html")
	assert.True(t, IsTurboRequest(turboRequest))
}
