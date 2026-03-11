package parser

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/weaweawe01/twig-ast/internal/ast"
	"github.com/weaweawe01/twig-ast/internal/lexer"
	"github.com/weaweawe01/twig-ast/internal/syntaxerr"
)

type Parser struct {
	name                   string
	tokens                 []lexer.Token
	pos                    int
	blocks                 []ast.NamedNode
	macros                 []ast.NamedNode
	traits                 []ast.TraitUseEntry
	embeddedTemplates      []ast.NamedNode
	parent                 ast.Node
	securityEnabled        bool
	suppressBlockReference bool
	escapeStrategy         string // "html", "js", etc.
	importedTemplates      map[string]bool
	importedMacros         map[string]string // alias -> original macro name
	currentBlock           string
}

func (p *Parser) parseExpr(source string, sc scope, line int) (ast.Node, error) {
	return parseExpressionFull(source, sc, p.name, line, p.importedTemplates, p.importedMacros, p.currentBlock)
}

func ParseTemplate(source string) (*ast.ModuleNode, error) {
	return ParseNamedTemplate("template", source)
}

func ParseNamedTemplate(name string, source string) (*ast.ModuleNode, error) {
	tokens, err := lexer.ScanNamedTemplate(source, name)
	if err != nil {
		return nil, err
	}

	p := &Parser{name: name, tokens: tokens, escapeStrategy: "html"}
	nodes, term, err := p.parseNodes(scope{}, nil)
	if err != nil {
		return nil, err
	}
	if term != "" {
		return nil, syntaxerr.New(1, 0, fmt.Sprintf("Unexpected block terminator %q at top level.", term))
	}

	module := ast.NewModule(nodes)
	if len(p.embeddedTemplates) > 0 {
		module.EmbeddedTemplates = ast.NewNodes(p.embeddedTemplates...)
	}
	if len(p.blocks) > 0 {
		module.Blocks = ast.NewNodes(p.blocks...)
	}
	if len(p.macros) > 0 {
		module.Macros = ast.NewNodes(p.macros...)
	}
	if len(p.traits) > 0 {
		module.Traits = ast.NewTraitUse(p.traits...)
	}
	if p.parent != nil {
		module.Parent = p.parent
		// When blocks exist in an extends template, wrap body in Nodes container (like PHP does)
		if len(p.blocks) > 0 {
			module.Body = &ast.BodyNode{Children: []ast.Node{ast.SequenceNode(nodes)}}
		}
	}
	if p.securityEnabled {
		module.ConstructorEnd = ast.NewSecurityConstructorEnd()
		module.ClassEnd = ast.NewSecurityClassEnd()
	}
	return module, nil
}

type scope map[string]bool

func (s scope) clone() scope {
	out := make(scope, len(s))
	for key, value := range s {
		out[key] = value
	}
	return out
}

func (s scope) with(name string) scope {
	out := s.clone()
	out[name] = true
	return out
}

type terminatorFunc func(string) bool

func (p *Parser) parseNodes(sc scope, until terminatorFunc) ([]ast.Node, string, error) {
	var nodes []ast.Node

	for p.pos < len(p.tokens) {
		tok := p.tokens[p.pos]
		p.pos++

		switch tok.Type {
		case lexer.TokenText:
			// Create TextNode for all non-empty text tokens
			if tok.Value != "" {
				nodes = append(nodes, ast.NewText(tok.Value))
			}
		case lexer.TokenVar:
			expr, err := p.parseExpr(tok.Value, sc, tok.Line)
			if err != nil {
				return nil, "", err
			}
			nodes = append(nodes, p.buildPrintNode(expr))
		case lexer.TokenBlock:
			content := strings.TrimSpace(tok.Value)
			if until != nil && until(content) {
				return nodes, content, nil
			}

			node, err := p.parseBlock(tok, content, sc)
			if err != nil {
				return nil, "", err
			}
			if node != nil {
				nodes = append(nodes, node)
			}
		}
	}

	return nodes, "", nil
}

func (p *Parser) parseBlock(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// Normalize internal whitespace (newlines/tabs → spaces) for multi-line tags
	content = normalizeBlockContent(content)
	switch {
	case strings.HasPrefix(content, "if "):
		return p.parseIf(tok, content, sc)
	case strings.HasPrefix(content, "for "):
		return p.parseFor(tok, content, sc)
	case strings.HasPrefix(content, "set "):
		return p.parseSet(tok, content, sc)
	case strings.HasPrefix(content, "include "):
		return p.parseInclude(tok, content, sc)
	case strings.HasPrefix(content, "block "):
		return p.parseBlockDefinition(tok, content, sc)
	case strings.HasPrefix(content, "extends "):
		return p.parseExtends(tok, content, sc)
	case strings.HasPrefix(content, "import "):
		return p.parseImport(tok, content, sc)
	case strings.HasPrefix(content, "macro "):
		return p.parseMacro(tok, content, sc)
	case strings.HasPrefix(content, "from "):
		return p.parseFromImport(tok, content, sc)
	case strings.HasPrefix(content, "use "):
		return p.parseUse(tok, content, sc)
	case strings.HasPrefix(content, "embed "):
		return p.parseEmbed(tok, content, sc)
	case content == "sandbox":
		return p.parseSandbox(tok, sc)
	case strings.HasPrefix(content, "do "):
		return p.parseDo(tok, content, sc)
	case strings.HasPrefix(content, "with "):
		return p.parseWith(tok, content, sc)
	case strings.HasPrefix(content, "autoescape "):
		return p.parseAutoEscape(tok, content, sc)
	case content == "flush":
		return p.parseFlush(tok)
	case strings.HasPrefix(content, "deprecated "):
		return p.parseDeprecated(tok, content, sc)
	case strings.HasPrefix(content, "apply "):
		return p.parseApply(tok, content, sc)
	case content == "verbatim":
		return p.parseVerbatim(tok, sc)
	case content == "endif" || content == "endfor" || content == "else" || strings.HasPrefix(content, "elseif "):
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unknown %q tag in %q at line %d.", content, p.name, tok.Line))
	default:
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unknown %q tag in %q at line %d.", content, p.name, tok.Line))
	}
}

func (p *Parser) parseIf(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	currentConditionText := strings.TrimSpace(strings.TrimPrefix(content, "if"))
	var tests []ast.IfTest

	for {
		condition, err := parseExpression(currentConditionText, sc, p.name, tok.Line)
		if err != nil {
			return nil, err
		}
		condition = normalizeIfCondition(condition)

		bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
			return v == "else" || v == "endif" || strings.HasPrefix(v, "elseif ")
		})
		if err != nil {
			return nil, err
		}

		tests = append(tests, ast.IfTest{
			Condition: condition,
			Body:      ast.SequenceOrSingle(bodyNodes),
		})

		switch {
		case term == "endif":
			return ast.NewIf(tests, nil), nil
		case term == "else":
			elseNodes, endTerm, err := p.parseNodes(sc, func(v string) bool {
				return v == "endif"
			})
			if err != nil {
				return nil, err
			}
			if endTerm != "endif" {
				return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
			}
			return ast.NewIf(tests, ast.SequenceOrSingle(elseNodes)), nil
		case strings.HasPrefix(term, "elseif "):
			currentConditionText = strings.TrimSpace(strings.TrimPrefix(term, "elseif"))
		default:
			return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
		}
	}
}

func (p *Parser) parseFor(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	parts := strings.Fields(content)
	if len(parts) < 4 || parts[0] != "for" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "for", p.name, tok.Line))
	}

	inIndex := -1
	for idx, part := range parts {
		if part == "in" {
			inIndex = idx
			break
		}
	}
	if inIndex < 2 {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "for", p.name, tok.Line))
	}

	// 支持 for key, value in items 形式
	var keyName string
	var valueName string
	targetPart := strings.Join(parts[1:inIndex], " ")
	if strings.Contains(targetPart, ",") {
		// 逗号分隔的形式: key, value
		keyValue := strings.Split(targetPart, ",")
		keyName = strings.TrimSpace(keyValue[0])
		valueName = strings.TrimSpace(keyValue[1])
	} else {
		// 只有 value: for value in items
		valueName = strings.TrimSpace(targetPart)
		keyName = "_key"
	}

	sequenceText := strings.Join(parts[inIndex+1:], " ")
	sequence, err := parseExpression(sequenceText, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	// 添加循环变量到作用域
	bodyScope := sc.with(valueName).with("_key").with("loop")
	if keyName != "_key" {
		bodyScope = bodyScope.with(keyName)
	}

	bodyNodes, term, err := p.parseNodes(bodyScope, func(v string) bool {
		return v == "endfor" || v == "else"
	})
	if err != nil {
		return nil, err
	}

	var elseNode ast.Node
	if term == "else" {
		elseNodes, endTerm, err := p.parseNodes(sc, func(v string) bool {
			return v == "endfor"
		})
		if err != nil {
			return nil, err
		}
		if endTerm != "endfor" {
			return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
		}
		elseNode = ast.NewForElse(ast.SequenceOrSingle(elseNodes))
	} else if term != "endfor" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	var bodyNode ast.Node
	if len(bodyNodes) == 0 {
		bodyNode = ast.NewNodes()
	} else {
		bodyNode = ast.SequenceOrSingle(bodyNodes)
	}

	// 检测循环体是否引用了 loop 变量
	withLoop := containsLoopVar(bodyNode)

	forLoop := ast.NewForLoop()

	entries := make([]ast.NamedNode, 0, 2)
	entries = append(entries, ast.NamedNode{Name: "0", Node: bodyNode})
	entries = append(entries, ast.NamedNode{Name: strconv.Itoa(len(entries)), Node: forLoop})

	// 创建 key 和 value 变量节点
	var keyTarget ast.Node
	var valueTarget ast.Node
	if keyName != "_key" {
		keyTarget = ast.NewAssignContextVariable(keyName)
	} else {
		keyTarget = ast.NewAssignContextVariable("_key")
	}
	valueTarget = ast.NewAssignContextVariable(valueName)

	forNode := ast.NewFor(
		keyTarget,
		valueTarget,
		sequence,
		ast.NewNodes(entries...),
		elseNode,
	)
	forNode.WithLoop = withLoop
	return forNode, nil
}

