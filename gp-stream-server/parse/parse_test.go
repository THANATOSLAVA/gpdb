package parse

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseYaml(t *testing.T) {
	cases := []struct {
		filename string
	}{
		{"v1_source_kafka"},
		{"v2_source_file"},
		{"v2_source_kafka_with_avro_options"},
		{"v2_source_kafka_with_key"},
		{"v2_source_kafka_with_meta"},
		{"v2_source_file_with_meta"},
		{"v3_source_file"},
		{"v3_source_kafka_with_avro_options"},
		{"v3_source_kafka_with_meta"},
		{"v3_source_kafka_without_mode"},
	}
	for _, c := range cases {
		c.filename = "testdata/" + c.filename
		v1v2 := c.filename + ".yaml"
		v3 := c.filename + ".golden"
		testParse(t, v1v2, v3, nil)
	}
}

func TestParseYml(t *testing.T) {
	files, err := filepath.Glob("./testdata/*.yml")
	if nil != err {
		t.Error(err)
	}
	for _, fname := range files {
		v1v2 := fname
		v3 := strings.TrimRight(fname, "yml") + "golden"
		if fname == "testdata/simple_correct_with_properties.yml" {
			properties := make(map[string]string, 2)
			properties["row_limit"] = "25"
			testParse(t, v1v2, v3, properties)
		} else {
			testParse(t, v1v2, v3, nil)
		}
	}
}

func testParse(t *testing.T, yml, golden string, properties map[string]string) {
	pb0, err := OmniParseToPB(yml, properties)
	if nil != err {
		t.Error(err)
	}
	pb1, err := OmniParseToPB(golden, nil)
	if nil != err {
		t.Error(err)
	}
	got1 := fmt.Sprintf("%+v", pb0)
	got2 := fmt.Sprintf("%+v", pb1)
	if got1 != got2 {
		t.Errorf("case: %v\n %v\n != want:\n %v\n", yml, got1, got2)
	}
}
