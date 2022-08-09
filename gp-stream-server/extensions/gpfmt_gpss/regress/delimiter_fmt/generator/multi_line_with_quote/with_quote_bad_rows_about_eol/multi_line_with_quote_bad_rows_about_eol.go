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
	f, err := os.Create("/tmp/multi_line_with_quote_bad_rows_about_eol.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	//escape := "|"
	quote := "&"

	_, err = f.Write(magicBuf.Bytes())
	check(err)

	var b bytes.Buffer

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	//b.WriteString(eol) lack eof

	//normal row
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	//b.WriteString(quote) incomplete row
	//b.WriteString(eol)

	//normal row
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(4))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(4))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(4))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(quote)
	b.WriteString(eol)
	b.WriteString(eol) //redundant eol

	//normal data
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(6))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(6))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(6))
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
