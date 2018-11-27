package format

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pkg/errors"
)

const ConfluentAvroMagic string = "RSVA"

type ConfluentAvroFormat struct {
	schemaURL string
	location  int
}

func NewConfluentAvroFormat(option *kafkaconfig.ConfigKafkaInputOption) ConfluentAvroFormat {
	format := ConfluentAvroFormat{
		schemaURL: option.AvroOption.SchemaURL,
		location:  option.Location,
	}

	return format
}

func (format ConfluentAvroFormat) GetFormat() string {
	return "CUSTOM"
}

func (format ConfluentAvroFormat) GetFormatFunction() string {
	return "confluent_avro_in"
}
func (format ConfluentAvroFormat) GetFormatOption() []string {
	options := []string{}
	postfix := 0
	posStart := 0
	for posStart+64 < len(format.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, format.schemaURL[posStart:posStart+64]))
		posStart += 64
		postfix++
	}
	if posStart < len(format.schemaURL) {
		options = append(options, fmt.Sprintf("schema_url_%d='%s'", postfix, format.schemaURL[posStart:len(format.schemaURL)]))
	}
	return options
}

func (format ConfluentAvroFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(ConfluentAvroMagic))
	gplog.FatalOnError(err, "Failed to append magic to avro data")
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
	gplog.FatalOnError(err, "Failed to append length to avro data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append avro data")
	return buf.Bytes()
}
