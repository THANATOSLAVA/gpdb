package main

import (
	"bytes"
	"encoding/binary"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/key_value_fixedwidth.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(36))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(10))
	check(err)

	var keyMessageBuffer bytes.Buffer
	keyMessageBuffer.WriteString("abcdefghi\n")

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString("123456789\n")

	for i := 0; i < 10; i++ {
		// write the chunk header
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		// write the segment's key header
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		_, err = file.Write(keyMessageBuffer.Bytes())
		check(err)

		// write the segment's value header
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		_, err = file.Write(valueMessageBuffer.Bytes())
		check(err)
	}
	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
