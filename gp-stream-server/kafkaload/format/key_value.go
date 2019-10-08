package format

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
)

const (
	KeyValueMagic   string = "VKFK"
	FlagHasKey      uint32 = 0x40000000
	FlagHasValue    uint32 = 0x80000000
	FlagHasKeyValue uint32 = 0xc0000000

	OptionPrefixKey   = "key_"
	OptionPrefixValue = "value_"

	keyValueType = "key_value"
)

type KeyValueFormat struct {
	location     int
	keyFormat    Format
	keyColumns   int
	valueFormat  Format
	valueColumns int
}

func NewKeyValueFormat(option *kafkaconfig.ConfigKafkaInputOption) KeyValueFormat {
	if option.KeyValueOption.KeyOption == nil && option.KeyValueOption.ValueOption == nil {
		// TODO: remove fatal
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

func (format KeyValueFormat) FormatData(key []byte, value []byte) (data []byte, err error) {
	buf := new(bytes.Buffer)
	var keyData, valueData []byte
	keyData, err = format.keyFormat.FormatData(key, value)
	if err != nil {
		err = util.ErrWrapf(err, formatKeyDataFail, keyValueType)
		return
	}
	valueData, err = format.valueFormat.FormatData(key, value)
	if err != nil {
		err = util.ErrWrapf(err, formatValueDataFail, keyValueType)
		return
	}

	_, err = buf.Write([]byte(KeyValueMagic))
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, keyValueType)
		return
	}
	length := uint32(len(keyData)+len(valueData)) | FlagHasKeyValue
	err = binary.Write(buf, binary.LittleEndian, length)
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, keyValueType)
		return
	}
	_, err = buf.Write(keyData)
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, keyValueType)
		return
	}
	_, err = buf.Write(valueData)
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, keyValueType)
		return
	}

	data = buf.Bytes()
	return
}
