// Copyright 2026 Chirantan Rajhans and contributors. Licensed under Apache-2.0. See LICENSE.
package cli

import (
	"encoding/json"
	"testing"
)

// docNode mirrors the ProseMirror JSON shape for assertions.
type docNode struct {
	Type    string         `json:"type"`
	Content []docNode      `json:"content"`
	Text    string         `json:"text"`
	Attrs   map[string]any `json:"attrs"`
	Marks   []struct {
		Type string `json:"type"`
	} `json:"marks"`
}

func parseDoc(t *testing.T, md string) docNode {
	t.Helper()
	var doc docNode
	if err := json.Unmarshal([]byte(markdownToProseMirrorExt(md)), &doc); err != nil {
		t.Fatalf("converter emitted invalid JSON: %v", err)
	}
	if doc.Type != "doc" {
		t.Fatalf("root type = %q, want doc", doc.Type)
	}
	return doc
}

func TestButtonDirectives(t *testing.T) {
	// Node shapes verified against a live Substack draft (2026-07-05):
	// created via the editor's Button menu, read back through the drafts
	// API, and round-tripped (PUT + editor reload renders real buttons).
	tests := []struct {
		name     string
		md       string
		wantURL  string
		wantText string
	}{
		{"subscribe", "{{subscribe}}", "%%checkout_url%%", "Subscribe now"},
		{"share", "{{share}}", "%%share_url%%", "Share"},
		{"comment", "{{comment}}", "%%half_magic_comments_url%%", "Leave a comment"},
		{"custom", "{{button:Work with us|https://example.com/work}}", "https://example.com/work", "Work with us"},
		{"custom text may contain pipes", "{{button:Fast | Cheap | Good|https://example.com}}", "https://example.com", "Fast | Cheap | Good"},
		{"inner whitespace tolerated", "{{ subscribe }}", "%%checkout_url%%", "Subscribe now"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parseDoc(t, tt.md)
			if len(doc.Content) != 1 {
				t.Fatalf("node count = %d, want 1", len(doc.Content))
			}
			n := doc.Content[0]
			if n.Type != "button" {
				t.Fatalf("type = %q, want button", n.Type)
			}
			if got := n.Attrs["url"]; got != tt.wantURL {
				t.Errorf("url = %v, want %q", got, tt.wantURL)
			}
			if got := n.Attrs["text"]; got != tt.wantText {
				t.Errorf("text = %v, want %q", got, tt.wantText)
			}
			// The editor emits action/class as explicit nulls; presence
			// matters because we mirror the captured schema exactly.
			for _, key := range []string{"action", "class"} {
				if v, ok := n.Attrs[key]; !ok || v != nil {
					t.Errorf("attrs[%q] = %v (present=%v), want explicit null", key, v, ok)
				}
			}
		})
	}
}

func TestSubscribeWidgetDirective(t *testing.T) {
	t.Run("with caption", func(t *testing.T) {
		doc := parseDoc(t, "{{subscribe-widget:Thanks for reading!}}")
		if len(doc.Content) != 1 {
			t.Fatalf("node count = %d, want 1", len(doc.Content))
		}
		n := doc.Content[0]
		if n.Type != "subscribeWidget" {
			t.Fatalf("type = %q, want subscribeWidget", n.Type)
		}
		if got := n.Attrs["url"]; got != "%%checkout_url%%" {
			t.Errorf("url = %v, want %%%%checkout_url%%%%", got)
		}
		if got := n.Attrs["text"]; got != "Subscribe" {
			t.Errorf("text = %v, want Subscribe", got)
		}
		if got := n.Attrs["language"]; got != "en" {
			t.Errorf("language = %v, want en", got)
		}
		if len(n.Content) != 1 || n.Content[0].Type != "ctaCaption" {
			t.Fatalf("children = %+v, want single ctaCaption", n.Content)
		}
		capt := n.Content[0]
		if len(capt.Content) != 1 || capt.Content[0].Text != "Thanks for reading!" {
			t.Errorf("caption content = %+v, want text 'Thanks for reading!'", capt.Content)
		}
	})
	t.Run("without caption", func(t *testing.T) {
		doc := parseDoc(t, "{{subscribe-widget}}")
		n := doc.Content[0]
		if n.Type != "subscribeWidget" {
			t.Fatalf("type = %q, want subscribeWidget", n.Type)
		}
		if len(n.Content) != 1 || n.Content[0].Type != "ctaCaption" {
			t.Fatalf("children = %+v, want single empty ctaCaption", n.Content)
		}
		if len(n.Content[0].Content) != 0 {
			t.Errorf("caption should be empty, got %+v", n.Content[0].Content)
		}
	})
}

