package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/multi_keys_multi_values.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	var typeFlag uint16 = 3
	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(296))
	check(err)

	_, err = file.Write(headerBuf.Bytes())
	check(err)

	// write the segment header
	var keyComponentBuf bytes.Buffer
	keyComponentBuf.WriteString("UC")

	keyComponentBuf.WriteByte(0)
	keyComponentBuf.WriteByte(0)

	err = binary.Write(&keyComponentBuf, binary.LittleEndian, uint32(140))
	check(err)

	_, err = file.Write(keyComponentBuf.Bytes())
	check(err)

	var lenBuf bytes.Buffer
	lenBuf.WriteByte(10)
	lenBuf.WriteByte(0)
	lenBuf.WriteByte(0)
	lenBuf.WriteByte(0)
	var keyMessageBuffer bytes.Buffer
	keyMessageBuffer.WriteString("0123456789")

	// write key message
	for i := 0; i < 10; i++ {
		_, err = file.Write(lenBuf.Bytes())
		check(err)
		_, err = file.Write(keyMessageBuffer.Bytes())
		check(err)
	}

	var valueComponentBuf bytes.Buffer
	valueComponentBuf.WriteString("UC")

	valueComponentBuf.WriteByte(0)
	valueComponentBuf.WriteByte(0)

	err = binary.Write(&valueComponentBuf, binary.LittleEndian, uint32(140))
	check(err)
	_, err = file.Write(valueComponentBuf.Bytes())
	check(err)

	// write value message
	for i := 0; i < 10; i++ {
		_, err = file.Write(lenBuf.Bytes())
		check(err)

		var valueMessageBuffer bytes.Buffer
		valueMessageBuffer.WriteString(fmt.Sprint("abcdefghi", i))
		_, err = file.Write(valueMessageBuffer.Bytes())
		check(err)
	}

	var header bytes.Buffer
	header.WriteString("FK")

	err = binary.Write(&header, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&header, binary.LittleEndian, uint32(44))
	check(err)

	for i := 1; i < 10; i++ {
		_, err = file.Write(header.Bytes())
		check(err)

		var keyComponentBuf bytes.Buffer
		keyComponentBuf.WriteString("UC")

		keyComponentBuf.WriteByte(0)
		keyComponentBuf.WriteByte(0)

		err = binary.Write(&keyComponentBuf, binary.LittleEndian, uint32(14))
		check(err)

		_, err = file.Write(keyComponentBuf.Bytes())
		check(err)

		// write key message
		_, err = file.Write(lenBuf.Bytes())
		check(err)
		_, err = file.Write(keyMessageBuffer.Bytes())
		check(err)

		var valueComponentBuf bytes.Buffer
		valueComponentBuf.WriteString("UC")

		valueComponentBuf.WriteByte(0)
		valueComponentBuf.WriteByte(0)

		err = binary.Write(&valueComponentBuf, binary.LittleEndian, uint32(14))
		check(err)
		_, err = file.Write(valueComponentBuf.Bytes())
		check(err)

		// write value message
		_, err = file.Write(lenBuf.Bytes())
		check(err)

		var valueMessageBuffer bytes.Buffer
		valueMessageBuffer.WriteString(fmt.Sprint("abcdefghi", i))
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
