package ast

import (
	"fmt"
	"strconv"
	"strings"
)

type Node interface {
	String() string
	dump(*dumper, int)
}

type parenthesized interface {
	SetWithParentheses(bool)
}

type RawString string

type NamedNode struct {
	Name string
	Node Node
}

type dumper struct {
	lines []string
}

func (d *dumper) line(indent int, text string) {
	d.lines = append(d.lines, strings.Repeat(" ", indent*2)+text)
}

func (d *dumper) String() string {
	return strings.Join(d.lines, "\n")
}

func dumpNode(node Node) string {
	d := &dumper{}
	node.dump(d, 0)
	return d.String()
}

func childLines(node Node) []string {
	if node == nil {
		return []string{"Twig\\Node\\EmptyNode"}
	}

	return strings.Split(dumpNode(node), "\n")
}

func emitNamedNode(d *dumper, indent int, name string, node Node) {
	lines := childLines(node)
	d.lines = append(d.lines, strings.Repeat(" ", indent*2)+name+": "+lines[0])
	for _, line := range lines[1:] {
		d.lines = append(d.lines, strings.Repeat(" ", indent*2)+line)
	}
}

func formatValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "NULL"
	case bool:
		if v {
			return "true"
		}
		return "false"
	case string:
		return strconv.Quote(v)
	case RawString:
		return string(v)
	case int:
		return strconv.Itoa(v)
	case float64:
		// 对于浮点数，检查是否有小数部分
		// 如果值等于其整数形式，检查是否需要小数点
		if v == float64(int64(v)) {
			// 是整数形式的浮点数 (如 3.0)，格式化为带小数点
			return fmt.Sprintf("%.1f", v)
		}
		// 否则使用正常格式
		return strconv.FormatFloat(v, 'f', -1, 64)
	default:
		return fmt.Sprintf("%v", v)
	}
}

func formatPlainString(value any) string {
	switch v := value.(type) {
	case string:
		return quoteSingle(v)
	default:
		return formatValue(v)
	}
}

func quoteSingle(value string) string {
	// 处理字符串转义：Go 的 lexer 已经保留了转义序列
	// 我们需要还原然后重新转义以匹配 PHP 的输出格式
	// 先还原已转义的反斜杠
	value = strings.ReplaceAll(value, "\\\\", "\\")
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	// 然后重新转义以匹配 PHP 输出
	value = strings.ReplaceAll(value, "\\", "\\\\")
	return "'" + strings.ReplaceAll(value, "'", "\\'") + "'"
}

// builtInFunctions matches PHP names that are dumped as callable closures in many contexts.
var builtInFunctions = map[string]bool{
	"join":              true,
	"implode":           true,
	"explode":           true,
	"split":             true,
	"strtolower":        true,
	"strtoupper":        true,
	"ucfirst":           true,
	"lcfirst":           true,
	"trim":              true,
	"ltrim":             true,
	"rtrim":             true,
	"substr":            true,
	"strlen":            true,
	"str_replace":       true,
	"str_repeat":        true,
	"str_pad":           true,
	"ucwords":           true,
	"nl2br":             true,
	"htmlspecialchars":  true,
	"htmlentities":      true,
	"json_encode":       true,
	"json_decode":       true,
	"count":             true,
	"array_merge":       true,
	"array_push":        true,
	"array_pop":         true,
	"array_shift":       true,
	"array_unshift":     true,
	"array_keys":        true,
	"array_values":      true,
	"array_map":         true,
	"array_filter":      true,
	"array_reduce":      true,
	"in_array":          true,
	"array_search":      true,
	"sort":              true,
	"rsort":             true,
	"asort":             true,
	"arsort":            true,
	"assert":            true,
	"file_put_contents": true,
	"file_get_contents": true,
	"ksort":             true,
	"krsort":            true,
	"reset":             true,
	"end":               true,
	"current":           true,
	"key":               true,
	"next":              true,
	"prev":              true,
	"range":             true,
	"round":             true,
	"floor":             true,
	"ceil":              true,
	"abs":               true,
	"max":               true,
	"min":               true,
	"rand":              true,
	"mt_rand":           true,
	"date":              true,
	"file":              true,
	"hash":              true,
	"header":            true,
	"time":              true,
	"mktime":            true,
	"strtotime":         true,
}

type ModuleNode struct {
	Index             any
	EmbeddedTemplates Node
	Body              *BodyNode
	Blocks            Node
	Macros            Node
	Traits            Node
	Parent            Node
	ConstructorEnd    Node
	ClassEnd          Node
}

func NewModule(body []Node) *ModuleNode {
	return &ModuleNode{
		Index:             nil,
		EmbeddedTemplates: &EmptyNode{},
		Body:              &BodyNode{Children: body},
		Blocks:            &EmptyNode{},
		Macros:            &EmptyNode{},
		Traits:            &EmptyNode{},
		ConstructorEnd:    &NodesNode{},
		ClassEnd:          &NodesNode{},
	}
}

func NewEmbeddedModule(body []Node, parent Node, index any) *ModuleNode {
	module := NewModule(body)
	module.Index = index
	module.Parent = parent
	return module
}

func (n *ModuleNode) String() string {
	return dumpNode(n)
}