func (p *Parser) parseSet(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "set"))
	parts := strings.SplitN(rest, "=", 2)
	if len(parts) == 2 {
		// 普通赋值: {% set name = expr %}
		name := strings.TrimSpace(parts[0])
		value, err := parseExpression(strings.TrimSpace(parts[1]), sc, p.name, tok.Line)
		if err != nil {
			return nil, err
		}
		return ast.NewSet(name, value), nil
	}

	// Capture 模式: {% set name %}...{% endset %}
	name := strings.TrimSpace(rest)
	if name == "" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "set", p.name, tok.Line))
	}
	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endset"
	})
	if err != nil {
		return nil, err
	}
	if term != "endset" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	// 将捕获的内容转为值节点
	var valueNode ast.Node
	capture := false
	if len(bodyNodes) == 1 {
		if textNode, ok := bodyNodes[0].(*ast.TextNode); ok {
			valueNode = ast.NewConstant(textNode.Data)
		}
	}
	if valueNode == nil {
		valueNode = ast.NewCapture(ast.SequenceOrSingle(bodyNodes), false)
		capture = true
	}

	return &ast.SetNode{
		Name:    name,
		Value:   valueNode,
		Capture: capture,
		Safe:    true,
	}, nil
}

func (p *Parser) parseInclude(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "include"))

	exprStr := rest
	var variables ast.Node
	only := false
	ignoreMissing := false

	// Strip "only" from the end first
	if strings.HasSuffix(exprStr, " only") {
		only = true
		exprStr = strings.TrimSuffix(exprStr, " only")
		exprStr = strings.TrimSpace(exprStr)
	}

	// Strip "ignore missing" from the end (after expression, before only)
	if strings.HasSuffix(exprStr, " ignore missing") {
		ignoreMissing = true
		exprStr = strings.TrimSuffix(exprStr, " ignore missing")
		exprStr = strings.TrimSpace(exprStr)
	}

	// Check for "with" clause
	if idx := strings.Index(exprStr, " with "); idx >= 0 {
		withPart := strings.TrimSpace(exprStr[idx+6:])
		exprStr = strings.TrimSpace(exprStr[:idx])
		varsExpr, err := parseExpression(withPart, sc, p.name, tok.Line)
		if err != nil {
			return nil, err
		}
		variables = varsExpr
	}

	expr, err := parseExpression(exprStr, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	return ast.NewInclude(expr, variables, only, ignoreMissing), nil
}

func (p *Parser) parseBlockDefinition(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	name := strings.TrimSpace(strings.TrimPrefix(content, "block"))
	if name == "" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "block", p.name, tok.Line))
	}

	// 记录解析子节点前的 blocks 数量，以便在正确位置插入当前 block
	insertPos := len(p.blocks)

	prevBlock := p.currentBlock
	p.currentBlock = name
	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endblock"
	})
	p.currentBlock = prevBlock
	if err != nil {
		return nil, err
	}
	if term != "endblock" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	entry := ast.NamedNode{
		Name: name,
		Node: &ast.BodyNode{Children: []ast.Node{ast.NewBlock(name, emptyNodesOrSequence(bodyNodes))}},
	}
	// 在 insertPos 位置插入，保持外层 block 在内层之前
	p.blocks = append(p.blocks, ast.NamedNode{})
	copy(p.blocks[insertPos+1:], p.blocks[insertPos:])
	p.blocks[insertPos] = entry

	if p.suppressBlockReference || p.parent != nil {
		return nil, nil
	}
	return ast.NewBlockReference(name), nil
}

func (p *Parser) parseExtends(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "extends"))
	expr, err := parseExpression(rest, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}
	p.parent = expr
	return ast.NewTaggedEmpty("extends"), nil
}

func (p *Parser) parseImport(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "import"))
	parts := strings.Split(rest, " as ")
	if len(parts) != 2 {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "import", p.name, tok.Line))
	}
	expr, err := parseExpression(strings.TrimSpace(parts[0]), sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(parts[1])
	if p.importedTemplates == nil {
		p.importedTemplates = make(map[string]bool)
	}
	p.importedTemplates[name] = true
	return ast.NewImport(expr, name), nil
}

func (p *Parser) parseMacro(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "macro"))
	open := strings.Index(rest, "(")
	close := strings.LastIndex(rest, ")")
	if open <= 0 || close <= open {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "macro", p.name, tok.Line))
	}
	name := strings.TrimSpace(rest[:open])
	argList := strings.TrimSpace(rest[open+1 : close])

	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endmacro"
	})
	if err != nil {
		return nil, err
	}
	if term != "endmacro" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	entries := []struct {
		name string
		node ast.Node
	}{}
	if argList != "" {
		parts := strings.Split(argList, ",")
		index := 0
		for _, part := range parts {
			part = strings.TrimSpace(part)
			// 检查是否有默认值: name = default_expr
			eqIdx := strings.Index(part, "=")
			var argName string
			var defaultNode ast.Node
			if eqIdx >= 0 {
				argName = strings.TrimSpace(part[:eqIdx])
				defaultExpr := strings.TrimSpace(part[eqIdx+1:])
				parsed, err := parseExpression(defaultExpr, sc, p.name, tok.Line)
				if err != nil {
					return nil, err
				}
				defaultNode = parsed
			} else {
				argName = part
				defaultNode = &ast.ImplicitNullConstant{}
			}
			entries = append(entries,
				struct {
					name string
					node ast.Node
				}{name: strconv.Itoa(index), node: ast.NewLocalVariable(argName)},
				struct {
					name string
					node ast.Node
				}{name: strconv.Itoa(index + 1), node: defaultNode},
			)
			index += 2
		}
	}

	arguments := ast.NewArray()
	if len(entries) > 0 {
		argEntries := make([]ast.NamedNode, 0, len(entries))
		for _, entry := range entries {
			argEntries = append(argEntries, ast.NamedNode{Name: entry.name, Node: entry.node})
		}
		arguments = ast.NewArrayFromNamedNodes(argEntries...)
	}

	p.macros = append(p.macros, ast.NamedNode{
		Name: name,
		Node: ast.NewMacro(name, &ast.BodyNode{Children: bodyNodes}, arguments),
	})

	return ast.NewTaggedEmpty("macro"), nil
}

func (p *Parser) parseFromImport(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "from"))
	parts := strings.Split(rest, " import ")
	if len(parts) != 2 {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "from", p.name, tok.Line))
	}
	expr, err := parseExpression(strings.TrimSpace(parts[0]), sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	// Parse import list: "input as input_field, submit"
	if p.importedMacros == nil {
		p.importedMacros = make(map[string]string)
	}
	importList := strings.TrimSpace(parts[1])
	for _, item := range strings.Split(importList, ",") {
		item = strings.TrimSpace(item)
		if asParts := strings.Split(item, " as "); len(asParts) == 2 {
			original := strings.TrimSpace(asParts[0])
			alias := strings.TrimSpace(asParts[1])
			p.importedMacros[alias] = original
		} else {
			p.importedMacros[item] = item
		}
	}

	return ast.NewFromImport(expr), nil
}

func (p *Parser) parseUse(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "use"))

	// Check for "with" clause: use "template" with blockName as alias, ...
	exprStr := rest
	targets := ast.NewNodes()
	if idx := strings.Index(rest, " with "); idx >= 0 {
		exprStr = strings.TrimSpace(rest[:idx])
		withPart := strings.TrimSpace(rest[idx+6:])
		// Parse comma-separated "name as alias" pairs
		pairs := strings.Split(withPart, ",")
		for _, pair := range pairs {
			pair = strings.TrimSpace(pair)
			parts := strings.SplitN(pair, " as ", 2)
			if len(parts) == 2 {
				originalName := strings.TrimSpace(parts[0])
				aliasName := strings.TrimSpace(parts[1])
				targets.Entries = append(targets.Entries, ast.NamedNode{
					Name: originalName,
					Node: ast.NewConstant(aliasName),
				})
			}
		}
	}

	expr, err := parseExpression(exprStr, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}
	p.traits = append(p.traits, ast.TraitUseEntry{
		Template: expr,
		Targets:  targets,
	})
	return ast.NewTaggedEmpty("use"), nil
}

