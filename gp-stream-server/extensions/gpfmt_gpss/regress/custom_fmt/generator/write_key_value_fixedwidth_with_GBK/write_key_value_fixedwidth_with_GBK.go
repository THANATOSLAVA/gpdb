package main

import (
	"bytes"
	"encoding/binary"
	"os"

	"io/ioutil"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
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
	//create file
	file, err := os.Create("/tmp/key_value_fixedwidth_with_GBK.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(56))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(20))
	check(err)

	var lenBuf bytes.Buffer
	lenBuf.WriteByte(16)
	lenBuf.WriteByte(01)
	lenBuf.WriteByte(01)
	lenBuf.WriteByte(01)
	var keyMessageBuffer bytes.Buffer
	keyMessageBuffer.WriteString("1234567887654321")

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString("8765432112345678")

	// write the chunk header
	headerEncoding, err := Utf8ToGbk(headerBuf.Bytes())
	check(err)
	_, err = file.Write(headerEncoding)
	check(err)

	// write the segment's key header
	componentEncoding, err := Utf8ToGbk(componentBuf.Bytes())
	check(err)
	_, err = file.Write(componentEncoding)
	check(err)

	_, err = file.Write(lenBuf.Bytes())
	check(err)
	keyMessageEncoding, err := Utf8ToGbk(keyMessageBuffer.Bytes())
	check(err)
	_, err = file.Write(keyMessageEncoding)
	check(err)

	// write the segment's value header
	_, err = file.Write(componentEncoding)
	check(err)

	_, err = file.Write(lenBuf.Bytes())
	check(err)
	valueMessageEncoding, err := Utf8ToGbk(valueMessageBuffer.Bytes())
	check(err)
	_, err = file.Write(valueMessageEncoding)
	check(err)
	_ = file.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
