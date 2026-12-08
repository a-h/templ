package htmlfind_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/a-h/templ/internal/htmlfind"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/html"
)

func TestFind(t *testing.T) {
	tests := []struct {
		name   string
		input  string
		find   htmlfind.Matcher
		assert func(t *testing.T, nodes []*html.Node)
	}{
		{
			name:  "find a paragraph",
			input: "<div><p>hello</p></div>",
			find:  htmlfind.Element("p"),
			assert: func(t *testing.T, nodes []*html.Node) {
				require.Len(t, nodes, 1)
				n := nodes[0]
				assert.Equal(t, "p", n.Data)
				assert.Equal(t, "hello", n.FirstChild.Data)
			},
		},
		{
			name: "find a div with a specific attribute",
			input: `<div class="a">
			  <div class="b">
				  <div class="c"></div>
					</div>
				</div>`,
			find: htmlfind.Element("div", htmlfind.Attr("class", "b")),
			assert: func(t *testing.T, nodes []*html.Node) {
				require.Len(t, nodes, 1)
				n := nodes[0]
				assert.Equal(t, "div", n.Data)
				assert.Equal(t, "b", n.Attr[0].Val)
			},
		},
		{
			name: "find multiple divs with a specific attribute",
			input: `<div class="a">
			  <div class="b">
				  Content A
				</div>
				<div noclass></div>
				<div class="b">
				  Content B
				</div>
				<div class="c">
				</div>
			</div>`,
			find: htmlfind.Element("div", htmlfind.Attr("class", "b")),
			assert: func(t *testing.T, nodes []*html.Node) {
				require.Len(t, nodes, 2)
				for _, n := range nodes {
					assert.Equal(t, "div", n.Data)
					assert.Equal(t, "b", n.Attr[0].Val)
					assert.Contains(t, []string{"Content A", "Content B"}, strings.TrimSpace(n.FirstChild.Data))
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := strings.NewReader(tt.input)
			results, err := htmlfind.AllReader(r, tt.find)
			require.NoError(t, err)
			require.NotNil(t, tt.assert, "no assertion provided")
			tt.assert(t, results)
		})
	}

	t.Run("invalid HTML returns an error", func(t *testing.T) {
		var r errorReader
		finder := func(n *html.Node) bool {
			return n.Data == "p"
		}
		_, err := htmlfind.AllReader(r, finder)
		require.Same(t, errFailedToRead, err)
	})
}

var errFailedToRead = errors.New("failed to read")

type errorReader struct{}

func (errorReader) Read(p []byte) (n int, err error) {
	return 0, errFailedToRead
}