func (n *ModuleNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\ModuleNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "index: "+formatValue(n.Index))
	emitNamedNode(d, indent+2, "embedded_templates", n.EmbeddedTemplates)
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
	emitNamedNode(d, indent+2, "blocks", n.Blocks)
	emitNamedNode(d, indent+2, "macros", n.Macros)
	emitNamedNode(d, indent+2, "traits", n.Traits)
	emitNamedNode(d, indent+2, "display_start", &NodesNode{})
	emitNamedNode(d, indent+2, "display_end", &NodesNode{})
	emitNamedNode(d, indent+2, "constructor_start", &NodesNode{})
	emitNamedNode(d, indent+2, "constructor_end", n.ConstructorEnd)
	emitNamedNode(d, indent+2, "class_end", n.ClassEnd)
	if n.Parent != nil {
		emitNamedNode(d, indent+2, "parent", n.Parent)
	}
}

type BodyNode struct {
	Children []Node
}

func (n *BodyNode) String() string {
	return dumpNode(n)
}

func (n *BodyNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\BodyNode")
	d.line(indent+1, "nodes:")
	switch len(n.Children) {
	case 0:
		emitNamedNode(d, indent+2, "0", &NodesNode{})
		return
	case 1:
		emitNamedNode(d, indent+2, "0", n.Children[0])
	default:
		emitNamedNode(d, indent+2, "0", SequenceNode(n.Children))
	}
}

type EmptyNode struct{}

func (n *EmptyNode) String() string {
	return dumpNode(n)
}

func (n *EmptyNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\EmptyNode")
}

type TaggedEmptyNode struct {
	Tag string
}

func NewTaggedEmpty(tag string) *TaggedEmptyNode {
	return &TaggedEmptyNode{Tag: tag}
}

func (n *TaggedEmptyNode) String() string {
	return dumpNode(n)
}

func (n *TaggedEmptyNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\EmptyNode")
	d.line(indent+1, "tag: "+n.Tag)
}

type NodesNode struct {
	Entries []NamedNode
}

func NewNodes(entries ...NamedNode) *NodesNode {
	return &NodesNode{Entries: entries}
}

func SequenceNode(nodes []Node) *NodesNode {
	entries := make([]NamedNode, 0, len(nodes))
	for i, node := range nodes {
		entries = append(entries, NamedNode{
			Name: strconv.Itoa(i),
			Node: node,
		})
	}
	return &NodesNode{Entries: entries}
}

func (n *NodesNode) String() string {
	return dumpNode(n)
}

func (n *NodesNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Nodes")
	if len(n.Entries) == 0 {
		return
	}

	d.line(indent+1, "nodes:")
	for _, entry := range n.Entries {
		emitNamedNode(d, indent+2, entry.Name, entry.Node)
	}
}

type TextNode struct {
	Data string
}

func NewText(data string) *TextNode {
	return &TextNode{Data: data}
}

func (n *TextNode) String() string {
	return dumpNode(n)
}

func (n *TextNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\TextNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "data: "+formatDumpValue(n.Data))
}

type PrintNode struct {
	Expr Node
}

func NewPrint(expr Node) *PrintNode {
	return &PrintNode{Expr: expr}
}

func (n *PrintNode) String() string {
	return dumpNode(n)
}

func (n *PrintNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\PrintNode")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
}

type FilterExpression struct {
	Node            Node
	NameValue       any
	CallableName    string
	FilterValue     any
	Arguments       Node
	WithParentheses bool
}

type filterConstantNode struct {
	Value any
}

func (n *filterConstantNode) String() string {
	return dumpNode(n)
}

func (n *filterConstantNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ConstantExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "value: "+formatFilterNameValue(n.Value))
}

func NewFilter(node Node, filterName string) *FilterExpression {
	return &FilterExpression{
		Node:         node,
		NameValue:    filterName,
		CallableName: filterName,
		FilterValue:  filterName,
		Arguments:    DefaultFilterArguments(),
	}
}

func NewNamedFilter(node Node, nameValue any, callableName string, filterValue any, arguments Node) *FilterExpression {
	return &FilterExpression{
		Node:         node,
		NameValue:    nameValue,
		CallableName: callableName,
		FilterValue:  filterValue,
		Arguments:    arguments,
	}
}

func (n *FilterExpression) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *FilterExpression) String() string {
	return dumpNode(n)
}

func (n *FilterExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\FilterExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatFilterNameValue(n.NameValue))
	d.line(indent+2, "type: 'filter'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigFilter("+n.CallableName+")")))
	if n.WithParentheses {
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
	emitNamedNode(d, indent+2, "filter", &filterConstantNode{Value: n.FilterValue})
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

func DefaultFilterArguments() *NodesNode {
	return NewNodes(
		NamedNode{Name: "0", Node: NewConstant("html")},
		NamedNode{Name: "1", Node: NewConstant(nil)},
		NamedNode{Name: "2", Node: NewConstant(true)},
	)
}

func FilterArguments(strategy string) *NodesNode {
	return NewNodes(
		NamedNode{Name: "0", Node: NewConstant(strategy)},
		NamedNode{Name: "1", Node: NewConstant(nil)},
		NamedNode{Name: "2", Node: NewConstant(true)},
	)
}

func NewFilterWithStrategy(node Node, filterName string, strategy string) *FilterExpression {
	return &FilterExpression{
		Node:         node,
		NameValue:    filterName,
		CallableName: filterName,
		FilterValue:  filterName,
		Arguments:    FilterArguments(strategy),
	}
}

// RawFilter represents the raw filter (Filter\RawFilter in PHP)
type RawFilter struct {
	Node      Node
	FilterVal Node
	Arguments Node
}

func NewRawFilter(node Node, arguments Node) *RawFilter {
	return &RawFilter{
		Node:      node,
		FilterVal: NewConstant("raw"),
		Arguments: arguments,
	}
}

func (n *RawFilter) String() string {
	return dumpNode(n)
}

func (n *RawFilter) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Filter\\RawFilter")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: 'raw'")
	d.line(indent+2, "type: 'filter'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigFilter(raw)")))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
	emitNamedNode(d, indent+2, "filter", n.FilterVal)
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

