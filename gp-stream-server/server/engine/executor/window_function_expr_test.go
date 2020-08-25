package executor

import "fmt"

func ExampleNewWindowFunctionExpression() {
	p := []string{"a"}
	o := []string{"b"}
	e := NewWindowFunctionExpression("row_number", ToNames(p), nil)
	fmt.Println(e)
	e = NewWindowFunctionExpression("row_number", ToNames(p), ToNames(o))
	fmt.Println(e)

	// Output:
	// row_number() OVER (PARTITION BY "a")
	// row_number() OVER (PARTITION BY "a" ORDER BY "b" DESC)
}
