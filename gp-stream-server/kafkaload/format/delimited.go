package format

import (
	"bytes"
	"encoding/binary"
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pkg/errors"
)

const DelimitedMagic string = "ILED"

type DelimitedFormat struct {
	delimiter string
	location  int
}

func NewDelimitedFormat(option *kafkaconfig.ConfigKafkaInputOption) DelimitedFormat {
	format := DelimitedFormat{
		delimiter: option.DelimitedOption.Delimiter,
		location:  option.Location,
	}
	return format
}

func (format DelimitedFormat) GetFormat() string {
	return "CUSTOM"
}

func (format DelimitedFormat) GetFormatFunction() string {
	return "delimited_in"
}

func (format DelimitedFormat) GetFormatOption() []string {
	return []string{fmt.Sprintf("delimiter='%s'", format.delimiter)}
}

func (format DelimitedFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(DelimitedMagic))
	gplog.FatalOnError(err, "Failed to append magic to delimited data")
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
	gplog.FatalOnError(err, "Failed to append length to delimited data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append delimited data")
	return buf.Bytes()
}
