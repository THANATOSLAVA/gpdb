package executor

import "fmt"

type orderByExpression struct {
	name  Expression
	order string
}

func newOrderByExpression(name Expression, order string) *orderByExpression {
	if order == "" {
		order = "DESC"
	}
	return &orderByExpression{
		name:  name,
		order: order,
	}
}

func (ob *orderByExpression) String() string {
	return ob.name.String() + " " + ob.order
}

// WindowFunctionExpression represents a window function in a SELECT query
// row_number() OVER (PARTITION BY match ORDER BY order)
type WindowFunctionExpression struct {
	funcName    string
	partitionBy []Expression
	orderBy     []Expression
}

// NewWindowFunctionExpression creates WindowFunctionExpression
func NewWindowFunctionExpression(funcName string, partitionBy []Expression,
	orderByColumns []Expression) *WindowFunctionExpression {
	var orderBy []Expression
	if orderByColumns != nil {
		orderBy = make([]Expression, len(orderByColumns))
		for i, c := range orderByColumns {
			orderBy[i] = newOrderByExpression(c, "")
		}
	}
	return &WindowFunctionExpression{
		funcName:    funcName,
		partitionBy: partitionBy,
		orderBy:     orderBy,
	}
}

func (wfe *WindowFunctionExpression) String() string {
	partitionBy := JoinExpressions(wfe.partitionBy, ",")
	if len(wfe.orderBy) > 0 {
		orderBy := JoinExpressions(wfe.orderBy, ",")
		return fmt.Sprintf("%s() OVER (PARTITION BY %s ORDER BY %s)",
			wfe.funcName, partitionBy, orderBy)
	}
	return fmt.Sprintf("%s() OVER (PARTITION BY %s)",
		wfe.funcName, partitionBy)
}
