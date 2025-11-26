package main

import (
	"flag"
	"fmt"

	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/cmd/cli"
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
	cli.GetGpsscliCmd().DisableAutoGenTag = true
	if err := doc.GenMarkdownTree(cmd.GetGpssCmd(), gpssDir); err != nil {
		fmt.Printf("failed to generate markdown tree for gpss")
		return
	}
	fmt.Printf("generated gpss command document to %s\n", gpssDir)
	if err := doc.GenMarkdownTree(cli.GetGpsscliCmd(), gpsscliDir); err != nil {
		fmt.Printf("failed to generate markdown tree for gpsscli")
		return
	}
	fmt.Printf("generated gpsscli command document to %s\n", gpsscliDir)
	if err := doc.GenMarkdownTree(cmd.GetGpkafkaCmd(), gpkafkaDir); err != nil {
		fmt.Printf("failed to generate markdown tree for gpkafka")
		return
	}
	fmt.Printf("generated gpkafka command document to %s\n", gpkafkaDir)
}

func init() {
	flag.StringVar(&gpssDir, "gpssdir", "./", "gpss doc directory")
	flag.StringVar(&gpsscliDir, "gpssclidir", "./", "gpsscli doc directory")
	flag.StringVar(&gpkafkaDir, "gpkafkadir", "./", "gpkafka doc directory")
}
