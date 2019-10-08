package format

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/pivotal/gp-stream-server/utils/util"

	"github.com/pivotal/gp-stream-server/common/kafkaconfig"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pkg/errors"
)

var (
	ErrUnknownDataLocation = errors.New("Unknown data location")
)

const (
	appendDataFail      = "Failed to append to %v data"
	formatKeyDataFail   = "Failed to format %v's key data"
	formatValueDataFail = "Failed to format %v's value data"
)

type Format interface {
	GetFormat() string
	GetFormatFunction() string
	GetFormatOption() []string
	FormatData(key []byte, value []byte) ([]byte, error)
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

func NewFormat(option *kafkaconfig.ConfigKafkaInputOption) Format {
	if option == nil {
		return nil
	}

	var format Format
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
		format = NewKeyValueFormat(option)
	case "BINARY":
		format = NewBinaryFormat(option)
	case "CUSTOM":
		format = NewCustomFormat(option)
	default:
		// TODO: replace fatal here
		gplog.Fatal(nil, "%s formatter is not supported!", option.Format)
	}
	return format
}

/*
baseFormatData is similar as a base class method in other programming language
only derived Format interface's format struct could call this function
*/
func baseFormatData(magic string, location int, typ string, key []byte, value []byte) (data []byte, err error) {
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
