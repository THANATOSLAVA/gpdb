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
	//generate magic bytes
	var magicBuf bytes.Buffer
	magicBuf.WriteString("ED")
	magicBuf.WriteByte(0)
	magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("/tmp/single_delimiter_compatible.tbl")

	check(err)
	defer f.Close()
	//delimiter
	delimiter := ";"
	//write data to file

	for i := 0; i < 100; i++ {
		_, err = f.Write(magicBuf.Bytes())
		check(err)
		//generate data
		var b bytes.Buffer
		b.WriteString("123456")
		b.WriteString(delimiter)
		b.WriteString("ABCDEF")
		b.WriteString(delimiter)
		b.WriteString("abcdef")

		// generate length bytes
		lengthBuf := new(bytes.Buffer)
		err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
		check(err)
		_, err = f.Write(lengthBuf.Bytes())
		check(err)

		encoding, _ := Utf8ToGbk(b.Bytes())
		_, err = f.Write(encoding)
		check(err)
		_ = f.Sync()
	}
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
