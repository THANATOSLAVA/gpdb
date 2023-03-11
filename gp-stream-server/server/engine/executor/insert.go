package executor

import "github.com/pivotal/gp-stream-server/utils/db"

// NewInsertExecutor creates InsertExecutor instance.
// targetTable: the table where records are going to be inserted
// sourceTable: the table where records come from
// mapping: a mapping relationship to describe how columns of target table and source table are mapped
// filter: filter rows of input in insert temp stage.
// outputFilter: filter rows of output in insert temp stage.
func NewInsertExecutor(targetTable, sourceTable *db.TableExpression, mapping Mapping, filter string, outputFilter string) *SimpleExecutor {
	if mapping == nil {
		// when mapping is nil, replace with empty mapping, then the following insert query would be:
		// insert into target select * from source;
		mapping = NewSimpleExpressionMapping()
	}
	// Generally, there is no difference here to use alias true or false.
	// We use alias:false here to make it compatible with situations in this case: end2end_test_user_defined_function_json_multi_exp.yml
	// if alias is true, the sql will be the following,which would cause an error:
	//		INSERT INTO "public"."tbl_2_column_from_json"(c1, c2,c0)
	//			SELECT (parse_json_tbl(value)).* AS c1, c2,(parse_json_tbl(value)).x+1 AS c0
	//			FROM "public"."gpkafkaloadext_e9eb0bbda43e446ab7dd5c502594bb11";
	// but if alias is false, the sql will be the following and everything is ok:
	// 		INSERT INTO "public"."tbl_2_column_from_json"(c1, c2,c0)
	//			SELECT (parse_json_tbl(value)).*,(parse_json_tbl(value)).x+1
	//			FROM "public"."gpkafkaloadext_e9eb0bbda43e446ab7dd5c502594bb11";
	s := mapping.ToSelectQuery(sourceTable, false, filter, outputFilter)
	e := db.NewInsertQuery(targetTable, mapping.ToTargetColumnExpressions(""), s)
	return NewSimpleExecutor(e)
}
