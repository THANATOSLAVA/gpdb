package main

import (
	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"
	"text/tabwriter"
)

// FIXME(cover the codes in command_progress)
// this test codes don't cover the origin logic except several variables

var update = flag.Bool("update", false, "update .golden files")

// To checking the padding tab number of the golden file, please use vim tool:
// 1. open the golden file with vim at switch to command mode
// 2. set listchars :  set listchars=eol:¬,tab:>·,trail:~,extends:>,precedes:<,space:␣
// 3. enable list: set list
// You would see the following display:
//
// StartTime>······>·······>·······EndTime>>·······>·······>·······MsgNum>·>·······MsgSize>>·······InsertedRecords>RejectedRecords¬
// 2019-09-26T08:55:15.441267Z>····2019-09-26T08:55:17.440407Z>····333␣␣␣␣␣␣␣>·····2244␣␣␣␣␣␣␣␣␣␣␣>300␣␣␣␣␣␣␣>·····33␣␣␣␣␣␣␣␣^M¬
// 2019-09-26T08:55:15.441267Z>····2019-09-26T08:55:17.440407Z>····3333333333>·····224422442244>···300>····>·······33¬
//
// Now we could count the tab number for each line
// more details, please refer https://stackoverflow.com/questions/1675688/make-vim-show-all-white-spaces-as-a-character

func updateGoldenFile(t *testing.T, goldenFile string, rawHeaderLineFormat, rawDataLineFormat string,
	formatPrint func(writer io.Writer, formatter string)) {
	f1, err := os.OpenFile(goldenFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		t.Errorf("open file %s error: %v", goldenFile, err)
	}
	defer f1.Close()
	w1 := bufio.NewWriter(f1)
	defer w1.Flush()
	writer := tabwriter.NewWriter(w1, 0, 8, 1, '\t', tabwriter.AlignRight)
	defer writer.Flush()
	fmt.Fprintln(writer, rawHeaderLineFormat)
	formatPrint(writer, rawDataLineFormat)
}

func generateTargetFile(t *testing.T, targetFile string, headerLineFormat, dataLineFormat string,
	formatPrint func(writer io.Writer, formatter string)) {
	f2, err := os.OpenFile(targetFile, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0666)
	if err != nil {
		t.Errorf("open file %s error: %v", targetFile, err)
	}
	defer f2.Close()
	w2 := bufio.NewWriter(f2)
	defer w2.Flush()

	fmt.Fprintln(w2, headerLineFormat)
	formatPrint(w2, dataLineFormat)
}

func compare2Files(t *testing.T, goldenFile string, targetFile string) {
	f1, err1 := ioutil.ReadFile(goldenFile)
	if err1 != nil {
		t.Fatalf("read %s error %v", goldenFile, err1)
	}
	f2, err2 := ioutil.ReadFile(targetFile)
	if err2 != nil {
		t.Fatalf("read %s error %v", targetFile, err2)
	}
	if !bytes.Equal(f1, f2) {
		t.Errorf("file %v diff from file %v", goldenFile, targetFile)
		t.Fail()
	}
}

func progressDisplayChecker(t *testing.T, rawHeaderLineFormat, rawDataLineFormat,
	headerLineFormat, dataLineFormat string,
	formatPrint func(writer io.Writer, formatter string)) {
	goldenFile := filepath.Join("testdata", t.Name()+".golden")
	targetFile := filepath.Join("testdata", t.Name()+".output")
	defer func() {
		compare2Files(t, goldenFile, targetFile)
		os.Remove(targetFile)
	}()

	if *update {
		updateGoldenFile(t, goldenFile, rawHeaderLineFormat, rawDataLineFormat, formatPrint)
	}
	generateTargetFile(t, targetFile, headerLineFormat, dataLineFormat, formatPrint)
}

func TestProgressDisplayForNoPartition(t *testing.T) {
	start := "2019-09-26T08:55:15.441267Z"
	end := "2019-09-26T08:55:17.440407Z"
	var inputData = []struct {
		StartTime    string `width:0`
		EndTime      string `width:0`
		MsgNum       int    `width:10`
		MsgSize      int    `width:15`
		InsertedRecs int    `width:10`
		RejectedRecs int    `width:10`
	}{
		{start, end, 333, 2244, 300, 33},
		{start, end, 3333333333, 224422442244, 10000000, 20000000},
	}

	progressDisplayChecker(t, noParRawHeaderLineFormat, noParRawDataLineFormat, noParHeaderLineFormat, noParDataLineFormat,
		func(writer io.Writer, formatter string) {
			for _, item := range inputData {
				dataLine := fmt.Sprintf(formatter, item.StartTime, item.EndTime, item.MsgNum, item.MsgSize, item.InsertedRecs, item.RejectedRecs)
				fmt.Fprintln(writer, dataLine)
			}
		})
}

func TestProgressDisplayForPartition(t *testing.T) {
	start := "2019-09-26T08:55:15.441267Z"
	end := "2019-09-26T08:55:17.440407Z"
	var inputData = []struct {
		PartitionID int    `width:5`
		StartTime   string `width:0`
		EndTime     string `width:0`
		BeginOffset int    `width:12`
		EndOffset   int    `width:12`
		MsgSize     int    `width:15`
	}{
		{0, start, end, 555491, 100491, 329768},
		{1, start, end, 94793, 108801, 435747},
	}
	progressDisplayChecker(t, withParRawHeaderLineFormat, withParRawDataLineFormat, withParHeaderLineFormat, withParDataLineFormat,
		func(writer io.Writer, formatter string) {
			for _, item := range inputData {
				dataLine := fmt.Sprintf(formatter, item.PartitionID, item.StartTime, item.EndTime, item.BeginOffset, item.EndOffset, item.MsgSize)
				fmt.Fprintln(writer, dataLine)
			}
		})
}
