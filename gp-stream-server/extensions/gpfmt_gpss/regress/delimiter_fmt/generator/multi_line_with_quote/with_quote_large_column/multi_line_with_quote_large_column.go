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
	f, err := os.Create("/tmp/multi_line_with_quote_large_column.tbl")
	check(err)
	defer f.Close()

	delimiter := ";"
	eol := "*\n"
	quote := "&"
	//write data to file

	var a bytes.Buffer
	for j := 0; j < 1000; j++ {
		a.WriteString("abcdefghijklmnopqrstuvwxyz")
	}
	fmt.Println(a.Len())

	_, err = f.Write(magicBuf.Bytes())
	check(err)

	var b bytes.Buffer
	for i := 0; i < 100; i++ {
		//generate data
		b.WriteString(quote)
		b.WriteString(fmt.Sprint(i))
		b.WriteString(quote)
		b.WriteString(delimiter)
		b.WriteString(quote)
		b.WriteString("false")
		b.WriteString(quote)
		b.WriteString(delimiter)
		b.WriteString(quote)
		b.Write(a.Bytes())
		b.WriteString(quote)
		b.WriteString(eol)
	}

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
