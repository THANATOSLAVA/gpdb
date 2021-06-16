package format

import (
	"encoding/binary"
	"fmt"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
)

const (
	keyValueMagic = "FK"

	flagHasValue = 0x1 << 0
	flagHasKey   = 0x1 << 1
	flagHasMeta  = 0x1 << 2

	optionPrefixKey   = "key_"
	optionPrefixValue = "value_"
	optionPrefixMeta  = "meta_"
)

var (
	errInvalidKeyValueFmt = errors.New("must specify both KeyOption and ValueOption")
)

type singleFormat struct {
	source  Format
	columns []shared.Column
	pool    *FPool
	prefix  string
}

func newSingleFormat(source shared.SourceDataFormatter, prefix string) (*singleFormat, error) {
	if source == nil {
		return nil, nil
	}
	f, err := NewFormat(source)
	if err != nil {
		return nil, err
	}
	return &singleFormat{
		source:  f,
		columns: source.GetColumns(),
		pool:    NewFPool(),
		prefix:  prefix,
	}, nil
}

func (sf *singleFormat) getOptions() []string {
	if sf == nil {
		return nil
	}
	options := []string{
		fmt.Sprintf("%scolumns='%v'", sf.prefix, len(sf.columns)),
	}
	for _, opt := range sf.source.GetFormatOption() {
		options = append(options, sf.prefix+opt)
	}
	return options
}

// MultiFormatContainer has multiple Format inside. It's derived from the previous KV format.
type MultiFormatContainer struct {
	key, value, meta *singleFormat
}

// NewMultiFormatContainer creates MultiFormatContainer instance using key, value config.
func NewMultiFormatContainer(key, value, meta shared.SourceDataFormatter) (*MultiFormatContainer, error) {
	if meta != nil {
		// If meta is present, one of key or value is required
		if key == nil && value == nil {
			return nil, errInvalidKeyValueFmt
		}
	} else {
		// If meta is missing, both key and value are required
		if key == nil || value == nil {
			return nil, errInvalidKeyValueFmt
		}
	}

	ks, err := newSingleFormat(key, optionPrefixKey)
	if err != nil {
		return nil, err
	}
	vs, err := newSingleFormat(value, optionPrefixValue)
	if err != nil {
		return nil, err
	}
	ms, err := newSingleFormat(meta, optionPrefixMeta)
	if err != nil {
		return nil, err
	}
	return &MultiFormatContainer{
		key:   ks,
		value: vs,
		meta:  ms,
	}, nil
}

// NewMultiFormatContainerFromSingleSource creates MultiFormatContainer from single source.
// Usually single source should use the formatter directly instead of a container. But we
// need to support custom formatter developed by customer, which is implemented on top of
// multi container. To avoid creation of single container, just use with single component.
func NewMultiFormatContainerFromSingleSource(key, value shared.SourceDataFormatter) (*MultiFormatContainer, error) {
	// Only key or value is allowed.
	if key != nil && value != nil {
		return nil, errInvalidKeyValueFmt
	}
	if key == nil && value == nil {
		return nil, errInvalidKeyValueFmt
	}
	ks, err := newSingleFormat(key, optionPrefixKey)
	if err != nil {
		return nil, err
	}
	vs, err := newSingleFormat(value, optionPrefixValue)
	if err != nil {
		return nil, err
	}
	return &MultiFormatContainer{
		key:   ks,
		value: vs,
	}, nil
}

// GetColumns returns all columns of key, value, meta combined
func (mfc *MultiFormatContainer) GetColumns() []shared.Column {
	columns := []shared.Column{}
	if mfc.key != nil {
		columns = append(columns, mfc.key.columns...)
	}
	if mfc.value != nil {
		columns = append(columns, mfc.value.columns...)
	}
	if mfc.meta != nil {
		columns = append(columns, mfc.meta.columns...)
	}
	return columns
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
	options = append(options, mfc.key.getOptions()...)
	options = append(options, mfc.value.getOptions()...)
	options = append(options, mfc.meta.getOptions()...)
	return options
}

// FormatData return a key-value fdata
func (mfc *MultiFormatContainer) FormatData(fpool *FPool, key []byte, value []byte, meta []byte, info string) (fdata *FData, err error) {
	if nil == fpool {
		return nil, errFPoolIsNil
	}

	kvHeader := newFormatHeader(keyValueMagicByte, 0, 0)
	fdata = fpool.Get()
	fdata.Write(kvHeader) // [kvMagic][kvFlag][kvHeader]

	var flag uint16
	var part *FData

	total := 0
	if mfc.key != nil && len(key) > 0 {
		part, err = mfc.key.source.FormatData(mfc.key.pool, key)
		if nil != err {
			return
		}
		total += part.Len()
		flag |= flagHasKey
		fdata.Write(part.Bytes())
		part.Free()
	}
	if mfc.value != nil && len(value) > 0 {
		part, err = mfc.value.source.FormatData(mfc.value.pool, value)
		if nil != err {
			return
		}
		total += part.Len()
		flag |= flagHasValue
		fdata.Write(part.Bytes())
		part.Free()
	}
	if mfc.meta != nil && len(meta) > 0 {
		part, err = mfc.meta.source.FormatData(mfc.meta.pool, meta)
		if nil != err {
			return
		}
		total += part.Len()
		flag |= flagHasMeta
		fdata.Write(part.Bytes())
		part.Free()
	}
	b := fdata.Bytes()
	// Set flags and total length in header
	binary.LittleEndian.PutUint16(b[2:], flag)
	binary.LittleEndian.PutUint32(b[4:], uint32(total))
	fdata.info = info
	return
}

var keyValueMagicByte []byte

func init() {
	keyValueMagicByte = []byte(keyValueMagic)
}
