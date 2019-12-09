package main

import (
	"flag"
	"fmt"

	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/spf13/cobra/doc"
)

var (
	gpssDir    string
	gpsscliDir string
	gpkafkaDir string
)

// generate documents automatically
func main() {
	flag.Parse()
	cmd.GetGpkafkaCmd().DisableAutoGenTag = true
	cmd.GetGpssCmd().DisableAutoGenTag = true
	cmd.GetGpsscliCmd().DisableAutoGenTag = true
	doc.GenMarkdownTree(cmd.GetGpssCmd(), gpssDir)
	fmt.Printf("generated gpss command document to %s\n", gpssDir)
	doc.GenMarkdownTree(cmd.GetGpsscliCmd(), gpsscliDir)
	fmt.Printf("generated gpsscli command document to %s\n", gpsscliDir)
	doc.GenMarkdownTree(cmd.GetGpkafkaCmd(), gpkafkaDir)
	fmt.Printf("generated gpkafka command document to %s\n", gpkafkaDir)
}

func init() {
	flag.StringVar(&gpssDir, "gpssdir", "./", "gpss doc directory")
	flag.StringVar(&gpsscliDir, "gpssclidir", "./", "gpsscli doc directory")
	flag.StringVar(&gpkafkaDir, "gpkafkadir", "./", "gpkafka doc directory")
}
