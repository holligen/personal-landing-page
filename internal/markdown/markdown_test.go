package markdown

import (
	"fmt"
	"strings"
	"testing"
)

func TestRenderBasicMarkdown(t *testing.T) {
	input := "## Title\n\nHello **world** and *friends* with `code`.\n\n- Item 1\n- [Go](https://go.dev)\n"
	got := Render(input)

	for _, want := range []string{
		"<h2>Title</h2>",
		"<p>Hello <strong>world</strong> and <em>friends</em> with <code>code</code>.</p>",
		"<ul>",
		"<li>Item 1</li>",
		`<a href="https://go.dev" target="_blank" rel="noopener noreferrer">Go</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Render() missing %q in:\n%s", want, got)
		}
	}
}

func TestRenderNeutralizesXSS(t *testing.T) {
	input := `<script>alert(1)</script> [click](javascript:alert(1))`
	got := Render(input)

	if strings.Contains(got, "<script>") {
		t.Fatalf("raw script tag was not escaped: %s", got)
	}
	if strings.Contains(got, "javascript:") {
		t.Fatalf("javascript: link was not stripped: %s", got)
	}
}

func TestRenderManyInlineCodeSpansAndAsteriskURLs(t *testing.T) {
	var parts []string
	for i := 0; i < 48; i++ {
		parts = append(parts, fmt.Sprintf("`span_%d`", i))
	}
	parts = append(parts, "[**Thesis**](https://example.com/*ir*imaging*thesis*)")

	got := Render(strings.Join(parts, " "))

	for i := 0; i < 48; i++ {
		want := fmt.Sprintf("<code>span_%d</code>", i)
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s in output:\n%s", want, got)
		}
	}
	wantLink := `<a href="https://example.com/*ir*imaging*thesis*" target="_blank" rel="noopener noreferrer"><strong>Thesis</strong></a>`
	if !strings.Contains(got, wantLink) {
		t.Fatalf("asterisk URL or bold label corrupted; got:\n%s", got)
	}
}
