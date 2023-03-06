package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/value_delimited.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(1))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("ED")
	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	//options
	delimiter := ";"

	//generate data
	var b bytes.Buffer
	b.WriteString(fmt.Sprint(1))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(3.14))
	b.WriteString(delimiter)
	b.WriteString("message")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(b.Len()+8))
	check(err)

	// write the header
	_, err = file.Write(headerBuf.Bytes())
	check(err)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(b.Len()))
	check(err)

	// write key data
	_, err = file.Write(componentBuf.Bytes())
	check(err)

	_, err = file.Write(b.Bytes())
	check(err)

	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
