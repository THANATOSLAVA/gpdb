package parse

// OmniForeignSourceFormatAvro is corresponding to FormatAvro in proto
type OmniForeignSourceFormatAvro struct {
	SourceColumnName       string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
	SchemaURL              string `yaml:"schema_url,omitempty" mapstructure:"schema_url"`
	BytesToBase64          bool   `yaml:"bytes_to_base64,omitempty" mapstructure:"bytes_to_base64"`
	IgnoreDeserializeError bool   `yaml:"ignore_deserialize_error,omitempty" mapstructure:"ignore_deserialize_error"`
	SchemaPathOnGpdb       string `yaml:"schema_path_on_gpdb,omitempty" mapstructure:"schema_path_on_gpdb"`
	SchemaCaOnGpdb         string `yaml:"schema_ca_on_gpdb,omitempty" mapstructure:"schema_ca_on_gpdb"`
	SchemaCertOnGpdb       string `yaml:"schema_cert_on_gpdb,omitempty" mapstructure:"schema_cert_on_gpdb"`
	SchemaKeyOnGpdb        string `yaml:"schema_key_on_gpdb,omitempty" mapstructure:"schema_key_on_gpdb"`
	SchemaMinTlsVersion    string `yaml:"schema_min_tls_version,omitempty" mapstructure:"schema_min_tls_version"`
	ShadowPasswd           bool   `yaml:"shadow_passwd,omitempty" mapstructure:"shadow_passwd"`
}