func (p *Parser) parseEmbed(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	rest := strings.TrimSpace(strings.TrimPrefix(content, "embed"))

	exprStr := rest
	var variables ast.Node
	only := false
	ignoreMissing := false

	// Strip "only" from the end first
	if strings.HasSuffix(exprStr, " only") {
		only = true
		exprStr = strings.TrimSuffix(exprStr, " only")
		exprStr = strings.TrimSpace(exprStr)
	}

	// Strip "ignore missing" from the end
	if strings.HasSuffix(exprStr, " ignore missing") {
		ignoreMissing = true
		exprStr = strings.TrimSuffix(exprStr, " ignore missing")
		exprStr = strings.TrimSpace(exprStr)
	}

	// Check for "with" clause
	if idx := strings.Index(exprStr, " with "); idx >= 0 {
		withPart := strings.TrimSpace(exprStr[idx+6:])
		exprStr = strings.TrimSpace(exprStr[:idx])
		varsExpr, err := parseExpression(withPart, sc, p.name, tok.Line)
		if err != nil {
			return nil, err
		}
		variables = varsExpr
	}

	expr, err := parseExpression(exprStr, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	child := &Parser{
		name:                   p.name,
		tokens:                 p.tokens,
		pos:                    p.pos,
		securityEnabled:        p.securityEnabled,
		suppressBlockReference: true,
	}
	bodyNodes, term, err := child.parseNodes(scope{}, func(v string) bool {
		return v == "endembed"
	})
	if err != nil {
		return nil, err
	}
	if term != "endembed" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}
	p.pos = child.pos

	childModule := ast.NewEmbeddedModule(
		[]ast.Node{ast.NewTaggedEmpty("extends")},
		expr,
		0,
	)
	if len(child.embeddedTemplates) > 0 {
		childModule.EmbeddedTemplates = ast.NewNodes(child.embeddedTemplates...)
	}
	if len(child.blocks) > 0 {
		childModule.Blocks = ast.NewNodes(child.blocks...)
	}
	if len(child.macros) > 0 {
		childModule.Macros = ast.NewNodes(child.macros...)
	}
	if len(child.traits) > 0 {
		childModule.Traits = ast.NewTraitUse(child.traits...)
	}
	if child.securityEnabled {
		childModule.ConstructorEnd = ast.NewSecurityConstructorEnd()
		childModule.ClassEnd = ast.NewSecurityClassEnd()
	}
	if len(bodyNodes) > 0 {
		childModule.Body = &ast.BodyNode{Children: append([]ast.Node{ast.NewTaggedEmpty("extends")}, bodyNodes...)}
	}
	// When blocks exist in an embed template, wrap body in Nodes container (like PHP does)
	if len(child.blocks) > 0 {
		childModule.Body = &ast.BodyNode{Children: []ast.Node{ast.SequenceNode(childModule.Body.Children)}}
	}

	p.embeddedTemplates = append(p.embeddedTemplates, ast.NamedNode{
		Name: strconv.Itoa(len(p.embeddedTemplates)),
		Node: childModule,
	})

	return ast.NewEmbed(expr, p.name, 0, variables, only, ignoreMissing), nil
}

func (p *Parser) parseSandbox(tok lexer.Token, sc scope) (ast.Node, error) {
	p.securityEnabled = true

	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endsandbox"
	})
	if err != nil {
		return nil, err
	}
	if term != "endsandbox" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}
	return ast.NewSandbox(ast.SequenceOrSingle(bodyNodes)), nil
}

func (p *Parser) parseDo(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// do 标签: {% do expression %}
	rest := strings.TrimSpace(strings.TrimPrefix(content, "do"))
	if rest == "" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "do", p.name, tok.Line))
	}

	expr, err := parseExpression(rest, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	return ast.NewDo(expr), nil
}

func (p *Parser) parseWith(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// with 标签: {% with expression %}{% endwith %} 或 {% with expression only %}{% endwith %}
	rest := strings.TrimSpace(strings.TrimPrefix(content, "with"))

	var variables ast.Node
	var only bool

	if rest != "" {
		// 检查是否有 "only" 关键字
		if strings.HasSuffix(rest, "only") {
			rest = strings.TrimSpace(strings.TrimSuffix(rest, "only"))
			only = true
		}

		if rest != "" {
			expr, err := parseExpression(rest, sc, p.name, tok.Line)
			if err != nil {
				return nil, err
			}
			variables = expr
		}
	}

	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endwith"
	})
	if err != nil {
		return nil, err
	}
	if term != "endwith" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	return ast.NewWith(ast.SequenceOrSingle(bodyNodes), variables, only), nil
}

func (p *Parser) parseAutoEscape(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// autoescape 标签: {% autoescape 'html' %}{% endautoescape %}
	rest := strings.TrimSpace(strings.TrimPrefix(content, "autoescape"))

	var value string
	if rest != "" {
		// 解析转义策略 (html, js, css, url, etc.)
		// 支持: 'html', "html", true, false
		rest = strings.TrimSpace(rest)
		if strings.HasPrefix(rest, "'") || strings.HasPrefix(rest, "\"") {
			// 字符串形式 - 去掉首尾引号
			quote := string(rest[0])
			value = rest[1 : len(rest)-1]
			// 处理转义字符
			value = strings.ReplaceAll(value, "\\"+quote, quote)
		} else if rest == "true" {
			value = "html"
		} else if rest == "false" {
			value = "false"
		} else {
			// 尝试作为变量解析，这里简化处理
			value = "html"
		}
	} else {
		value = "html"
	}

	// 设置 autoescape 策略，解析完子节点后恢复
	prevStrategy := p.escapeStrategy
	p.escapeStrategy = value

	bodyNodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endautoescape"
	})

	p.escapeStrategy = prevStrategy
	if err != nil {
		return nil, err
	}
	if term != "endautoescape" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	return ast.NewAutoEscape(value, ast.SequenceOrSingle(bodyNodes)), nil
}

func (p *Parser) parseFlush(tok lexer.Token) (ast.Node, error) {
	// flush 标签: {% flush %}
	return ast.NewFlush(), nil
}

func (p *Parser) parseVerbatim(tok lexer.Token, sc scope) (ast.Node, error) {
	// verbatim 标签: {% verbatim %} raw content {% endverbatim %}
	// The lexer already handles raw text collection - just consume tokens until endverbatim
	var textContent string
	for p.pos < len(p.tokens) {
		t := p.tokens[p.pos]
		p.pos++

		if t.Type == lexer.TokenBlock && strings.TrimSpace(t.Value) == "endverbatim" {
			if textContent != "" {
				return ast.NewText(textContent), nil
			}
			return ast.NewTaggedEmpty("verbatim"), nil
		}

		if t.Type == lexer.TokenText {
			textContent += t.Value
		}
	}
	return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unclosed %q tag in %q at line %d.", "verbatim", p.name, tok.Line))
}

func (p *Parser) parseDeprecated(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// deprecated 标签: {% deprecated 'message' %}
	rest := strings.TrimSpace(strings.TrimPrefix(content, "deprecated"))
	if rest == "" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "deprecated", p.name, tok.Line))
	}

	expr, err := parseExpression(rest, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	return ast.NewDeprecated(expr), nil
}

func (p *Parser) parseApply(tok lexer.Token, content string, sc scope) (ast.Node, error) {
	// apply 标签: {% apply upper %}...{% endapply %}
	rest := strings.TrimSpace(strings.TrimPrefix(content, "apply"))
	if rest == "" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Malformed %q tag in %q at line %d.", "apply", p.name, tok.Line))
	}

	// 解析过滤器链
	// 在 apply 标签中，过滤器链应该从 LocalVariable 开始
	// 例如 escape|upper 应该被解析为: upper -> escape -> LocalVariable("")

	// 解析过滤器链
	filterExpr, err := parseExpression(rest, sc, p.name, tok.Line)
	if err != nil {
		return nil, err
	}

	// 修复过滤器链
	// 如果是 ContextVariable (单个过滤器)，直接构建完整的过滤器链
	// 如果是 FilterExpression (过滤器链)，替换内部的 ContextVariable 为 LocalVariable
	filterExpr = fixFilterChain(filterExpr, rest)

	// 解析 apply 标签内的内容
	nodes, term, err := p.parseNodes(sc, func(v string) bool {
		return v == "endapply"
	})
	if err != nil {
		return nil, err
	}
	if term != "endapply" {
		return nil, syntaxerr.New(tok.Line, 0, fmt.Sprintf("Unexpected end of template in %q at line %d.", p.name, tok.Line))
	}

	var valueNode ast.Node
	capture := false
	if len(nodes) == 1 {
		if textNode, ok := nodes[0].(*ast.TextNode); ok {
			valueNode = ast.NewConstant(textNode.Data)
		}
	}
	if valueNode == nil {
		valueNode = ast.NewCapture(ast.SequenceOrSingle(nodes), false)
		capture = true
	}

	setNode := &ast.SetNode{
		Name:    "",
		Value:   valueNode,
		Capture: capture,
		Safe:    true,
		IsApply: true,
	}

	printExpr := filterExpr
	if !capture && !isSafePrintExpr(filterExpr) {
		printExpr = ast.NewFilterWithStrategy(filterExpr, "escape", "html")
	}
	printNode := &ast.PrintNode{Expr: printExpr}

	// 创建 NodesNode 包含 SetNode 和 PrintNode
	applyNodes := ast.SequenceNode([]ast.Node{setNode, printNode})

	// 创建 ApplyNode 包含 NodesNode
	return ast.NewApply(applyNodes), nil
}

// fixFilterChain 修复过滤器链，确保基础节点是 LocalVariable 而不是 ContextVariable
func fixFilterChain(node ast.Node, originalFilterChain string) ast.Node {
	// 修复过滤器链

	// 如果是 ContextVariable - 重新构建整个过滤器链
	if ctxVar, ok := node.(*ast.ContextVariable); ok {
		_ = ctxVar // 已使用
		if originalFilterChain == "" {
			return ast.NewLocalVariable("")
		}

		filters := strings.Split(originalFilterChain, "|")

		// 从最内层开始构建: LocalVariable("")
		var currentNode ast.Node = ast.NewLocalVariable("")

		// 从最后一个过滤器开始向外构建
		for i := len(filters) - 1; i >= 0; i-- {
			f := strings.TrimSpace(filters[i])
			currentNode = &ast.FilterExpression{
				Node:         currentNode,
				NameValue:    f,
				CallableName: f,
				FilterValue:  f,
				Arguments:    &ast.EmptyNode{},
			}
		}
		return currentNode
	}

	// 如果是 FilterExpression
	if filter, ok := node.(*ast.FilterExpression); ok {
		// 检查内部节点是否是 ContextVariable
		// 如果是，说明这是过滤器链的最内层，ContextVariable 的名称实际上是过滤器名称
		if ctxVar, isCtxVar := filter.Node.(*ast.ContextVariable); isCtxVar {
			// ContextVariable 的名称是过滤器名称（如 "escape"）
			// 需要将其替换为: FilterExpression(name=ctxVar.Name, node=LocalVariable(""))
			innerFilterName := ctxVar.Name
			innerFilter := &ast.FilterExpression{
				Node:         ast.NewLocalVariable(""),
				NameValue:    innerFilterName,
				CallableName: innerFilterName,
				FilterValue:  innerFilterName,
				Arguments:    &ast.EmptyNode{},
			}
			// 替换内部节点
			return &ast.FilterExpression{
				Node:         innerFilter,
				NameValue:    filter.NameValue,
				CallableName: filter.CallableName,
				FilterValue:  filter.FilterValue,
				Arguments:    filter.Arguments,
			}
		}
		// 如果内部节点不是 ContextVariable，递归处理
		fixedNode := fixFilterChain(filter.Node, "")
		if fixedNode != filter.Node {
			return &ast.FilterExpression{
				Node:         fixedNode,
				NameValue:    filter.NameValue,
				CallableName: filter.CallableName,
				FilterValue:  filter.FilterValue,
				Arguments:    filter.Arguments,
			}
		}
	}

	return node
}

