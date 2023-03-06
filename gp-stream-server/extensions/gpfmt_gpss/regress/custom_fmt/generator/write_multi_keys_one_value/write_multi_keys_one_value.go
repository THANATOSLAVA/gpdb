package main

import (
	"bytes"
	"encoding/binary"
	"os"
)

func main() {
	//create file
	file, err := os.Create("/tmp/multi_keys_one_value.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var errorHeaderBuf bytes.Buffer
	errorHeaderBuf.WriteString("FK")

	var typeFlag uint16 = 3
	err = binary.Write(&errorHeaderBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&errorHeaderBuf, binary.LittleEndian, uint32(170))
	check(err)

	_, err = file.Write(errorHeaderBuf.Bytes())
	check(err)

	// write the segment header
	var errorKeyComponentBuf bytes.Buffer
	errorKeyComponentBuf.WriteString("UC")

	errorKeyComponentBuf.WriteByte(0)
	errorKeyComponentBuf.WriteByte(0)

	err = binary.Write(&errorKeyComponentBuf, binary.LittleEndian, uint32(140))
	check(err)

	_, err = file.Write(errorKeyComponentBuf.Bytes())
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

	for i := 0; i < 9; i++ {
		_, err = file.Write(lenBuf.Bytes())
		check(err)
		_, err = file.Write(keyMessageBuffer.Bytes())
		check(err)
	}

	var errorValueComponentBuf bytes.Buffer
	errorValueComponentBuf.WriteString("UC")

	errorValueComponentBuf.WriteByte(0)
	errorValueComponentBuf.WriteByte(0)

	err = binary.Write(&errorValueComponentBuf, binary.LittleEndian, uint32(14))
	check(err)
	_, err = file.Write(errorValueComponentBuf.Bytes())
	check(err)

	// write value message
	_, err = file.Write(lenBuf.Bytes())
	check(err)

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString("abcdefghij")
	_, err = file.Write(valueMessageBuffer.Bytes())
	check(err)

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
