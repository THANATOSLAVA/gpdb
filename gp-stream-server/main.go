package main

import (
	"fmt"
	"os"

	"github.com/greenplum-db/gpss/controller"

	_ "github.com/lib/pq"
)

func main() {
	if len(os.Args) <= 1 {
		fmt.Printf("Usage: %s [ListenAddr]:ListenPort\n", os.Args[0])
		return
	}
	controller.Run(os.Args[1])
}