func (p *Parser) buildPrintNode(expr ast.Node) ast.Node {
	if constant, ok := expr.(*ast.ConstantExpression); ok {
		if text, isString := constant.Value.(string); isString {
			return ast.NewText(text)
		}
		return ast.NewPrint(expr)
	}

	if p.escapeStrategy == "false" || isSafePrintExpr(expr) {
		return ast.NewPrint(expr)
	}

	if ternary, ok := expr.(*ast.ConditionalTernary); ok {
		strategy := p.escapeStrategy
		if strategy == "" {
			strategy = "html"
		}
		ternary.Left = p.escapeExpr(ternary.Left, strategy)
		ternary.Right = p.escapeExpr(ternary.Right, strategy)
		return ast.NewPrint(ternary)
	}

	if nc, ok := expr.(*ast.NullCoalesceBinary); ok {
		strategy := p.escapeStrategy
		if strategy == "" {
			strategy = "html"
		}
		nc.Left = p.escapeExpr(nc.Left, strategy)
		nc.Right = p.escapeExpr(nc.Right, strategy)
		return ast.NewPrint(nc)
	}

	if eb, ok := expr.(*ast.ElvisBinary); ok {
		strategy := p.escapeStrategy
		if strategy == "" {
			strategy = "html"
		}
		eb.Left = p.escapeExpr(eb.Left, strategy)
		eb.Right = p.escapeExpr(eb.Right, strategy)
		return ast.NewPrint(eb)
	}

	// BlockReferenceExpression with output=true replaces PrintNode entirely
	if blockRef, ok := expr.(*ast.BlockReferenceExpression); ok {
		blockRef.Output = true
		return blockRef
	}

	// ParentExpression with output=true replaces PrintNode entirely
	if parentExpr, ok := expr.(*ast.ParentExpression); ok {
		parentExpr.Output = true
		return parentExpr
	}

	// DefaultFilter is safe, wrap with escape
	if _, ok := expr.(*ast.DefaultFilterNode); ok {
		strategy := p.escapeStrategy
		if strategy == "" {
			strategy = "html"
		}
		return ast.NewPrint(ast.NewFilterWithStrategy(expr, "escape", strategy))
	}

	strategy := p.escapeStrategy
	if strategy == "" {
		strategy = "html"
	}
	return ast.NewPrint(ast.NewFilterWithStrategy(expr, "escape", strategy))
}

// escapeExpr wraps an expression with escape filter if needed (for ternary branches)
func (p *Parser) escapeExpr(expr ast.Node, strategy string) ast.Node {
	if strategy == "false" || isSafePrintExpr(expr) {
		return expr
	}
	if _, ok := expr.(*ast.ConstantExpression); ok {
		return expr
	}
	if nc, ok := expr.(*ast.NullCoalesceBinary); ok {
		nc.Left = p.escapeExpr(nc.Left, strategy)
		nc.Right = p.escapeExpr(nc.Right, strategy)
		return nc
	}
	if eb, ok := expr.(*ast.ElvisBinary); ok {
		eb.Left = p.escapeExpr(eb.Left, strategy)
		eb.Right = p.escapeExpr(eb.Right, strategy)
		return eb
	}
	if ternary, ok := expr.(*ast.ConditionalTernary); ok {
		ternary.Left = p.escapeExpr(ternary.Left, strategy)
		ternary.Right = p.escapeExpr(ternary.Right, strategy)
		return ternary
	}
	return ast.NewFilterWithStrategy(expr, "escape", strategy)
}

func normalizeIfCondition(expr ast.Node) ast.Node {
	switch expr.(type) {
	case *ast.BinaryExpression, *ast.TrueTest, *ast.TestExpression:
		// Binary, TrueTest 和 TestExpression 表达式不需要转换
		return expr
	case *ast.ConstantExpression:
		// ConstantExpression 不需要转换，PHP 直接使用它
		return expr
	default:
		return ast.NewTrueTest(expr)
	}
}

func emptyNodesOrSequence(nodes []ast.Node) ast.Node {
	if len(nodes) == 0 {
		return ast.NewNodes()
	}
	return ast.SequenceOrSingle(nodes)
}

func isSafePrintExpr(expr ast.Node) bool {
	switch n := expr.(type) {
	case *ast.RawFilter, *ast.MacroReferenceExpression:
		return true
	case *ast.FunctionExpression:
		return n.CallableName == "source"
	case *ast.FilterExpression:
		switch n.CallableName {
		case "spaceless", "nl2br":
			return true
		case "escape":
			args, ok := n.Arguments.(*ast.NodesNode)
			if !ok || len(args.Entries) == 0 {
				return true
			}
			if constant, ok := args.Entries[0].Node.(*ast.ConstantExpression); ok {
				if strategy, ok := constant.Value.(string); ok {
					return strategy == "html" || strategy == "html_attr"
				}
			}
			return false
		default:
			return false
		}
	default:
		return false
	}
}

type exprTokenType int

const (
	exprEOF exprTokenType = iota
	exprName
	exprNumber
	exprString
	exprDot
	exprOperator
	exprLParen
	exprRParen
	exprLBracket
	exprRBracket
	exprLBrace
	exprRBrace
	exprPipe
	exprComma
	exprQuestion
	exprColon
	exprArrow
)

type exprToken struct {
	Type  exprTokenType
	Value string
}

type exprLexer struct {
	source string
	pos    int
}

func (l *exprLexer) next() (exprToken, error) {
	for l.pos < len(l.source) && unicode.IsSpace(rune(l.source[l.pos])) {
		l.pos++
	}
	if l.pos >= len(l.source) {
		return exprToken{Type: exprEOF}, nil
	}

	switch ch := l.source[l.pos]; {
	case isNameStart(ch):
		start := l.pos
		l.pos++
		for l.pos < len(l.source) && isNamePart(l.source[l.pos]) {
			l.pos++
		}
		name := l.source[start:l.pos]
		// Handle b-or, b-and, b-xor as single operator tokens
		if name == "b" && l.pos < len(l.source) && l.source[l.pos] == '-' {
			rest := l.source[l.pos:]
			if strings.HasPrefix(rest, "-or") && (len(rest) == 3 || !isNamePart(rest[3])) {
				l.pos += 3
				return exprToken{Type: exprName, Value: "b-or"}, nil
			}
			if strings.HasPrefix(rest, "-and") && (len(rest) == 4 || !isNamePart(rest[4])) {
				l.pos += 4
				return exprToken{Type: exprName, Value: "b-and"}, nil
			}
			if strings.HasPrefix(rest, "-xor") && (len(rest) == 4 || !isNamePart(rest[4])) {
				l.pos += 4
				return exprToken{Type: exprName, Value: "b-xor"}, nil
			}
		}
		return exprToken{Type: exprName, Value: name}, nil
	case ch >= '0' && ch <= '9':
		start := l.pos
		l.pos++
		for l.pos < len(l.source) && (l.source[l.pos] >= '0' && l.source[l.pos] <= '9' || l.source[l.pos] == '.' && l.pos+1 < len(l.source) && l.source[l.pos+1] != '.') {
			l.pos++
		}
		return exprToken{Type: exprNumber, Value: l.source[start:l.pos]}, nil
	case ch == '\'' || ch == '"':
		quote := ch
		start := l.pos + 1
		l.pos++
		for l.pos < len(l.source) && l.source[l.pos] != quote {
			if l.source[l.pos] == '\\' && l.pos+1 < len(l.source) {
				l.pos += 2
				continue
			}
			l.pos++
		}
		if l.pos >= len(l.source) {
			return exprToken{}, fmt.Errorf("unterminated string literal")
		}
		value := l.source[start:l.pos]
		l.pos++
		// Unescape backslash sequences
		if strings.ContainsRune(value, '\\') {
			value = unescapeString(value)
		}
		return exprToken{Type: exprString, Value: value}, nil
	case l.match("==="):
		l.pos += 3
		return exprToken{Type: exprOperator, Value: "==="}, nil
	case l.match("!=="):
		l.pos += 3
		return exprToken{Type: exprOperator, Value: "!=="}, nil
	case l.match("<=>"):
		l.pos += 3
		return exprToken{Type: exprOperator, Value: "<=>"}, nil
	case l.match(">="):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: ">="}, nil
	case l.match("<="):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "<="}, nil
	case l.match("=="):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "=="}, nil
	case l.match("!="):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "!="}, nil
	case l.match("=>"):
		l.pos += 2
		return exprToken{Type: exprArrow, Value: "=>"}, nil
	case l.match("??"):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "??"}, nil
	case l.match("?:"):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "?:"}, nil
	case l.match("//"):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "//"}, nil
	case l.match("**"):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: "**"}, nil
	case l.match("..."):
		l.pos += 3
		return exprToken{Type: exprOperator, Value: "..."}, nil
	case l.match(".."):
		l.pos += 2
		return exprToken{Type: exprOperator, Value: ".."}, nil
	case ch == '~':
		l.pos++
		return exprToken{Type: exprOperator, Value: "~"}, nil
	case ch == '.' || ch == '>' || ch == '<' || ch == '+' || ch == '-' || ch == '*' || ch == '/' || ch == '%':
		l.pos++
		if ch == '.' {
			return exprToken{Type: exprDot, Value: "."}, nil
		}
		return exprToken{Type: exprOperator, Value: string(ch)}, nil
	case ch == '(':
		l.pos++
		return exprToken{Type: exprLParen, Value: "("}, nil
	case ch == ')':
		l.pos++
		return exprToken{Type: exprRParen, Value: ")"}, nil
	case ch == '[':
		l.pos++
		return exprToken{Type: exprLBracket, Value: "["}, nil
	case ch == ']':
		l.pos++
		return exprToken{Type: exprRBracket, Value: "]"}, nil
	case ch == '{':
		l.pos++
		return exprToken{Type: exprLBrace, Value: "{"}, nil
	case ch == '}':
		l.pos++
		return exprToken{Type: exprRBrace, Value: "}"}, nil
	case ch == '|':
		l.pos++
		return exprToken{Type: exprPipe, Value: "|"}, nil
	case ch == ',':
		l.pos++
		return exprToken{Type: exprComma, Value: ","}, nil
	case ch == '?':
		// 处理 ?后面跟着 : 或 ? 的情况已经在上面处理了
		// 这里只处理单独的三元运算符 ?
		l.pos++
		// 检查是否是三元运算符的一部分 (后面跟着非 : 和非 ?)
		return exprToken{Type: exprQuestion, Value: "?"}, nil
	case ch == ':':
		l.pos++
		return exprToken{Type: exprColon, Value: ":"}, nil
	default:
		return exprToken{}, fmt.Errorf("unsupported expression token %q", string(ch))
	}
}

