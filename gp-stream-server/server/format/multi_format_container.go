package format

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
)

const (
	keyValueMagic = "FK"

	flagHasValue = 0x1 << 0
	flagHasKey   = 0x1 << 1

	OptionPrefixKey   = "key_"
	OptionPrefixValue = "value_"
)

var (
	ErrInvalidKeyValueFmt = errors.New("Must specify both KeyOption and ValueOption")
)

// MultiFormatContainer has multiple Format inside. It's derived from the previous KV format.
type MultiFormatContainer struct {
	keyFormat, valueFormat   Format
	keyColumns, valueColumns []shared.Column
	// keyPool/valuePool is used to cache key/value format respectively.
	// Since we think the length of key is usually small and different from the length of value.
	keyPool, valuePool *FPool
}

// NewMultiFormatContainer creates MultiFormatContainer instance using key, value config.
func NewMultiFormatContainer(key, value shared.SourceDataFormatter) (*MultiFormatContainer, error) {
	if key == nil || value == nil {
		return nil, ErrInvalidKeyValueFmt
	}
	kf, err := NewFormat(key)
	if err != nil {
		return nil, err
	}
	vf, err := NewFormat(value)
	if err != nil {
		return nil, err
	}
	return &MultiFormatContainer{
		keyFormat:   kf,
		valueFormat: vf,

		keyColumns:   key.GetColumns(),
		valueColumns: value.GetColumns(),

		keyPool:   NewFPool(),
		valuePool: NewFPool(),
	}, nil
}

func (mfc *MultiFormatContainer) GetColumns() []shared.Column {
	return append(mfc.keyColumns, mfc.valueColumns...)
}

// GetFormat returns the Format, fixed to CUSTOM
func (mfc *MultiFormatContainer) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns the format function, fixed to multi_container_in.
// TODO: should rename to a more general name later.
func (mfc *MultiFormatContainer) GetFormatFunction() string {
	return "multi_container_in"
}

// GetFormatOption constructs the format option list.
// It will go through option list of underlying key,value format and combined them together.
func (mfc *MultiFormatContainer) GetFormatOption() []string {
	options := []string{}
	if mfc.keyFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixKey, len(mfc.keyColumns)))
		for _, opt := range mfc.keyFormat.GetFormatOption() {
			options = append(options, OptionPrefixKey+opt)
		}
	}

	if mfc.valueFormat != nil {
		options = append(options, fmt.Sprintf("%scolumns='%v'", OptionPrefixValue, len(mfc.valueColumns)))
		for _, opt := range mfc.valueFormat.GetFormatOption() {
			options = append(options, OptionPrefixValue+opt)
		}
	}

	return options
}

// FormatData return a key-value fdata
func (mfc *MultiFormatContainer) FormatData(fpool *FPool, key []byte, value []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	var kdata, vdata *FData
	keyFormat, valueFormat := mfc.keyFormat, mfc.valueFormat
	var klen, vlen uint32
	var flag uint16
	if len(key) > 0 {
		kdata, err = keyFormat.FormatData(mfc.keyPool, key)
		if nil != err {
			return
		}
		flag |= flagHasKey
		klen = uint32(kdata.Len())
	}
	if len(value) > 0 {
		vdata, err = valueFormat.FormatData(mfc.valuePool, value)
		if nil != err {
			return
		}
		flag |= flagHasValue
		vlen = uint32(vdata.Len())
	}
	kvHeader := newFormatHeader(keyValueMagicByte, flag, klen+vlen)
	fdata = fpool.Get()
	fdata.Write(kvHeader) // [kvMagic][kvFlag][kvHeader]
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
