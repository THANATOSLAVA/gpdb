package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"

	"github.com/pkg/errors"
)

const (
	keyValueMagic = "VKFK"

	// flagHasKeyValue represents the bits of 1100 0000[7], is used to bit operation for gpfdist header
	flagHasKeyValue = 0xc << (4 + 3*8)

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
	keyFormat, valueFormat := kvf.keyFormat, kvf.valueFormat
	kdata, err := keyFormat.FormatData(kvf.kpool, key, value)
	if nil != err {
		return
	}
	vdata, err := valueFormat.FormatData(kvf.vpool, key, value)
	if nil != err {
		return
	}
	kvHeader := newFormatHeader(uint32(kdata.Len()+vdata.Len()), flagHasKeyValue)
	fdata = fpool.Get()
	fdata.Write(keyValueMagicByte).Write(kvHeader) // [kvMagic][kvHeader]
	fdata.Write(kdata.Bytes()).Write(vdata.Bytes())
	kdata.Free()
	vdata.Free()
	return
}

var keyValueMagicByte []byte

func init() {
	keyValueMagicByte = []byte(keyValueMagic)
}
