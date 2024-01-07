package db

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// SQLQuery is a single complete query
type SQLQuery interface {
	Construct() string
	IsDDL() bool
}

type SimpleQuery string

func (q SimpleQuery) Construct() string {
	return string(q)
}

func (q SimpleQuery) IsDDL() bool {
	return false
}

// Expression is a generic interface that represents part of SQL query
type Expression interface {
	String() string
}

// SimpleExpression is an expression without modifications like quotes.
// Used in expressions in SELECT projections and WHERE conditions.
type SimpleExpression string

func (ce SimpleExpression) String() string {
	return string(ce)
}

// NameExpression is column or table name that needs quote
type NameExpression string

func (cn NameExpression) String() string {
	if string(cn) == "" {
		return ""
	}
	return QuoteIdentifier(string(cn))
}

// Value returns the original string (without quote)
func (cn NameExpression) Value() string {
	return string(cn)
}

// PrefixNameExpression is a name expression with prefix: prefix."name"
// Use to identify which table the column belongs to.
type PrefixNameExpression struct {
	name   Expression
	prefix string
}

// NewPrefixNameExpression creates PrefixNameExpression
func NewPrefixNameExpression(name Expression, prefix string) *PrefixNameExpression {
	return &PrefixNameExpression{
		name:   name,
		prefix: prefix,
	}
}

func (ae *PrefixNameExpression) String() string {
	return fmt.Sprintf("%s.%s", ae.prefix, ae.name)
}

// AddAlias adds alias to an array of expressions
func AddAlias(columns []Expression, alias string) []Expression {
	aliasColumns := make([]Expression, len(columns))
	for i, c := range columns {
		aliasColumns[i] = NewPrefixNameExpression(c, alias)
	}
	return aliasColumns
}

// AliasExpression is an expression with "AS" alias.
// Use in select projections to set attribute name.
type AliasExpression struct {
	expr  Expression
	alias string
}

// NewAliasExpression creates AliasExpression
func NewAliasExpression(expr Expression, alias string) *AliasExpression {
	return &AliasExpression{
		expr:  expr,
		alias: alias,
	}
}

func (ae *AliasExpression) String() string {
	return fmt.Sprintf("%s AS %s", ae.expr, ae.alias)
}

// EqualExpression is used in SET cluase or WHERE condition
type EqualExpression struct {
	left, right Expression
}

// NewEqualExpression creates EqualExpression
func NewEqualExpression(left, right Expression) *EqualExpression {
	return &EqualExpression{
		left:  left,
		right: right,
	}
}

func (ee *EqualExpression) String() string {
	return fmt.Sprintf("%s = %s", ee.left, ee.right)
}

// ToNames converts array of string to array of NameExpression
func ToNames(c []string) []Expression {
	if c == nil {
		return nil
	}
	cns := make([]Expression, len(c))
	for i := range c {
		cns[i] = NameExpression(c[i])
	}
	return cns
}

// ToSimpleExprs converts array of string to array of SimpleExpression
func ToSimpleExprs(c []string) []Expression {
	if c == nil {
		return nil
	}
	cns := make([]Expression, len(c))
	for i := range c {
		cns[i] = SimpleExpression(c[i])
	}
	return cns
}

// JoinExpressions joins all expressions with separator, usually "," or "AND"
func JoinExpressions(a []Expression, sep string) string {
	switch len(a) {
	case 0:
		return ""
	case 1:
		return a[0].String()
	}
	n := len(sep) * (len(a) - 1)
	for i := 0; i < len(a); i++ {
		n += len(a[i].String())
	}

	var b strings.Builder
	b.Grow(n)
	b.WriteString(a[0].String())
	for _, s := range a[1:] {
		b.WriteString(sep)
		b.WriteString(s.String())
	}
	return b.String()
}

// TableExpression handles table name with schema and optionally an alias
// It constructs the following SQL parts: schema.table [AS alias]
type TableExpression struct {
	schema, name Expression
	alias        string
}

// NewTableExpression creates a TableExpression
func NewTableExpression(schema, name string) *TableExpression {
	return &TableExpression{
		schema: NameExpression(schema),
		name:   NameExpression(name),
	}
}

// NewTempTableExpression creates a TableExpression for temp table
func NewTempTableExpression() *TableExpression {
	r := make([]byte, 16)
	_, err := rand.Read(r)
	if err != nil {
		return nil
	}
	return &TableExpression{
		schema: SimpleExpression(""),
		name:   NameExpression("gpsstmp_" + hex.EncodeToString(r)),
	}
}

func (te *TableExpression) WithAlias(alias string) *TableExpression {
	return &TableExpression{
		schema: te.schema,
		name:   te.name,
		alias:  alias,
	}
}

func (te *TableExpression) String() string {
	var table string
	if te.schema.String() == "" {
		table = te.name.String()
	} else {
		table = fmt.Sprintf("%s.%s", te.schema, te.name)
	}

	if te.alias == "" {
		return table
	}
	return fmt.Sprintf("%s AS %s", table, te.alias)
}

func (te *TableExpression) GetSchemaAndName() (schema, name string) {
	return te.schema.String(), te.name.String()
}

func (te *TableExpression) GetName() Expression {
	return te.name
}

// GetRawSchema returns the raw schema (unquoted)
func (te *TableExpression) GetRawSchema() string {
	switch te.schema.(type) {
	case NameExpression:
		return string(te.schema.(NameExpression))
	case SimpleExpression:
		return string(te.schema.(SimpleExpression))
	}
	return ""
}

// GetRawName returns the raw name (unquoted)
func (te *TableExpression) GetRawName() string {
	switch te.name.(type) {
	case NameExpression:
		return string(te.name.(NameExpression))
	case SimpleExpression:
		return string(te.name.(SimpleExpression))
	}
	return ""
}

// ColumnExpression represents a name-type pair for table DDL queries
type ColumnExpression struct {
	name, typ SimpleExpression
}

// NewColumnExpression creates ColumnExpression
func NewColumnExpression(name, typ SimpleExpression) *ColumnExpression {
	return &ColumnExpression{
		name: name,
		typ:  typ,
	}
}

func (ce *ColumnExpression) String() string {
	return fmt.Sprintf("%s %s", ce.name, ce.typ)
}

// InvokeUserDefinedFunctionExpression is an expression to invoke user-defined function for source table
type InvokeUserDefinedFunctionExpression struct {
	sourceTableAlias string
	schema           string
	function         string
	properties       map[string]string
}

func (e *InvokeUserDefinedFunctionExpression) String() string {
	properties := "{}"
	if e.properties != nil {
		b, _ := json.Marshal(e.properties)
		properties = string(b)
	}
	if e.schema == "" {
		return fmt.Sprintf("%s(%s,'%s'::json)", e.function, e.sourceTableAlias, properties)
	} else {
		return fmt.Sprintf("%s.%s(%s,'%s'::json)", e.schema, e.function, e.sourceTableAlias, properties)
	}
}

// NewInvokeUserDefinedFunctionExpression creates ColumnExpression
func NewInvokeUserDefinedFunctionExpression(sourceTableAlias, schema, function string, properties map[string]string) *InvokeUserDefinedFunctionExpression {
	return &InvokeUserDefinedFunctionExpression{
		sourceTableAlias: sourceTableAlias,
		schema:           schema,
		function:         function,
		properties:       properties,
	}
}
