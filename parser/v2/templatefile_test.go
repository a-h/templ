package parser

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplateFileParser(t *testing.T) {
	t.Run("requests migration of legacy formats", func(t *testing.T) {
		input := `{% package templates %}
`
		_, err := ParseString(input)
		assert.Truef(t, err == ErrLegacyFileFormat, "expected ErrLegacyFileFormat, got %v", err)
	})
	t.Run("but can accept a package expression, if one is provided", func(t *testing.T) {
		input := `package goof

templ Hello() {
	Hello
}`
		tf, err := ParseString(input)
		require.NoError(t, err)
		assert.Len(t, tf.Nodes, 1)
		assert.Equal(t, "package goof", tf.Package.Expression.Value)
	})
	t.Run("can start with comments", func(t *testing.T) {
		input := `// Example comment.
package goof

templ Hello() {
	Hello
}`
		tf, err := ParseString(input)
		require.NoError(t, err)
		assert.Len(t, tf.Nodes, 1)
	})
	t.Run("template files can end with Go expressions", func(t *testing.T) {
		input := `package goof

const x = "123"

templ Hello() {
	Hello
}

const y = "456"
`
		tf, err := ParseString(input)
		require.NoError(t, err)
		if len(tf.Nodes) != 3 {
			var nodeTypes []string
			for _, n := range tf.Nodes {
				nodeTypes = append(nodeTypes, reflect.TypeOf(n).Name())
			}
			t.Fatalf("expected 3 nodes, got %d nodes, %v", len(tf.Nodes), nodeTypes)
		}
		expr, isGoExpression := tf.Nodes[0].(*TemplateFileGoExpression)
		if !isGoExpression {
			t.Errorf("0: expected expression, got %t", tf.Nodes[2])
		}
		assert.Equal(t, `const x = "123"`, expr.Expression.Value, "first expression")
		expr, isGoExpression = tf.Nodes[2].(*TemplateFileGoExpression)
		if !isGoExpression {
			t.Errorf("2: expected expression, got %t", tf.Nodes[2])
		}
		assert.Equal(t, `const y = "456"`, expr.Expression.Value, "second expression")
	})
	t.Run("template files can end with string literals", func(t *testing.T) {
		input := `package goof

const x = "123"

templ Hello() {
	Hello
}

const y = ` + "`456`"
		tf, err := ParseString(input)
		require.NoError(t, err)
		if len(tf.Nodes) != 3 {
			var nodeTypes []string
			for _, n := range tf.Nodes {
				nodeTypes = append(nodeTypes, reflect.TypeOf(n).Name())
			}
			t.Fatalf("expected 3 nodes, got %d nodes, %v", len(tf.Nodes), nodeTypes)
		}
		expr, isGoExpression := tf.Nodes[0].(*TemplateFileGoExpression)
		if !isGoExpression {
			t.Errorf("0: expected expression, got %t", tf.Nodes[2])
		}
		assert.Equal(t, `const x = "123"`, expr.Expression.Value, "first expression")
		expr, isGoExpression = tf.Nodes[2].(*TemplateFileGoExpression)
		if !isGoExpression {
			t.Errorf("2: expected expression, got %t", tf.Nodes[2])
		}
		assert.Equal(t, "const y = `456`", expr.Expression.Value, "second expression")
	})
	// https://github.com/a-h/templ/issues/505
	t.Run("template files can contain go expressions followed by multiline templates", func(t *testing.T) {
		input := `package goof

var a = "a"

templ template(
	a string,
) {
}`
		tf, err := ParseString(input)
		require.NoError(t, err)
		if len(tf.Nodes) != 2 {
			var nodeTypes []string
			for _, n := range tf.Nodes {
				nodeTypes = append(nodeTypes, reflect.TypeOf(n).Name())
			}
			t.Fatalf("expected 2 nodes, got %d nodes, %v\n%#v", len(tf.Nodes), nodeTypes, tf)
		}
		expr, isGoExpression := tf.Nodes[0].(*TemplateFileGoExpression)
		if !isGoExpression {
			t.Errorf("0: expected expression, got %t", tf.Nodes[2])
		}
		assert.Equal(t, `var a = "a"`, expr.Expression.Value)
		_, isGoExpression = tf.Nodes[1].(*HTMLTemplate)
		if !isGoExpression {
			t.Errorf("2: expected expression, got %t", tf.Nodes[2])
		}
	})
	t.Run("as you type a templ file, it parses as much as it can, even if there's an error, so that the LSP functions", func(t *testing.T) {
		input := `package main

templ Hello(name string) {
  if nam`
		tf, err := ParseString(input)
		require.Error(t, err)
		require.Len(t, tf.Nodes, 1)
		hello, ok := tf.Nodes[0].(*HTMLTemplate)
		require.Truef(t, ok, "expected HTML template, got %T", tf.Nodes[0])
		// Expect the range of the HTML template to be from `templ Hello` to the end of the input.
		expectedRange := Range{
			From: Position{Index: int64(len("package main\n\n")), Line: 2, Col: 0},
			To:   Position{Index: int64(len(input)), Line: 3, Col: 8},
		}
		if diff := cmp.Diff(expectedRange, hello.Range); diff != "" {
			t.Errorf("expected range %v, got %v\n%s", expectedRange, hello.Range, diff)
		}
		// Inside Hello, we expect an if expression.
		require.Len(t, hello.Children, 2, "expected whitespace and an if expression")
		ie, ok := hello.Children[1].(*IfExpression)
		require.Truef(t, ok, "expected if expression, got %T", hello.Children[0])
		assert.Equal(t, "nam", ie.Expression.Value)
		expectedIfExpressionRange := Range{
			From: Position{Index: 46, Line: 3, Col: 5},
			To:   Position{Index: 49, Line: 3, Col: 8},
		}
		if diff := cmp.Diff(expectedIfExpressionRange, ie.Expression.Range); diff != "" {
			t.Errorf("expected range %v, got %v\n%s", expectedIfExpressionRange, ie.Expression.Range, diff)
		}
	})
}

