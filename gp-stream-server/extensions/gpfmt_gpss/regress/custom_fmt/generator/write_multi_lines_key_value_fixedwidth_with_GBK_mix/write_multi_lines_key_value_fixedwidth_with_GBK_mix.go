package main

import (
	"bytes"
	"encoding/binary"
	"os"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"io/ioutil"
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
	file, err := os.Create("/tmp/multi_lines_key_value_fixedwidth_chinese_with_GBK_mix.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(54))
	check(err)

	// write the segment header
	var componentBuf bytes.Buffer
	componentBuf.WriteString("UC")

	componentBuf.WriteByte(0)
	componentBuf.WriteByte(0)

	err = binary.Write(&componentBuf, binary.LittleEndian, uint32(19))
	check(err)

	var keyMessageBuffer bytes.Buffer
	keyMessageBuffer.WriteString("一A二B三C四D五E")

	var valueMessageBuffer bytes.Buffer
	valueMessageBuffer.WriteString("五E六D七C八B九A")

	var lenBuf bytes.Buffer
	lenBuf.WriteByte(20)
	lenBuf.WriteByte(01)
	lenBuf.WriteByte(01)
	lenBuf.WriteByte(01)

	headerEncoding, err := Utf8ToGbk(headerBuf.Bytes())
	check(err)

	componentEncoding, err := Utf8ToGbk(componentBuf.Bytes())
	check(err)

	lenEncoding, err := Utf8ToGbk(lenBuf.Bytes())
	check(err)

	keyMessageEncoding, err := Utf8ToGbk(keyMessageBuffer.Bytes())
	check(err)

	// write the segment's value header
	valueMessageEncoding, err := Utf8ToGbk(valueMessageBuffer.Bytes())
	check(err)

	for i := 0; i < 10; i++ {
		// write the chunk header
		_, err = file.Write(headerEncoding)
		check(err)

		// write the segment's key header
		_, err = file.Write(componentEncoding)
		check(err)

		_, err = file.Write(lenEncoding)
		check(err)

		_, err = file.Write(keyMessageEncoding)
		check(err)

		// write the segment's value header
		_, err = file.Write(componentEncoding)
		check(err)

		_, err = file.Write(lenEncoding)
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
