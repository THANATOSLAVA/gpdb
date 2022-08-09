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
	f, err := os.Create("/tmp/multi_line_without_quote_bad_rows_about_escape.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	escape := "|"

	//some escape wrong
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	var b bytes.Buffer

	b.WriteString(escape) //escape nothing, this is permited in without_quote situation
	b.WriteString(fmt.Sprint(5))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(eol)

	b.WriteString(fmt.Sprint(5))
	b.WriteString(escape) //so the delimiter is invalid
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(eol)

	b.WriteString(fmt.Sprint(5))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(delimiter)
	b.WriteString(fmt.Sprint(5))
	b.WriteString(escape) // the eol is invalid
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
