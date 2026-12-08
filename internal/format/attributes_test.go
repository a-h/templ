package format

import (
	"testing"

	parser "github.com/a-h/templ/parser/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAttributes(t *testing.T) {
	tests := []struct {
		name     string
		children []parser.Node
		command  string
		check    func(t *testing.T, children []parser.Node)
	}{
		{
			name:     "no children returns nil without calling prettier",
			children: nil,
			command:  "nonexistent-command-that-would-fail",
		},
		{
			name: "no constant attributes returns nil without calling prettier",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ExpressionAttribute{},
					},
				},
			},
			command: "nonexistent-command-that-would-fail",
		},
		{
			name: "expression attribute keys are skipped",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{Key: parser.ExpressionAttributeKey{}, Value: "foo"},
					},
				},
			},
			command: "nonexistent-command-that-would-fail",
		},
		{
			name: "passthrough with cat preserves values",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "class"},
							Value: "text-lg font-medium",
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, "text-lg font-medium", ca.Value)
			},
		},
		{
			name: "empty attribute value survives round-trip",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "name"},
							Value: "",
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Empty(t, ca.Value)
			},
		},
		{
			name: "single quote flag is re-evaluated when value contains double quote",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:         parser.ConstantAttributeKey{Name: "title"},
							Value:       `He said "hello"`,
							SingleQuote: false,
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.True(t, ca.SingleQuote, "value contains a double quote")
			},
		},
		{
			name: "single quote flag is cleared when value does not contain double quote",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:         parser.ConstantAttributeKey{Name: "class"},
							Value:       "no-quotes-here",
							SingleQuote: true,
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.False(t, ca.SingleQuote, "value contains no double quote")
			},
		},
		{
			name: "HTML special characters round-trip correctly",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "data-value"},
							Value: `<script>&amp;`,
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, `<script>&amp;`, ca.Value)
			},
		},
		{
			name: "multiple elements are correlated correctly",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "class"},
							Value: "first",
						},
					},
				},
				&parser.Element{
					Name: "span",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "class"},
							Value: "second",
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				first := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				second := children[1].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, "first", first.Value)
				assert.Equal(t, "second", second.Value)
			},
		},
		{
			name: "conditional branches with duplicate keys are formatted independently",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConditionalAttribute{
							Then: []parser.Attribute{
								&parser.ConstantAttribute{
									Key:   parser.ConstantAttributeKey{Name: "class"},
									Value: "then-class",
								},
							},
							Else: []parser.Attribute{
								&parser.ConstantAttribute{
									Key:   parser.ConstantAttributeKey{Name: "class"},
									Value: "else-class",
								},
							},
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				cond := children[0].(*parser.Element).Attributes[0].(*parser.ConditionalAttribute)
				thenAttr := cond.Then[0].(*parser.ConstantAttribute)
				elseAttr := cond.Else[0].(*parser.ConstantAttribute)
				assert.Equal(t, "then-class", thenAttr.Value)
				assert.Equal(t, "else-class", elseAttr.Value)
			},
		},
		{
			name: "nested elements are collected via visitor",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "class"},
							Value: "outer",
						},
					},
					Children: []parser.Node{
						&parser.Element{
							Name: "span",
							Attributes: []parser.Attribute{
								&parser.ConstantAttribute{
									Key:   parser.ConstantAttributeKey{Name: "class"},
									Value: "inner",
								},
							},
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				outer := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				inner := children[0].(*parser.Element).Children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, "outer", outer.Value)
				assert.Equal(t, "inner", inner.Value)
			},
		},
		{
			name: "elements inside control flow are collected via visitor",
			children: []parser.Node{
				&parser.IfExpression{
					Then: []parser.Node{
						&parser.Element{
							Name: "div",
							Attributes: []parser.Attribute{
								&parser.ConstantAttribute{
									Key:   parser.ConstantAttributeKey{Name: "class"},
									Value: "conditional",
								},
							},
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.IfExpression).Then[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, "conditional", ca.Value)
			},
		},
		{
			name: "mixed-case attribute keys survive HTML parser lowercasing",
			children: []parser.Node{
				&parser.Element{
					Name: "select",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "optionC"},
							Value: "test",
						},
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "onMouseover"},
							Value: "handler()",
						},
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "CLASS"},
							Value: "my-class",
						},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				attrs := children[0].(*parser.Element).Attributes
				ca0 := attrs[0].(*parser.ConstantAttribute)
				assert.Equal(t, "test", ca0.Value, "optionC")
				ca1 := attrs[1].(*parser.ConstantAttribute)
				assert.Equal(t, "handler()", ca1.Value, "onMouseover")
				ca2 := attrs[2].(*parser.ConstantAttribute)
				assert.Equal(t, "my-class", ca2.Value, "CLASS")
			},
		},
		{
			name: "mixed attribute types only collect constant attributes",
			children: []parser.Node{
				&parser.Element{
					Name: "div",
					Attributes: []parser.Attribute{
						&parser.ConstantAttribute{
							Key:   parser.ConstantAttributeKey{Name: "class"},
							Value: "keep",
						},
						&parser.ExpressionAttribute{},
						&parser.BoolConstantAttribute{},
						&parser.BoolExpressionAttribute{},
						&parser.SpreadAttributes{},
					},
				},
			},
			command: "cat",
			check: func(t *testing.T, children []parser.Node) {
				t.Helper()
				ca := children[0].(*parser.Element).Attributes[0].(*parser.ConstantAttribute)
				assert.Equal(t, "keep", ca.Value)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			batch := newPrettierBatch(tt.command)
			require.NoError(t, batch.AddAttributes(tt.children))
			require.NoError(t, batch.Run())
			if tt.check != nil {
				tt.check(t, tt.children)
			}
		})
	}
}
