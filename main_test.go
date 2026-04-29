package main

import (
	"encoding/json"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParseMarkdownBasic(t *testing.T) {
	in := `# Title

Intro

## Child

Body`
	doc, err := parseMarkdown(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if doc.Title != "Title" {
		t.Fatalf("title mismatch: %q", doc.Title)
	}
	if len(doc.Headings) != 1 || len(doc.Headings[0].Children) != 1 {
		t.Fatalf("unexpected heading tree: %+v", doc.Headings)
	}
}

func TestRenderMarkdown(t *testing.T) {
	doc := &Document{Headings: []*HeadingNode{{
		Level: 1,
		Name:  "A",
		Text:  "alpha",
		Children: []*HeadingNode{{
			Level: 2,
			Name:  "B",
			Text:  "beta",
		}},
	}}}
	out := renderMarkdown(doc)
	if !strings.Contains(out, "# A") || !strings.Contains(out, "## B") {
		t.Fatalf("missing headings in output: %s", out)
	}
}

func TestDeepNestedH1ToH6SchemaForJQ(t *testing.T) {
	in := `# H1

root text

## H2

l2 text

### H3

l3 text

#### H4

l4 text

##### H5

l5 text

###### H6

l6 text`

	doc, err := parseMarkdown(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}

	if len(doc.Headings) != 1 {
		t.Fatalf("expected top-level headings array size 1, got %d", len(doc.Headings))
	}

	h1 := doc.Headings[0]
	if h1.Level != 1 || h1.Name != "H1" {
		t.Fatalf("unexpected h1: %+v", h1)
	}

	h2 := h1.Children[0]
	h3 := h2.Children[0]
	h4 := h3.Children[0]
	h5 := h4.Children[0]
	h6 := h5.Children[0]

	if h2.Level != 2 || h3.Level != 3 || h4.Level != 4 || h5.Level != 5 || h6.Level != 6 {
		t.Fatalf("unexpected nested levels: %d %d %d %d %d", h2.Level, h3.Level, h4.Level, h5.Level, h6.Level)
	}

	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}

	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}

	headingsAny, ok := m["headings"].([]any)
	if !ok {
		t.Fatalf("headings is not array in json schema: %T", m["headings"])
	}
	if len(headingsAny) != 1 {
		t.Fatalf("expected headings array len 1, got %d", len(headingsAny))
	}

	h1m := headingsAny[0].(map[string]any)
	if _, ok := h1m["level"].(float64); !ok {
		t.Fatalf("level is not numeric json value: %T", h1m["level"])
	}
	if _, ok := h1m["children"].([]any); !ok {
		t.Fatalf("children is not array json value: %T", h1m["children"])
	}
}

func TestYamlSmoke(t *testing.T) {
	doc := &Document{Headings: []*HeadingNode{{Level: 1, Name: "A"}}}
	b, err := yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var back Document
	if err := yaml.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Headings) != 1 || back.Headings[0].Name != "A" {
		t.Fatalf("yaml roundtrip failed: %+v", back)
	}
}
