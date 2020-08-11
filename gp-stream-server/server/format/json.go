package format

const (
	jsonMagic = "SJ"
)

// JSONFormat handles json format
type JSONFormat struct {
}

// NewJSONFormat creates JSONFormat instance
func NewJSONFormat() *JSONFormat {
	return &JSONFormat{}
}

// GetFormat returns formatter name
func (jf *JSONFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (jf *JSONFormat) GetFormatFunction() string {
	return "json_in"
}

// GetFormatOption returns formatter option strings
func (jf *JSONFormat) GetFormatOption() []string {
	return []string{}
}

// FormatData adds json header for input and writes it into FData
func (jf *JSONFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, jsonMagicByte)
}

var jsonMagicByte []byte

func init() {
	jsonMagicByte = []byte(jsonMagic)
}
