package executor

import (
	"fmt"
	"github.com/pivotal/gp-stream-server/utils/db"
)

func ExampleNewWindowFunctionExpression() {
	p := []string{"a"}
	o := []string{"b"}
	e := NewWindowFunctionExpression("row_number", db.ToNames(p), nil)
	fmt.Println(e)
	e = NewWindowFunctionExpression("row_number", db.ToNames(p), db.ToNames(o))
	fmt.Println(e)

	// Output:
	// row_number() OVER (PARTITION BY "a")
	// row_number() OVER (PARTITION BY "a" ORDER BY "b" DESC)
}
