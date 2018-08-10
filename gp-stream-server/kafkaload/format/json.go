package format

import (
	"bytes"
	"encoding/binary"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/greenplum-db/gpss/kafkaload/common"
)

const JSONMagic string = "NOSJ"

type JSONFormat struct {
}

func NewJSONFormat(config *Config) JSONFormat {
	format := JSONFormat{}
	return format
}

func (format JSONFormat) GetFormatter() string {
	return "CUSTOM"
}

func (format JSONFormat) GetOption() string {
	return "formatter='json_in'"
}

func (format JSONFormat) FormatData(data []byte) []byte {
	buf := new(bytes.Buffer)
	_, err := buf.Write([]byte(JSONMagic))
	gplog.FatalOnError(err, "Failed to append magic to json data")
	err = binary.Write(buf, binary.LittleEndian, int32(len(data)))
	gplog.FatalOnError(err, "Failed to append length to json data")
	_, err = buf.Write(data)
	gplog.FatalOnError(err, "Failed to append json data")
	return buf.Bytes()
}