func (l *exprLexer) match(value string) bool {
	return strings.HasPrefix(l.source[l.pos:], value)
}

func isNameStart(ch byte) bool {
	return unicode.IsLetter(rune(ch)) || ch == '_'
}

func isNamePart(ch byte) bool {
	return isNameStart(ch) || (ch >= '0' && ch <= '9')
}

type exprParser struct {
	lexer             *exprLexer
	scope             scope
	curr              exprToken
	templateName      string
	line              int
	importedTemplates map[string]bool
	importedMacros    map[string]string
	currentBlock      string
}

func parseExpression(source string, sc scope, templateName string, line int) (ast.Node, error) {
	return parseExpressionFull(source, sc, templateName, line, nil, nil, "")
}

func parseExpressionFull(source string, sc scope, templateName string, line int, importedTemplates map[string]bool, importedMacros map[string]string, currentBlock string) (ast.Node, error) {
	p := &exprParser{
		lexer:             &exprLexer{source: source},
		scope:             sc,
		templateName:      templateName,
		line:              line,
		importedTemplates: importedTemplates,
		importedMacros:    importedMacros,
		currentBlock:      currentBlock,
	}
	if err := p.advance(); err != nil {
		return nil, err
	}

	node, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}
	if p.curr.Type != exprEOF {
		return nil, p.unexpectedToken(p.curr.Value)
	}
	return node, nil
}

func (p *exprParser) advance() error {
	token, err := p.lexer.next()
	if err != nil {
		if syntaxError, ok := syntaxerr.As(err); ok {
			return syntaxError
		}
		return syntaxerr.New(p.line, 0, err.Error())
	}
	p.curr = token
	return nil
}

func (p *exprParser) parseExpression(minPrecedence int) (ast.Node, error) {
	left, err := p.parsePrefix()
	if err != nil {
		return nil, err
	}

	left, err = p.parsePostfix(left)
	if err != nil {
		return nil, err
	}

	for {
		// 处理箭头函数: v => expr (单参数中缀形式)
		if p.curr.Type == exprArrow {
			if ctxVar, ok := left.(*ast.ContextVariable); ok {
				if err := p.advance(); err != nil {
					return nil, err
				}
				body, err := p.parseExpression(0)
				if err != nil {
					return nil, err
				}
				return ast.NewArrowFunction(body, ast.NewListExpression([]string{ctxVar.Name})), nil
			}
		}

		if p.curr.Type == exprName && p.curr.Value == "is" {
			const testPrecedence = 30
			if testPrecedence < minPrecedence {
				break
			}

			left, err = p.parseTestExpression(left)
			if err != nil {
				return nil, err
			}
			continue
		}

		// 处理 in / not in 运算符
		if p.curr.Type == exprName && (p.curr.Value == "in" || p.curr.Value == "not") {
			isNotIn := false
			if p.curr.Value == "not" {
				// 检查下一个 token 是否是 "in"
				if err := p.advance(); err != nil {
					return nil, err
				}
				if p.curr.Type != exprName || p.curr.Value != "in" {
					// 不是 not in，回退
					p.lexer.pos -= len("not")
					break
				}
				isNotIn = true
			}

			const inPrecedence = 20
			if inPrecedence < minPrecedence {
				break
			}

			if err := p.advance(); err != nil {
				return nil, err
			}
			right, err := p.parseExpression(inPrecedence + 1)
			if err != nil {
				return nil, err
			}
			if isNotIn {
				left = buildBinary("not in", left, right)
			} else {
				left = buildBinary("in", left, right)
			}
			continue
		}

		// 处理 starts with / ends with 运算符
		if p.curr.Type == exprName && (p.curr.Value == "starts" || p.curr.Value == "ends") {
			keyword := p.curr.Value
			const swPrecedence = 20
			if swPrecedence < minPrecedence {
				break
			}
			// 下一个 token 必须是 "with"
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.curr.Type != exprName || p.curr.Value != "with" {
				return nil, p.unexpectedToken(p.curr.Value)
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			right, err := p.parseExpression(swPrecedence + 1)
			if err != nil {
				return nil, err
			}
			left = buildBinary(keyword+" with", left, right)
			continue
		}

		// 处理 matches 运算符
		if p.curr.Type == exprName && p.curr.Value == "matches" {
			const matchesPrecedence = 20
			if matchesPrecedence < minPrecedence {
				break
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			right, err := p.parseExpression(matchesPrecedence + 1)
			if err != nil {
				return nil, err
			}
			left = buildBinary("matches", left, right)
			continue
		}

		if p.curr.Type == exprQuestion {
			const ternaryPrecedence = 5
			if ternaryPrecedence < minPrecedence {
				break
			}

			left, err = p.parseTernaryExpression(left, ternaryPrecedence)
			if err != nil {
				return nil, err
			}
			continue
		}

		precedence, ok := infixPrecedence(p.curr)
		if !ok || precedence < minPrecedence {
			break
		}

		operator := p.curr.Value
		if err := p.advance(); err != nil {
			return nil, err
		}
		// 右结合运算符使用相同优先级，左结合使用 precedence+1
		rightPrecedence := precedence + 1
		if operator == "??" || operator == "?:" || operator == "**" {
			rightPrecedence = precedence
		}
		right, err := p.parseExpression(rightPrecedence)
		if err != nil {
			return nil, err
		}
		left = buildBinary(operator, left, right)
	}

	return left, nil
}

func (p *exprParser) parseArrayLiteral(isAssociative bool) (ast.Node, error) {
	entries := []ast.NamedNode{}
	index := 0

	// 检查是否为空数组
	if p.curr.Type == exprRBracket || p.curr.Type == exprRBrace {
		if err := p.advance(); err != nil {
			return nil, err
		}
		return ast.NewArrayFromNamedNodes(), nil
	}

	for {
		// Handle spread operator: ...expr
		if p.curr.Type == exprOperator && p.curr.Value == "..." {
			if err := p.advance(); err != nil {
				return nil, err
			}
			value, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}
			spread := ast.NewUnary("SpreadUnary", value)
			keyValue := index / 2 // logical element index
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", index), Node: ast.NewConstant(keyValue)})
			index++
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", index), Node: spread})
			index++

			// Handle comma or end
			switch p.curr.Type {
			case exprComma:
				if err := p.advance(); err != nil {
					return nil, err
				}
				if p.curr.Type == exprRBracket || p.curr.Type == exprRBrace {
					if err := p.advance(); err != nil {
						return nil, err
					}
					return ast.NewArrayFromNamedNodes(entries...), nil
				}
			case exprRBracket, exprRBrace:
				if err := p.advance(); err != nil {
					return nil, err
				}
				return ast.NewArrayFromNamedNodes(entries...), nil
			default:
				return nil, p.unexpectedToken(p.curr.Value)
			}
			continue
		}

		// 检查是否是关联数组的键值对
		if isAssociative {
			// 关联数组: {'key': 'value'} 或 [0: 'a', 1: 'b']
			// 首先解析键
			var keyNode ast.Node
			if p.curr.Type == exprString || p.curr.Type == exprNumber {
				// 字符串或数字作为键
				if p.curr.Type == exprString {
					keyNode = ast.NewConstant(p.curr.Value)
				} else {
					// 尝试解析为浮点数
					if strings.Contains(p.curr.Value, ".") {
						val, _ := strconv.ParseFloat(p.curr.Value, 64)
						keyNode = ast.NewConstant(val)
					} else {
						val, _ := strconv.Atoi(p.curr.Value)
						keyNode = ast.NewConstant(val)
					}
				}
				if err := p.advance(); err != nil {
					return nil, err
				}
			} else if p.curr.Type == exprName {
				// 在关联数组中，不加引号的名称后跟冒号是字符串常量键
				// 如 {cmd: value} 中 cmd 是 ConstantExpression('cmd')
				keyNode = ast.NewConstant(p.curr.Value)
				if err := p.advance(); err != nil {
					return nil, err
				}
			} else if p.curr.Type == exprLBracket {
				// 数组字面量作为键
				if err := p.advance(); err != nil {
					return nil, err
				}
				arr, err := p.parseArrayLiteral(false)
				if err != nil {
					return nil, err
				}
				keyNode = arr
			} else if p.curr.Type == exprLParen {
				// Dynamic key: (expr): value
				if err := p.advance(); err != nil {
					return nil, err
				}
				keyExpr, err := p.parseExpression(0)
				if err != nil {
					return nil, err
				}
				if p.curr.Type != exprRParen {
					return nil, p.unexpectedToken(p.curr.Value)
				}
				if err := p.advance(); err != nil {
					return nil, err
				}
				keyNode = keyExpr
			} else {
				// 尝试使用数字索引
				keyNode = ast.NewConstant(index)
			}

			// 检查冒号
			if p.curr.Type == exprColon {
				if err := p.advance(); err != nil {
					return nil, err
				}
			}

			// 解析值
			value, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}

			// PHP 使用扁平化的 key-value 对格式:
			// {'foo': 'bar'} -> entries: [key: 'foo', value: 'bar']
			// 即按顺序: key, value, key, value, ...
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", index), Node: keyNode})
			index++
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", index), Node: value})
			index++
		} else {
			// 索引数组: ['a', 'b', 'c']
			// PHP 使用扁平化的 key-value 对格式: [key, value, key, value, ...]
			value, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}
			// 索引始终使用 int
			keyNode := ast.NewConstant(index)
			// 先添加索引 (key)
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", len(entries)), Node: keyNode})
			// 再添加值
			entries = append(entries, ast.NamedNode{Name: fmt.Sprintf("%d", len(entries)), Node: value})
			index++
		}

		// 处理逗号或结束
		switch p.curr.Type {
		case exprComma:
			if err := p.advance(); err != nil {
				return nil, err
			}
			// 处理尾随逗号
			if p.curr.Type == exprRBracket || p.curr.Type == exprRBrace {
				if err := p.advance(); err != nil {
					return nil, err
				}
				return ast.NewArrayFromNamedNodes(entries...), nil
			}
		case exprRBracket:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return ast.NewArrayFromNamedNodes(entries...), nil
		case exprRBrace:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return ast.NewArrayFromNamedNodes(entries...), nil
		default:
			return nil, p.unexpectedToken(p.curr.Value)
		}
	}
}

