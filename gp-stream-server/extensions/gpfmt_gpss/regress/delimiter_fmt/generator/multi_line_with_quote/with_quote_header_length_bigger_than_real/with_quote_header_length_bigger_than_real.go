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
	f, err := os.Create("/tmp/with_quote_header_length_bigger_than_real.tbl")
	check(err)
	defer f.Close()
	//options
	delimiter := ";"
	eol := "*\n"
	quote := "&"
	escape := "|"
	//write data to file

	fmt.Println("maginc buffer %u", magicBuf.Bytes())
	_, err = f.Write(magicBuf.Bytes())
	check(err)

	//generate data
	var b bytes.Buffer

	for i := 0; i < 3; i++ {
		b.WriteString(quote)
		b.WriteString("true")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString(fmt.Sprint(4.33))
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("1/8/1999")
		b.WriteString(quote)
		b.WriteString(delimiter)

		b.WriteString(quote)
		b.WriteString("222")
		for i := 0; i < 5; i++ {
			b.WriteString(escape)
		}
		b.WriteString(quote)
		b.WriteString(delimiter)
		b.WriteString(quote)

		b.WriteString(eol)
	}

	// generate length bytes
	lengthBuf := new(bytes.Buffer)
	//real length is 117, but we write 130
	//we have consumed 3 tuples, and treat the head part of next block as a new line.
	//this will trigger some format error
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(130))
	check(err)
	_, err = f.Write(lengthBuf.Bytes())
	check(err)

	_, err = f.Write(b.Bytes())
	fmt.Printf("len %d", b.Len())
	fmt.Printf("data %v=\n", b.Bytes())
	check(err)

	//another block
	_, err = f.Write(magicBuf.Bytes())
	check(err)
	lengthBuf.Reset()
	err = binary.Write(lengthBuf, binary.LittleEndian, int32(b.Len()))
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
