package executor

import (
	"errors"
	"testing"

	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/stretchr/testify/assert"
)

func TestNewCustomExecutor(t *testing.T) {
	cases := []struct {
		sql         string
		sourceTable string
		targetTable string
		expected    string
		err         error
	}{
		{
			sql:         "select * from test",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},
		{
			sql:         "with c as (TABLE @source_table@) select * from c",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    `INSERT INTO "abc" (with c as (TABLE "xyz") select * from c)`,
			err:         nil,
		},
		{
			sql:         "with c as ('TABLE @source_table@') select * from c",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},
		{
			sql:         "(with c as (TABLE @source_table@) select * from c) union (with c as ('TABLE @source_table@') select * from c)",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    `INSERT INTO "abc" ((with c as (TABLE "xyz") select * from c) union (with c as ('TABLE @source_table@') select * from c))`,
			err:         nil,
		},
		{
			sql:         "(with c as ('TABLE @source_table@') select * from c) union (with c as (TABLE @source_table@) select * from c)",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    `INSERT INTO "abc" ((with c as ('TABLE @source_table@') select * from c) union (with c as (TABLE "xyz") select * from c))`,
			err:         nil,
		},
		{
			sql:         "TABLE @source_table@;",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errIllegalClauseAfterReplacingPlaceholder,
		},
		{
			sql:         "SELECT 'TABLE @source_table@'",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},

		{
			sql:         `TABLE "TABLE @source_table@"`,
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},
		{
			sql:         "SELECT 'TABLE @source_table@' FROM @source_table@",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},

		{
			sql:         `SELECT 'TABLE @source_table@' FROM (TABLE @source_table@) t`,
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    `INSERT INTO "abc" (SELECT 'TABLE @source_table@' FROM (TABLE "xyz") t)`,
			err:         nil,
		},
		{
			sql:         "SELECT $TABLE$TABLE @source_table@$TABLE$",
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},
		{
			sql:         `TABLE "@source_table@"`,
			sourceTable: "xyz",
			targetTable: "abc",
			expected:    "",
			err:         _errMissingValidPlaceholder,
		},
	}

	for _, c := range cases {
		var (
			target = db.NewTableExpression("", c.targetTable)
			source = db.NewTableExpression("", c.sourceTable)
		)
		exe, err := NewCustomExecutor(target, source, c.sql, nil)
		if c.err != nil {
			assert.True(t, errors.Is(err, c.err))
		} else {
			assert.Equal(t, len(exe.steps), 1)
			assert.Equal(t, c.expected, exe.steps[0].Construct())
		}
	}
}
