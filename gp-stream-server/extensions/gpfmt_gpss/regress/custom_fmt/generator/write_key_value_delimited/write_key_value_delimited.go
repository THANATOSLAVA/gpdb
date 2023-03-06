package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/key_value_delimited.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	//options
	delimiter := ";"

	// write the key segment header
	var keyComponentBuf bytes.Buffer
	keyComponentBuf.WriteString("ED")
	keyComponentBuf.WriteByte(0)
	keyComponentBuf.WriteByte(0)

	//generate key data
	var keyBuffer bytes.Buffer
	keyBuffer.WriteString(fmt.Sprint(1))
	keyBuffer.WriteString(delimiter)
	keyBuffer.WriteString(fmt.Sprint(3.14))
	keyBuffer.WriteString(delimiter)
	keyBuffer.WriteString("message")

	err = binary.Write(&keyComponentBuf, binary.LittleEndian, uint32(keyBuffer.Len()))
	check(err)

	// write the value segment header
	var valueComponentBuf bytes.Buffer
	valueComponentBuf.WriteString("ED")
	valueComponentBuf.WriteByte(0)
	valueComponentBuf.WriteByte(0)

	//generate value data
	var valueBuffer bytes.Buffer
	valueBuffer.WriteString(fmt.Sprint(0))
	valueBuffer.WriteString(delimiter)
	valueBuffer.WriteString(fmt.Sprint(2.71))
	valueBuffer.WriteString(delimiter)
	valueBuffer.WriteString("Hello")

	err = binary.Write(&valueComponentBuf, binary.LittleEndian, uint32(valueBuffer.Len()))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(keyBuffer.Len()+8+valueBuffer.Len()+8))
	check(err)

	// write the header
	_, err = file.Write(headerBuf.Bytes())
	check(err)

	// write key data
	_, err = file.Write(keyComponentBuf.Bytes())
	check(err)

	_, err = file.Write(keyBuffer.Bytes())
	check(err)

	// write key data
	_, err = file.Write(valueComponentBuf.Bytes())
	check(err)

	_, err = file.Write(valueBuffer.Bytes())
	check(err)

	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