// DefaultFilterNode represents the default filter (Filter\DefaultFilter in PHP)
type DefaultFilterNode struct {
	Node      Node // ConditionalTernary wrapping
	FilterVal Node
	Arguments Node
}

func (n *DefaultFilterNode) String() string {
	return dumpNode(n)
}

func (n *DefaultFilterNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Filter\\DefaultFilter")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: 'default'")
	d.line(indent+2, "type: 'filter'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigFilter(default)")))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
	emitNamedNode(d, indent+2, "filter", n.FilterVal)
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

var callableFilterNames = map[string]bool{
	"abs":           true,
	"count":         true,
	"date":          true,
	"date_modify":   true,
	"json_encode":   true,
	"join":          true,
	"key":           true,
	"nl2br":         true,
	"number_format": true,
	"round":         true,
	"sort":          true,
	"trim":          true,
	"current":       true,
}

var callableFunctionNames = map[string]bool{
	"constant": true,
	"date":     true,
	"dump":     true,
	"include":  true,
	"max":      true,
	"min":      true,
	"range":    true,
}

// callableTestNames are test names that are stored as callable objects in PHP
var callableTestNames = map[string]bool{
	"constant": true,
}

func formatCallableName(name string, callables map[string]bool) string {
	if callables[name] {
		return `\Closure`
	}
	return quoteSingle(name)
}

func formatDumpValue(value any) string {
	if s, ok := value.(string); ok {
		key := strings.ToLower(s)
		if builtInFunctions[key] || callableTestNames[key] {
			return `\Closure`
		}
		return quoteSingle(s)
	}
	return formatValue(value)
}

func formatFilterNameValue(value any) string {
	if s, ok := value.(string); ok {
		return formatCallableName(s, callableFilterNames)
	}
	return formatValue(value)
}

func formatTestNameValue(value any) string {
	if s, ok := value.(string); ok {
		return formatCallableName(s, callableTestNames)
	}
	return formatValue(value)
}

type ConstantExpression struct {
	Value any
}

func NewConstant(value any) *ConstantExpression {
	return &ConstantExpression{Value: value}
}

func (n *ConstantExpression) String() string {
	return dumpNode(n)
}

func (n *ConstantExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ConstantExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "value: "+formatDumpValue(n.Value))
}

type ContextVariable struct {
	Name               string
	AlwaysDefined      bool
	IgnoreStrictChecks bool
}

func NewContextVariable(name string, alwaysDefined bool) *ContextVariable {
	return &ContextVariable{
		Name:               name,
		AlwaysDefined:      alwaysDefined,
		IgnoreStrictChecks: false,
	}
}

func (n *ContextVariable) String() string {
	return dumpNode(n)
}

func (n *ContextVariable) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Variable\\ContextVariable")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatDumpValue(n.Name))
	d.line(indent+2, "ignore_strict_check: false")
	d.line(indent+2, "always_defined: "+formatValue(n.AlwaysDefined))
}

type AssignContextVariable struct {
	Name          string
	AlwaysDefined bool
}

func NewAssignContextVariable(name string) *AssignContextVariable {
	return &AssignContextVariable{Name: name, AlwaysDefined: true}
}

func NewAssignContextVariableWithState(name string, alwaysDefined bool) *AssignContextVariable {
	return &AssignContextVariable{Name: name, AlwaysDefined: alwaysDefined}
}

func (n *AssignContextVariable) String() string {
	return dumpNode(n)
}

func (n *AssignContextVariable) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Variable\\AssignContextVariable")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatDumpValue(n.Name))
	d.line(indent+2, "ignore_strict_check: false")
	d.line(indent+2, "always_defined: "+formatValue(n.AlwaysDefined))
}

type GetAttrExpression struct {
	Node              Node
	Attribute         Node
	Type              string
	Arguments         Node
	WithParentheses   bool
	IgnoreStrictCheck bool
	Optimizable       bool
	AlwaysDefined     bool
}

func NewGetAttr(node Node, attribute string) *GetAttrExpression {
	return &GetAttrExpression{
		Node:              node,
		Attribute:         NewConstant(attribute),
		Type:              "any",
		Arguments:         &ArrayExpression{},
		Optimizable:       true,
		IgnoreStrictCheck: false,
	}
}

func NewArrayGetAttr(node Node, attribute Node) *GetAttrExpression {
	return &GetAttrExpression{
		Node:              node,
		Attribute:         attribute,
		Type:              "array",
		Arguments:         &ArrayExpression{},
		Optimizable:       true,
		IgnoreStrictCheck: false,
	}
}

func (n *GetAttrExpression) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *GetAttrExpression) String() string {
	return dumpNode(n)
}

func (n *GetAttrExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\GetAttrExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "type: "+quoteSingle(n.Type))
	d.line(indent+2, "ignore_strict_check: "+formatValue(n.IgnoreStrictCheck))
	d.line(indent+2, "optimizable: "+formatValue(n.Optimizable))
	d.line(indent+2, "null_safe: false")
	d.line(indent+2, "is_short_circuited: false")
	d.line(indent+2, "var_name: NULL")
	if n.AlwaysDefined {
		d.line(indent+2, "always_defined: true")
	}
	if n.WithParentheses {
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
	emitNamedNode(d, indent+2, "attribute", n.Attribute)
	if n.Arguments != nil {
		emitNamedNode(d, indent+2, "arguments", n.Arguments)
	}
}

