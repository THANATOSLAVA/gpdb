package format

import "github.com/pivotal/gp-stream-server/common/jobconfig/shared"

const (
	jsonMagic = "SJ"
	jsonType  = "json"
)

type JSONFormat struct {
}

func NewJSONFormat(option *shared.ConfigInputOption) *JSONFormat {
	return &JSONFormat{}
}

func (jf *JSONFormat) GetFormat() string {
	return "CUSTOM"
}

func (jf *JSONFormat) GetFormatFunction() string {
	return "json_in"
}

func (jf *JSONFormat) GetFormatOption() []string {
	return []string{}
}

func (jf *JSONFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	return formatData(fpool, input, jsonMagicByte)
}

var jsonMagicByte []byte

func init() {
	jsonMagicByte = []byte(jsonMagic)
}
