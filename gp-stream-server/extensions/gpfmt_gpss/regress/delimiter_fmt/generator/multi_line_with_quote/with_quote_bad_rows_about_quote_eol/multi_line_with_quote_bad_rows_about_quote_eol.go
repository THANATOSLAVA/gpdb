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
	f, err := os.Create("/tmp/multi_line_with_quote_bad_rows_about_quote_eol.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";;;"
	eol := "***\n"
	quote := "&"

	_, err = f.Write(magicBuf.Bytes())
	check(err)

	//quote+eol is not in the end of line
	var b bytes.Buffer

	b.WriteString(quote)
	b.WriteString(eol) //the first column data is eol
	b.WriteString("111")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("111")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("111")
	b.WriteString(quote)
	b.WriteString(eol) //normal line eol, we can find a whole line

	b.WriteString(quote)
	b.WriteString("222")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol) //eol in column that not the first
	b.WriteString("222")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("222")
	b.WriteString(quote)
	b.WriteString(eol) //normal line eol, we can find a whole line

	b.WriteString(quote)
	b.WriteString("333")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol) //bad rows, eol is after the left quote, and this is not a whole line

	//this normal line should be read normally
	b.WriteString(quote)
	b.WriteString("444")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("444") //we can't find a eol here
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("444")
	b.WriteString(quote)
	b.WriteString(eol) //normal line eol, we can find a whole line

	b.WriteString(quote)
	b.WriteString("555")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol) //bad rows, but we can find a whole line with next line data.

	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol)   // so the former line will use this eol as its eol...
	b.WriteString(quote) // the left part will be bad data
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("666")
	b.WriteString(quote)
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

	/****************************************************************************************************************/
	//we need another header to check some test cases that we don't have enough space that contain delimiter or eol
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	b.Reset()

	//we can't find the right quote in second column until the end of buffer
	b.WriteString(quote)
	b.WriteString("777")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol)
	b.WriteString("777") // can't find the right quote, gpfmt_delimiter.c:271

	// generate length bytes
	lengthBuf = new(bytes.Buffer)
	fmt.Println(b.Len())
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	check(err)
	fmt.Println(lengthBuf.Bytes())
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	/****************************************************************************************************************/
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	b.Reset()

	//there is no enough space for delimiter
	b.WriteString(quote)
	b.WriteString("888")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol)
	b.WriteString(quote)
	b.WriteString("88") // delimiter `;;;`, but here only two char, gpfmt_delimiter.c:297

	// generate length bytes
	lengthBuf = new(bytes.Buffer)
	fmt.Println(b.Len())
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	check(err)
	fmt.Println(lengthBuf.Bytes())
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	/****************************************************************************************************************/
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	b.Reset()

	//there is no enough space for eol
	b.WriteString(quote)
	b.WriteString("999")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(eol)
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("999")
	b.WriteString(quote)
	b.WriteString("99") // eol `***\n`, but here only two char, gpfmt_delimiter.c:307

	// generate length bytes
	lengthBuf = new(bytes.Buffer)
	fmt.Println(b.Len())
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
	check(err)
	fmt.Println(lengthBuf.Bytes())
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	_, err = f.Write(b.Bytes())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
