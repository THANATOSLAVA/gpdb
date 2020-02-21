// Package format provides several implementations of kafka format interface
package format

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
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
	FormatData(fpool *FPool, key []byte, value []byte) (*FData, error)
}

func GetFormatOption(f Format) string {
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

func NewFormat(option *shared.ConfigInputOption) (format Format, err error) {
	if option == nil {
		return
	}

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
	case "KEYVALUE":
		format, err = NewKeyValueFormat(option)
	case "BINARY":
		format = NewBinaryFormat(option)
	case "CUSTOM":
		format = NewCustomFormat(option)
	default:
		err = errors.Errorf("%s formatter is not supported!", option.Format)
	}
	return
}

func formatDataWithKV(fpool *FPool, location int, typ string, key []byte, value []byte, prefix []byte) (fdata *FData, err error) {
	switch location {
	case kafkaconfig.DataLocationKey:
		return formatData(fpool, key, prefix)
	case kafkaconfig.DataLocationValue:
		return formatData(fpool, value, prefix)
	default:
		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", typ, location)
	}
	return
}

// origin function
func originFormatData(magic string, location int, typ string, key []byte, value []byte) (data []byte, err error) {
	buf := new(bytes.Buffer)
	_, err = buf.Write([]byte(magic))
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, typ)
		return
	}
	switch location {
	case kafkaconfig.DataLocationKey:
		data = key
	case kafkaconfig.DataLocationValue:
		data = value
	default:
		err = util.ErrWrapf(ErrUnknownDataLocation, "%s's location is: %v", typ, location)
		return
	}

	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, typ)
		return
	}
	_, err = buf.Write(data)
	if err != nil {
		err = util.ErrWrapf(err, appendDataFail, typ)
		return
	}
	data = buf.Bytes()
	return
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
