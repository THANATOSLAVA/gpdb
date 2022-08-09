package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
)

func main() {
	//generate magic bytes
	//var magic int32 = 0x21345678
	var magicBuf bytes.Buffer
	magicBuf.WriteString("ED")
	magicBuf.WriteByte(0)
	magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("/tmp/multi_line_with_quote_column_mismatch.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	quote := "&"
	//write data to file

	fmt.Println("maginc buffer %u", magicBuf.Bytes())
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	//generate data
	var b bytes.Buffer

	//normal data
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(111))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(111))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(111))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(222))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(222))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(222))
	b.WriteString(quote)
	b.WriteString(eol)

	// generate length bytes
	lengthBuf := new(bytes.Buffer)
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	_ = f.Sync()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
