package format

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
)

const AvroMagic string = "ORVA"
const OptionLength int = 63

type AvroFormat struct {
	schemaURL string
}

func NewAvroFormat(config *Config) AvroFormat {
	format := AvroFormat{
		schemaURL: config.Kafka.Input.AvroOption.SchemaURL,
	}

	return format
}

func (format AvroFormat) GetFormatter() string {
	return "CUSTOM"
}

func (format AvroFormat) GetOption() string {
	if format.schemaURL == "" {
		return "formatter='avro_in'"
	}
	var buf bytes.Buffer
	buf.WriteString("formatter='confluent_avro_in'")
	postfix := 0
	posStart := 0
	for posStart+OptionLength < len(format.schemaURL) {

		buf.WriteString(fmt.Sprintf(",schema_url_%d='%s'", postfix, format.schemaURL[posStart:posStart+OptionLength]))
		posStart += OptionLength
		postfix++
	}
	if posStart < len(format.schemaURL) {
		buf.WriteString(fmt.Sprintf(",schema_url_%d='%s'", postfix, format.schemaURL[posStart:len(format.schemaURL)]))
	}
	return buf.String()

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
