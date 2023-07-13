package testutil_test

import (
	"fmt"
	"github.com/stretchr/testify/assert"
	"io/ioutil"
	"os"
	"path"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
)

func TestGetTestDataPathForHighLevel(t *testing.T) {
	testutil.ConsumerType = string(testutil.HighLevelConsumer)
	cases := []string{
		"end2end_kafka_merge_error_redirect_recover_v2.yml",
		"end2end_kafka_merge_error_redirect_recover.yml",
		"end2end_kafka_multiple_outputs_v2.yml",
	}
	for i, c := range cases {
		got := testutil.GetTestDataPath(c)
		expected := path.Join("/tmp", path.Base(c))
		if got != expected {
			t.Errorf("case %v got: %v != want: %v\n", i, got, expected)
		}
		jc, err := parse.OmniParseFileToJobConfig(got, nil)
		if nil != err {
			t.Errorf("case %v fail to parse converted file\n", i)
		}
		if nil == jc.ForeignSourceKafka {
			t.Errorf("case %v fail, the converted file is invalid kafka config\n", i)
		}
		if jc.ForeignSourceKafka.Properties == nil {
			t.Errorf("case %v fail, the converted file has no kafka properties\n", i)
		}
		prop := jc.ForeignSourceKafka.Properties
		if prop["group.id"] != "gpsse2e" {
			t.Errorf("case %v fail, the converted file has no group.id property\n", i)
		}
	}
}

func TestNewGpssConfig(t *testing.T) {
	reuse := true
	config := testutil.NewGpssConfig(reuse)
	if config.ReuseTables() != reuse {
		t.Errorf("new gpss config failed, got %v != want %v", config.ReuseTables(), reuse)
	}
	if config.ListenAddress.Port != 5000 || config.ListenAddress.Host != "127.0.0.1" {
		t.Errorf("invalid ListenAddress default value: %v", config.ListenAddress)
	}
	if config.Gpfdist.Host != "127.0.0.1" || config.Gpfdist.Port != common.DefaultGpfdistPort {
		t.Errorf("invalid gpfdist default value: %v", config.Gpfdist)
	}

	reuse = false
	config = testutil.NewGpssConfig(reuse)
	if config.ReuseTables() != reuse {
		t.Errorf("new gpss config failed, got %v != want %v", config.ReuseTables(), reuse)
	}
}

func TestReplaceAndCreateNewFile(t *testing.T) {
	cases := []struct {
		file string
		old  string
		new  string
	}{
		{"v3_simple_correct_file.yml", "tbl_1_column_text", "tbl_1_column_text_new"},
		{"not_exist.yml", "whatever", "whatever_new"},
	}

	testutil.ConsumerType = string(testutil.LegacyConsumer)
	for i, c := range cases {
		filePath := testutil.GetTestDataPath(c.file)
		result, err := testutil.ReplaceAndCreateNewFile(filePath, c.old, c.new)
		if err != nil && !os.IsNotExist(err) {
			t.Errorf("case %d failed, got error %v", i, err)
		}
		if err == nil && !checkReplaced(result, c.old, c.new) {
			t.Errorf("case %d failed, result %s is unexpected", i, result)
		}
	}
}

// checkReplaced check the replaced file, should include new string
func checkReplaced(file, old, new string) (hasNewString bool) {
	input, err := ioutil.ReadFile(file)
	if err != nil {
		return
	}

	lines := strings.Split(string(input), "\n")
	for _, line := range lines {
		if strings.Contains(line, new) {
			hasNewString = true
		}
	}

	return
}

func TestWriteDataToFile(t *testing.T) {
	filename := "/tmp/datafile"
	numLines := 10
	messages := make([]string, numLines)
	for i := 0; i < numLines; i++ {
		messages[i] = fmt.Sprintf("message %d", i)
	}
	testutil.WriteDataToFile(filename, messages)

	b, err := ioutil.ReadFile(filename)
	if err != nil {
		t.Errorf("ioutil.ReadFile failed")
	}

	s := string(b)
	pos := 0

	for i := 0; i < numLines-1; i++ {
		if s[pos:pos+9] != messages[i] {
			t.Errorf("the content read not match the content write")
		}
		pos += 9
		if s[pos] != '\n' {
			t.Errorf("there is not a LF after the record")
		}
		pos++
	}

	if s[pos:pos+9] != messages[numLines-1] {
		t.Errorf("the content read not match the content write")
	}

}

func TestWriteDataToFileWithNewLine(t *testing.T) {
	filename := "/tmp/datafile"
	numLines := 10
	messages := make([]string, numLines)
	for i := 0; i < numLines; i++ {
		messages[i] = fmt.Sprintf("message %d", i)
	}
	testutil.WriteDataToFileWithNewLine(filename, messages)

	b, err := ioutil.ReadFile(filename)
	if err != nil {
		t.Errorf("ioutil.ReadFile failed")
	}

	s := string(b)
	pos := 0

	for i := 0; i < numLines; i++ {
		if s[pos:pos+9] != messages[i] {
			t.Errorf("the content read not match the content write")
		}
		pos += 9
		if s[pos] != '\n' {
			t.Errorf("there is not a LF after the record")
		}
		pos++
	}
}

func TestSameFileIgnoreLineOrder(t *testing.T) {
	file1, file2 := "/tmp/test_same_file_ignore_line_order1", "/tmp/test_same_file_ignore_line_order2"
	defer func() {
		os.Remove(file1)
		os.Remove(file2)
	}()
	cases := []struct {
		linesOfFile1 []string
		linesOfFile2 []string
		same         bool
		sameFunc     func(string, string) (bool, error)
	}{
		{[]string{"a", "b"}, []string{"a", "b", "c"}, false, testutil.CsvLineEqual},
		{[]string{"a", "b", "c"}, []string{"a", "b", "c"}, true, testutil.CsvLineEqual},
		{[]string{"a", "b", "c"}, []string{"b", "a", "c"}, true, testutil.CsvLineEqual},
		{[]string{`{"a":1,"b":2}`, `{"c":3,"d":4}`, `{"e":5}`}, []string{`{"a":1,"b":2}`, `{"c":3,"d":4}`, `{"e":5}`}, true, testutil.JsonLineEqual},
		{[]string{`{"a":1,"b":2}`, `{"c":3,"d":4}`, `{"e":5}`}, []string{`{"e":5}`, `{"a":1,"b":2}`, `{"c":3,"d":4}`}, true, testutil.JsonLineEqual},
		{[]string{`{"a":1,"b":2}`, `{"d":4,"c":3}`, `{"e":5}`}, []string{`{"e":5}`, `{"a":1,"b":2}`, `{"c":3,"d":4}`}, true, testutil.JsonLineEqual},
		{[]string{`{"a":1,"b":2}`, `{"c":3,"d":4}`, `{"e":5}`}, []string{`{"a":1,"b":2}`, `{"c":3,"x":4}`, `{"e":5}`}, false, testutil.JsonLineEqual},
		{[]string{`{"a":1,"b":2}`, `{"c":3,"d":4}`, `{"e":5}`}, []string{`{"a":1,"b":2}`, `{"c":3,"d":4}`}, false, testutil.JsonLineEqual},
	}
	for _, c := range cases {
		testutil.WriteDataToFile(file1, c.linesOfFile1)
		testutil.WriteDataToFile(file2, c.linesOfFile2)
		same, err := testutil.SameFileIgnoreLineOrder(file1, file2, c.sameFunc)
		if err != nil {
			t.Errorf("error SameFileIgnoreLineOrder, err:%v", err)
			return
		}
		assert.True(t, same == c.same)
	}
}
