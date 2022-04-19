package format

import (
	"bytes"
)

const (
	jsonMagic = "SJ"
)

// JSONFormat handles json format
type JSONFormat struct {
	IsJsonl bool
	NewLine string
}

// NewJSONFormat creates JSONFormat instance
func NewJSONFormat(isJsonl bool, nl string) *JSONFormat {
	return &JSONFormat{
		IsJsonl: isJsonl,
		NewLine: nl,
	}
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
	if jf.IsJsonl {
		newLine := []byte(jf.NewLine)
		if nil == fpool {
			return nil, errFPoolIsNil
		}
		fdata = fpool.Get()

		inputArray := bytes.Split(input, newLine)
		for _, eachInput := range inputArray {
			if 0 == len(eachInput) {
				continue
			}
			header := newFormatHeader(jsonMagicByte, 0, uint32(len(eachInput)))
			fdata.Write(header).Write(eachInput)
		}
		return fdata, nil
	}

	return formatData(fpool, input, jsonMagicByte)
}

var jsonMagicByte []byte

func init() {
	jsonMagicByte = []byte(jsonMagic)
}
