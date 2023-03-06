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
	//create file
	file, err := os.Create("/tmp/multi_lines_key_value_delimited_with_GBK.tbl")
	check(err)
	defer file.Close()

	// write the chunk header
	var headerBuf bytes.Buffer
	headerBuf.WriteString("FK")

	err = binary.Write(&headerBuf, binary.LittleEndian, uint16(3))
	check(err)

	// write the key segment header
	var keyComponentBuf bytes.Buffer
	keyComponentBuf.WriteString("ED")
	keyComponentBuf.WriteByte(0)
	keyComponentBuf.WriteByte(0)

	//generate key data
	var keyBuffer bytes.Buffer
	keyBuffer.WriteString("1;3.14;你好")
	key, err := Utf8ToGbk(keyBuffer.Bytes())
	check(err)

	err = binary.Write(&keyComponentBuf, binary.LittleEndian, uint32(11))
	check(err)

	// write the value segment header
	var valueComponentBuf bytes.Buffer
	valueComponentBuf.WriteString("ED")
	valueComponentBuf.WriteByte(0)
	valueComponentBuf.WriteByte(0)

	//generate value data
	var valueBuffer bytes.Buffer
	valueBuffer.WriteString("0;2.71;世界")
	value, err := Utf8ToGbk(valueBuffer.Bytes())
	check(err)

	err = binary.Write(&valueComponentBuf, binary.LittleEndian, uint32(11))
	check(err)

	err = binary.Write(&headerBuf, binary.LittleEndian, uint32(11+8+11+8))
	check(err)

	for i := 0; i < 10; i++ {
		// write the header
		_, err = file.Write(headerBuf.Bytes())
		check(err)

		// write key data
		_, err = file.Write(keyComponentBuf.Bytes())
		check(err)

		_, err = file.Write(key)
		check(err)

		// write key data
		_, err = file.Write(valueComponentBuf.Bytes())
		check(err)

		_, err = file.Write(value)
		check(err)

		_ = file.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
