package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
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
	f, err := os.Create("/tmp/multi_line_with_quote_multi_columns_with_GBK.tbl")
	check(err)
	defer f.Close()

	delimiter := ";"
	eol := "*\n"
	quote := "&"
	//write data to file

	var b bytes.Buffer

	for i := 0; i < 2; i++ {
		b.WriteString(quote)
		b.WriteString("1")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("false")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("test")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("2")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("3")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("false")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("test")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("4")
		b.WriteString(quote)
		b.WriteString(eol)
	}

	_, err = f.Write(magicBuf.Bytes())
	check(err)
	//generate data
	// generate length bytes
	lengthBuf := new(bytes.Buffer)
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	fmt.Println(b.Len())
	fmt.Printf("data length= %d\n", b.Len())
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)
	encoding, _ := Utf8ToGbk(b.Bytes())
	_, err = f.Write(encoding)
	check(err)

	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
