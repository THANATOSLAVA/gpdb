package format

import "encoding/binary"

// ProtobufFormat is used for data API
type ProtobufFormat struct {
}

// NewProtobufFormat returns a empty ProtobufFormat
func NewProtobufFormat() *ProtobufFormat {
	return &ProtobufFormat{}
}

// GetFormat returns formatter name
func (pbf *ProtobufFormat) GetFormat() string {
	return "CUSTOM"
}

// GetFormatFunction returns formatter UDF name
func (pbf *ProtobufFormat) GetFormatFunction() string {
	return "protobuf_in"
}

// GetFormatOption returns formatter option strings
func (pbf *ProtobufFormat) GetFormatOption() []string {
	return []string{}
}

func protobufHeaderLength() int {
	return 8
}

func protobufHeader(data []byte, header []byte) {
	var customFormatMagic = 0x12345678
	binary.LittleEndian.PutUint32(header, uint32(customFormatMagic))
	binary.LittleEndian.PutUint32(header[4:], uint32(len(data)))
}

// FormatData adds protobuf header for input and writes it into FData
func (pbf *ProtobufFormat) FormatData(fpool *FPool, input []byte) (fdata *FData, err error) {
	if nil == fpool {
		return nil, ErrFPoolIsNil
	}
	fdata = fpool.Get()
	len := protobufHeaderLength()
	header := make([]byte, len)
	protobufHeader(input, header)
	fdata.Write(header).Write(input)

	return
}
