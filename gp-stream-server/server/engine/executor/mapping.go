package executor

import (
	"fmt"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"

	"github.com/blang/semver"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ Mapping = (*SimpleExpressionMapping)(nil)
var _ Mapping = (*UserDefinedFunctionMapping)(nil)
var _ Mapping = (*ComplexMapping)(nil)

const (
	sourceTableAlias                 = "s"
	userDefinedFunctionInvokeAlias   = "f"
	comma                            = ","
	ErrMappingAndTransformerConflict = "config mapping and transformer conflict, you should just config one of them"
)

// Mapping represents mapping relationships from source columns to target columns
// There are 3 implementations: SimpleExpressionMapping, UserDefinedFunctionMapping and ComplexMapping
// 1.SimpleExpressionMapping is a mapping contains only simple expressions,for example:
//
//	 insert into target(a,b,c) from select (key->>'a',value->>'b',meta->>'c') from source
//	 this is a simple expression mapping contains:
//			a -> key->>'a'
//			b -> value->>'b'
//			c -> meta->>'c'
//
// 2.UserDefinedFunctionMapping is mapping contains user-defined function,for example:
//
//	 insert into target(a,b,c) from select (udf(source.*,properties::json)).* from source
//		this is an udf expression mapping contains:
//			a,b,c -> udf(source.*,properties)
//
// 3.ComplexMapping is a complex mapping contains SimpleExpressionMapping and UserDefinedFunctionMapping,for example:
//
//	 insert into target(a,b,c) from select (udf(source.*,properties::json)).*,c from source
//		this is a complex expression mapping contains:
//			udf expression mapping:
//				a,b -> udf(source.*,properties)
//			simple expression mapping:
//				c -> c
type Mapping interface {
	// AddMapping adds a target -> source mapping relationship
	AddMapping(target string, source string)

	// TargetColumnAlreadyMapped returns true if mapping contains target column
	TargetColumnAlreadyMapped(column string) bool

	// ToSourceColumnExpressions returns source column expressions
	ToSourceColumnExpressions(alias bool) []db.Expression

	// ToTargetColumnExpressions returns target columns expressions
	// if prefix!="", it'll return column expressions with prefix
	// e.g. a, b, c if prefix=="e", then e.a, e.b, e.c
	ToTargetColumnExpressions(prefix string) []db.Expression

	// ToSelectQuery returns a select query for this mapping
	ToSelectQuery(sourceTable *db.TableExpression, alias bool, filter string, outputFilter string) *db.SelectQuery

	// ToTargetStrings returns target columns string[]
	ToTargetStrings() []string
}

type BaseMapping struct {
	// targetColumns is used to ensure stable iteration orders
	targetColumns []string
}

func (m *BaseMapping) ToTargetStrings() []string {
	return m.targetColumns
}

func (m *BaseMapping) ToTargetColumnExpressions(prefix string) []db.Expression {
	targetColumns := m.targetColumns
	result := make([]db.Expression, 0, len(targetColumns))
	for _, target := range targetColumns {
		var e db.Expression = db.SimpleExpression(target)
		if prefix != "" {
			e = db.NewPrefixNameExpression(e, prefix)
		}
		result = append(result, e)
	}
	return result
}

type SimpleExpressionMapping struct {
	BaseMapping
	mapping map[string]string
}

func (m *SimpleExpressionMapping) TargetColumnAlreadyMapped(column string) bool {
	_, ok := m.mapping[column]
	return ok
}

// ToSelectQuery returns select from query for simple expression mapping
// e.g. select (key->>'a')::int as a, (value->>'b')::text as b from schema.source
func (m *SimpleExpressionMapping) ToSelectQuery(sourceTable *db.TableExpression, alias bool, filter string, outputFilter string) *db.SelectQuery {
	var conditions []db.Expression
	if filter != "" {
		conditions = append(conditions, db.SimpleExpression(filter))
	}
	if outputFilter != "" {
		conditions = append(conditions, db.SimpleExpression(outputFilter))
	}
	return &db.SelectQuery{
		Columns:    m.ToSourceColumnExpressions(alias),
		FromExpr:   sourceTable,
		Conditions: conditions,
	}
}

func (m *SimpleExpressionMapping) ToSourceColumnExpressions(alias bool) []db.Expression {
	targetColumns := m.targetColumns
	result := make([]db.Expression, 0, len(targetColumns))
	for _, target := range targetColumns {
		var e db.Expression = db.SimpleExpression(m.mapping[target])
		if alias {
			e = db.NewAliasExpression(e, target)
		}
		result = append(result, e)
	}
	return result
}

func (m *SimpleExpressionMapping) AddMapping(target string, source string) {
	if !m.TargetColumnAlreadyMapped(target) {
		m.mapping[target] = source
		m.targetColumns = append(m.targetColumns, target)
	}
}

func (m *SimpleExpressionMapping) GetMapping() map[string]string {
	return m.mapping
}

func (m *SimpleExpressionMapping) Append(columns []string) {
	for _, column := range columns {
		m.AddMapping(column, column)
	}
}

type UserDefinedFunctionMapping struct {
	BaseMapping
	schema          string
	function        string
	targetColumnSet map[string]struct{}
	properties      map[string]string
	gpdbVersion     semver.Version
}

func (m *UserDefinedFunctionMapping) AddMapping(target string, source string) {
	// this method is unsupported and should never be invoked
	panic("AddMapping is unsupported for UserDefinedFunctionMapping")
}

func (m *UserDefinedFunctionMapping) TargetColumnAlreadyMapped(column string) bool {
	_, ok := m.targetColumnSet[column]
	return ok
}

func (m *UserDefinedFunctionMapping) ToSourceColumnExpressions(_ bool) []db.Expression {
	// a simple explanation for why sourceTableAlias is $1 here
	// ToSourceColumnExpressions() is used only by CreateExpressionTestUDF() to create an expression test function,
	// the expression test function use $1 to represent source table record
	e := db.NewInvokeUserDefinedFunctionExpression("$1", m.schema, m.function, m.properties)
	return []db.Expression{e}
}

// ToSelectQuery returns select from query for user-defined function mapping
// A key point is how to invoke user-defined function once per row and then expand the return record to columns
// refer: https://stackoverflow.com/questions/24444008/how-can-you-expand-a-condensed-postgresql-row-into-separate-columns
// pay attention to the difference of the following 3 ways:
//
//	1.select (schema.udf(s.*,properties::json)).* from source s;
//	2.select (f).* from (select schema.udf(s,properties::json) from s) as sub(f);
//	3.select f.* from source s, schema.udf(s,properties::json) f;
//
// We don't use 1 because it will invoke udf() rows*cols times while 2 and 3 will invoke udf() only rows times.
// If gpdb version<=5, we choose to use 2;
//
//	e.g. select (f).a,(f).b from (select schema.udf(s,'{"k1":"v1"}'::json) from s) as sub(f)
//
// If gpdb version>=6, we choose to use 3;
//
//	e.g. select f.a,f.b from schema.source s,schema.udf(s,'{"k1":"v1"}'::json) f;
func (m *UserDefinedFunctionMapping) ToSelectQuery(sourceTable *db.TableExpression, _ bool, filter string, outputFilter string) *db.SelectQuery {
	var conditions []db.Expression
	if filter != "" {
		conditions = append(conditions, db.SimpleExpression(filter))
	}
	if outputFilter != "" {
		conditions = append(conditions, db.SimpleExpression(outputFilter))
	}

	major := int(m.gpdbVersion.Major)
	invoke := db.NewInvokeUserDefinedFunctionExpression(sourceTableAlias, m.schema, m.function, m.properties)
	source := db.NewAliasExpression(sourceTable, sourceTableAlias)
	if major >= 6 {
		from := []db.Expression{source}
		from = append(from, db.NewAliasExpression(invoke, userDefinedFunctionInvokeAlias))
		return &db.SelectQuery{
			// if no columns specified, we use select f.* from ... to query all columns
			EmptyProjection: "f.*",
			Columns:         m.ToTargetColumnExpressions(userDefinedFunctionInvokeAlias),
			FromExpr:        db.SimpleExpression(db.JoinExpressions(from, comma)),
			Conditions:      conditions,
		}
	} else {
		sub := &db.SelectQueryWithAlias{
			Query: &db.SelectQuery{Columns: []db.Expression{invoke}, FromExpr: source, Conditions: conditions},
			Alias: fmt.Sprintf("sub(%s)", userDefinedFunctionInvokeAlias),
		}
		return &db.SelectQuery{
			// if no columns specified, we use select (f).* from ... to query all columns
			EmptyProjection: "(f).*",
			Columns:         m.ToTargetColumnExpressions(fmt.Sprintf("(%s)", userDefinedFunctionInvokeAlias)),
			FromExpr:        sub,
		}
	}
}

type ComplexMapping struct {
	userDefinedFunctionMapping *UserDefinedFunctionMapping
	simpleExpressionMapping    *SimpleExpressionMapping
}

func (m *ComplexMapping) AddMapping(target string, source string) {
	m.simpleExpressionMapping.AddMapping(target, source)
}

func (m *ComplexMapping) TargetColumnAlreadyMapped(column string) bool {
	return m.userDefinedFunctionMapping.TargetColumnAlreadyMapped(column) || m.simpleExpressionMapping.TargetColumnAlreadyMapped(column)
}

func (m *ComplexMapping) ToSourceColumnExpressions(alias bool) []db.Expression {
	expressions := m.simpleExpressionMapping.ToSourceColumnExpressions(alias)
	return append(expressions, m.userDefinedFunctionMapping.ToSourceColumnExpressions(false)...)
}

func (m *ComplexMapping) ToTargetColumnExpressions(prefix string) []db.Expression {
	// add all target expressions of userDefinedFunctionMapping
	result := m.userDefinedFunctionMapping.ToTargetColumnExpressions(prefix)
	for _, target := range m.simpleExpressionMapping.targetColumns {
		// add target expressions of simpleExpressionMapping which not contained by userDefinedFunctionMapping
		if !m.userDefinedFunctionMapping.TargetColumnAlreadyMapped(target) {
			var e db.Expression = db.SimpleExpression(target)
			if prefix != "" {
				e = db.NewPrefixNameExpression(e, prefix)
			}
			result = append(result, e)
		}
	}
	return result
}

// FIXME, just support interface Mapping, never used
func (m *ComplexMapping) ToTargetStrings() []string {
	return nil
}

// ToSelectQuery returns select from query for complex mapping
func (m *ComplexMapping) ToSelectQuery(sourceTable *db.TableExpression, alias bool, filter string, outputFilter string) *db.SelectQuery {
	sq := m.userDefinedFunctionMapping.ToSelectQuery(sourceTable, alias, filter, outputFilter)
	major := int(m.userDefinedFunctionMapping.gpdbVersion.Major)
	// e.g. schema.udf() returns table(a,b),c is not returned by udf,but c is added in MATCH_COLUMNS/UPDATE_COLUMNS
	if major >= 6 {
		// current query: select f.a,f.b from schema.source s,schema.udf(s,'{"k1":"v1"}'::json) f;
		for _, c := range m.simpleExpressionMapping.targetColumns {
			if !m.userDefinedFunctionMapping.TargetColumnAlreadyMapped(c) {
				// here we add s.c in above example
				// expected: select f.a,f.b,s.c from schema.source s,schema.udf(s,'{"k1":"v1"}'::json) f;
				sq.Columns = append(sq.Columns, db.NewPrefixNameExpression(db.SimpleExpression(c), sourceTableAlias))
			}
		}
	} else {
		// current query: select (f).a,(f).b from (select schema.udf(s,'{"k1":"v1"}'::json) from schema.source as s) as sub(f)
		innerQuery := sq.FromExpr.(*db.SelectQueryWithAlias).Query
		for _, c := range m.simpleExpressionMapping.targetColumns {
			if !m.userDefinedFunctionMapping.TargetColumnAlreadyMapped(c) {
				// here we add c to inner query and outer query
				// expected: select (f).a,(f).b, c from (select schema.udf(s,'{"k1":"v1"}'::json), c from schema.source as s) as sub(f)
				innerQuery.Columns = append(innerQuery.Columns, db.SimpleExpression(c))
				sq.Columns = append(sq.Columns, db.SimpleExpression(c))
			}
		}
	}
	return sq
}

// NewSimpleExpressionMapping creates a SimpleExpressionMapping
func NewSimpleExpressionMapping() *SimpleExpressionMapping {
	return &SimpleExpressionMapping{
		BaseMapping: BaseMapping{
			targetColumns: []string{},
		},
		mapping: map[string]string{},
	}
}

// NewUserDefinedFunctionMapping creates an UserDefinedFunctionMapping
func NewUserDefinedFunctionMapping(schema, function string, columns []string, properties map[string]string, version semver.Version) *UserDefinedFunctionMapping {
	columnSet := map[string]struct{}{}
	for _, column := range columns {
		columnSet[column] = struct{}{}
	}
	return &UserDefinedFunctionMapping{
		BaseMapping: BaseMapping{
			targetColumns: columns,
		},
		schema:          schema,
		function:        function,
		targetColumnSet: columnSet,
		properties:      properties,
		gpdbVersion:     version,
	}
}

// NewComplexMapping creates a ComplexMapping
func NewComplexMapping(udf *UserDefinedFunctionMapping, simple *SimpleExpressionMapping) *ComplexMapping {
	return &ComplexMapping{userDefinedFunctionMapping: udf, simpleExpressionMapping: simple}
}

// CreateMapping creates a mapping according to mapping/transformer config
func CreateMapping(conn db.GPDBConnection, schema string, mappings []shared.ColumnMap, udfTransformer *shared.ConfigUDFTransformer,
	matchColumns []string, updateColumns []string, orderColumns []string) (Mapping, error) {
	if len(mappings) > 0 && udfTransformer != nil {
		return nil, errors.New(ErrMappingAndTransformerConflict)
	}

	if len(mappings) > 0 {
		mapping := NewSimpleExpressionMapping()
		for _, om := range mappings {
			mapping.AddMapping(om.Name, om.Expression)
		}
		mapping.Append(matchColumns)
		mapping.Append(updateColumns)
		mapping.Append(orderColumns)
		return mapping, nil
	}

	if udfTransformer != nil {
		version, err := conn.GetGPDBVersion()
		if err != nil {
			return nil, err
		}
		udf := NewUserDefinedFunctionMapping(schema, udfTransformer.Transform, udfTransformer.Columns, udfTransformer.Properties, *version)

		simple := NewSimpleExpressionMapping()
		simple.Append(matchColumns)
		simple.Append(updateColumns)
		simple.Append(orderColumns)
		return NewComplexMapping(udf, simple), nil
	}
	return nil, nil
}