func (p *exprParser) parsePrefix() (ast.Node, error) {
	switch p.curr.Type {
	case exprName:
		value := p.curr.Value
		if err := p.advance(); err != nil {
			return nil, err
		}
		switch value {
		case "true":
			return ast.NewConstant(true), nil
		case "false":
			return ast.NewConstant(false), nil
		case "null":
			return ast.NewConstant(nil), nil
		case "not":
			node, err := p.parseExpression(60)
			if err != nil {
				return nil, err
			}
			return ast.NewUnaryNot(node), nil
		case "and", "or":
			return nil, p.unexpectedToken(value)
		default:
			return ast.NewContextVariable(value, p.scope[value]), nil
		}
	case exprOperator:
		operator := p.curr.Value
		if operator != "+" && operator != "-" {
			return nil, p.unexpectedToken(p.curr.Value)
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		node, err := p.parseExpression(60)
		if err != nil {
			return nil, err
		}
		if operator == "+" {
			return ast.NewUnary("PosUnary", node), nil
		}
		return ast.NewUnary("NegUnary", node), nil
	case exprNumber:
		// 尝试解析为浮点数
		if strings.Contains(p.curr.Value, ".") {
			value, err := strconv.ParseFloat(p.curr.Value, 64)
			if err != nil {
				return nil, err
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			return ast.NewConstant(value), nil
		}
		value, err := strconv.Atoi(p.curr.Value)
		if err != nil {
			return nil, err
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		return ast.NewConstant(value), nil
	case exprString:
		value := p.curr.Value
		if err := p.advance(); err != nil {
			return nil, err
		}
		if strings.Contains(value, "#{") {
			return p.parseInterpolatedString(value)
		}
		return ast.NewConstant(value), nil
	case exprLBracket:
		// 索引数组: ['a', 'b', 'c']
		if err := p.advance(); err != nil {
			return nil, err
		}
		return p.parseArrayLiteral(false)
	case exprLBrace:
		// 关联数组: {'key': 'value'} 或数组: [1, 2, 3]
		if err := p.advance(); err != nil {
			return nil, err
		}
		// 检查是否是关联数组语法 {'key': 'value'}
		return p.parseArrayLiteral(true)
	case exprLParen:
		// 保存词法位置(已在'('之后)，用于箭头函数失败时回退
		savedLexerPos := p.lexer.pos
		if err := p.advance(); err != nil {
			return nil, err
		}
		// 尝试解析 (a, b) => expr 箭头函数
		if params, ok := p.tryArrowFuncParams(); ok {
			body, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}
			return ast.NewArrowFunction(body, ast.NewListExpression(params)), nil
		}
		// 不是箭头函数 — 回退到'('之后重新解析括号表达式
		p.lexer.pos = savedLexerPos
		if err := p.advance(); err != nil {
			return nil, err
		}
		node, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		if p.curr.Type != exprRParen {
			return nil, p.unexpectedToken("")
		}
		if err := p.advance(); err != nil {
			return nil, err
		}
		if wrapped, ok := node.(interface{ SetWithParentheses(bool) }); ok {
			wrapped.SetWithParentheses(true)
		}
		return node, nil
	default:
		return nil, p.unexpectedToken(p.curr.Value)
	}
}

func (p *exprParser) parsePostfix(node ast.Node) (ast.Node, error) {
	for {
		switch p.curr.Type {
		case exprDot:
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.curr.Type != exprName {
				return nil, p.unexpectedToken(p.curr.Value)
			}
			attribute := p.curr.Value
			if err := p.advance(); err != nil {
				return nil, err
			}

			// 检查是否是动态函数调用，如 user.getName()
			// 在属性访问后如果遇到 (，则创建方法调用
			if p.curr.Type == exprLParen {
				// 解析函数调用参数，使用 ArrayExpression 格式
				if err := p.advance(); err != nil {
					return nil, err
				}
				args, err := p.parseArgumentListAsArray()
				if err != nil {
					return nil, err
				}

				// 检查是否是 import 的模板变量或 _self 的方法调用
				if ctxVar, ok := node.(*ast.ContextVariable); ok {
					if p.importedTemplates[ctxVar.Name] || ctxVar.Name == "_self" {
						templateVar := ast.NewTemplateVariable(ctxVar.Name)
						macroName := "macro_" + attribute
						macroRef := ast.NewMacroReference(macroName, templateVar)
						macroRef.Arguments = args
						node = macroRef
						continue
					}
				}

				// 创建动态方法调用: node.attribute(args)
				// 使用 GetAttrExpression，Type 设置为 "method"
				node = &ast.GetAttrExpression{
					Node:              node,
					Attribute:         ast.NewConstant(attribute),
					Type:              "method",
					Arguments:         args,
					Optimizable:       true,
					IgnoreStrictCheck: false,
				}
				continue
			}

			// 检查是否是 _self.property 或 import 变量的特殊处理
			if ctxVar, ok := node.(*ast.ContextVariable); ok && (p.importedTemplates[ctxVar.Name] || ctxVar.Name == "_self") {
				templateVar := ast.NewTemplateVariable(ctxVar.Name)
				macroName := "macro_" + attribute
				node = ast.NewMacroReference(macroName, templateVar)
			} else {
				node = ast.NewGetAttr(node, attribute)
			}
		case exprLBracket:
			if err := p.advance(); err != nil {
				return nil, err
			}
			indexNode, err := p.parseExpression(0)
			if err != nil {
				return nil, err
			}
			if p.curr.Type != exprRBracket {
				return nil, p.unexpectedToken(p.curr.Value)
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			node = ast.NewArrayGetAttr(node, indexNode)
		case exprPipe:
			if err := p.advance(); err != nil {
				return nil, err
			}
			if p.curr.Type != exprName {
				return nil, p.unexpectedToken(p.curr.Value)
			}
			filterName := p.curr.Value
			if err := p.advance(); err != nil {
				return nil, err
			}

			var arguments ast.Node = &ast.EmptyNode{}
			if p.curr.Type == exprLParen {
				if err := p.advance(); err != nil {
					return nil, err
				}
				parsedArgs, err := p.parseArgumentList()
				if err != nil {
					return nil, err
				}
				arguments = parsedArgs
			}

			if filterName == "raw" {
				node = ast.NewRawFilter(node, arguments)
			} else if filterName == "default" {
				// Build DefaultFilter
				var defaultValue ast.Node = &ast.EmptyNode{}
				if args, ok := arguments.(*ast.NodesNode); ok && len(args.Entries) > 0 {
					defaultValue = args.Entries[0].Node
				}
				var innerNode ast.Node
				if _, isVar := node.(*ast.ContextVariable); isVar {
					// Variable: wrap in ConditionalTernary(DefinedTest, FilterExpression, defaultValue)
					definedTest := ast.NewTest("DefinedTest", cloneVar(node, false), ast.RawString(`\Closure`), "defined", &ast.EmptyNode{})
					filterExpr := ast.NewNamedFilter(cloneVar(node, false), "default", "default", "default", arguments)
					innerNode = ast.NewConditionalTernary(definedTest, filterExpr, defaultValue)
				} else {
					// Constant or other: just wrap in FilterExpression
					innerNode = ast.NewNamedFilter(node, "default", "default", "default", arguments)
				}
				node = &ast.DefaultFilterNode{
					Node:      innerNode,
					FilterVal: ast.NewConstant("default"),
					Arguments: arguments,
				}
			} else {
				if filterName == "nl2br" {
					node = ast.NewFilterWithStrategy(node, "escape", "html")
				}
				node = ast.NewNamedFilter(node, filterName, filterName, filterName, arguments)
			}
		case exprLParen:
			contextVar, ok := node.(*ast.ContextVariable)
			if !ok {
				return node, nil
			}
			if err := p.advance(); err != nil {
				return nil, err
			}
			// attribute() 是 Twig 内置特殊函数，生成 GetAttrExpression
			if contextVar.Name == "attribute" {
				args, err := p.parseArgumentList()
				if err != nil {
					return nil, err
				}
				if len(args.Entries) >= 2 {
					objNode := args.Entries[0].Node
					attrNode := args.Entries[1].Node
					node = &ast.GetAttrExpression{
						Node:              objNode,
						Attribute:         attrNode,
						Type:              "any",
						Arguments:         nil,
						Optimizable:       true,
						IgnoreStrictCheck: false,
					}
				} else {
					node = ast.NewFunction(contextVar.Name, args)
				}
			} else if contextVar.Name == "block" {
				// block() 内置函数，生成 BlockReferenceExpression
				args, err := p.parseArgumentList()
				if err != nil {
					return nil, err
				}
				if len(args.Entries) >= 1 {
					node = ast.NewBlockReferenceExpression(args.Entries[0].Node, true)
				} else {
					node = ast.NewFunction(contextVar.Name, args)
				}
			} else if contextVar.Name == "parent" {
				// parent() 内置函数，生成 ParentExpression
				_, err := p.parseArgumentList()
				if err != nil {
					return nil, err
				}
				node = ast.NewParentExpression(p.currentBlock, true)
			} else {
				// Check if this is a from-imported macro
				if macroName, ok := p.importedMacros[contextVar.Name]; ok {
					args, err := p.parseArgumentListAsArray()
					if err != nil {
						return nil, err
					}
					templateVar := &ast.TemplateVariable{Name: nil}
					macroRef := ast.NewMacroReference("macro_"+macroName, templateVar)
					macroRef.Arguments = args
					node = macroRef
				} else {
					args, err := p.parseArgumentList()
					if err != nil {
						return nil, err
					}
					node = ast.NewFunction(contextVar.Name, args)
				}
			}
		default:
			return node, nil
		}
	}
}

func (p *exprParser) parseInterpolatedString(value string) (ast.Node, error) {
	var parts []ast.Node
	start := 0
	for start < len(value) {
		idx := strings.Index(value[start:], "#{")
		if idx < 0 {
			if tail := value[start:]; tail != "" {
				parts = append(parts, ast.NewConstant(tail))
			}
			break
		}

		idx += start
		if idx > start {
			parts = append(parts, ast.NewConstant(value[start:idx]))
		}

		exprStart := idx + 2
		depth := 1
		i := exprStart
	searchEnd:
		for i < len(value) {
			switch value[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					break searchEnd
				}
			}
			i++
		}
		if i >= len(value) || depth != 0 {
			return nil, p.unexpectedToken("}")
		}

		exprText := value[exprStart:i]
		part, err := parseExpressionFull(exprText, p.scope, p.templateName, p.line, p.importedTemplates, p.importedMacros, p.currentBlock)
		if err != nil {
			return nil, err
		}
		parts = append(parts, part)
		start = i + 1
	}

	if len(parts) == 0 {
		return ast.NewConstant(""), nil
	}
	node := parts[0]
	for _, part := range parts[1:] {
		node = ast.NewBinary("ConcatBinary", node, part)
	}
	return node, nil
}

// tryArrowFuncParams 尝试从当前位置(已在'('内)解析多参数箭头函数参数列表。
// 成功时 p.curr 已跨过 `=>`，返回参数名列表和 true。
// 失败时状态不确定，调用方需通过保存的词法位置回退。
func (p *exprParser) tryArrowFuncParams() (params []string, ok bool) {
	// 处理空参数列表: () =>
	if p.curr.Type == exprRParen {
		if err := p.advance(); err != nil {
			return nil, false
		}
		if p.curr.Type != exprArrow {
			return nil, false
		}
		if err := p.advance(); err != nil {
			return nil, false
		}
		return []string{}, true
	}

	if p.curr.Type != exprName {
		return nil, false
	}

	params = []string{p.curr.Value}
	for {
		if err := p.advance(); err != nil {
			return nil, false
		}
		switch p.curr.Type {
		case exprComma:
			if err := p.advance(); err != nil {
				return nil, false
			}
			if p.curr.Type != exprName {
				return nil, false
			}
			params = append(params, p.curr.Value)
		case exprRParen:
			if err := p.advance(); err != nil {
				return nil, false
			}
			if p.curr.Type != exprArrow {
				return nil, false
			}
			if err := p.advance(); err != nil {
				return nil, false
			}
			return params, true
		default:
			return nil, false
		}
	}
}

func (p *exprParser) parseTestExpression(node ast.Node) (ast.Node, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}

	negated := false
	if p.curr.Type == exprName && p.curr.Value == "not" {
		negated = true
		if err := p.advance(); err != nil {
			return nil, err
		}
	}

	nameParts := []string{}
	for p.curr.Type == exprName {
		if p.curr.Value == "and" || p.curr.Value == "or" {
			break
		}
		nameParts = append(nameParts, p.curr.Value)
		if err := p.advance(); err != nil {
			return nil, err
		}
	}
	if len(nameParts) == 0 {
		return nil, p.unexpectedToken("")
	}

	var arguments ast.Node
	if p.curr.Type == exprLParen {
		if err := p.advance(); err != nil {
			return nil, err
		}
		parsedArgs, err := p.parseArgumentList()
		if err != nil {
			return nil, err
		}
		arguments = parsedArgs
	}

	testNode := buildTest(strings.Join(nameParts, " "), node, arguments)
	if negated {
		return ast.NewUnaryNot(testNode), nil
	}
	return testNode, nil
}

func (p *exprParser) parseTernaryExpression(test ast.Node, precedence int) (ast.Node, error) {
	if err := p.advance(); err != nil {
		return nil, err
	}

	left, err := p.parseExpression(0)
	if err != nil {
		return nil, err
	}
	if p.curr.Type != exprColon {
		// Short ternary: a ? b (no else part) => right defaults to ''
		return ast.NewConditionalTernary(normalizeIfCondition(test), left, ast.NewConstant("")), nil
	}
	if err := p.advance(); err != nil {
		return nil, err
	}
	right, err := p.parseExpression(precedence)
	if err != nil {
		return nil, err
	}
	return ast.NewConditionalTernary(normalizeIfCondition(test), left, right), nil
}

func (p *exprParser) parseArgumentList() (*ast.NodesNode, error) {
	entries := []ast.NamedNode{}
	if p.curr.Type == exprRParen {
		if err := p.advance(); err != nil {
			return nil, err
		}
		return ast.NewNodes(entries...), nil
	}

	index := 0
	for {
		arg, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		entries = append(entries, ast.NamedNode{
			Name: strconv.Itoa(index),
			Node: arg,
		})
		index++

		switch p.curr.Type {
		case exprComma:
			if err := p.advance(); err != nil {
				return nil, err
			}
		case exprRParen:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return ast.NewNodes(entries...), nil
		default:
			return nil, p.unexpectedToken(p.curr.Value)
		}
	}
}

// parseArgumentListAsArray 解析函数参数列表并返回 ArrayExpression
// 用于动态方法调用，如 object.method(arg1, arg2)
// PHP Twig 使用平坦键值对格式：[LocalVariable(pos), value, LocalVariable(pos), value, ...]
func (p *exprParser) parseArgumentListAsArray() (ast.Node, error) {
	entries := []ast.NamedNode{}

	if p.curr.Type == exprRParen {
		if err := p.advance(); err != nil {
			return nil, err
		}
		return ast.NewArrayFromNamedNodes(), nil
	}

	pos := 0
	for {
		arg, err := p.parseExpression(0)
		if err != nil {
			return nil, err
		}
		// 先放位置键 LocalVariable(pos)，再放实际值
		entries = append(entries, ast.NamedNode{
			Name: strconv.Itoa(len(entries)),
			Node: ast.NewLocalVariablePos(pos),
		})
		entries = append(entries, ast.NamedNode{
			Name: strconv.Itoa(len(entries)),
			Node: arg,
		})
		pos++

		switch p.curr.Type {
		case exprComma:
			if err := p.advance(); err != nil {
				return nil, err
			}
		case exprRParen:
			if err := p.advance(); err != nil {
				return nil, err
			}
			return ast.NewArrayFromNamedNodes(entries...), nil
		default:
			return nil, p.unexpectedToken(p.curr.Value)
		}
	}
}

func (p *exprParser) unexpectedToken(value string) error {
	if value == "" {
		return syntaxerr.New(p.line, 0, fmt.Sprintf("Unexpected token %q of value %q in %q at line %d.", "end of print statement", "", p.templateName, p.line))
	}
	return syntaxerr.New(p.line, 0, fmt.Sprintf("Unexpected token %q in %q at line %d.", value, p.templateName, p.line))
}

func infixPrecedence(token exprToken) (int, bool) {
	if token.Type == exprOperator {
		switch token.Value {
		case "**":
			return 200, true // 右结合
		case "*", "/", "%", "//":
			return 60, true
		case "~":
			return 40, true
		case "+", "-":
			return 30, true
		case "..":
			return 25, true
		case ">", ">=", "<", "<=", "==", "!=", "===", "!==", "<=>":
			return 20, true
		case "in", "not in", "matches", "starts with", "ends with", "has some", "has every":
			return 20, true
		case "??", "?:":
			return 5, true // 右结合
		}
	}

	if token.Type == exprName {
		switch token.Value {
		case "and":
			return 15, true
		case "or":
			return 10, true
		case "xor":
			return 12, true
		case "b-and":
			return 18, true
		case "b-or":
			return 16, true
		case "b-xor":
			return 17, true
		}
	}

	return 0, false
}

func buildTest(name string, node ast.Node, arguments ast.Node) ast.Node {
	switch name {
	case "true":
		return ast.NewTrueTest(node)
	case "null":
		return ast.NewTest("NullTest", node, "null", "null", nil)
	case "defined":
		return ast.NewTest("DefinedTest", node, ast.RawString(`\Closure`), "defined", nil)
	case "same as":
		return ast.NewTest("SameasTest", node, "same as", "same as", arguments)
	case "constant":
		return ast.NewTest("ConstantTest", node, "constant", "constant", arguments)
	default:
		return ast.NewTest(testClassName(name), node, name, name, arguments)
	}
}

func testClassName(name string) string {
	// 特殊测试名称映射 - 只有这些使用专用类
	specialNames := map[string]string{
		"divisible by": "DivisiblebyTest",
		"even":         "EvenTest",
		"odd":          "OddTest",
		"same as":      "SameasTest",
	}
	if val, ok := specialNames[name]; ok {
		return val
	}

	// 大多数测试使用通用类 TestExpression
	return "TestExpression"
}

func buildBinary(operator string, left ast.Node, right ast.Node) ast.Node {
	switch operator {
	case "+":
		return ast.NewBinary("AddBinary", left, right)
	case "-":
		return ast.NewBinary("SubBinary", left, right)
	case "*":
		return ast.NewBinary("MulBinary", left, right)
	case "/":
		return ast.NewBinary("DivBinary", left, right)
	case "%":
		return ast.NewBinary("ModBinary", left, right)
	case "//":
		return ast.NewBinary("FloorDivBinary", left, right)
	case "**":
		return ast.NewBinary("PowerBinary", left, right)
	case "~":
		return ast.NewBinary("ConcatBinary", left, right)
	case "..":
		return ast.NewBinary("RangeBinary", left, right)
	case ">":
		return ast.NewBinary("GreaterBinary", left, right)
	case ">=":
		return ast.NewBinary("GreaterEqualBinary", left, right)
	case "<":
		return ast.NewBinary("LessBinary", left, right)
	case "<=":
		return ast.NewBinary("LessEqualBinary", left, right)
	case "==":
		return ast.NewBinary("EqualBinary", left, right)
	case "!=":
		return ast.NewBinary("NotEqualBinary", left, right)
	case "===":
		return ast.NewBinary("SameAsBinary", left, right)
	case "!==":
		return ast.NewBinary("NotSameAsBinary", left, right)
	case "<=>":
		return ast.NewBinary("SpaceshipBinary", left, right)
	case "in":
		return ast.NewBinary("InBinary", left, right)
	case "not in":
		return ast.NewBinary("NotInBinary", left, right)
	case "matches":
		return ast.NewBinary("MatchesBinary", left, right)
	case "starts with":
		return ast.NewBinary("StartsWithBinary", left, right)
	case "ends with":
		return ast.NewBinary("EndsWithBinary", left, right)
	case "has some":
		return ast.NewBinary("HasSomeBinary", left, right)
	case "has every":
		return ast.NewBinary("HasEveryBinary", left, right)
	case "and":
		return ast.NewBinary("AndBinary", left, right)
	case "or":
		return ast.NewBinary("OrBinary", left, right)
	case "xor":
		return ast.NewBinary("XorBinary", left, right)
	case "b-and":
		return ast.NewBinary("BitwiseAndBinary", left, right)
	case "b-or":
		return ast.NewBinary("BitwiseOrBinary", left, right)
	case "b-xor":
		return ast.NewBinary("BitwiseXorBinary", left, right)
	case "??":
		// NullCoalesceBinary: left with always_defined=true, test = AndBinary(DefinedTest(var), NotUnary(NullTest(var_always_defined)))
		alwaysDefinedLeft := cloneWithAlwaysDefined(left)
		definedTest := ast.NewTest("DefinedTest", cloneVar(left, false), ast.RawString(`\Closure`), "defined", &ast.EmptyNode{})
		nullTest := ast.NewTest("NullTest", cloneWithAlwaysDefined(left), "null", "null", &ast.EmptyNode{})
		notNull := ast.NewUnaryNot(nullTest)
		test := ast.NewBinary("AndBinary", definedTest, notNull)
		return ast.NewNullCoalesceBinary(alwaysDefinedLeft, right, test)
	case "?:":
		// ElvisBinary: left with always_defined=true, test = var (original)
		alwaysDefinedLeft := cloneWithAlwaysDefined(left)
		return ast.NewElvisBinary(alwaysDefinedLeft, right, left)
	default:
		return ast.NewBinary("UnknownBinary", left, right)
	}
}

// containsVisibleText checks if the string contains at least one non-whitespace character
func containsVisibleText(s string) bool {
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return true
		}
	}
	return false
}

