package parser

import (
	"bytes"
	"github.com/a-h/templ/internal/jstokenizer"
	"path/filepath"
	"strings"
	"testing"

	_ "embed"

	"github.com/a-h/parse"
	"github.com/a-h/templ/runtime"
	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/txtar"
)

func TestScriptElementParserPlain(t *testing.T) {
	files, _ := filepath.Glob("scriptparsertestdata/*.txt")
	if len(files) == 0 {
		t.Errorf("no test files found")
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			a, err := txtar.ParseFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if len(a.Files) != 2 {
				t.Fatalf("expected 2 files, got %d", len(a.Files))
			}

			input := parse.NewInput([]byte(clean(a.Files[0].Data)))
			result, ok, err := scriptElement.Parse(input)
			if err != nil {
				t.Fatalf("parser error: %v", err)
			}
			if !ok {
				t.Fatalf("failed to parse at %d", input.Index())
			}

			se, isScriptElement := result.(*ScriptElement)
			if !isScriptElement {
				t.Fatalf("expected ScriptElement, got %T", result)
			}

			var actual strings.Builder
			for _, content := range se.Contents {
				if content.GoCode != nil {
					t.Fatalf("expected plain text, got GoCode")
				}
				if content.Value == nil {
					t.Fatalf("expected plain text, got nil")
				}
				actual.WriteString(*content.Value)
			}

			expected := clean(a.Files[1].Data)
			if diff := cmp.Diff(string(expected), actual.String()); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func TestScriptElementParser(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected *ScriptElement
	}{
		{
			name:  "no content",
			input: `<script></script>`,
			expected: &ScriptElement{
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 8, Col: 8}, To: Position{Index: 17, Col: 17}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 17, Line: 0, Col: 17},
				},
			},
		},
		{
			name:  "vbscript",
			input: `<script type="vbscript">dim x = 1</script>`,
			expected: &ScriptElement{
				Attributes: []Attribute{
					&ConstantAttribute{
						Value: "vbscript",
						Key: ConstantAttributeKey{
							Name: "type",
							NameRange: Range{
								From: Position{Index: 8, Line: 0, Col: 8},
								To:   Position{Index: 12, Line: 0, Col: 12},
							},
						},
						ValueRange: Range{
							From: Position{Index: 14, Line: 0, Col: 14},
							To:   Position{Index: 22, Line: 0, Col: 22},
						},
						Range: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 23, Line: 0, Col: 23},
						},
					},
				},
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("dim x = 1"),
				},
				OpenTagRange:  Range{To: Position{Index: 24, Col: 24}},
				CloseTagRange: Range{From: Position{Index: 33, Col: 33}, To: Position{Index: 42, Col: 42}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 42, Line: 0, Col: 42},
				},
			},
		},
		{
			name:  "go expression",
			input: `<script>{{ name }}</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 11, Line: 0, Col: 11},
								To:   Position{Index: 15, Line: 0, Col: 15},
							},
						},
						Range: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 18, Line: 0, Col: 18},
						},
					}, ScriptContentsContextExpression),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 18, Col: 18}, To: Position{Index: 27, Col: 27}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 27, Line: 0, Col: 27},
				},
			},
		},
		{
			name:  "go expression with explicit type",
			input: `<script type="text/javascript">{{ name }}</script>`,
			expected: &ScriptElement{
				Attributes: []Attribute{&ConstantAttribute{
					Value: "text/javascript",
					Key: ConstantAttributeKey{
						Name: "type", NameRange: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 12, Line: 0, Col: 12},
						},
					},
					ValueRange: Range{
						From: Position{Index: 14, Line: 0, Col: 14},
						To:   Position{Index: 29, Line: 0, Col: 29},
					},
					Range: Range{
						From: Position{Index: 8, Line: 0, Col: 8},
						To:   Position{Index: 30, Line: 0, Col: 30},
					},
				}},
				Contents: []ScriptContents{
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 34, Line: 0, Col: 34},
								To:   Position{Index: 38, Line: 0, Col: 38},
							},
						},
						Range: Range{
							From: Position{Index: 31, Line: 0, Col: 31},
							To:   Position{Index: 41, Line: 0, Col: 41},
						},
					}, ScriptContentsContextExpression),
				},
				OpenTagRange:  Range{To: Position{Index: 31, Col: 31}},
				CloseTagRange: Range{From: Position{Index: 41, Col: 41}, To: Position{Index: 50, Col: 50}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 50, Line: 0, Col: 50},
				},
			},
		},
		{
			name:  "go expression with module type",
			input: `<script type="module">{{ name }}</script>`,
			expected: &ScriptElement{
				Attributes: []Attribute{&ConstantAttribute{
					Value: "module",
					Key: ConstantAttributeKey{
						Name: "type", NameRange: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 12, Line: 0, Col: 12},
						},
					},
					ValueRange: Range{
						From: Position{Index: 14, Line: 0, Col: 14},
						To:   Position{Index: 20, Line: 0, Col: 20},
					},
					Range: Range{
						From: Position{Index: 8, Line: 0, Col: 8},
						To:   Position{Index: 21, Line: 0, Col: 21},
					},
				}},
				Contents: []ScriptContents{
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 25, Line: 0, Col: 25},
								To:   Position{Index: 29, Line: 0, Col: 29},
							},
						},
						Range: Range{
							From: Position{Index: 22, Line: 0, Col: 22},
							To:   Position{Index: 32, Line: 0, Col: 32},
						},
					}, ScriptContentsContextExpression),
				},
				OpenTagRange:  Range{To: Position{Index: 22, Col: 22}},
				CloseTagRange: Range{From: Position{Index: 32, Col: 32}, To: Position{Index: 41, Col: 41}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 41, Line: 0, Col: 41},
				},
			},
		},
		{
			name:  "go expression with javascript type",
			input: `<script type="javascript">{{ name }}</script>`,
			expected: &ScriptElement{
				Attributes: []Attribute{&ConstantAttribute{
					Value: "javascript",
					Key: ConstantAttributeKey{
						Name: "type", NameRange: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 12, Line: 0, Col: 12},
						},
					},
					ValueRange: Range{
						From: Position{Index: 14, Line: 0, Col: 14},
						To:   Position{Index: 24, Line: 0, Col: 24},
					},
					Range: Range{
						From: Position{Index: 8, Line: 0, Col: 8},
						To:   Position{Index: 25, Line: 0, Col: 25},
					},
				}},
				Contents: []ScriptContents{
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 29, Line: 0, Col: 29},
								To:   Position{Index: 33, Line: 0, Col: 33},
							},
						},
						Range: Range{
							From: Position{Index: 26, Line: 0, Col: 26},
							To:   Position{Index: 36, Line: 0, Col: 36},
						},
					}, ScriptContentsContextExpression),
				},
				OpenTagRange:  Range{To: Position{Index: 26, Col: 26}},
				CloseTagRange: Range{From: Position{Index: 36, Col: 36}, To: Position{Index: 45, Col: 45}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 45, Line: 0, Col: 45},
				},
			},
		},
		{
			name: "go expression - multiline 1",
			input: `<script>
{{ name }}
</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\n"),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 12, Line: 1, Col: 3},
								To:   Position{Index: 16, Line: 1, Col: 7},
							},
						},
						TrailingSpace: SpaceVertical,
						Range: Range{
							From: Position{Index: 9, Line: 1, Col: 0},
							To:   Position{Index: 20, Line: 2, Col: 0},
						},
					}, ScriptContentsContextExpression),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 20, Line: 2}, To: Position{Index: 29, Line: 2, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 29, Line: 2, Col: 9},
				},
			},
		},
		{
			name:  "go expression in single quoted string",
			input: `<script>var x = '{{ name }}';</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("var x = '"),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 20, Line: 0, Col: 20},
								To:   Position{Index: 24, Line: 0, Col: 24},
							},
						},
						Range: Range{
							From: Position{Index: 17, Line: 0, Col: 17},
							To:   Position{Index: 27, Line: 0, Col: 27},
						},
					}, ScriptContentsContextString),
					NewScriptContentsScriptCode("';"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 29, Col: 29}, To: Position{Index: 38, Col: 38}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 38, Line: 0, Col: 38},
				},
			},
		},
		{
			name:  "go expression in double quoted string",
			input: `<script>var x = "{{ name }}";</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("var x = \""),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 20, Line: 0, Col: 20},
								To:   Position{Index: 24, Line: 0, Col: 24},
							},
						},
						Range: Range{
							From: Position{Index: 17, Line: 0, Col: 17},
							To:   Position{Index: 27, Line: 0, Col: 27},
						},
					}, ScriptContentsContextString),
					NewScriptContentsScriptCode("\";"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 29, Col: 29}, To: Position{Index: 38, Col: 38}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 38, Line: 0, Col: 38},
				},
			},
		},
		{
			name: "go expression in double quoted multiline string",
			input: `<script>var x = "This is a test \
{{ name }} \
to see if it works";</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("var x = \"This is a test \\\n"),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 37, Line: 1, Col: 3},
								To:   Position{Index: 41, Line: 1, Col: 7},
							},
						},
						TrailingSpace: SpaceHorizontal,
						Range: Range{
							From: Position{Index: 34, Line: 1, Col: 0},
							To:   Position{Index: 45, Line: 1, Col: 11},
						},
					}, ScriptContentsContextString),
					NewScriptContentsScriptCode("\\\nto see if it works\";"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 67, Line: 2, Col: 20}, To: Position{Index: 76, Line: 2, Col: 29}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 76, Line: 2, Col: 29},
				},
			},
		},
		{
			name:  "go expression in backtick quoted string",
			input: `<script>var x = ` + "`" + "{{ name }}" + "`" + `;</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("var x = `"),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "name",
							Range: Range{
								From: Position{Index: 20, Line: 0, Col: 20},
								To:   Position{Index: 24, Line: 0, Col: 24},
							},
						},
						Range: Range{
							From: Position{Index: 17, Line: 0, Col: 17},
							To:   Position{Index: 27, Line: 0, Col: 27},
						},
					}, ScriptContentsContextTemplateLiteral),
					NewScriptContentsScriptCode("`;"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 29, Col: 29}, To: Position{Index: 38, Col: 38}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 38, Line: 0, Col: 38},
				},
			},
		},
		{
			name: "single line commented out go expressions are ignored",
			input: `<script>
// {{ name }}
</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\n"),
					NewScriptContentsScriptCode("// {{ name }}\n"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 23, Line: 2}, To: Position{Index: 32, Line: 2, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 32, Line: 2, Col: 9},
				},
			},
		},
		{
			name: "single line comments after expressions are allowed",
			input: `<script>
const category = path.split('/')[2]; // example comment
</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\nconst category = path.split('/')[2]; "),
					NewScriptContentsScriptCode("// example comment\n"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 65, Line: 2}, To: Position{Index: 74, Line: 2, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 74, Line: 2, Col: 9},
				},
			},
		},
		{
			name: "multiline commented out go expressions are ignored",
			input: `<script>
/* There's some content
{{ name }}
but it's commented out */
</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\n"),
					NewScriptContentsScriptCode("/* There's some content\n{{ name }}\nbut it's commented out */\n"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 70, Line: 4}, To: Position{Index: 79, Line: 4, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 79, Line: 4, Col: 9},
				},
			},
		},
		{
			name: "non js content is parsed raw",
			input: `<script type="text/hyperscript">
set tier_1 to #tier-1's value
</script>`,
			expected: &ScriptElement{
				Attributes: []Attribute{&ConstantAttribute{
					Value: "text/hyperscript",
					Key: ConstantAttributeKey{
						Name: "type", NameRange: Range{
							From: Position{Index: 8, Line: 0, Col: 8},
							To:   Position{Index: 12, Line: 0, Col: 12},
						},
					},
					ValueRange: Range{
						From: Position{Index: 14, Line: 0, Col: 14},
						To:   Position{Index: 30, Line: 0, Col: 30},
					},
					Range: Range{
						From: Position{Index: 8, Line: 0, Col: 8},
						To:   Position{Index: 31, Line: 0, Col: 31},
					},
				}},
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\nset tier_1 to #tier-1's value\n"),
				},
				OpenTagRange:  Range{To: Position{Index: 32, Col: 32}},
				CloseTagRange: Range{From: Position{Index: 63, Line: 2}, To: Position{Index: 72, Line: 2, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 72, Line: 2, Col: 9},
				},
			},
		},
		{
			name: "regexp expressions",
			input: `<script>
const result = call(1000 / 10, {{ data }}, 1000 / 10);
</script>`,
			expected: &ScriptElement{
				Contents: []ScriptContents{
					NewScriptContentsScriptCode("\nconst result = call(1000 / 10, "),
					NewScriptContentsGo(&GoCode{
						Expression: Expression{
							Value: "data",
							Range: Range{
								From: Position{Index: 43, Line: 1, Col: 34},
								To:   Position{Index: 47, Line: 1, Col: 38},
							},
						},
						Range: Range{
							From: Position{Index: 40, Line: 1, Col: 31},
							To:   Position{Index: 50, Line: 1, Col: 41},
						},
					}, ScriptContentsContextExpression),
					NewScriptContentsScriptCode(", 1000 / 10);\n"),
				},
				OpenTagRange:  Range{To: Position{Index: 8, Col: 8}},
				CloseTagRange: Range{From: Position{Index: 64, Line: 2}, To: Position{Index: 73, Line: 2, Col: 9}},
				Range: Range{
					From: Position{Index: 0, Line: 0, Col: 0},
					To:   Position{Index: 73, Line: 2, Col: 9},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := parse.NewInput([]byte(tt.input))
			result, ok, err := scriptElement.Parse(input)
			if err != nil {
				t.Fatalf("parser error: %v", err)
			}
			if !ok {
				t.Fatalf("failed to parse at %d", input.Index())
			}
			if diff := cmp.Diff(tt.expected, result); diff != "" {
				t.Error(diff)
			}
		})
	}
}

// scriptContentsContextEscape mirrors the Context-to-function mapping in
// generator.go, so that the test below can show what a given Context
// actually produces in rendered output, rather than asserting on the
// Context enum value itself.
func scriptContentsContextEscape(c ScriptContentsContext, value string) (string, error) {
	switch c {
	case ScriptContentsContextString:
		return runtime.ScriptContentInsideStringLiteral(value)
	case ScriptContentsContextTemplateLiteral:
		return runtime.ScriptContentInsideTemplateLiteral(value)
	case ScriptContentsContextRegexp:
		return runtime.ScriptContentInsideRegexp(value)
	case ScriptContentsContextRegexpStart:
		escaped, err := runtime.ScriptContentInsideRegexp(value)
		return "(?:)" + escaped, err
	default:
		return runtime.ScriptContentOutsideStringLiteral(value)
	}
}

// TestScriptElementRendersGoExpressionsWithPositionAppropriateEscaping covers
// GHSA-jq3r-rjqp-mwgj. Each case supplies the literal value "${x}" for every
// {{ }} expression in the input, and asserts the exact text that ends up in
// the rendered <script> body. "${x}" is used because it shows the difference
// a position's escaping makes: '$' and '{' have no special meaning inside an
// ordinary quoted string or a JSON-encoded value, but inside a backtick
// quoted template literal they must be hex-escaped, or the browser would
// evaluate "${x}" as a JavaScript substitution instead of treating it as text.
func TestScriptElementRendersGoExpressionsWithPositionAppropriateEscaping(t *testing.T) {
	const value = "${x}"
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "a value directly inside a backtick template literal is hex-escaped so ${x} cannot be evaluated",
			input:    "<script>var a = `{{ name }}`;</script>",
			expected: `var a = ` + "`" + `\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a value inside a dollar-brace substitution is JSON encoded, so it is quoted rather than evaluated",
			input:    "<script>var a = `${ {{ name }} }`;</script>",
			expected: `var a = ` + "`" + `${ "${x}"}` + "`" + `;`,
		},
		{
			name:     "a value after a dollar-brace substitution has closed is template-literal text again",
			input:    "<script>var a = `${ {{ x }} }{{ y }}`;</script>",
			expected: `var a = ` + "`" + `${ "${x}"}\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a brace in a string inside a substitution does not keep the substitution open",
			input:    "<script>var a = `${\"{\"}{{ name }}`;</script>",
			expected: `var a = ` + "`" + `${"{"}\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a brace in a single quoted string inside a substitution does not keep the substitution open",
			input:    "<script>var a = `${'{'}{{ name }}`;</script>",
			expected: `var a = ` + "`" + `${'{'}\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a closing brace in a string inside a substitution does not end the substitution",
			input:    "<script>var a = `${ \"}\" + {{ name }} }`;</script>",
			expected: `var a = ` + "`" + `${ "}" + "${x}"}` + "`" + `;`,
		},
		{
			name:     "a brace in a comment inside a substitution does not keep the substitution open",
			input:    "<script>var a = `${ 1 /* { */ }{{ name }}`;</script>",
			expected: `var a = ` + "`" + `${ 1 /* { */ }\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "an object literal inside a substitution keeps the substitution open until its own brace closes",
			input:    "<script>var a = `${ f({ a: 1 }) + {{ x }} }{{ y }}`;</script>",
			expected: `var a = ` + "`" + `${ f({ a: 1 }) + "${x}"}\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a value in a nested template literal inside a substitution is hex-escaped",
			input:    "<script>var a = `${ `{{ x }}` }{{ y }}`;</script>",
			expected: `var a = ` + "`" + `${ ` + "`" + `\u0024\u007bx\u007d` + "`" + ` }\u0024\u007bx\u007d` + "`" + `;`,
		},
		{
			name:     "a value in a string inside a substitution is string escaped",
			input:    "<script>var a = `${ \"{{ x }}\" }`;</script>",
			expected: `var a = ` + "`" + `${ "${x}" }` + "`" + `;`,
		},
		{
			name:     "comment markers in a string after a value remain string data",
			input:    `<script>var a = "{{ x }}/*"; var b = {{ y }};</script>`,
			expected: `var a = "${x}/*"; var b = "${x}";`,
		},
		{
			name:     "a slash after a value is division, so a later quote is not mistaken for regexp text",
			input:    `<script>var a = b / 2; var c = "/"; var d = {{ x }};</script>`,
			expected: `var a = b / 2; var c = "/"; var d = "${x}";`,
		},
		{
			name:     "a slash after a closing parenthesis is division",
			input:    `<script>var a = (b) / 2; var c = "/"; var d = {{ x }};</script>`,
			expected: `var a = (b) / 2; var c = "/"; var d = "${x}";`,
		},
		{
			name:     "a slash after a keyword starts a regexp, so a quote inside it is not a string",
			input:    `<script>function f(s) { return /"/.test(s); } var d = {{ x }};</script>`,
			expected: `function f(s) { return /"/.test(s); } var d = "${x}";`,
		},
		{
			name:     "a slash after an assignment starts a regexp, so a quote inside it is not a string",
			input:    `<script>var r = /'/g; var d = {{ x }};</script>`,
			expected: `var r = /'/g; var d = "${x}";`,
		},
		{
			name:     "a slash after a value inside a substitution is division",
			input:    "<script>var a = `${ b / 2 }{{ x }}`; var c = \"/\";</script>",
			expected: `var a = ` + "`" + `${ b / 2 }\u0024\u007bx\u007d` + "`" + `; var c = "/";`,
		},
		{
			name:     "a value inside a double quoted string is left alone, since $ and { aren't special there",
			input:    `<script>var a = "{{ name }}";</script>`,
			expected: `var a = "${x}";`,
		},
		{
			name:     "a value outside any string literal is JSON encoded",
			input:    "<script>var a = {{ name }};</script>",
			expected: `var a = "${x}";`,
		},
		{
			name:     "a slash after the condition of an if statement starts a regexp, so a quote inside it is not a string",
			input:    `<script>if (ok) /"/.test(s); var d = {{ x }};</script>`,
			expected: `if (ok) /"/.test(s); var d = "${x}";`,
		},
		{
			name:     "a value after an HTML open comment is JSON encoded",
			input:    "<script><!-- \"\nvar d = {{ x }};</script>",
			expected: "<!-- \"\nvar d = \"${x}\";",
		},
		{
			name:     "a value in a regexp is regexp escaped",
			input:    `<script>var r = /a{{ x }}/;</script>`,
			expected: `var r = /a\$\{x\}/;`,
		},
		{
			name:     "a value after a CRLF line continuation in a double quoted string is string escaped",
			input:    "<script>var a = \"hello \\\r\n{{ name }}\";</script>",
			expected: "var a = \"hello \\\r\n${x}\";",
		},
		{
			name:     "a value in code after a CRLF line continuation in a string is JSON encoded",
			input:    "<script>var a = \"hello \\\r\nworld\"; var b = {{ name }};</script>",
			expected: "var a = \"hello \\\r\nworld\"; var b = \"${x}\";",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := parse.NewInput([]byte(tt.input))
			result, ok, err := scriptElement.Parse(input)
			if err != nil {
				t.Fatalf("parser error: %v", err)
			}
			if !ok {
				t.Fatalf("failed to parse at %d", input.Index())
			}
			se, isScriptElement := result.(*ScriptElement)
			if !isScriptElement {
				t.Fatalf("expected ScriptElement, got %T", result)
			}
			var actual strings.Builder
			for _, c := range se.Contents {
				if c.Value != nil {
					actual.WriteString(*c.Value)
					continue
				}
				escaped, err := scriptContentsContextEscape(c.Context, value)
				if err != nil {
					t.Fatalf("unexpected error escaping value: %v", err)
				}
				actual.WriteString(escaped)
			}
			if diff := cmp.Diff(tt.expected, actual.String()); diff != "" {
				t.Error(diff)
			}
		})
	}
}

