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
	f, err := os.Create("/tmp/multi_line_with_quote_bad_rows_about_quote.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	quote := "&"

	_, err = f.Write(magicBuf.Bytes())
	check(err)

	//some quote wrong
	var b bytes.Buffer

	//b.WriteString(quote) lack quote
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	//b.WriteString(quote) lack quote
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	//b.WriteString(quote) lack quote
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	//b.WriteString(quote) lack quote
	b.WriteString(eol)

	//normal data, the former row finding 'quote + eol' will found this row's
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(quote) //redundant quote
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(quote) //redundant quote
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(quote) //redundant quote
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(eol)

	b.WriteString(quote)
	b.WriteString(fmt.Sprint(1))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(2))
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(fmt.Sprint(3))
	b.WriteString(quote)
	b.WriteString(quote) //redundant quote
	b.WriteString(eol)

	// generate length bytes
	lengthBuf := new(bytes.Buffer)
	fmt.Println(b.Len())
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	check(err)
	fmt.Println(lengthBuf.Bytes())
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
