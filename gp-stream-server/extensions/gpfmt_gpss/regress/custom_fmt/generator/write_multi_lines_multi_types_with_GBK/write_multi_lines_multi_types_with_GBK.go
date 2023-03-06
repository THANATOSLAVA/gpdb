package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"golang.org/x/text/encoding/simplifiedchinese"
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
	file, err := os.Create("/tmp/multi_lines_multi_types_with_GBK.tbl")
	check(err)
	defer file.Close()

	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(1008))
	check(err)

	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")
	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(1000))
	check(err)

	var messageBuffer bytes.Buffer
	messageBuffer.WriteString("abc3.1476\n")

	for i := 0; i < 10; i++ {
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		_, err = file.Write(componentBuf.Bytes())
		check(err)

		// write 100 messages for each segment
		for j := 0; j < 100; j++ {
			messageEncoding, messageErr := simplifiedchinese.GBK.NewEncoder().Bytes(messageBuffer.Bytes())
			check(messageErr)
			_, err = file.Write(messageEncoding)
			check(err)
		}
	}
	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
