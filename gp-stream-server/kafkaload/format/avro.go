package format

import (
	"bytes"
	"encoding/binary"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pkg/errors"
)

const AvroMagic string = "ORVA"
const OptionLength int = 63

type AvroFormat struct {
	location int
}

func NewAvroFormat(option *common.ConfigKafkaInputOption) AvroFormat {
	format := AvroFormat{
		location: option.Location,
	}

	return format
}

func (format AvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (format AvroFormat) GetFormatFunction() string {
	return "avro_in"
}

func (format AvroFormat) GetFormatOption() []string {
	return []string{}
}

func (format AvroFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(AvroMagic))
	gplog.FatalOnError(err, "Failed to append magic to avro data")
	var data []byte
	switch format.location {
	case common.DataLocationKey:
		data = key
	case common.DataLocationValue:
		data = value
	default:
		gplog.Fatal(errors.Errorf("Unknown data location"), "")
	}

	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	gplog.FatalOnError(err, "Failed to append length to avro data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append avro data")
	return buf.Bytes()
}
