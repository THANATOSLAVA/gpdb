package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"

	"github.com/pkg/errors"
)

const (
	keyValueMagic = "VKFK"

	flagHasKey   = 0x1 << 31
	flagHasValue = 0x1 << 30

	OptionPrefixKey   = "key_"
	OptionPrefixValue = "value_"
)

var (
	ErrInvalidKeyValueFmt = errors.New("Must specify both KeyOption and ValueOption")
)

type KeyValueFormat struct {
	location     int
	keyFormat    Format
	keyColumns   int
	valueFormat  Format
	valueColumns int
	kpool        *FPool // kpool is used to cache key format, since we think the length of key is usually small and different from the length of value
	vpool        *FPool // vpool is used to cache value format
}

// It'better to break cycle call
func NewKeyValueFormat(option *kafkaconfig.ConfigKafkaInputOption) (kvfmt *KeyValueFormat, err error) {
	if option.KeyValueOption.KeyOption == nil || option.KeyValueOption.ValueOption == nil {
		err = ErrInvalidKeyValueFmt
		return
	}
	opts := option.KeyValueOption
	key, value := opts.KeyOption, opts.ValueOption
	var keyFormat, valueFormat Format
	keyFormat, err = NewFormat(key)
	if err != nil {
		return
	}
	valueFormat, err = NewFormat(value)
	if err != nil {
		return
	}
	kvfmt = &KeyValueFormat{
		kpool:        NewFPool(),
		vpool:        NewFPool(),
		location:     option.Location,
		keyColumns:   len(key.Columns),
		valueColumns: len(value.Columns),
		keyFormat:    keyFormat,
		valueFormat:  valueFormat,
	}
	return
}

func (kvf *KeyValueFormat) GetFormat() string {
	return "CUSTOM"
}

func (kvf *KeyValueFormat) GetFormatFunction() string {
	return "kafka_in"
}

func (kvf *KeyValueFormat) GetFormatOption() []string {
	options := []string{}
	if kvf.keyFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixKey, kvf.keyColumns))
		for _, opt := range kvf.keyFormat.GetFormatOption() {
			options = append(options, OptionPrefixKey+opt)
		}
	}

	if kvf.valueFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixValue, kvf.valueColumns))
		for _, opt := range kvf.valueFormat.GetFormatOption() {
			options = append(options, OptionPrefixValue+opt)
		}
	}

	return options
}

// FormatData return a key-value fdata
func (kvf *KeyValueFormat) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	var kdata, vdata *FData
	keyFormat, valueFormat := kvf.keyFormat, kvf.valueFormat
	var klen, vlen, flag uint32
	if len(key) > 0 {
		kdata, err = keyFormat.FormatData(kvf.kpool, key, value)
		if nil != err {
			return
		}
		flag |= flagHasKey
		klen = uint32(kdata.Len())
	}
	if len(value) > 0 {
		vdata, err = valueFormat.FormatData(kvf.vpool, key, value)
		if nil != err {
			return
		}
		flag |= flagHasValue
		vlen = uint32(vdata.Len())
	}
	kvHeader := newFormatHeader(klen+vlen, flag)
	fdata = fpool.Get()
	fdata.Write(keyValueMagicByte).Write(kvHeader) // [kvMagic][kvHeader]
	if (flag & flagHasKey) != 0 {
		fdata.Write(kdata.Bytes())
		kdata.Free()
	}
	if (flag & flagHasValue) != 0 {
		fdata.Write(vdata.Bytes())
		vdata.Free()
	}
	return
}

var keyValueMagicByte []byte

func init() {
	keyValueMagicByte = []byte(keyValueMagic)
}
