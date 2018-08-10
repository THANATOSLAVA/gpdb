package format

import (
	"bytes"
	"encoding/binary"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
)

const AvroMagic string = "ORVA"

type AvroFormat struct {
}

func NewAvroFormat(config *Config) AvroFormat {
	format := AvroFormat{}
	return format
}

func (format AvroFormat) GetFormatter() string {
	return "CUSTOM"
}

func (format AvroFormat) GetOption() string {
	return "formatter='avro_in'"
}

func (format AvroFormat) FormatData(data []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(AvroMagic))
	gplog.FatalOnError(err, "Failed to append magic to avro data")
	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	gplog.FatalOnError(err, "Failed to append length to avro data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append avro data")
	return buf.Bytes()
}
