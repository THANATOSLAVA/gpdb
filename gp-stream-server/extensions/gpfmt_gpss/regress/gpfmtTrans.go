package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
)

func main() {
	transFolder := "kafka_fmt/data/kafka*"
	transFile := "" //"kafka_fmt/data/kafka_key_binary.tbl"
	if transFolder != "" {
		matches, err := filepath.Glob(transFolder)
		check(err)
		fmt.Println(matches)
		for _, fileName := range matches {
			transJsonFile(fileName)
		}
		return
	}
	if transFile != "" {
		transJsonFile(transFile)
	}
}

var old_magic = []byte{'A', 'N', 'I', 'B'}
var new_magic = []byte{'I', 'B'}

func transJsonFile(fileName string) {
	fileData, err := ioutil.ReadFile(fileName)
	check(err)
	len := len(fileData)
	for i := 0; i < len-8; {
		if bytes.Compare(fileData[i:i+4], old_magic) != 0 {
			i += 1
			continue
		}
		fileData[i+0] = new_magic[0]
		fileData[i+1] = new_magic[1]
		fileData[i+2] = fileData[i+7] >> 6
		fileData[i+3] = 0
		fileData[i+7] = 0
		next := binary.LittleEndian.Uint32(fileData[i+4 : i+8])
		i = i + int(next) + 8
	}
	f, err := os.Create(fileName)
	check(err)
	_, err = f.Write(fileData)
	check(err)
	f.Sync()
	f.Close()
}

func check(e error) {
	if e != nil {
		panic(e)
	}
}