func TestMalformedDirectivesStayVisible(t *testing.T) {
	// A broken directive must fall through to a plain paragraph so the
	// mistake is visible in the draft, not silently dropped or half-built.
	tests := []struct {
		name string
		md   string
	}{
		{"button missing pipe", "{{button:No url here}}"},
		{"button non-http url", "{{button:Text|not-a-url}}"},
		{"button empty text", "{{button:|https://example.com}}"},
		{"unknown directive", "{{fireworks}}"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := parseDoc(t, tt.md)
			if len(doc.Content) != 1 {
				t.Fatalf("node count = %d, want 1", len(doc.Content))
			}
			n := doc.Content[0]
			if n.Type != "paragraph" {
				t.Fatalf("type = %q, want paragraph (visible fallthrough)", n.Type)
			}
			if len(n.Content) != 1 || n.Content[0].Text != tt.md {
				t.Errorf("paragraph content = %+v, want literal %q", n.Content, tt.md)
			}
		})
	}
}

func TestDirectiveRequiresOwnLine(t *testing.T) {
	doc := parseDoc(t, "Click here: {{subscribe}} today")
	if len(doc.Content) != 1 || doc.Content[0].Type != "paragraph" {
		t.Fatalf("inline directive must stay a paragraph, got %+v", doc.Content)
	}
}

func TestDirectiveBreaksParagraph(t *testing.T) {
	doc := parseDoc(t, "Intro line\n{{subscribe}}\nOutro line")
	types := make([]string, len(doc.Content))
	for i, n := range doc.Content {
		types[i] = n.Type
	}
	want := []string{"paragraph", "button", "paragraph"}
	if len(types) != len(want) {
		t.Fatalf("node types = %v, want %v", types, want)
	}
	for i := range want {
		if types[i] != want[i] {
			t.Fatalf("node types = %v, want %v", types, want)
		}
	}
}

func TestConverterBaseline(t *testing.T) {
	// Regression guards for pre-existing behavior around the directive hook.
	t.Run("paywall still works", func(t *testing.T) {
		doc := parseDoc(t, "{{paywall}}")
		if len(doc.Content) != 1 || doc.Content[0].Type != "paywall" {
			t.Fatalf("got %+v, want single paywall node", doc.Content)
		}
	})
	t.Run("bold uses strong mark", func(t *testing.T) {
		doc := parseDoc(t, "some **bold** text")
		n := doc.Content[0]
		if n.Type != "paragraph" || len(n.Content) != 3 {
			t.Fatalf("got %+v, want paragraph with 3 inline nodes", n)
		}
		if len(n.Content[1].Marks) != 1 || n.Content[1].Marks[0].Type != "strong" {
			t.Errorf("bold mark = %+v, want strong", n.Content[1].Marks)
		}
	})
	t.Run("youtube embed unaffected", func(t *testing.T) {
		doc := parseDoc(t, "https://www.youtube.com/watch?v=abc123")
		if len(doc.Content) != 1 || doc.Content[0].Type != "youtube2" {
			t.Fatalf("got %+v, want single youtube2 node", doc.Content)
		}
	})
}
