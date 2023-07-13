package shared

var _ SourceDataFormatter = (*ProtobufSourceDataFormat)(nil)

// ProtobufSourceDataFormat is a Protobuf format
type ProtobufSourceDataFormat struct {
	Columns []Column
}

// GetColumns returns Columns list
func (format *ProtobufSourceDataFormat) GetColumns() []Column {
	return format.Columns
}

// NewProtobufSourceDataFormat returns a new protobuf format
func NewProtobufSourceDataFormat(columns []Column) (cf *ProtobufSourceDataFormat, err error) {
	return &ProtobufSourceDataFormat{Columns: columns}, nil
}
