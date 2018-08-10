package format

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
)

const DelimitedMagic string = "ILED"

type DelimitedFormat struct {
	delimiter string
}

func NewDelimitedFormat(config *Config) DelimitedFormat {
	format := DelimitedFormat{
		delimiter: config.Kafka.Input.DelimitedOption.Delimiter,
	}
	return format
}

func (format DelimitedFormat) GetFormatter() string {
	return "CUSTOM"
}

func (format DelimitedFormat) GetOption() string {
	var buf bytes.Buffer
	buf.WriteString("formatter='delimited_in'")
	buf.WriteString(",")
	buf.WriteString(fmt.Sprintf("delimiter='%s'", format.delimiter))
	return buf.String()
}

func (format DelimitedFormat) FormatData(data []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(DelimitedMagic))
	gplog.FatalOnError(err, "Failed to append magic to delimited data")
	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	gplog.FatalOnError(err, "Failed to append length to delimited data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append delimited data")
	return buf.Bytes()
}
