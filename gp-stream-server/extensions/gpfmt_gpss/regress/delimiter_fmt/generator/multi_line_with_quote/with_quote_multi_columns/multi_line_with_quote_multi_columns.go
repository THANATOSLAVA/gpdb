package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//generate magic bytes
	var magicBuf bytes.Buffer
	magicBuf.WriteString("ED")
	magicBuf.WriteByte(0)
	magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("/tmp/multi_line_with_quote_multi_columns.tbl")
	check(err)
	defer f.Close()

	delimiter := ";"
	eol := "*\n"
	quote := "&"
	//write data to file

	var b bytes.Buffer

	for i := 0; i < 2; i++ {
		for j := 0; j < 1; j++ {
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
		}
		for j := 0; j < 249; j++ {
			b.WriteString(delimiter)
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
		}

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
	_, err = f.Write(b.Bytes())
	check(err)

	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
