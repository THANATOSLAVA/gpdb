package parse

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/stretchr/testify/assert"
)

var update = flag.Bool("update", false, "update .golden file")

func TestConvert(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssConfigTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
	cases := []struct {
		filename string
	}{
		{"v1_source_kafka"},
		{"v1_without_error_limit"},
		{"v2_source_file"},
		{"v2_without_error_limit"},
		{"v2_source_kafka_with_avro_options"},
		{"v2_source_kafka_with_avro_options_ss"},
		{"v2_source_kafka_with_key"},
		{"v2_source_kafka_with_idle_duration"},
		{"v2_source_consistency_at_least"},
		{"v2_source_kafka_with_meta"},
		{"v2_source_kafka_with_partial_partitions"},
		{"v2_source_kafka_custom_format"},
		{"v2_source_file_with_meta"},
		{"v2_with_save_and_recover"},
		{"v2_source_kafka_fallback_earliest"},
		{"v2_source_kafka_fallback_latest"},
		{"v2_source_kafka_with_csv_option"},
		{"v2_source_kafka_with_header"},
		{"v2_with_csv_option"},
		{"v2_file_delimited"},
		{"v2_rabbitmq"},
		{"v2_exec_full_input"},
		{"v3_source_file"},
		{"v3_source_kafka_with_avro_options"},
		{"v3_source_kafka_with_meta"},
		{"v3_complex_example"},
		{"v3_source_kafka_with_csv_option"},
		{"v3_with_csv_option"},
	}
	for _, c := range cases {
		runConvertTest(t, c.filename)
	}
}

func runConvertTest(t *testing.T, filename string) {
	//fmt.Printf("run case %s\n", filename)
	in := filepath.Join("./testdata", filename+".yaml")
	expectedFile := filepath.Join("./testdata", filename+".golden")
	content, err := os.ReadFile(in)
	if nil != err {
		t.Errorf("case: %v failed, err: %v", filename, err)
		return
	}
	expected, err := os.ReadFile(expectedFile)
	if nil != err {
		t.Errorf("case: %v failed, err: %v", filename, err)
		return
	}
	got, err := ConfigConvert(content)
	if nil != err {
		t.Errorf("case: %v failed, err: %v", filename, err)
		return
	}
	if !bytes.Equal(expected, got) {
		if *update {
			if err := os.WriteFile(expectedFile, got, 0644); err != nil {
				return
			}
		}
		t.Errorf("(ConfigConvert got: %s.got) != want: %[1]s\n", expectedFile)
		if err := os.WriteFile(expectedFile+".got", got, 0644); err != nil {
			t.Error(err)
		}
	}
}

func TestSerialize(t *testing.T) {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameGpssConfigTest, Dir: "./"})
	gpss.InitGlobalLogger(l)
	cases := []struct {
		filename string
	}{
		{"v1_source_kafka"},
		{"v1_without_error_limit"},
		{"v2_source_file"},
		{"v2_without_error_limit"},
		{"v2_source_kafka_with_avro_options"},
		{"v2_source_kafka_with_avro_options_ss"},
		{"v2_source_kafka_with_key"},
		{"v2_source_kafka_with_idle_duration"},
		{"v2_source_consistency_at_least"},
		{"v2_source_kafka_with_meta"},
		{"v2_source_kafka_with_partial_partitions"},
		{"v2_source_kafka_custom_format"},
		{"v2_source_file_with_meta"},
		{"v2_with_save_and_recover"},
		{"v2_source_kafka_fallback_earliest"},
		{"v2_source_kafka_fallback_latest"},
		{"v2_source_kafka_with_csv_option"},
		{"v2_source_kafka_with_header"},
		{"v2_with_csv_option"},
		{"v2_file_delimited"},
		{"v2_rabbitmq"},
		{"v2_exec_full_input"},
		{"v3_source_file"},
		{"v3_source_kafka_with_avro_options"},
		{"v3_source_kafka_with_meta"},
		{"v3_complex_example"},
		{"v3_source_kafka_with_csv_option"},
		{"v3_with_csv_option"},
	}
	for _, c := range cases {
		filename := c.filename
		in := filepath.Join("./testdata", filename+".yaml")
		expectedFile := filepath.Join("./testdata", filename+".golden")
		content, err := os.ReadFile(in)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}
		config, err := OmniParseToJobConfig(content)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}
		serialized, err := Serialize(config, shared.Version3)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}

		got, err := OmniParseToJobConfig([]byte(serialized))
		got.SetYamlContent(nil)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}

		expectContent, err := os.ReadFile(expectedFile)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}
		expected, err := OmniParseToJobConfig(expectContent)
		expected.SetYamlContent(nil)
		if err != nil {
			t.Errorf("case: %v failed, err: %v", filename, err)
			return
		}
		if !assert.Equal(t, got, expected) {
			t.Errorf("case: %v failed", c)
		}
	}
}
