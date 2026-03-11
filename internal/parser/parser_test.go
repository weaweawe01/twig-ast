package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTemplateHello(t *testing.T) {
	module, err := ParseTemplate("Hello {{ name }}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"Twig\\Node\\TextNode",
		"data: 'Hello '",
		"name: 'name'",
		"Twig\\Node\\Expression\\FilterExpression",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateForScope(t *testing.T) {
	module, err := ParseTemplate("{% for item in items %}{{ item }}{% endfor %}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	if !strings.Contains(output, "Twig\\Node\\ForNode") {
		t.Fatalf("expected ForNode in output\n%s", output)
	}
	if !strings.Contains(output, "always_defined: true") {
		t.Fatalf("expected loop variable to become always_defined\n%s", output)
	}
}

func TestParseTemplateIfElse(t *testing.T) {
	module, err := ParseTemplate("{% if age > 18 %}Adult{% else %}Minor{% endif %}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"Twig\\Node\\IfNode",
		"tag: if",
		"Twig\\Node\\Expression\\Binary\\GreaterBinary",
		"data: 'Adult'",
		"data: 'Minor'",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateStringLiteralBecomesTextNode(t *testing.T) {
	module, err := ParseTemplate(`{{ "hello" }}`)
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	if !strings.Contains(output, "Twig\\Node\\TextNode") {
		t.Fatalf("expected TextNode in output\n%s", output)
	}
	if strings.Contains(output, "Twig\\Node\\PrintNode") {
		t.Fatalf("did not expect PrintNode for constant string\n%s", output)
	}
}

func TestParseTemplateNumberLiteralStaysConstantExpression(t *testing.T) {
	module, err := ParseTemplate("{{ 42 }}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	if !strings.Contains(output, "Twig\\Node\\PrintNode") || !strings.Contains(output, "value: 42") {
		t.Fatalf("expected constant print for number literal\n%s", output)
	}
	if strings.Contains(output, "Twig\\Node\\Expression\\FilterExpression") {
		t.Fatalf("did not expect escape filter for number literal\n%s", output)
	}
}

func TestParseTemplateIfSimpleUsesTrueTest(t *testing.T) {
	module, err := ParseTemplate("{% if ok %}yes{% endif %}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	if !strings.Contains(output, "Twig\\Node\\Expression\\Test\\TrueTest") {
		t.Fatalf("expected TrueTest in output\n%s", output)
	}
}

func TestParseTemplateForWithTextGroupsBodyNodes(t *testing.T) {
	module, err := ParseTemplate("{% for item in items %}Item: {{ item }}{% endfor %}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"body: Twig\\Node\\Nodes",
		"0: Twig\\Node\\Nodes",
		"data: 'Item: '",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateMissingEndIf(t *testing.T) {
	if _, err := ParseTemplate("{% if ok %}yes"); err == nil {
		t.Fatal("expected missing endif error")
	} else if !strings.Contains(err.Error(), `message: Unexpected end of template in "template" at line 1.`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseTemplateUnexpectedEndFor(t *testing.T) {
	if _, err := ParseTemplate("{% endfor %}"); err == nil {
		t.Fatal("expected unexpected block error")
	} else if !strings.Contains(err.Error(), `message: Unknown "endfor" tag in "template" at line 1.`) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestParseTemplateArithmeticAndLogic(t *testing.T) {
	module, err := ParseTemplate("{{ not (a + b > c) or d }}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"Twig\\Node\\Expression\\Unary\\NotUnary",
		"Twig\\Node\\Expression\\Binary\\AddBinary",
		"Twig\\Node\\Expression\\Binary\\GreaterBinary",
		"Twig\\Node\\Expression\\Binary\\OrBinary",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateFilterFunctionAndArrayAccess(t *testing.T) {
	module, err := ParseTemplate("{{ range(1, 3)|upper }} {{ items[0] }}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"Twig\\Node\\Expression\\FunctionExpression",
		"Twig\\Node\\Expression\\FilterExpression",
		"Twig\\Node\\Expression\\GetAttrExpression",
		"type: 'array'",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateSetIncludeBlockImportExtends(t *testing.T) {
	template := `{% set foo = 1 %}{% include "base" %}{% block title %}Hi{% endblock %}{% import "forms" as forms %}{% extends "base" %}`
	module, err := ParseTemplate(template)
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	for _, needle := range []string{
		"Twig\\Node\\SetNode",
		"Twig\\Node\\IncludeNode",
		"Twig\\Node\\BlockReferenceNode",
		"Twig\\Node\\ImportNode",
		"parent: Twig\\Node\\Expression\\ConstantExpression",
	} {
		if !strings.Contains(output, needle) {
			t.Fatalf("output missing %q\n%s", needle, output)
		}
	}
}

func TestParseTemplateForElse(t *testing.T) {
	module, err := ParseTemplate("{% for item in items %}{{ item }}{% else %}empty{% endfor %}")
	if err != nil {
		t.Fatalf("ParseTemplate returned error: %v", err)
	}

	output := module.String()
	if !strings.Contains(output, "Twig\\Node\\ForElseNode") {
		t.Fatalf("expected ForElseNode in output\n%s", output)
	}
}

func TestErrorCaseFiles(t *testing.T) {
	cases := map[string]string{
		"unclosed_var.txt":       `message: Unclosed "variable" in "unclosed_var" at line 1.`,
		"unclosed_if.txt":        `message: Unexpected end of template in "unclosed_if" at line 1.`,
		"unexpected_endif.txt":   `message: Unknown "endif" tag in "unexpected_endif" at line 1.`,
		"invalid_expression.txt": `message: Unexpected token "end of print statement" of value "" in "invalid_expression" at line 1.`,
	}

	for fileName, want := range cases {
		path := filepath.Join("..", "..", "tests", "golden", "cases", "error", fileName)
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile(%s) returned error: %v", fileName, err)
		}

		_, err = ParseNamedTemplate(strings.TrimSuffix(fileName, ".txt"), string(content))
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("ParseTemplate(%s) error = %v, want substring %q", fileName, err, want)
		}
	}
}
