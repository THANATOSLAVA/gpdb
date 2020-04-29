// Package format provides several implementations of kafka format interface
package format

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pkg/errors"
)

var (
	ErrUnknownDataLocation = errors.New("Unknown data location")
	ErrFPoolIsNil          = errors.New("fpool is nil") // ErrFPoolIsNil represents fpool is nil
)

const (
	appendDataFail = "Failed to append to %v data"
)

// Format represents a formater to format data from kafka
type Format interface {
	GetFormat() string
	GetFormatFunction() string
	GetFormatOption() []string
	FormatData(fpool *FPool, input []byte) (*FData, error)
}

// Container chooses the data source for underlying format.
type Container interface {
	GetFormat() string
	GetFormatFunction() string
	GetFormatOption() []string
	FormatData(fpool *FPool, key []byte, value []byte) (*FData, error)
}

// GetFormatOption builds the option string in external table
func GetFormatOption(f Container) string {
	options := f.GetFormatOption()
	if len(options) == 0 {
		function := f.GetFormatFunction()
		if len(function) == 0 {
			return ""
		}
		return fmt.Sprintf("formatter='%s'", function)
	}
	return fmt.Sprintf("formatter='%s', %s", f.GetFormatFunction(), strings.Join(options, ","))
}

// NewFormat creates Format for a single data source.
func NewFormat(option *shared.ConfigInputOption) (format Format, err error) {
	switch option.Format {
	case "DELIMITED":
		format = NewDelimitedFormat(option)
	case "CSV":
		format = NewCSVAndTextFormat(option)
	case "AVRO":
		if option.AvroOption.SchemaURL != "" {
			format = NewConfluentAvroFormat(option)
		} else {
			format = NewAvroFormat(option)
		}
	case "JSON":
		format = NewJSONFormat(option)
	case "BINARY":
		format = NewBinaryFormat(option)
	case "CUSTOM":
		format = NewCustomFormat(option)
	default:
		err = errors.Errorf("%s formatter is not supported!", option.Format)
	}
	return
}

// NewFormatContainer creates Container using ConfigInputOption.
// Currently we use a special KEYVALUE format inside to indicate key,value sources,
// this will be changed soon.
func NewFormatContainer(option *shared.ConfigInputOption) (Container, error) {
	if option == nil {
		return nil, nil
	}

	if option.Format == "KEYVALUE" {
		return NewMultiFormatContainer(option.KeyValueOption.KeyOption, option.KeyValueOption.ValueOption)
	} else {
		return NewSingleFormatContainer(option)
	}
}

// formatData formats input data
func formatData(fpool *FPool, input []byte, prefix []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	fdata = fpool.Get()
	header := newFormatHeader(prefix, 0, uint32(len(input)))
	fdata.Write(header).Write(input)
	return
}

// newFormatHeader return a fixed length header
/*
 *	---------------------------------
 *	| Magic | Flag  |     Length    |
 *	|---+---+---+---+---+---+---+---+
 * 	|<-2B ->|<-2B ->|<-----4B------>|
 */
// parameter flag is optional and it's very specific for formatter type
func newFormatHeader(magic []byte, flag uint16, length uint32) []byte {
	b := make([]byte, 8)
	copy(b, magic)
	binary.LittleEndian.PutUint16(b[2:], flag)
	binary.LittleEndian.PutUint32(b[4:], length)
	return b
}

//type writerForTest struct {
//	buffer
//}
//
//func (wft *writerForTest) Write(p []byte) (int, error) {
//	wft.buffer.write(p)
//	return len(p), nil
//}
//
//// format with pool
//func formatDataWithPoolBinaryWrite(fpool *FPool, typ string, input []byte, prefix []byte) (data *FData, err error) {
//	buf := fpool.Get()
//	buf.Write(prefix)
//	err = binary.Write(&writerForTest{buf.buf}, binary.LittleEndian, int32(len(input)))
//	if err != nil {
//		err = util.ErrWrapf(err, appendDataFail, typ)
//		return
//	}
//	buf.Write(input)
//	data = buf
//	return
//}
//
//// format with pool, with copy
////https://play.golang.org/p/1r9sFU4ia9N
//func formatDataWithPoolUsingCopy(fpool *FPool, magic string, typ string, input []byte) (data []byte, err error) {
//	buf := fpool.Get()
//	buf.Write([]byte(magic))
//	err = binary.Write(&writerForTest{buf.buf}, binary.LittleEndian, int32(len(input)))
//	if err != nil {
//		err = util.ErrWrapf(err, appendDataFail, typ)
//		return
//	}
//	buf.Write(input)
//	data = make([]byte, buf.Len())
//	copy(data, buf.Bytes())
//	buf.Free()
//	return
//}
