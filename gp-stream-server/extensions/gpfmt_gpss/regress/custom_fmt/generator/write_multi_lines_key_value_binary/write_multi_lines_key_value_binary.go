package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/multi_lines_key_value_binary.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(20))
	check(err)

	for i := 0; i < 10; i++ {
		// write the header
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i))
		b.WriteByte('\x01')

		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)

		// write the segment header
		var componentBuf bytes.Buffer
		componentBuf.WriteString("IB")
		componentBuf.WriteByte(0)
		componentBuf.WriteByte(0)

		err = binary.Write(&componentBuf, binary.LittleEndian, uint32(b.Len()))
		check(err)

		// write key data
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		_, err = file.Write(b.Bytes())
		check(err)

		// write value data
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		_, err = file.Write(b.Bytes())
		check(err)

		_ = file.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
