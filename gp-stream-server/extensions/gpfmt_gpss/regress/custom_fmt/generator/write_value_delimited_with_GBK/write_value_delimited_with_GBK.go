package main

import (
	"bytes"
	"encoding/binary"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"io/ioutil"
	"os"
)

func Utf8ToGbk(s []byte) ([]byte, error) {
	reader := transform.NewReader(bytes.NewReader(s), simplifiedchinese.GBK.NewEncoder())
	d, e := ioutil.ReadAll(reader)
	if e != nil {
		return nil, e
	}
	return d, nil
}

func main() {
	file, err := os.Create("/tmp/value_delimited_with_GBK.tbl")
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

	//generate data
	var fieldsBuffer bytes.Buffer
	fieldsBuffer.WriteString("一二三;四五六;七八九")
	fields, err := Utf8ToGbk(fieldsBuffer.Bytes())
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(3*3*2+2+8))
	check(err)

	// write the header
	_, err = file.Write(headerBuf.Bytes())
	check(err)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(3*3*2+2))
	check(err)

	// write key data
	_, err = file.Write(componentBuf.Bytes())
	check(err)

	_, err = file.Write(fields)
	check(err)

	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