func TestDefaultPackageName(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "standard filename",
			input:    "/files/on/disk/header.templ",
			expected: "disk",
		},
		{
			name:     "path that starts with numbers",
			input:    "/files/on/123disk/header.templ",
			expected: "main",
		},
		{
			name:     "path that includes hyphens",
			input:    "/files/on/disk-drive/header.templ",
			expected: "main",
		},
		{
			name:     "relative path",
			input:    "header.templ",
			expected: "main",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := getDefaultPackageName(tt.input)
			assert.Equal(t, tt.expected, actual)
		})
	}
}

func TestTemplateFileParserLargeFileWithManyTemplates(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("package main\n\n")
	for i := range 80 {
		_, _ = fmt.Fprintf(&sb, "templ Component%d() {\n", i)
		for j := range 40 {
			_, _ = fmt.Fprintf(&sb, "\t<p>Some HTML content for component %d row %d.</p>\n", i, j)
		}
		sb.WriteString("}\n\n")
	}

	_, err := ParseString(sb.String())
	require.NoError(t, err)
}

func TestTemplateFileParserLargeFileWithManyIfExpressions(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("package main\n\n")
	for i := range 300 {
		_, _ = fmt.Fprintf(&sb, "templ Component%d(variant string) {\n", i)
		sb.WriteString("\tif variant == \"a\" {\n\t\t<p>A</p>\n")
		for j := range 4 {
			_, _ = fmt.Fprintf(&sb, "\t} else if variant == \"%d\" {\n\t\t<p>%d</p>\n", j, j)
		}
		sb.WriteString("\t} else {\n\t\t<p>B</p>\n\t}\n}\n\n")
	}

	_, err := ParseString(sb.String())
	if err != nil {
		t.Fatalf("expected large template file to parse: %v", err)
	}
}