type arrayEntry struct {
	Name string
	Node Node
}

type ArrayExpression struct {
	Entries []arrayEntry
}

func NewArray(entries ...arrayEntry) *ArrayExpression {
	return &ArrayExpression{Entries: entries}
}

func NewArrayFromNamedNodes(entries ...NamedNode) *ArrayExpression {
	out := &ArrayExpression{}
	for _, entry := range entries {
		out.Entries = append(out.Entries, arrayEntry{
			Name: entry.Name,
			Node: entry.Node,
		})
	}
	return out
}

func (n *ArrayExpression) String() string {
	return dumpNode(n)
}

func (n *ArrayExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ArrayExpression")
	if len(n.Entries) == 0 {
		return
	}

	// PHP 使用扁平化的 key-value 对格式:
	// {'foo': 'bar'} -> entries: [key: 'foo', value: 'bar']
	// 即按顺序: key, value, key, value, ...
	// 检查是否是扁平化格式（所有 entry 都不是嵌套的 ArrayExpression）
	isFlatFormat := true
	for _, entry := range n.Entries {
		if _, isArray := entry.Node.(*ArrayExpression); isArray {
			isFlatFormat = false
			break
		}
	}

	d.line(indent+1, "nodes:")
	if isFlatFormat {
		// 扁平化格式：直接输出每个 entry 的 Node
		for _, entry := range n.Entries {
			emitNamedNode(d, indent+2, entry.Name, entry.Node)
		}
	} else {
		// 嵌套格式：每个 entry 是一个 key-value 对
		for _, entry := range n.Entries {
			emitNamedNode(d, indent+2, entry.Name, entry.Node)
		}
	}
}

type BinaryExpression struct {
	ClassName       string
	Left            Node
	Right           Node
	WithParentheses bool
}

func NewBinary(className string, left Node, right Node) *BinaryExpression {
	return &BinaryExpression{
		ClassName: className,
		Left:      left,
		Right:     right,
	}
}

func (n *BinaryExpression) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *BinaryExpression) String() string {
	return dumpNode(n)
}

func (n *BinaryExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Binary\\"+n.ClassName)
	if n.WithParentheses {
		d.line(indent+1, "attributes:")
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "left", n.Left)
	emitNamedNode(d, indent+2, "right", n.Right)
}

// NullCoalesceBinary represents a ?? b with test node
type NullCoalesceBinary struct {
	Left            Node
	Right           Node
	Test            Node
	WithParentheses bool
}

func NewNullCoalesceBinary(left, right, test Node) *NullCoalesceBinary {
	return &NullCoalesceBinary{Left: left, Right: right, Test: test}
}

func (n *NullCoalesceBinary) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *NullCoalesceBinary) String() string {
	return dumpNode(n)
}

func (n *NullCoalesceBinary) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Binary\\NullCoalesceBinary")
	if n.WithParentheses {
		d.line(indent+1, "attributes:")
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "left", n.Left)
	emitNamedNode(d, indent+2, "right", n.Right)
	emitNamedNode(d, indent+2, "test", n.Test)
}

// ElvisBinary represents a ?: b with test node
type ElvisBinary struct {
	Left            Node
	Right           Node
	Test            Node
	WithParentheses bool
}

func NewElvisBinary(left, right, test Node) *ElvisBinary {
	return &ElvisBinary{Left: left, Right: right, Test: test}
}

func (n *ElvisBinary) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *ElvisBinary) String() string {
	return dumpNode(n)
}

func (n *ElvisBinary) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Binary\\ElvisBinary")
	if n.WithParentheses {
		d.line(indent+1, "attributes:")
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "left", n.Left)
	emitNamedNode(d, indent+2, "right", n.Right)
	emitNamedNode(d, indent+2, "test", n.Test)
}

type UnaryNot struct {
	Node            Node
	WithParentheses bool
}

func NewUnaryNot(node Node) *UnaryNot {
	return &UnaryNot{Node: node}
}

func (n *UnaryNot) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *UnaryNot) String() string {
	return dumpNode(n)
}

func (n *UnaryNot) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Unary\\NotUnary")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "with_parentheses: "+formatValue(n.WithParentheses))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
}

type UnaryExpression struct {
	ClassName       string
	Node            Node
	WithParentheses bool
}

func NewUnary(className string, node Node) *UnaryExpression {
	return &UnaryExpression{
		ClassName: className,
		Node:      node,
	}
}

func (n *UnaryExpression) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *UnaryExpression) String() string {
	return dumpNode(n)
}

func (n *UnaryExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Unary\\"+n.ClassName)
	d.line(indent+1, "attributes:")
	d.line(indent+2, "with_parentheses: "+formatValue(n.WithParentheses))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
}

type TrueTest struct {
	Node Node
}

func NewTrueTest(node Node) *TrueTest {
	return &TrueTest{Node: node}
}

func (n *TrueTest) String() string {
	return dumpNode(n)
}

func (n *TrueTest) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Test\\TrueTest")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: 'true'")
	d.line(indent+2, "type: 'test'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigTest(true)")))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
}

type TestExpression struct {
	ClassName    string
	Node         Node
	NameValue    any
	CallableName string
	Arguments    Node
}

