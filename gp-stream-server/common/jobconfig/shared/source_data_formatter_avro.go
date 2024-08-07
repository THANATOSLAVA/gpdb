package shared

var _ SourceDataFormatter = (*AvroSourceDataFormat)(nil)

type AvroSourceDataFormatOpts struct {
	SchemaURL              string
	SchemaCaOnGpdb         string
	SchemaCertOnGpdb       string
	SchemaKeyOnGpdb        string
	SchemaMinTlsVersion    string
	SourceColumnName       string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaPathOnGpdb       string
	ShadowPasswd           bool
}

// AvroSourceDataFormat is an avro format
type AvroSourceDataFormat struct {
	columns                []Column
	SourceColumnName       string
	SchemaURL              string
	SchemaCaOnGpdb         string
	SchemaKeyOnGpdb        string
	SchemaCertOnGpdb       string
	SchemaMinTlsVersion    string
	BytesToBase64          bool
	IgnoreDeserializeError bool
	SchemaPathOnGpdb       string
	ShadowPasswd           bool
}

// GetColumns returns Columns list
func (af *AvroSourceDataFormat) GetColumns() []Column {
	return af.columns
}

// NewAvroSourceDataFormat returns an avro format
func NewAvroSourceDataFormat(opts *AvroSourceDataFormatOpts) (af *AvroSourceDataFormat, err error) {
	if len(opts.SchemaURL) > 0 && len(opts.SchemaPathOnGpdb) > 0 {
		err = ErrOneSchemaOnly
		return
	}
	return &AvroSourceDataFormat{
		SourceColumnName:       opts.SourceColumnName,
		SchemaURL:              opts.SchemaURL,
		BytesToBase64:          opts.BytesToBase64,
		IgnoreDeserializeError: opts.IgnoreDeserializeError,
		SchemaPathOnGpdb:       opts.SchemaPathOnGpdb,
		SchemaCaOnGpdb:         opts.SchemaCaOnGpdb,
		SchemaCertOnGpdb:       opts.SchemaCertOnGpdb,
		SchemaKeyOnGpdb:        opts.SchemaKeyOnGpdb,
		SchemaMinTlsVersion:    opts.SchemaMinTlsVersion,
		ShadowPasswd:           opts.ShadowPasswd,
		columns:                newSingleColumns(opts.SourceColumnName, "JSON"),
	}, nil
}
