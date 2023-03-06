package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"os"

	"io/ioutil"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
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
	file, err := os.Create("/tmp/write_multi_lines_multi_segments_with_GBK.tbl")
	check(err)
	defer file.Close()

	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, typeFlag)
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(1308))
	check(err)

	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(1300))
	check(err)

	var messageBuffer bytes.Buffer
	messageBuffer.WriteString("一二三四五六\n")

	for i := 0; i < 10; i++ {
		// write the chunk header
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		// write the component header
		_, err = file.Write(componentBuf.Bytes())
		check(err)

		// write 100 messages for each component
		for j := 0; j < 100; j++ {
			messageEncoding, err := Utf8ToGbk(messageBuffer.Bytes())
			check(err)
			_, err = file.Write(messageEncoding)
			check(err)
		}
	}
	_ = file.Sync()
}

func Utf8ToGbk(s []byte) ([]byte, error) {
	reader := transform.NewReader(bytes.NewReader(s), simplifiedchinese.GBK.NewEncoder())
	d, e := ioutil.ReadAll(reader)
	if e != nil {
		return nil, e
	}
	return d, nil
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