func NewTest(className string, node Node, nameValue any, callableName string, arguments Node) *TestExpression {
	return &TestExpression{
		ClassName:    className,
		Node:         node,
		NameValue:    nameValue,
		CallableName: callableName,
		Arguments:    arguments,
	}
}

func (n *TestExpression) String() string {
	return dumpNode(n)
}

func (n *TestExpression) dump(d *dumper, indent int) {
	if n.ClassName == "TestExpression" {
		d.line(indent, "Twig\\Node\\Expression\\TestExpression")
	} else {
		d.line(indent, "Twig\\Node\\Expression\\Test\\"+n.ClassName)
	}
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatTestNameValue(n.NameValue))
	d.line(indent+2, "type: 'test'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigTest("+n.CallableName+")")))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "node", n.Node)
	if n.Arguments != nil {
		emitNamedNode(d, indent+2, "arguments", n.Arguments)
	}
}

type ConditionalTernary struct {
	Test            Node
	Left            Node
	Right           Node
	WithParentheses bool
}

func NewConditionalTernary(test Node, left Node, right Node) *ConditionalTernary {
	return &ConditionalTernary{
		Test:  test,
		Left:  left,
		Right: right,
	}
}

func (n *ConditionalTernary) SetWithParentheses(with bool) {
	n.WithParentheses = with
}

func (n *ConditionalTernary) String() string {
	return dumpNode(n)
}

func (n *ConditionalTernary) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Ternary\\ConditionalTernary")
	if n.WithParentheses {
		d.line(indent+1, "attributes:")
		d.line(indent+2, "with_parentheses: true")
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "test", n.Test)
	emitNamedNode(d, indent+2, "left", n.Left)
	emitNamedNode(d, indent+2, "right", n.Right)
}

type IfTest struct {
	Condition Node
	Body      Node
}

type IfNode struct {
	Tests []IfTest
	Else  Node
}

func NewIf(tests []IfTest, elseNode Node) *IfNode {
	return &IfNode{
		Tests: tests,
		Else:  elseNode,
	}
}

func (n *IfNode) String() string {
	return dumpNode(n)
}

func (n *IfNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\IfNode")
	d.line(indent+1, "tag: if")
	d.line(indent+1, "nodes:")
	testEntries := make([]NamedNode, 0, len(n.Tests)*2)
	index := 0
	for _, test := range n.Tests {
		testEntries = append(testEntries, NamedNode{Name: strconv.Itoa(index), Node: test.Condition})
		index++
		testEntries = append(testEntries, NamedNode{Name: strconv.Itoa(index), Node: test.Body})
		index++
	}
	emitNamedNode(d, indent+2, "tests", NewNodes(testEntries...))
	if n.Else != nil {
		emitNamedNode(d, indent+2, "else", n.Else)
	}
}

type ForLoopNode struct {
	WithLoop bool
}

func NewForLoop() *ForLoopNode {
	return &ForLoopNode{}
}

func (n *ForLoopNode) String() string {
	return dumpNode(n)
}

func (n *ForLoopNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\ForLoopNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "with_loop: "+formatValue(n.WithLoop))
	d.line(indent+2, "ifexpr: false")
	d.line(indent+2, "else: false")
}

type ApplyNode struct {
	Nodes *NodesNode
}

func NewApply(nodes *NodesNode) *ApplyNode {
	return &ApplyNode{
		Nodes: nodes,
	}
}

func (n *ApplyNode) String() string {
	return dumpNode(n)
}

func (n *ApplyNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Nodes")
	d.line(indent+1, "tag: apply")
	d.line(indent+1, "nodes:")
	if n.Nodes != nil {
		for _, entry := range n.Nodes.Entries {
			emitNamedNode(d, indent+2, entry.Name, entry.Node)
		}
	}
}

type ForNode struct {
	KeyTarget   Node
	ValueTarget Node
	Sequence    Node
	Body        *NodesNode
	Else        Node
	WithLoop    bool
}

func NewFor(keyTarget Node, valueTarget Node, sequence Node, body *NodesNode, elseNode Node) *ForNode {
	return &ForNode{
		KeyTarget:   keyTarget,
		ValueTarget: valueTarget,
		Sequence:    sequence,
		Body:        body,
		Else:        elseNode,
	}
}

func (n *ForNode) String() string {
	return dumpNode(n)
}

func (n *ForNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\ForNode")
	d.line(indent+1, "tag: for")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "with_loop: "+formatValue(n.WithLoop))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "key_target", n.KeyTarget)
	emitNamedNode(d, indent+2, "value_target", n.ValueTarget)
	emitNamedNode(d, indent+2, "seq", n.Sequence)
	emitNamedNode(d, indent+2, "body", n.Body)
	if n.Else != nil {
		emitNamedNode(d, indent+2, "else", n.Else)
	}
}

type ForElseNode struct {
	Body Node
}

func NewForElse(body Node) *ForElseNode {
	return &ForElseNode{Body: body}
}

func (n *ForElseNode) String() string {
	return dumpNode(n)
}

func (n *ForElseNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\ForElseNode")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
}

type SetNode struct {
	Name    string
	Value   Node
	Capture bool
	Safe    bool
	IsApply bool // true for apply tag, false for regular set tag
}

type CaptureNode struct {
	Body Node
	Raw  bool
}

func NewCapture(body Node, raw bool) *CaptureNode {
	return &CaptureNode{Body: body, Raw: raw}
}

func (n *CaptureNode) String() string {
	return dumpNode(n)
}

