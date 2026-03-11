package lexer

import "testing"

func TestScanTemplate(t *testing.T) {
	tokens, err := ScanTemplate("Hello {{ name }} {% if ok %}yes{% endif %}")
	if err != nil {
		t.Fatalf("ScanTemplate returned error: %v", err)
	}

	if len(tokens) != 6 {
		t.Fatalf("expected 6 tokens, got %d", len(tokens))
	}

	if tokens[0].Type != TokenText || tokens[0].Value != "Hello " {
		t.Fatalf("unexpected first token: %#v", tokens[0])
	}
	if tokens[1].Type != TokenVar || tokens[1].Value != "name" {
		t.Fatalf("unexpected second token: %#v", tokens[1])
	}
	if tokens[2].Type != TokenText || tokens[2].Value != " " {
		t.Fatalf("unexpected third token: %#v", tokens[2])
	}
	if tokens[3].Type != TokenBlock || tokens[3].Value != "if ok" {
		t.Fatalf("unexpected fourth token: %#v", tokens[3])
	}
	if tokens[4].Type != TokenText || tokens[4].Value != "yes" {
		t.Fatalf("unexpected fifth token: %#v", tokens[4])
	}
	if tokens[5].Type != TokenBlock || tokens[5].Value != "endif" {
		t.Fatalf("unexpected sixth token: %#v", tokens[5])
	}
}

func TestScanTemplateUnclosedVar(t *testing.T) {
	if _, err := ScanTemplate("{{ name"); err == nil {
		t.Fatal("expected unclosed variable error")
	}
}

func TestScanTemplateSkipsComments(t *testing.T) {
	tokens, err := ScanTemplate("A{# hidden #}B")
	if err != nil {
		t.Fatalf("ScanTemplate returned error: %v", err)
	}

	if len(tokens) != 2 {
		t.Fatalf("expected 2 tokens, got %d", len(tokens))
	}
	if tokens[0].Value != "A" || tokens[1].Value != "B" {
		t.Fatalf("unexpected token values: %#v", tokens)
	}
}

func TestScanTemplateUnclosedComment(t *testing.T) {
	if _, err := ScanTemplate("{# hidden"); err == nil {
		t.Fatal("expected unclosed comment error")
	}
}
