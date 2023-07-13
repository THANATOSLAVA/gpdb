package common

// TupleFormatter is a formatter to format tuple
type TupleFormatter interface {
	// FormatTuple formats a tuple to []byte
	FormatTuple(tuple Tuple) ([]byte, error)
}
