package executor

import (
	"crypto/md5"
	"fmt"
	"strings"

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
	ErrMappingAndTransformerMissing  = "can't create mapping because mapping and transformer are missing"
)

// TempColumn will calculate the temp column name according to source expression,
// now we use c+md5(sourceExpression) as temp column name, a "c" prefix is used to avoid column names starting with digits.
// e.g. (meta->>'offset')::bigint -> c9954ffe4f3ab04d5416a7043ed41c238
func TempColumn(sourceExpression string) string {
	return "c" + fmt.Sprintf("%x", md5.Sum([]byte(sourceExpression)))
}

// Mapping represents mapping relationships from source columns(expressions) to target columns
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
	// target is case-insensitive but source is case-sensitive
	// if target is not empty, it should be a real table column
	// if target is empty, this means the source maps to a temp column which may not exist in any table,
	// we will generate the temp column name according to source
	AddMapping(target string, source string)

	// IsTargetMapped returns true if mapping contains target column
	IsTargetMapped(target string) bool

	// ToSourceExpressions returns source column expressions
	ToSourceExpressions(alias, includeTempColumns bool) []db.Expression

	// ToTargetColumns returns target columns expressions from sources
	// if table is not "", it'll return column expressions with table name
	// e.g. a, b, c if table=="e", then e.a, e.b, e.c
	ToTargetColumns(table string) []db.Expression

	// ToSelectQuery returns a select query for this mapping
	ToSelectQuery(sourceTable *db.TableExpression, withColumnAlias, includeTempColumns bool, filters ...string) *db.SelectQuery
}

type BaseMapping struct {
	// targetColumns is used to ensure stable iteration orders
	targetColumns []string
}

func (m *BaseMapping) ToTargetColumns(table string) []db.Expression {
	var (
		targets = m.targetColumns
		result  = make([]db.Expression, 0, len(targets))
	)
	for _, target := range targets {
		var e db.Expression = db.SimpleExpression(target)
		if table != "" {
			e = db.NewPrefixNameExpression(e, table)
		}
		result = append(result, e)
	}
	return result
}

type SimpleExpressionMapping struct {
	BaseMapping
	// difference between targetColumns and tempColumns:
	// targetColumns are real columns of target table,
	// tempColumns are temp columns, they are not any column of target table, they may be used in intermediate query,
	// currently they are used only in "partition by order by" clause of merge/update mode
	// e.g.
	//	SELECT ext.id,ext.meta
	//	FROM
	//	(
	//		SELECT ext.id,ext.meta,row_number() OVER (PARTITION BY "id" ORDER BY "c9954ffe4f3ab04d5416a7043ed41c238" DESC) AS gpss_rank
	//		FROM
	//		(
	//			SELECT id AS id,meta AS meta,(meta->>'offset')::bigint AS c9954ffe4f3ab04d5416a7043ed41c238
	//			FROM "public"."tbl_order_by"
	//		) AS ext
	//	) AS ext
	//	WHERE ext.gpss_rank = 1;
	// in the above sql, id and meta are target columns, c9954ffe4f3ab04d5416a7043ed41c238 is temp column
	tempColumns []string
	mapping     map[string]string
}

func (m *SimpleExpressionMapping) IsTargetMapped(column string) bool {
	_, ok := m.mapping[strings.ToLower(column)]
	return ok
}

// ToSelectQuery returns select from query for simple expression mapping
// e.g. select (key->>'a')::int as a, (value->>'b')::text as b from schema.source
func (m *SimpleExpressionMapping) ToSelectQuery(sourceTable *db.TableExpression, withColumnAlias, includeTempColumns bool, filters ...string) *db.SelectQuery {
	var (
		conditions []db.Expression
		columns    []db.Expression
	)
	for _, filter := range filters {
		if len(filter) > 0 {
			conditions = append(conditions, db.SimpleExpression(filter))
		}
	}
	columns = m.ToSourceExpressions(withColumnAlias, includeTempColumns)
	return &db.SelectQuery{
		Columns:    columns,
		FromExpr:   sourceTable,
		Conditions: conditions,
	}
}

func (m *SimpleExpressionMapping) ToSourceExpressions(alias, includeTempColumns bool) []db.Expression {
	var (
		targets = m.targetColumns
		result  = make([]db.Expression, 0, len(targets))

		appendColumns = func(columns []string) {
			for _, column := range columns {
				var e db.Expression = db.SimpleExpression(m.mapping[column])
				if alias {
					e = db.NewAliasExpression(e, column)
				}
				result = append(result, e)
			}
		}
	)
	appendColumns(targets)
	if includeTempColumns {
		appendColumns(m.tempColumns)
	}
	return result
}

