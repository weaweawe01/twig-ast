package ast_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/weaweawe01/twig-ast/internal/parser"
)

// 读取 diff_twig/ 目录下的 .twig 文件，解析成 AST 后与 diff_ast/ 目录下对应的 .txt 文件进行对比
func ParseCheck2(name string, t *testing.T) {
	// 获取当前目录的绝对路径
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("get current working directory: %v", err)
	}
	file := ""
	// 如果是 Windows 系统，替换路径分隔符
	if os.PathSeparator == '\\' {
		file = fmt.Sprintf(cwd+"\\diff_twig\\%s.twig", name)
	} else {
		file = fmt.Sprintf(cwd+"/diff_twig/%s.twig", name)
	}

	tplBytes, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read cases file: %v", err)
	}

	astFile := ""
	// 如果是 Windows 系统，替换路径分隔符
	if os.PathSeparator == '\\' {
		astFile = fmt.Sprintf(cwd+"\\diff_ast\\%s.txt", name)
	} else {
		astFile = fmt.Sprintf(cwd+"/diff_ast/%s.txt", name)
	}

	token, err := parser.ParseNamedTemplate("inline", string(tplBytes))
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

func TestDiffASTVersion2(t *testing.T) {
	ParseCheck2("system_map", t)
}

func TestDiffASTVersionconstruct_map(t *testing.T) {
	ParseCheck2("__construct_map", t)
}

func TestDiffASTVersionopenFile_get(t *testing.T) {
	ParseCheck2("openFile_get", t)
}

// filter_system

func TestDiffASTVersionfilter_system(t *testing.T) {
	ParseCheck2("filter_system", t)
}

// query_filter_system
func TestDiffASTVersionquery_filter_system(t *testing.T) {
	ParseCheck2("query_filter_system", t)
}

// query_filter_system2
func TestDiffASTVersionquery_filter_system2(t *testing.T) {
	ParseCheck2("query_filter_system2", t)
}

// attribute_self
func TestDiffASTVersionattribute_self(t *testing.T) {
	ParseCheck2("attribute_self", t)
}

// attribute_self_json_encode
func TestDiffASTVersionattribute_self_json_encode(t *testing.T) {
	ParseCheck2("attribute_self_json_encode", t)
}

// _self
func TestDiffASTVersion_self(t *testing.T) {
	ParseCheck2("_self", t)
}

// _self_abc
func TestDiffASTVersion_self_abc(t *testing.T) {
	ParseCheck2("_self_abc", t)
}

// registerUndefinedFilterCallback
func TestDiffASTVersionregisterUndefinedFilterCallback(t *testing.T) {
	ParseCheck2("registerUndefinedFilterCallback", t)
}

// whoami_system
func TestDiffASTVersionwhoami_system(t *testing.T) {
	ParseCheck2("whoami_system", t)
}

// map_hello
func TestDiffASTVersionmap_hello(t *testing.T) {
	ParseCheck2("map_hello", t)
}

// map_system_id
func TestDiffASTVersionmap_system_id(t *testing.T) {
	ParseCheck2("map_system_id", t)
}

// map_passthru_id
func TestDiffASTVersionmap_passthru_id(t *testing.T) {
	ParseCheck2("map_passthru_id", t)
}

// map_phpinfo_id
func TestDiffASTVersionmap_phpinfo_id(t *testing.T) {
	ParseCheck2("map_phpinfo_id", t)
}

// assert_phpinfo_join
func TestDiffASTVersionassert_phpinfo_join(t *testing.T) {
	ParseCheck2("assert_phpinfo_join", t)
}

// file_put_contents
func TestDiffASTVersionfile_put_contents(t *testing.T) {
	ParseCheck2("file_put_contents", t)
}

// sort_system
func TestDiffASTVersionsort_system(t *testing.T) {
	ParseCheck2("sort_system", t)

}

// filter_system_id
func TestDiffASTVersionfilter_system_id(t *testing.T) {
	ParseCheck2("filter_system_id", t)
}

// reduce_system_id
func TestDiffASTVersionreduce_system_id(t *testing.T) {
	ParseCheck2("reduce_system_id", t)
}
