package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
	"io"
	"io/ioutil"
	"os"
)

const magic = "SJ"

func main() {
	args := os.Args
	isGBK := flag.Bool("isGBK", false, "using GBK")
	if len(args) < 3 {
		fmt.Printf("Usage: json_fmt <output_file.tbl> <input_json1> [input_json2...]\n")
		return
	}

	outputPath := args[1]
	f, err := os.Create(outputPath)
	defer func() {
		_ = f.Close()
	}()
	check(err)

	for _, inputPath := range args[2:] {
		json, err := ioutil.ReadFile(inputPath)
		check(err)
		if *isGBK {
			err = writeJsonWithGBK(f, json)
		} else {
			err = writeJson(f, json)
		}
		check(err)
	}

}

// See format doc at
// https://docs.google.com/document/d/1FNhahplcK8emlTrkAlegsZxtIF_DLMh2mu8KthXqtN8
// |MagicNo.(2 bytes)|Flag(2 bytes)|ContentLength(4 Bytes)|Content|
func writeJson(writer io.Writer, jsonData []byte) (err error) {
	// Magic header
	_, err = writer.Write([]byte(magic))
	if err != nil {
		return
	}
	// flag
	flagBuf := []byte{0, 0}
	_, err = writer.Write(flagBuf)
	if err != nil {
		return
	}
	// Content length
	// err = binary.Write(lengthBuf, binary.LittleEndian, int32(len(fileData)))
	err = binary.Write(writer, binary.LittleEndian, int32(len(jsonData)))
	if err != nil {
		return
	}
	// Write JSON content
	_, err = writer.Write(jsonData)
	if err != nil {
		return
	}
	return
}

func Utf8ToGbk(s []byte) ([]byte, error) {
	reader := transform.NewReader(bytes.NewReader(s), simplifiedchinese.GBK.NewEncoder())
	d, e := ioutil.ReadAll(reader)
	if e != nil {
		return nil, e
	}
	return d, nil
}

func writeJsonWithGBK(writer io.Writer, jsonData []byte) (err error) {
	// Magic header
	_, err = writer.Write([]byte(magic))
	if err != nil {
		return
	}
	// flag
	flagBuf := []byte{0, 0}
	_, err = writer.Write(flagBuf)
	if err != nil {
		return
	}
	// Content length
	// err = binary.Write(lengthBuf, binary.LittleEndian, int32(len(fileData)))
	err = binary.Write(writer, binary.LittleEndian, int32(len(jsonData)))
	if err != nil {
		return
	}
	// Write JSON content

	encoding, _ := Utf8ToGbk(jsonData)
	_, err = writer.Write(encoding)
	if err != nil {
		return
	}
	return
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
