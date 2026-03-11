package main

import (
	"fmt"
	"os"

	"github.com/weaweawe01/twig-ast/internal/parser"
)

func main() {
	source := `{{["phpinfo();"]|map("assert")|join(",")}}`

	module, err := parser.ParseNamedTemplate("inline", source)
	if err != nil {
		fmt.Fprintf(os.Stderr, "parse template: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(module.String())
}
