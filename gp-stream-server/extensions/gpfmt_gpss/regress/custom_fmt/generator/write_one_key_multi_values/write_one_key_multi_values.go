package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/one_key_multi_values.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	var typeFlag uint16 = 3
	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(170))
	check(err)

	_, err = file.Write(headerBuf.Bytes())
	check(err)

	// write the segment header
	var keyComponentBuf bytes.Buffer
	keyComponentBuf.WriteString("UC")

	keyComponentBuf.WriteByte(0)
	keyComponentBuf.WriteByte(0)

	err = binary.Write(&keyComponentBuf, binary.LittleEndian, uint32(14))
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
	_, err = file.Write(lenBuf.Bytes())
	check(err)
	_, err = file.Write(keyMessageBuffer.Bytes())
	check(err)

	var valueComponentBuf bytes.Buffer
	valueComponentBuf.WriteString("UC")

	valueComponentBuf.WriteByte(0)
	valueComponentBuf.WriteByte(0)

	err = binary.Write(&valueComponentBuf, binary.LittleEndian, uint32(140))
	check(err)
	_, err = file.Write(valueComponentBuf.Bytes())
	check(err)
	for i := 0; i < 10; i++ {
		// write value message
		_, err = file.Write(lenBuf.Bytes())
		check(err)

		var valueMessageBuffer bytes.Buffer
		valueMessageBuffer.WriteString(fmt.Sprint("abcdefghi", i))
		_, err = file.Write(valueMessageBuffer.Bytes())
		check(err)
	}

	_ = file.Sync()

	var correctHeaderBuf bytes.Buffer
	correctHeaderBuf.WriteString("FK")
	err = binary.Write(&correctHeaderBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&correctHeaderBuf, binary.LittleEndian, uint32(44))
	check(err)

	var correctKeyComponentBuf bytes.Buffer
	correctKeyComponentBuf.WriteString("UC")

	correctKeyComponentBuf.WriteByte(0)
	correctKeyComponentBuf.WriteByte(0)

	err = binary.Write(&correctKeyComponentBuf, binary.LittleEndian, uint32(14))
	check(err)

	var correctValueComponentBuf bytes.Buffer
	correctValueComponentBuf.WriteString("UC")

	correctValueComponentBuf.WriteByte(0)
	correctValueComponentBuf.WriteByte(0)

	err = binary.Write(&correctValueComponentBuf, binary.LittleEndian, uint32(14))
	check(err)

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString("abcdefghij")
	for i := 1; i < 10; i++ {
		_, err = file.Write(correctHeaderBuf.Bytes())
		check(err)

		// write key component header
		_, err = file.Write(correctKeyComponentBuf.Bytes())
		check(err)

		// write key message
		_, err = file.Write(lenBuf.Bytes())
		check(err)
		_, err = file.Write(keyMessageBuffer.Bytes())
		check(err)

		// write value component header
		_, err = file.Write(correctValueComponentBuf.Bytes())
		check(err)

		// write value message
		_, err = file.Write(lenBuf.Bytes())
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
