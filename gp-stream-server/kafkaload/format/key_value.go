package format

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
)

const KeyValueMagic string = "VKFK"
const FlagHasKey uint32 = 0x40000000
const FlagHasValue uint32 = 0x80000000
const FlagHasKeyValue uint32 = 0xc0000000

const OptionPrefixKey = "key_"
const OptionPrefixValue = "value_"

type KeyValueFormat struct {
	location     int
	keyFormat    Format
	keyColumns   int
	valueFormat  Format
	valueColumns int
}

func NewKeyValueFormat(option *kafkaconfig.ConfigKafkaInputOption) KeyValueFormat {
	if option.KeyValueOption.KeyOption == nil && option.KeyValueOption.ValueOption == nil {
		gplog.Fatal(errors.Errorf("Must specify either KeyOption or ValueOption"), "")
	}

	f := KeyValueFormat{}
	f.location = option.Location
	if option.KeyValueOption.KeyOption != nil {
		key := option.KeyValueOption.KeyOption
		f.keyColumns = len(key.Columns)
		f.keyFormat = NewFormat(key)
	}

	if option.KeyValueOption.ValueOption != nil {
		value := option.KeyValueOption.ValueOption
		f.valueColumns = len(value.Columns)
		f.valueFormat = NewFormat(value)
	}

	return f
}

func (format KeyValueFormat) GetFormat() string {
	return "CUSTOM"
}

func (format KeyValueFormat) GetFormatFunction() string {
	return "kafka_in"
}

func (format KeyValueFormat) GetFormatOption() []string {
	options := []string{}
	if format.keyFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixKey, format.keyColumns))
		for _, opt := range format.keyFormat.GetFormatOption() {
			options = append(options, OptionPrefixKey+opt)
		}
	}

	if format.valueFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixValue, format.valueColumns))
		for _, opt := range format.valueFormat.GetFormatOption() {
			options = append(options, OptionPrefixValue+opt)
		}
	}

	return options
}

func (format KeyValueFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	keyData := format.keyFormat.FormatData(key, value)
	valueData := format.valueFormat.FormatData(key, value)

	buf.Write([]byte(KeyValueMagic))
	length := uint32(len(keyData)+len(valueData)) | FlagHasKeyValue
	binary.Write(buf, binary.LittleEndian, length)
	buf.Write(keyData)
	buf.Write(valueData)

	return buf.Bytes()
}
