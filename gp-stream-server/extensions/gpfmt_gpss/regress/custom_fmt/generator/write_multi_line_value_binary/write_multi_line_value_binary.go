package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/multi_line_value_binary.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(1))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(10))
	check(err)

	// generate length bytes
	lengthBuf := new(bytes.Buffer)
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(2))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("IB")
	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(2))
	check(err)

	for i := 0; i < 10; i++ {
		// write the header
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		// write value data
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		//generate data
		var b bytes.Buffer
		b.WriteString(fmt.Sprint(i))
		b.WriteByte('\x01')

		_, err = file.Write(b.Bytes())
		check(err)
	}

	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