// normalizeBlockContent collapses all whitespace sequences (including newlines/tabs)
// to single spaces, for multi-line tag content like {% if\n    cond %}.
func normalizeBlockContent(s string) string {
	var b strings.Builder
	inSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !inSpace {
				b.WriteByte(' ')
				inSpace = true
			}
		} else {
			b.WriteRune(r)
			inSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

// unescapeString processes backslash escape sequences in string literals.
func unescapeString(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			next := s[i+1]
			switch next {
			case '\\':
				b.WriteByte('\\')
			case '\'':
				b.WriteByte('\'')
			case '"':
				b.WriteByte('"')
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				// Keep unknown escape sequences as-is
				b.WriteByte('\\')
				b.WriteByte(next)
			}
			i++
		} else {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// cloneWithAlwaysDefined returns a copy of the node with AlwaysDefined=true (for ContextVariable)
func cloneWithAlwaysDefined(node ast.Node) ast.Node {
	if cv, ok := node.(*ast.ContextVariable); ok {
		return ast.NewContextVariable(cv.Name, true)
	}
	if ga, ok := node.(*ast.GetAttrExpression); ok {
		return &ast.GetAttrExpression{
			Node:              cloneWithAlwaysDefined(ga.Node),
			Attribute:         ga.Attribute,
			Type:              ga.Type,
			Arguments:         ga.Arguments,
			WithParentheses:   ga.WithParentheses,
			IgnoreStrictCheck: ga.IgnoreStrictCheck,
			Optimizable:       ga.Optimizable,
			AlwaysDefined:     true,
		}
	}
	return node
}

// cloneVar returns a copy of the variable node with the specified alwaysDefined state
func cloneVar(node ast.Node, alwaysDefined bool) ast.Node {
	if cv, ok := node.(*ast.ContextVariable); ok {
		return ast.NewContextVariable(cv.Name, alwaysDefined)
	}
	if ga, ok := node.(*ast.GetAttrExpression); ok {
		return &ast.GetAttrExpression{
			Node:              cloneVar(ga.Node, alwaysDefined),
			Attribute:         ga.Attribute,
			Type:              ga.Type,
			Arguments:         ga.Arguments,
			WithParentheses:   ga.WithParentheses,
			IgnoreStrictCheck: true,
			Optimizable:       false,
			AlwaysDefined:     alwaysDefined,
		}
	}
	return node
}

// containsLoopVar checks if a node tree references the "loop" variable
func containsLoopVar(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *ast.ContextVariable:
		return n.Name == "loop"
	case *ast.BodyNode:
		for _, child := range n.Children {
			if containsLoopVar(child) {
				return true
			}
		}
	case *ast.GetAttrExpression:
		return containsLoopVar(n.Node) || containsLoopVar(n.Attribute) || containsLoopVar(n.Arguments)
	case *ast.NodesNode:
		for _, entry := range n.Entries {
			if containsLoopVar(entry.Node) {
				return true
			}
		}
	case *ast.PrintNode:
		return containsLoopVar(n.Expr)
	case *ast.FilterExpression:
		return containsLoopVar(n.Node) || containsLoopVar(n.Arguments)
	case *ast.RawFilter:
		return containsLoopVar(n.Node) || containsLoopVar(n.Arguments)
	case *ast.DefaultFilterNode:
		return containsLoopVar(n.Node) || containsLoopVar(n.Arguments)
	case *ast.BinaryExpression:
		return containsLoopVar(n.Left) || containsLoopVar(n.Right)
	case *ast.NullCoalesceBinary:
		return containsLoopVar(n.Left) || containsLoopVar(n.Right) || containsLoopVar(n.Test)
	case *ast.ElvisBinary:
		return containsLoopVar(n.Left) || containsLoopVar(n.Right) || containsLoopVar(n.Test)
	case *ast.ConditionalTernary:
		return containsLoopVar(n.Test) || containsLoopVar(n.Left) || containsLoopVar(n.Right)
	case *ast.TrueTest:
		return containsLoopVar(n.Node)
	case *ast.TestExpression:
		return containsLoopVar(n.Node) || containsLoopVar(n.Arguments)
	case *ast.UnaryNot:
		return containsLoopVar(n.Node)
	case *ast.UnaryExpression:
		return containsLoopVar(n.Node)
	case *ast.IfNode:
		for _, test := range n.Tests {
			if containsLoopVar(test.Condition) || containsLoopVar(test.Body) {
				return true
			}
		}
		return containsLoopVar(n.Else)
	case *ast.ForNode:
		return containsLoopVar(n.Sequence) || containsLoopVar(n.Body) || containsLoopVar(n.Else)
	case *ast.ForElseNode:
		return containsLoopVar(n.Body)
	case *ast.SetNode:
		return containsLoopVar(n.Value)
	case *ast.CaptureNode:
		return containsLoopVar(n.Body)
	case *ast.WithNode:
		return containsLoopVar(n.Body) || containsLoopVar(n.Variables)
	case *ast.AutoEscapeNode:
		return containsLoopVar(n.Body)
	case *ast.IncludeNode, *ast.EmbedNode:
		return true
	case *ast.ArrayExpression:
		for _, entry := range n.Entries {
			if containsLoopVar(entry.Node) {
				return true
			}
		}
	case *ast.FunctionExpression:
		return containsLoopVar(n.Arguments)
	case *ast.BlockNode:
		return containsLoopVar(n.Body)
	}
	return false
}
