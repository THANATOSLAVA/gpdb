package testutil_test

import (
	"path"
	"testing"

	"github.com/pivotal/gp-stream-server/cmd/e2e/testutil"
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
		if nil == jc.Kafka {
			t.Errorf("case %v fail, the converted file is invalid kafka config\n", i)
		}
		if jc.Kafka.Properties == nil {
			t.Errorf("case %v fail, the converted file has no kafka properties\n", i)
		}
		prop := jc.Kafka.Properties
		if prop["group.id"] != "gpsse2e" {
			t.Errorf("case %v fail, the converted file has no group.id property\n", i)
		}
	}
}
