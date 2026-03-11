package ast_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/weaweawe01/twig-ast/internal/parser"
)

// 标准化行：去掉缩进差异
func normalizedLines(input string) []string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(input), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		out = append(out, strings.TrimLeft(line, " \t"))
	}
	return out
}

// 读取 diff_twig/ 目录下的 .twig 文件，解析成 AST 后与 diff_ast/ 目录下对应的 .txt 文件进行对比
func ParseCheck(name string, t *testing.T) {
	file := fmt.Sprintf("diff_twig/%s.twig", name)
	tplBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read cases file: %v", err)
	}
	astFile := fmt.Sprintf("diff_ast/%s.txt", name)
	token, err := parser.ParseNamedTemplate(name, string(tplBytes))
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}

	expectedBytes, err := os.ReadFile(astFile)
	if err != nil {
		t.Fatalf("read expected file: %v", err)
	}
	expected := string(expectedBytes)

	// 标准化：去掉缩进差异
	tokenLines := normalizedLines(token.String())
	expectedLines := normalizedLines(expected)

	limit := len(tokenLines)
	if len(expectedLines) > limit {
		limit = len(expectedLines)
	}

	for i := 0; i < limit; i++ {
		var left, right string
		if i < len(tokenLines) {
			left = tokenLines[i]
		}
		if i < len(expectedLines) {
			right = expectedLines[i]
		}
		if left != right {
			fmt.Printf("line %d mismatch:\nGot: %s\nExpected: %s\n", i+1, left, right)
			t.Fatalf("line %d mismatch", i+1)
		}
	}

}

// 读取 twig_code/ 目录下的 .twig 文件，解析成 AST 后与 twig_ast/ 目录下对应的 .txt 文件进行对比
func ParseCheckCode(name string, t *testing.T) {
	file := fmt.Sprintf("twig_code/%s.twig", name)
	tplBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read cases file: %v", err)
	}
	astFile := fmt.Sprintf("twig_ast/%s.txt", name)
	token, err := parser.ParseNamedTemplate(name, string(tplBytes))
	if err != nil {
		t.Fatalf("parse template: %v", err)
	}

	expectedBytes, err := os.ReadFile(astFile)
	if err != nil {
		t.Fatalf("read expected file: %v", err)
	}
	expected := string(expectedBytes)

	// 标准化：去掉缩进差异
	tokenLines := normalizedLines(token.String())
	expectedLines := normalizedLines(expected)

	limit := len(tokenLines)
	if len(expectedLines) > limit {
		limit = len(expectedLines)
	}

	for i := 0; i < limit; i++ {
		var left, right string
		if i < len(tokenLines) {
			left = tokenLines[i]
		}
		if i < len(expectedLines) {
			right = expectedLines[i]
		}
		if left != right {
			fmt.Printf("line %d mismatch:\nGot: %s\nExpected: %s\n", i+1, left, right)
			t.Fatalf("line %d mismatch", i+1)
		}
	}

}

// 自动发现并运行所有测试
func TestDiffAST(t *testing.T) {
	files, err := filepath.Glob("diff_twig/*.twig")
	if err != nil {
		t.Fatalf("failed to glob: %v", err)
	}

	for _, file := range files {
		name := filepath.Base(file[:len(file)-len(".twig")])
		t.Run(name, func(t *testing.T) {
			ParseCheck(name, t)
		})
	}
}

// 自动发现并运行所有测试
func TestDiffASTtwig(t *testing.T) {
	files, err := filepath.Glob("twig_code/*.twig")
	if err != nil {
		t.Fatalf("failed to glob: %v", err)
	}

	for _, file := range files {
		name := filepath.Base(file[:len(file)-len(".twig")])
		t.Run(name, func(t *testing.T) {
			ParseCheckCode(name, t)
		})
	}
}

func TestDiffASTVersion(t *testing.T) {
	ParseCheck("apply_basic", t)
}
