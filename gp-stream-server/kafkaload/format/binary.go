package format

import (
	"bytes"
	"encoding/binary"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pkg/errors"
)

const BinaryMagic string = "ANIB"

type BinaryFormat struct {
	location int
}

func NewBinaryFormat(option *kafkaconfig.ConfigKafkaInputOption) BinaryFormat {
	format := BinaryFormat{
		location: option.Location,
	}
	return format
}

func (format BinaryFormat) GetFormat() string {
	return "CUSTOM"
}

func (format BinaryFormat) GetFormatFunction() string {
	return "binary_in"
}

func (format BinaryFormat) GetFormatOption() []string {
	return []string{}
}

func (format BinaryFormat) FormatData(key []byte, value []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(BinaryMagic))
	gplog.FatalOnError(err, "Failed to append magic to binary data")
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
	gplog.FatalOnError(err, "Failed to append length to binary data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append binary data")
	return buf.Bytes()
}