func FuzzScriptParser(f *testing.F) {
	files, _ := filepath.Glob("scriptparsertestdata/*.txt")
	if len(files) == 0 {
		f.Errorf("no test files found")
	}
	for _, file := range files {
		a, err := txtar.ParseFile(file)
		if err != nil {
			f.Fatal(err)
		}
		if len(a.Files) != 2 {
			f.Fatalf("expected 2 files, got %d", len(a.Files))
		}
		f.Add(clean(a.Files[0].Data))
	}

	f.Fuzz(func(t *testing.T, input string) {
		_, _, _ = scriptElement.Parse(parse.NewInput([]byte(input)))
	})
}

func clean(b []byte) string {
	b = bytes.ReplaceAll(b, []byte("$\n"), []byte("\n"))
	b = bytes.TrimSuffix(b, []byte("\n"))
	return string(b)
}

func TestEveryJSTokenizerContextHasAScriptContentsContext(t *testing.T) {
	for c := jstokenizer.ContextCode; c <= jstokenizer.ContextRegexpStart; c++ {
		if _, ok := jsTokenizerContextToScriptContentsContext[c]; !ok {
			t.Errorf("jstokenizer context %d has no script contents context, so values in it would be JSON encoded", c)
		}
	}
}

// TestScriptElementParserErrors covers <script after an unclosed <!-- in a script
// element. The HTML parser of a browser reads <!-- as the start of escaped script
// data, even within a JavaScript string or comment, and after <!-- and then
// <script, a </script> end tag does not end the element. templ would end the
// element where the browser does not, and escape the Go expressions that follow
// as HTML rather than JavaScript. See
// https://html.spec.whatwg.org/multipage/scripting.html#restrictions-for-contents-of-script-elements.
func TestScriptElementParserErrors(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected error
	}{
		{
			name:     "a script start tag after an HTML open comment in code is an error",
			input:    "<script><!-- <script>\n</script>",
			expected: parse.Error(errScriptStartTagInEscapedScriptData, parse.Position{Index: 13, Line: 0, Col: 13}),
		},
		{
			name:     "a Go expression whose context depends on an ambiguous slash is an error",
			input:    `<script>if (b) {} /"/.test(s); var a = {{ x }};</script>`,
			expected: parse.Error(errGoExpressionContextIsAmbiguous, parse.Position{Index: 39, Line: 0, Col: 39}),
		},
		{
			name:     "a script start tag after an HTML open comment in a string is an error",
			input:    `<script>var s = "<!--<script>";</script>`,
			expected: parse.Error(errScriptStartTagInEscapedScriptData, parse.Position{Index: 21, Line: 0, Col: 21}),
		},
		{
			name:     "a script start tag in a string after an HTML open comment in a JavaScript comment is an error",
			input:    "<script>// <!--\nvar s = \"<script \";</script>",
			expected: parse.Error(errScriptStartTagInEscapedScriptData, parse.Position{Index: 25, Line: 1, Col: 9}),
		},
		{
			name:     "an uppercase script start tag after an HTML open comment is an error",
			input:    `<script>var s = "<!--<SCRIPT/";</script>`,
			expected: parse.Error(errScriptStartTagInEscapedScriptData, parse.Position{Index: 21, Line: 0, Col: 21}),
		},
		{
			name:     "a Go expression between dashes is not assumed to close an HTML open comment",
			input:    `<script>var s = "<!-- -{{ x }}-> <script>";</script>`,
			expected: parse.Error(errScriptStartTagInEscapedScriptData, parse.Position{Index: 33, Line: 0, Col: 33}),
		},
		{
			name:     "an uppercase script end tag in a string is an error, because the browser ends the element there",
			input:    `<script>var s = "</SCRIPT>";</script>`,
			expected: parse.Error(errScriptEndTagNotRecognized, parse.Position{Index: 17, Line: 0, Col: 17}),
		},
		{
			name:     "a script end tag followed by a space in a string is an error, because the browser ends the element there",
			input:    `<script>var s = "</script >";</script>`,
			expected: parse.Error(errScriptEndTagNotRecognized, parse.Position{Index: 17, Line: 0, Col: 17}),
		},
		{
			name:     "a script end tag after an HTML open comment is an error, because the browser ends the element there",
			input:    "<script>var s = \"<!-- </script\t\";</script>",
			expected: parse.Error(errScriptEndTagNotRecognized, parse.Position{Index: 22, Line: 0, Col: 22}),
		},
		{
			name:     "a Go expression directly after part of a script end tag is an error, because its value could complete the tag",
			input:    `<script>var s = "</scr{{ x }}";</script>`,
			expected: parse.Error(errGoExpressionCompletesTag, parse.Position{Index: 22, Line: 0, Col: 22}),
		},
		{
			name:     "a Go expression directly after a less than sign is an error, because its value could form an HTML open comment",
			input:    `<script>var s = "<{{ x }}";</script>`,
			expected: parse.Error(errGoExpressionCompletesTag, parse.Position{Index: 18, Line: 0, Col: 18}),
		},
		{
			name:     "a Go expression directly after part of a script start tag is an error, because its value could complete the tag",
			input:    `<script>var s = "<!-- <SCR{{ x }}";</script>`,
			expected: parse.Error(errGoExpressionCompletesTag, parse.Position{Index: 26, Line: 0, Col: 26}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := scriptElement.Parse(parse.NewInput([]byte(tt.input)))
			if diff := cmp.Diff(tt.expected, err); diff != "" {
				t.Error(diff)
			}
		})
	}
}