func (n *CaptureNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\CaptureNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "raw: "+formatValue(n.Raw))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
}

func NewSet(name string, value Node) *SetNode {
	return &SetNode{Name: name, Value: value, Capture: false, Safe: false}
}

func NewSetWithCapture(name string, value Node, capture bool, safe bool) *SetNode {
	return &SetNode{Name: name, Value: value, Capture: capture, Safe: safe}
}

func (n *SetNode) String() string {
	return dumpNode(n)
}

func (n *SetNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\SetNode")
	if !n.IsApply {
		d.line(indent+1, "tag: set")
	}
	d.line(indent+1, "attributes:")
	if n.Capture {
		d.line(indent+2, "capture: true")
	} else {
		d.line(indent+2, "capture: false")
	}
	if n.Safe {
		d.line(indent+2, "safe: true")
	} else {
		d.line(indent+2, "safe: false")
	}
	d.line(indent+1, "nodes:")

	if n.IsApply {
		// apply 标签中的 SetNode 格式
		// names 是 LocalVariable (name: NULL)
		emitNamedNode(d, indent+2, "names", NewLocalVariable(n.Name))
		// values 直接是 n.Value，带有 "values:" 标签
		if n.Value != nil {
			emitNamedNode(d, indent+2, "values", n.Value)
		} else {
			d.line(indent+2, "values: Twig\\Node\\EmptyNode")
		}
	} else {
		// 普通 set 标签中的 SetNode 格式
		// names 是 Nodes 包含 AssignContextVariable
		assignVar := NewAssignContextVariableWithState(n.Name, false)
		namesNode := NewNodes(NamedNode{Name: "0", Node: assignVar})
		emitNamedNode(d, indent+2, "names", namesNode)
		// values: safe 模式直接输出 Value，普通模式用 Nodes 包裹
		if n.Value != nil {
			if n.Safe {
				emitNamedNode(d, indent+2, "values", n.Value)
			} else {
				valuesNode := NewNodes(NamedNode{Name: "0", Node: n.Value})
				emitNamedNode(d, indent+2, "values", valuesNode)
			}
		} else {
			d.line(indent+2, "values: Twig\\Node\\EmptyNode")
		}
	}
}

type IncludeNode struct {
	Expr          Node
	Variables     Node
	Only          bool
	IgnoreMissing bool
}

func NewInclude(expr Node, variables Node, only bool, ignoreMissing bool) *IncludeNode {
	return &IncludeNode{Expr: expr, Variables: variables, Only: only, IgnoreMissing: ignoreMissing}
}

func (n *IncludeNode) String() string {
	return dumpNode(n)
}

func (n *IncludeNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\IncludeNode")
	d.line(indent+1, "tag: include")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "only: "+formatValue(n.Only))
	d.line(indent+2, "ignore_missing: "+formatValue(n.IgnoreMissing))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
	if n.Variables != nil {
		emitNamedNode(d, indent+2, "variables", n.Variables)
	}
}

type EmbedNode struct {
	Expr          Node
	Variables     Node
	Name          string
	Index         any
	Only          bool
	IgnoreMissing bool
}

func NewEmbed(expr Node, name string, index any, variables Node, only bool, ignoreMissing bool) *EmbedNode {
	return &EmbedNode{
		Expr:          expr,
		Variables:     variables,
		Name:          name,
		Index:         index,
		Only:          only,
		IgnoreMissing: ignoreMissing,
	}
}

func (n *EmbedNode) String() string {
	return dumpNode(n)
}

func (n *EmbedNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\EmbedNode")
	d.line(indent+1, "tag: embed")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "only: "+formatValue(n.Only))
	d.line(indent+2, "ignore_missing: "+formatValue(n.IgnoreMissing))
	d.line(indent+2, "name: "+quoteSingle(n.Name))
	d.line(indent+2, "index: "+formatValue(n.Index))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", NewConstant("not_used"))
	if n.Variables != nil {
		emitNamedNode(d, indent+2, "variables", n.Variables)
	}
}

type SandboxNode struct {
	Body Node
}

func NewSandbox(body Node) *SandboxNode {
	return &SandboxNode{Body: body}
}

func (n *SandboxNode) String() string {
	return dumpNode(n)
}

func (n *SandboxNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\SandboxNode")
	d.line(indent+1, "tag: sandbox")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
}

type DoNode struct {
	Expr Node
}

func NewDo(expr Node) *DoNode {
	return &DoNode{Expr: expr}
}

func (n *DoNode) String() string {
	return dumpNode(n)
}

func (n *DoNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\DoNode")
	d.line(indent+1, "tag: do")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
}

type WithNode struct {
	Body      Node
	Variables Node
	Only      bool
}

func NewWith(body Node, variables Node, only bool) *WithNode {
	return &WithNode{Body: body, Variables: variables, Only: only}
}

func (n *WithNode) String() string {
	return dumpNode(n)
}

func (n *WithNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\WithNode")
	d.line(indent+1, "tag: with")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "only: "+formatValue(n.Only))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
	if n.Variables != nil {
		emitNamedNode(d, indent+2, "variables", n.Variables)
	}
}

type AutoEscapeNode struct {
	Value string
	Body  Node
}

func NewAutoEscape(value string, body Node) *AutoEscapeNode {
	return &AutoEscapeNode{Value: value, Body: body}
}

func (n *AutoEscapeNode) String() string {
	return dumpNode(n)
}

