// Package twig provides a Go parser for the Twig template language,
// producing an AST 100% compatible with the PHP reference implementation.
package twig

import (
	"github.com/weaweawe01/twig-ast/internal/ast"
	"github.com/weaweawe01/twig-ast/internal/parser"
)

// Node is the interface implemented by all AST nodes.
type Node = ast.Node

// ModuleNode is the root node of a parsed Twig template.
type ModuleNode = ast.ModuleNode

// Parse parses a Twig template source string and returns the root AST node.
func Parse(source string) (*ModuleNode, error) {
	return parser.ParseTemplate(source)
}

// ParseNamed parses a Twig template with a given name (used in error messages).
func ParseNamed(name, source string) (*ModuleNode, error) {
	return parser.ParseNamedTemplate(name, source)
}