func (m *SimpleExpressionMapping) AddMapping(target string, source string) {
	if len(target) == 0 {
		// target is not a real column, so it will not be added to m.targetColumns,
		// we should calculate its temp column name and add it to m.tempColumns
		target = TempColumn(source)
		m.mapping[target] = source
		m.tempColumns = append(m.tempColumns, target)
	} else {
		// target!="", source maps to a column
		target = strings.ToLower(target)
		if _, ok := m.mapping[target]; !ok {
			m.mapping[target] = source
			m.targetColumns = append(m.targetColumns, target)
		}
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

func (m *UserDefinedFunctionMapping) AddMapping(_, _ string) {
	// this method is unsupported and should never be invoked
	panic("AddMapping is unsupported for UserDefinedFunctionMapping")
}

func (m *UserDefinedFunctionMapping) IsTargetMapped(column string) bool {
	_, ok := m.targetColumnSet[strings.ToLower(column)]
	return ok
}

func (m *UserDefinedFunctionMapping) ToSourceExpressions(_, _ bool) []db.Expression {
	// a simple explanation for why sourceTableAlias is $1 here
	// ToSourceExpressions() is used only by CreateExpressionTestUDF() to create an expression test function,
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
func (m *UserDefinedFunctionMapping) ToSelectQuery(sourceTable *db.TableExpression, _, _ bool, filters ...string) *db.SelectQuery {
	var conditions []db.Expression
	for _, filter := range filters {
		if len(filter) > 0 {
			conditions = append(conditions, db.SimpleExpression(filter))
		}
	}

	var (
		major  = int(m.gpdbVersion.Major)
		invoke = db.NewInvokeUserDefinedFunctionExpression(sourceTableAlias, m.schema, m.function, m.properties)
		source = db.NewAliasExpression(sourceTable, sourceTableAlias)
	)
	if major >= 6 {
		from := []db.Expression{source}
		from = append(from, db.NewAliasExpression(invoke, userDefinedFunctionInvokeAlias))
		return &db.SelectQuery{
			// if no columns specified, we use select f.* from ... to query all columns
			EmptyProjection: "f.*",
			Columns:         m.ToTargetColumns(userDefinedFunctionInvokeAlias),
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
			Columns:         m.ToTargetColumns(fmt.Sprintf("(%s)", userDefinedFunctionInvokeAlias)),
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

func (m *ComplexMapping) IsTargetMapped(column string) bool {
	return m.userDefinedFunctionMapping.IsTargetMapped(column) || m.simpleExpressionMapping.IsTargetMapped(column)
}

func (m *ComplexMapping) ToSourceExpressions(alias, includeTempColumns bool) []db.Expression {
	expressions := m.simpleExpressionMapping.ToSourceExpressions(alias, includeTempColumns)
	return append(expressions, m.userDefinedFunctionMapping.ToSourceExpressions(false, includeTempColumns)...)
}

func (m *ComplexMapping) ToTargetColumns(table string) []db.Expression {
	// add all target expressions of userDefinedFunctionMapping
	result := m.userDefinedFunctionMapping.ToTargetColumns(table)
	for _, target := range m.simpleExpressionMapping.targetColumns {
		// add target expressions of simpleExpressionMapping which not contained by userDefinedFunctionMapping
		if !m.userDefinedFunctionMapping.IsTargetMapped(target) {
			var e db.Expression = db.SimpleExpression(target)
			if table != "" {
				e = db.NewPrefixNameExpression(e, table)
			}
			result = append(result, e)
		}
	}
	return result
}

// ToSelectQuery returns select from query for complex mapping
func (m *ComplexMapping) ToSelectQuery(sourceTable *db.TableExpression, withColumnAlias, includeTempColumns bool, filters ...string) *db.SelectQuery {
	var (
		sq    = m.userDefinedFunctionMapping.ToSelectQuery(sourceTable, withColumnAlias, includeTempColumns, filters...)
		major = int(m.userDefinedFunctionMapping.gpdbVersion.Major)
	)
	// e.g. schema.udf() returns table(a,b),c is not returned by udf,but c is added in MATCH_COLUMNS/UPDATE_COLUMNS
	if major >= 6 {
		// current query: select f.a,f.b from schema.source s,schema.udf(s,'{"k1":"v1"}'::json) f;
		for _, c := range m.simpleExpressionMapping.targetColumns {
			if !m.userDefinedFunctionMapping.IsTargetMapped(c) {
				// here we add s.c in above example
				// expected: select f.a,f.b,s.c from schema.source s,schema.udf(s,'{"k1":"v1"}'::json) f;
				sq.Columns = append(sq.Columns, db.NewPrefixNameExpression(db.SimpleExpression(c), sourceTableAlias))
			}
		}
	} else {
		// current query: select (f).a,(f).b from (select schema.udf(s,'{"k1":"v1"}'::json) from schema.source as s) as sub(f)
		innerQuery := sq.FromExpr.(*db.SelectQueryWithAlias).Query
		for _, c := range m.simpleExpressionMapping.targetColumns {
			if !m.userDefinedFunctionMapping.IsTargetMapped(c) {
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
func CreateMapping(conn db.GPDBConnection, schema string, mappings []shared.ColumnMap, udfTransformer *shared.ConfigUDFTransformer) (Mapping, error) {
	if len(mappings) > 0 && udfTransformer != nil {
		return nil, errors.New(ErrMappingAndTransformerConflict)
	}
	if len(mappings) == 0 && udfTransformer == nil {
		return nil, errors.New(ErrMappingAndTransformerMissing)
	}

	if len(mappings) > 0 {
		mapping := NewSimpleExpressionMapping()
		for _, om := range mappings {
			mapping.AddMapping(om.Name, om.Expression)
		}
		return mapping, nil
	}

	// udfTransformer != nil
	var (
		version *semver.Version
		simple  *SimpleExpressionMapping
		udf     *UserDefinedFunctionMapping
		err     error
	)
	if version, err = conn.GetGPDBVersion(); err != nil {
		return nil, err
	}
	udf = NewUserDefinedFunctionMapping(schema, udfTransformer.Transform, udfTransformer.Columns, udfTransformer.Properties, *version)
	simple = NewSimpleExpressionMapping()
	return NewComplexMapping(udf, simple), nil
}