func (n *AutoEscapeNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\AutoEscapeNode")
	d.line(indent+1, "tag: autoescape")
	d.line(indent+1, "attributes:")
	if n.Value == "false" {
		d.line(indent+2, "value: false")
	} else {
		d.line(indent+2, "value: "+quoteSingle(n.Value))
	}
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
}

type FlushNode struct{}

func NewFlush() *FlushNode {
	return &FlushNode{}
}

func (n *FlushNode) String() string {
	return dumpNode(n)
}

func (n *FlushNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\FlushNode")
	d.line(indent+1, "tag: flush")
}

type DeprecatedNode struct {
	Expr    Node
	Package Node
	Version Node
}

func NewDeprecated(expr Node) *DeprecatedNode {
	return &DeprecatedNode{Expr: expr}
}

func (n *DeprecatedNode) String() string {
	return dumpNode(n)
}

func (n *DeprecatedNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\DeprecatedNode")
	d.line(indent+1, "tag: deprecated")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
	if n.Package != nil {
		emitNamedNode(d, indent+2, "package", n.Package)
	}
	if n.Version != nil {
		emitNamedNode(d, indent+2, "version", n.Version)
	}
}

type CheckSecurityCallNode struct{}

func (n *CheckSecurityCallNode) String() string {
	return dumpNode(n)
}

func (n *CheckSecurityCallNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\CheckSecurityCallNode")
}

type CheckSecurityNode struct{}

func (n *CheckSecurityNode) String() string {
	return dumpNode(n)
}

func (n *CheckSecurityNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\CheckSecurityNode")
}

func NewSecurityConstructorEnd() *NodesNode {
	return NewNodes(
		NamedNode{Name: "0", Node: &CheckSecurityCallNode{}},
		NamedNode{Name: "1", Node: &NodesNode{}},
	)
}

func NewSecurityClassEnd() *NodesNode {
	return NewNodes(
		NamedNode{Name: "0", Node: &CheckSecurityNode{}},
		NamedNode{Name: "1", Node: &NodesNode{}},
	)
}

type LocalVariable struct {
	Name any // string, int, or nil
}

func NewLocalVariable(name string) *LocalVariable {
	if name == "" {
		return &LocalVariable{Name: nil}
	}
	return &LocalVariable{Name: name}
}

func NewLocalVariablePos(pos int) *LocalVariable {
	return &LocalVariable{Name: pos}
}

func (n *LocalVariable) String() string {
	return dumpNode(n)
}

func (n *LocalVariable) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Variable\\LocalVariable")
	d.line(indent+1, "attributes:")
	switch v := n.Name.(type) {
	case nil:
		d.line(indent+2, "name: NULL")
	case int:
		d.line(indent+2, "name: "+strconv.Itoa(v))
	case string:
		d.line(indent+2, "name: "+quoteSingle(v))
	default:
		d.line(indent+2, "name: "+fmt.Sprintf("%v", v))
	}
}

type ImplicitNullConstant struct{}

func (n *ImplicitNullConstant) String() string {
	return dumpNode(n)
}

func (n *ImplicitNullConstant) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ConstantExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "value: NULL")
	d.line(indent+2, "is_implicit: true")
}

type MacroNode struct {
	Name      string
	Body      Node
	Arguments Node
}

func NewMacro(name string, body Node, arguments Node) *MacroNode {
	return &MacroNode{Name: name, Body: body, Arguments: arguments}
}

func (n *MacroNode) String() string {
	return dumpNode(n)
}

func (n *MacroNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\MacroNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+quoteSingle(n.Name))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

type BlockReferenceNode struct {
	Name string
}

func NewBlockReference(name string) *BlockReferenceNode {
	return &BlockReferenceNode{Name: name}
}

func (n *BlockReferenceNode) String() string {
	return dumpNode(n)
}

func (n *BlockReferenceNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\BlockReferenceNode")
	d.line(indent+1, "tag: block")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatDumpValue(n.Name))
}

type BlockReferenceExpression struct {
	Output bool
	Name   Node
}

func NewBlockReferenceExpression(name Node, output bool) *BlockReferenceExpression {
	return &BlockReferenceExpression{Output: output, Name: name}
}

func (n *BlockReferenceExpression) String() string {
	return dumpNode(n)
}

func (n *BlockReferenceExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\BlockReferenceExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "output: "+formatValue(n.Output))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "name", n.Name)
}

type ParentExpression struct {
	Output    bool
	BlockName string
}

func NewParentExpression(blockName string, output bool) *ParentExpression {
	return &ParentExpression{Output: output, BlockName: blockName}
}

func (n *ParentExpression) String() string {
	return dumpNode(n)
}

func (n *ParentExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ParentExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "output: "+formatValue(n.Output))
	d.line(indent+2, "name: "+quoteSingle(n.BlockName))
}

type BlockNode struct {
	Name string
	Body Node
}

func NewBlock(name string, body Node) *BlockNode {
	return &BlockNode{Name: name, Body: body}
}

func (n *BlockNode) String() string {
	return dumpNode(n)
}

func (n *BlockNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\BlockNode")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatDumpValue(n.Name))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "body", n.Body)
}

type TemplateVariable struct {
	Name any
}

// reservedTemplateVarNames are names that get a \u035C prefix in TemplateVariable
var reservedTemplateVarNames = map[string]bool{
	"varargs": true, "context": true, "macros": true, "blocks": true, "this": true,
}

func NewTemplateVariable(name string) *TemplateVariable {
	if reservedTemplateVarNames[name] {
		name = "\u035C" + name
	}
	return &TemplateVariable{Name: name}
}

