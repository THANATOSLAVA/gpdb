// +build gpkafkaload

package main

import (
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/greenplum-db/gpss/kafkaload"
)

var config *string

func init() {
	config = flag.String("kafka-args", "", "")
}

func TestEntry(t *testing.T) {
	os.Args = []string{"gpkafkaload", *config}
	entry()
	fmt.Printf("kafkaload.ErrCode: %v\n", kafkaload.ErrCode)
}
