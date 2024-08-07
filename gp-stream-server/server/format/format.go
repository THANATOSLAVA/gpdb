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
	errUnknownDataLocation = errors.New("unknown data location")
	errFPoolIsNil          = errors.New("fpool is nil") // errFPoolIsNil represents fpool is nil
)

/*
const (
	appendDataFail = "Failed to append to %v data"
)
*/

// Format represents a formatter to format data from kafka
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
	GetColumns() []shared.Column
	FormatData(fpool *FPool, key, value, meta, header []byte, info string) (*FData, error)
}

// GetFormatOptions builds the option string in external table
func GetFormatOptions(f Container) string {
	options := f.GetFormatOption()

	if len(options) > 0 && strings.ToLower(f.GetFormat()) == "csv" {
		return strings.Join(options, " ")
	}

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
func NewFormat(source shared.SourceDataFormatter) (format Format, err error) {
	switch s := source.(type) {
	case *shared.DelimitedSourceDataFormat:
		format = NewDelimitedFormat(s.Delimiter, s.EolPrefix, s.Quote, s.Escape)
	case *shared.CSVSourceDataFormat:
		format = NewCSVAndTextFormat("CSV", &CSVFormatOpts{
			Delimiter:         s.Delimiter,
			Quote:             s.Quote,
			Null:              s.Null,
			Escape:            s.Escape,
			ForceNotNull:      s.ForceNotNull,
			NewLine:           s.NewLine,
			FillMissingFields: s.FillMissingFields,
			Header:            s.Header,
			FormatJob:         s.FormatJob,
		})
	case *shared.AvroSourceDataFormat:
		if s.SchemaURL != "" {
			format, err = NewConfluentAvroFormat(
				&ConfluentAvroFormatOpts{
					SchemaURL:              s.SchemaURL,
					BytesToBase64:          s.BytesToBase64,
					IgnoreDeserializeError: s.IgnoreDeserializeError,
					SchemaCaOnGpdb:         s.SchemaCaOnGpdb,
					SchemaCertOnGpdb:       s.SchemaCertOnGpdb,
					SchemaKeyOnGpdb:        s.SchemaKeyOnGpdb,
					SchemaMinTlsVersion:    s.SchemaMinTlsVersion,
					ShadowPasswd:           s.ShadowPasswd})
			if err != nil {
				return
			}
		} else {
			format = NewAvroFormat(s.BytesToBase64, s.SchemaPathOnGpdb, s.IgnoreDeserializeError)
		}
	case *shared.JSONSourceDataFormat:
		format = NewJSONFormat(s.IsJsonl, s.NewLine)
	case *shared.BinarySourceDataFormat:
		format = NewBinaryFormat()
	case *shared.ProtobufSourceDataFormat:
		format = NewProtobufFormat()
	case *shared.CustomSourceDataFormat:
		format = NewCustomFormat(s.Name, s.Options)
	default:
		err = errors.New("unknown formatter type")
	}
	return
}

// formatData formats input data
func formatData(fpool *FPool, input []byte, prefix []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, errFPoolIsNil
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
