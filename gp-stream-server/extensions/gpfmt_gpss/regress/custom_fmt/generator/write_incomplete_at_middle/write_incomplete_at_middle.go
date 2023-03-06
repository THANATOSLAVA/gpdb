package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"os"
)

func main() {
	var typz string
	flag.StringVar(&typz, "type", "", "type should be key or value")
	flag.Parse()

	var typeFlag uint16
	if typz == "key" {
		typeFlag = 2
	} else if typz == "value" {
		typeFlag = 1
	} else {
		flag.PrintDefaults()
		os.Exit(1)
	}

	//create file
	file, err := os.Create("/tmp/incomplete_at_middle.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(1005))
	check(err)

	_, err = file.Write(headerBuf.Bytes())
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(997))
	check(err)

	_, err = file.Write(componentBuf.Bytes())
	check(err)

	// write 100 messages
	var messageBuffer bytes.Buffer
	messageBuffer.WriteString("abcdefghi\n")
	for i := 0; i < 49; i++ {
		_, err = file.Write(messageBuffer.Bytes())
		check(err)
	}

	var incompleteBuffer bytes.Buffer
	incompleteBuffer.WriteString("abcdef\n")
	_, err = file.Write(incompleteBuffer.Bytes())
	check(err)

	for i := 0; i < 50; i++ {
		_, err = file.Write(messageBuffer.Bytes())
		check(err)
	}
	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
