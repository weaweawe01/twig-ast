# twig-ast

使用 Go 语言实现的 [Twig](https://twig.symfony.com/) 模板引擎 AST（抽象语法树）解析器，生成与 PHP 官方实现 **100% 兼容** 的 AST 输出。

## 概述

`twig-ast` 接收 Twig 模板源码作为输入，生成与 PHP Twig 官方库在**结构和文本上完全一致**的抽象语法树。适用于跨语言工具链、静态分析、安全审计以及需要 AST 级别精确对齐的迁移场景。

## 快速上手

## 安装

```bash
go get github.com/weaweawe01/twig-ast
```


### 解析模板

```go
package main

import (
	"fmt"
	twig "github.com/weaweawe01/twig-ast"
)

func main() {
	module, err := twig.Parse(`Hello {{ name|upper }}`)
	if err != nil {
		panic(err)
	}
	fmt.Println(module.String())
}
```


## 特性

- **完整的 Twig 语法支持** — 变量、过滤器、函数、控制结构（`if` / `for` / `block` / `macro` / `set` / `apply` / `embed` / `use` / `extends` / `include` / `import` / `from`）、三元运算符、空值合并运算符、一元/二元表达式、箭头函数等
- **100% AST 兼容** — dump 输出与 PHP Twig 的 `Node::dump()` 逐字节一致，包括节点类名、属性格式和树形缩进
- **全面的测试覆盖** — **433 个测试用例**，源自真实 Twig 模板，逐一与 PHP 参考 AST 输出进行验证
- **零外部依赖** — 纯 Go 实现，无 CGo，无第三方库
- **架构清晰** — Lexer → Parser → AST，包边界明确

## 项目结构

```
twig-ast/
├── twig.go              # 公开 API 入口（Parse / ParseNamed）
├── cmd/ast-print/       # 命令行工具：解析模板并打印 AST
├── internal/
│   ├── ast/             # AST 节点类型与 dump 逻辑
│   ├── lexer/           # 模板分词器（{{ }}、{% %}、{# #}）
│   ├── parser/          # 递归下降解析器
│   ├── golden/          # Golden 文件测试基础设施
│   └── syntaxerr/       # 语法错误类型
└── tests/
    ├── diff_twig/       # Twig 模板输入（146 个文件）
    ├── diff_ast/        # 预期 AST 输出（146 个文件）
    ├── twig_code/       # 扩展模板输入（287 个文件）
    └── twig_ast/        # 扩展 AST 输出（287 个文件）
```



## 工作原理

1. **词法分析（Lexer）** — 将原始模板源码扫描为 `Text`、`Var`（`{{ }}`）和 `Block`（`{% %}`）令牌流，处理空白控制符（`{{-` `-}}`、`{%-` `-%}`）
2. **语法分析（Parser）** — 递归下降解析器消费令牌流，构建类型化的 AST，解析过滤器、测试、运算符和模板继承关系
3. **AST 输出（Dump）** — 每个节点实现 `dump()` 方法，生成与 PHP Twig `Twig\Node\*` 类层次结构一致的输出

## 测试方法

全部 **433 个** `.twig` 测试文件由 Go 实现解析，生成的 AST dump 与 PHP Twig 参考输出逐行比对。测试集分为两组：

- **diff 集**（146 个用例）— 针对单一语言特性的聚焦测试
- **twig_code 集**（287 个用例）— 涵盖复杂实际场景的综合测试

## PHP基准
1. PHP版本 8.5.2
2. Twig版本 3.x
3. 运行环境：Debian GNU/Linux 12 (bookworm) x86_64
4. 测试脚本 2.php 


## 测试
```bash
go test -run TestDiffAST$ ./tests
ok      github.com/weaweawe01/twig-ast/tests    0.077s

go test -run TestDiffASTtwig$ ./tests
ok      github.com/weaweawe01/twig-ast/tests    0.128s

## 许可证

Apache License 2.0
