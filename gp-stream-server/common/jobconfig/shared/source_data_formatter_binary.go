package shared

var _ SourceDataFormatter = (*BinarySourceDataFormat)(nil)

// BinarySourceDataFormat is a binary format
type BinarySourceDataFormat struct {
	SourceColumnName string
	columns          []Column
}

// GetColumns returns Columns list
func (bf *BinarySourceDataFormat) GetColumns() []Column {
	return bf.columns
}

// NewBinarySourceDataFormat returns a new binary format
func NewBinarySourceDataFormat(sourceColumnName string) (bf *BinarySourceDataFormat, err error) {
	return &BinarySourceDataFormat{
		SourceColumnName: sourceColumnName,
		columns:          newSingleColumns(sourceColumnName, "BYTEA"),
	}, nil
}
