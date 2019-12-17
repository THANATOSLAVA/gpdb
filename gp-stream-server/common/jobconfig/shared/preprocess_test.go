package shared_test

import (
	"bytes"
	"flag"
	"io/ioutil"
	"path/filepath"
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var update = flag.Bool("update", false, "update .golden file")

func TestConvertConfigMapping(t *testing.T) {
	cases := []struct {
		filename string
	}{
		{"gpload_mapping_convert"},
		{"gpload_mapping_convert_empty_line"},
		{"gpload_mapping_convert_no_mapping"},
		{"gpload_mapping_convert_empty_mapping"},
		{"gpload_mapping_convert_with_comment"},
	}
	for _, c := range cases {
		runPreprocessTest(t, c.filename)
	}
}

func runPreprocessTest(t *testing.T, filename string) {
	in := filepath.Join("../testdata", filename+".input")
	out := filepath.Join("../testdata", filename+".golden")
	input, err := ioutil.ReadFile(in)
	if nil != err {
		t.Error(err)
		return
	}
	expected, err := ioutil.ReadFile(out)
	if nil != err {
		t.Error(err)
		return
	}
	got, err := shared.ConvertConfigMapping(input)
	if nil != err {
		t.Error(err)
		return
	}
	if !bytes.Equal(expected, got) {
		if *update {
			if err := ioutil.WriteFile(out, got, 0666); err != nil {
				t.Error(err)
				return
			}
		}
		t.Errorf("(ConvertConfigMap got: %s) != %s (see %s.got)", in, out, out)
		if err := ioutil.WriteFile(out+".got", got, 0666); err != nil {
			t.Error(err)
		}
	}
}
