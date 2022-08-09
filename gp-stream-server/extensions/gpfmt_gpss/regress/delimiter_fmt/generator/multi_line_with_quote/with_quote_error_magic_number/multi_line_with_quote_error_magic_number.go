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
	magicBuf.WriteString("ILYD")
	//magicBuf.WriteByte(0)
	//magicBuf.WriteByte(0)
	//create file
	f, err := os.Create("/tmp/multi_line_with_quote_error_magic_number.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	escape := "|"
	quote := "&"
	//write data to file

	fmt.Println("maginc buffer %u", magicBuf.Bytes())
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	//generate data
	var b bytes.Buffer

	//normal data
	b.WriteString(quote)
	b.WriteString("111")
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("111")
	b.WriteString(quote)
	b.WriteString(eol)

	//2*n +1 escape + quote + (delimiter or eol) in column
	b.WriteString(quote)
	b.WriteString("222")
	for i := 0; i < 5; i++ {
		b.WriteString(escape)
	}
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("222")
	for i := 0; i < 5; i++ {
		b.WriteString(escape)
	}
	b.WriteString(quote)
	b.WriteString(eol)
	b.WriteString(quote)
	b.WriteString(eol)

	//2*n escape + quote + eol in column
	b.WriteString(quote)
	b.WriteString("333")
	for i := 0; i < 4; i++ {
		b.WriteString(escape)
	}
	b.WriteString(quote)
	b.WriteString(delimiter)
	b.WriteString(quote)
	b.WriteString("333")
	for i := 0; i < 4; i++ {
		b.WriteString(escape)
	}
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
