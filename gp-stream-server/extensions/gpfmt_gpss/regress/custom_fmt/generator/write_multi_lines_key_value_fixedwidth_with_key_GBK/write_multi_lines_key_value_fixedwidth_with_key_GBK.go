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
	file, err := os.Create("/tmp/multi_lines_key_value_fixedwidth_key_with_GBK.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(48))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")
	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(16))
	check(err)

	key := "一二三四五六"
	value := "123456654321"
	var keyLenBuf bytes.Buffer
	keyLenBuf.WriteByte(18)
	keyLenBuf.WriteByte(01)
	keyLenBuf.WriteByte(01)
	keyLenBuf.WriteByte(01)

	var valueLenBuf bytes.Buffer
	valueLenBuf.WriteByte(12)
	valueLenBuf.WriteByte(01)
	valueLenBuf.WriteByte(01)
	valueLenBuf.WriteByte(01)

	var keyMessageBuffer bytes.Buffer
	keyMessageBuffer.WriteString(key)

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString(value)

	headerEncoding, err := Utf8ToGbk(headerBuf.Bytes())
	check(err)

	componentEncoding, err := Utf8ToGbk(componentBuf.Bytes())
	check(err)

	keyLenEncoding, err := Utf8ToGbk(keyLenBuf.Bytes())
	check(err)

	keyMessageEncoding, err := Utf8ToGbk(keyMessageBuffer.Bytes())
	check(err)

	valueLenEncoding, err := Utf8ToGbk(valueLenBuf.Bytes())
	check(err)

	valueMessageEncoding, err := Utf8ToGbk(valueMessageBuffer.Bytes())
	check(err)

	for i := 0; i < 10; i++ {
		// write the chunk header
		_, err = file.Write(headerEncoding)
		check(err)

		// write the segment's key header
		_, err = file.Write(componentEncoding)
		check(err)

		_, err = file.Write(keyLenEncoding)
		check(err)

		_, err = file.Write(keyMessageEncoding)
		check(err)

		// write the segment's value header
		_, err = file.Write(componentEncoding)
		check(err)

		_, err = file.Write(valueLenEncoding)
		check(err)

		_, err = file.Write(valueMessageEncoding)
		check(err)

		_ = file.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
