package format

import (
	"bytes"
	"encoding/binary"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pkg/errors"
)

const JSONMagic string = "NOSJ"

type JSONFormat struct {
	location int
}

func NewJSONFormat(option *kafkaconfig.ConfigKafkaInputOption) JSONFormat {
	format := JSONFormat{
		location: option.Location,
	}
	return format
}

func (format JSONFormat) GetFormat() string {
	return "CUSTOM"
}

func (format JSONFormat) GetFormatFunction() string {
	return "json_in"
}

func (format JSONFormat) GetFormatOption() []string {
	return []string{}
}

func (format JSONFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(JSONMagic))
	gplog.FatalOnError(err, "Failed to append magic to json data")
	var data []byte
	switch format.location {
	case kafkaconfig.DataLocationKey:
		data = key
	case kafkaconfig.DataLocationValue:
		data = value
	default:
		gplog.Fatal(errors.Errorf("Unknown data location"), "")
	}

	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	gplog.FatalOnError(err, "Failed to append length to json data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append json data")
	return buf.Bytes()
}