// TestScriptElementParserAcceptsHTMLComments covers HTML comment markers that do
// not change where the browser ends a script element.
func TestScriptElementParserAcceptsHTMLComments(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "an HTML open comment without a script start tag is accepted",
			input: `<script>var s = "<!--";</script>`,
		},
		{
			name:  "a script start tag after a closed HTML comment is accepted",
			input: `<script>var s = "<!-- --> <script>";</script>`,
		},
		{
			name:  "a script start tag after an HTML comment that closes immediately is accepted",
			input: `<script>var s = "<!--> <script>";</script>`,
		},
		{
			name:  "a script start tag without an HTML open comment is accepted",
			input: `<script>var s = "<script>";</script>`,
		},
		{
			name:  "a Go expression after a less than sign and a space is accepted",
			input: `<script>if (a < {{ x }}) {}</script>`,
		},
		{
			name:  "a Go expression after a complete HTML open comment is accepted",
			input: `<script>var s = "<!--{{ x }}";</script>`,
		},
		{
			name:  "an end tag for another element in a string is accepted",
			input: `<script>var s = "</div></scripts>";</script>`,
		},
		{
			name:  "a Go expression after part of a script start tag without an HTML open comment is accepted, because only an escaped script start tag changes where the element ends",
			input: `<script>var s = "<scr{{ x }}";</script>`,
		},
		{
			name:  "a script start tag after an HTML open comment that was closed by --> with extra dashes is accepted",
			input: `<script>var s = "<!-- ---> <script>";</script>`,
		},
		{
			name:  "a tag that starts with script after an HTML open comment is accepted",
			input: `<script>var s = "<!-- <scripts>";</script>`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok, err := scriptElement.Parse(parse.NewInput([]byte(tt.input)))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !ok {
				t.Fatal("expected the script element to be parsed")
			}
		})
	}
}