func (n *TemplateVariable) String() string {
	return dumpNode(n)
}

func (n *TemplateVariable) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Variable\\TemplateVariable")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+formatDumpValue(n.Name))
}

type AssignTemplateVariable struct {
	Var Node
}

func NewAssignTemplateVariable(name string) *AssignTemplateVariable {
	return &AssignTemplateVariable{Var: NewTemplateVariable(name)}
}

func (n *AssignTemplateVariable) String() string {
	return dumpNode(n)
}

func (n *AssignTemplateVariable) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\Variable\\AssignTemplateVariable")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "global: true")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "var", n.Var)
}

type ImportNode struct {
	Tag  string
	Expr Node
	Var  Node
}

func NewImport(expr Node, name string) *ImportNode {
	return &ImportNode{
		Tag:  "import",
		Expr: expr,
		Var:  NewAssignTemplateVariable(name),
	}
}

func NewFromImport(expr Node) *ImportNode {
	return &ImportNode{
		Tag:  "from",
		Expr: expr,
		Var: &AssignTemplateVariable{
			Var: &TemplateVariable{Name: nil},
		},
	}
}

func (n *ImportNode) String() string {
	return dumpNode(n)
}

func (n *ImportNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\ImportNode")
	d.line(indent+1, "tag: "+n.Tag)
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
	emitNamedNode(d, indent+2, "var", n.Var)
}

type TraitUseEntry struct {
	Template Node
	Targets  Node
}

type TraitUseNode struct {
	Entries []TraitUseEntry
}

func NewTraitUse(entries ...TraitUseEntry) *TraitUseNode {
	return &TraitUseNode{Entries: entries}
}

func (n *TraitUseNode) String() string {
	return dumpNode(n)
}

func (n *TraitUseNode) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Nodes")
	if len(n.Entries) == 0 {
		return
	}
	d.line(indent+1, "nodes:")
	for i, entry := range n.Entries {
		emitNamedNode(d, indent+2, strconv.Itoa(i), NewNodes(
			NamedNode{Name: "template", Node: entry.Template},
			NamedNode{Name: "targets", Node: entry.Targets},
		))
	}
}

type FunctionExpression struct {
	CallableName string
	Arguments    *NodesNode
}

func NewFunction(callableName string, arguments *NodesNode) *FunctionExpression {
	return &FunctionExpression{
		CallableName: callableName,
		Arguments:    arguments,
	}
}

func (n *FunctionExpression) String() string {
	return dumpNode(n)
}

func (n *FunctionExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\FunctionExpression")
	d.line(indent+1, "attributes:")
	// PHP 中部分函数使用 \Closure（匿名函数），其余使用函数名
	nameValue := functionNameValue(n.CallableName)
	d.line(indent+2, "name: "+nameValue)
	d.line(indent+2, "type: 'function'")
	d.line(indent+2, "twig_callable: "+formatValue(RawString("Twig\\TwigFunction("+n.CallableName+")")))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

// functionNameValue returns the dump representation for a function's name attribute.
// PHP closures use \Closure, named callables use quoted name.
func functionNameValue(name string) string {
	return formatCallableName(name, callableFunctionNames)
}

type MacroReferenceExpression struct {
	Name      string
	Template  Node
	Arguments Node
}

func NewMacroReference(name string, template Node) *MacroReferenceExpression {
	return &MacroReferenceExpression{
		Name:      name,
		Template:  template,
		Arguments: NewArray(),
	}
}

func (n *MacroReferenceExpression) String() string {
	return dumpNode(n)
}

func (n *MacroReferenceExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\MacroReferenceExpression")
	d.line(indent+1, "attributes:")
	d.line(indent+2, "name: "+quoteSingle(n.Name))
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "template", n.Template)
	emitNamedNode(d, indent+2, "arguments", n.Arguments)
}

type ListExpression struct {
	Nodes []*AssignContextVariable
}

func NewListExpression(names []string) *ListExpression {
	nodes := make([]*AssignContextVariable, len(names))
	for i, name := range names {
		nodes[i] = NewAssignContextVariableWithState(name, false)
	}
	return &ListExpression{Nodes: nodes}
}

func (n *ListExpression) String() string {
	return dumpNode(n)
}

func (n *ListExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ListExpression")
	if len(n.Nodes) == 0 {
		return
	}
	d.line(indent+1, "nodes:")
	for i, node := range n.Nodes {
		emitNamedNode(d, indent+2, strconv.Itoa(i), node)
	}
}

type ArrowFunctionExpression struct {
	Expr  Node
	Names *ListExpression
}

func NewArrowFunction(expr Node, names *ListExpression) *ArrowFunctionExpression {
	return &ArrowFunctionExpression{Expr: expr, Names: names}
}

func (n *ArrowFunctionExpression) String() string {
	return dumpNode(n)
}

func (n *ArrowFunctionExpression) dump(d *dumper, indent int) {
	d.line(indent, "Twig\\Node\\Expression\\ArrowFunctionExpression")
	d.line(indent+1, "nodes:")
	emitNamedNode(d, indent+2, "expr", n.Expr)
	emitNamedNode(d, indent+2, "names", n.Names)
}

func PrintWithAutoEscape(expr Node) *PrintNode {
	return NewPrint(NewFilter(expr, "escape"))
}

func SequenceOrSingle(nodes []Node) Node {
	switch len(nodes) {
	case 0:
		return &EmptyNode{}
	case 1:
		return nodes[0]
	default:
		return SequenceNode(nodes)
	}
}
