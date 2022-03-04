package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"io/ioutil"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/stretchr/testify/assert"
)

func TestParseYaml(t *testing.T) {
	cases := []struct {
		filename   string
		properties map[string]string
	}{
		{"v1_source_kafka", nil},
		{"v1_with_properties", map[string]string{"row_limit": "25"}},
		{"v2_source_file", nil},
		{"v2_source_kafka_with_avro_options", nil},
		{"v2_source_kafka_with_avro_options_ss", nil},
		{"v2_source_kafka_with_key", nil},
		{"v2_source_kafka_with_idle_duration", nil},
		{"v2_source_consistency_at_least", nil},
		{"v2_source_kafka_with_meta", nil},
		{"v2_source_file_with_meta", nil},
		{"v2_source_kafka_custom_format", nil},
		{"v2_source_kafka_fallback_earliest", nil},
		{"v2_source_kafka_fallback_latest", nil},
		{"v2_with_properties", map[string]string{"max_row_int": "1000"}},
		{"v2_with_csv_option", nil},
		{"v3_source_file", nil},
		{"v3_source_kafka_with_avro_options", nil},
		{"v3_source_kafka_with_avro_options_ss", nil},
		{"v3_source_kafka_with_meta", nil},
		{"v3_complex_example", nil},
		{"v3_with_csv_option", nil},
		{"v3_source_kafka_with_csv_option", nil},
	}
	for _, c := range cases {
		c.filename = "testdata/" + c.filename
		v1v2 := c.filename + ".yaml"
		v3 := c.filename + ".golden"
		testParse(t, v1v2, v3, c.properties)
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
		if strings.Contains(fname, "with_properties") {
			properties := make(map[string]string, 2)
			properties["row_limit"] = "25"
			testParse(t, v1v2, v3, properties)
		} else {
			testParse(t, v1v2, v3, nil)
		}
	}
}

func TestParseRabbitMQ(t *testing.T) {
	filename := "testdata/v3_simple_correct_rabbitmq.yaml"
	content, err := ioutil.ReadFile(filename)
	assert.NoError(t, err)
	rc, ok := OmniParseToRabbitMQ(content)
	assert.True(t, ok)
	t.Logf("rabbitmq config: target %+v, source %+v, content: %+v \n", *rc.Target, *rc.Source, *rc.Source.Content)
	uri := rc.GetURI()
	assert.Equal(t, "amqp://gpadmin:changeme@localhost:5672/vhost_gpss", uri)
	uid := rc.GetConfigKey()
	assert.NotEmpty(t, uid)
	assert.Equal(t, "tbl_1_column_text", rc.Target.GetTable())
}

func TestParseS3(t *testing.T) {
	filename := "testdata/v3_simple_correct_s3.yaml"
	content, err := ioutil.ReadFile(filename)
	assert.NoError(t, err)
	rc, ok := OmniParseToS3(content)
	assert.True(t, ok)
	t.Logf("S3 config: Database: %+v, Host: %+v, Port: %+v \n", rc.DBConnection.Database,
		rc.DBConnection.Host, rc.DBConnection.Port)

	_, suc := rc.Input.Content.(*shared.CSVFormat)
	assert.True(t, suc)

	sql := rc.GetPrepareStatement()
	assert.Equal(t, sql, "PREPARE_STATEMENT")
	sql = rc.GetTeardownStatement()
	assert.Equal(t, sql, "TEARDOWN_STATEMENT")

	input := rc.GetInput()
	assert.NotEqual(t, input, nil)
	assert.Equal(t, shared.ErrorLimit("25"), input.ErrorLimit)
	output := rc.GetOutput()
	assert.Equal(t, "s3_target", output.Table)
	assert.Equal(t, "public", output.Schema)
	//Use default value
	assert.Equal(t, "s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/regress/small17/data0000 config=/home/zhaorui/workspace/6_greenplum/gpdb/gpcloud.conf",
		rc.Source.URL)
	uid := rc.GetConfigKey()
	assert.NotEmpty(t, uid)
	uid1 := rc.GetConfigKeyByID(0)
	assert.Equal(t, uid, uid1)

	config, err := OmniParseFileToJobConfig(filename, nil)
	assert.Nil(t, err)
	assert.Nil(t, config.File)
	assert.Nil(t, config.Kafka)
}
func TestS3SourceGetSection(t *testing.T) {
	cases := []struct {
		url string
		re  string
	}{
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000", "default"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 ", "default"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 section=", "default"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 section= ", "default"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 section=default", "default"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 section=hello", "hello"},
		{"s3://s3-us-east-1.amazonaws.com/us-east-1.s3test.pivotal.io/0000 section=hello ", "hello"},
	}

	for _, c := range cases {
		var s3s OmniS3Source
		s3s.URI = make([]string, 0)
		s3s.URI = append(s3s.URI, c.url)
		re := s3s.GetSection()
		assert.Equal(t, re, c.re)
	}
}

func testParse(t *testing.T, yml, golden string, properties map[string]string) {
	pb0, err := OmniParseToSubmitRequest(yml, properties)
	assert.NoError(t, err, yml)
	pb1, err := OmniParseToSubmitRequest(golden, nil)
	assert.NoError(t, err, yml)
	conf1, err := OmniParseToJobConfig([]byte(pb0.YamlContent))
	assert.NoError(t, err, yml)
	conf2, err := OmniParseToJobConfig([]byte(pb1.YamlContent))
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf1)
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf2)
	assert.NoError(t, err, yml)
	// conf is equal except the YamlContent
	assert.Equal(t, conf1.Kafka, conf2.Kafka, yml)
	assert.Equal(t, conf1.File, conf2.File, yml)
}

// Due to the nature of yaml lists, the list is not ordered. To make the config comparison succeed, sort the slice
// before comparing.
func stabilizeConfigSlice(cnf *jobconfig.JobConfig) error {
	// There is probably more slices need to be sorted. Add them when needed later.
	c, err := cnf.GetContainer()
	if nil != err {
		return err
	}
	m := c.GetOutput().Mapping
	sort.Slice(m, func(i, j int) bool {
		return m[i].Name < m[j].Name
	})
	return nil
}

func TestOmniParseToV3(t *testing.T) {
	cases := []struct {
		filename string
		expected string
	}{
		{"v3_complex_example", "file:///a/b/c"},
		{"v3_source_kafka_with_meta", "test1"},
		{"v2_source_file", "file:///tmp/data.csv"},
		{"v2_source_kafka_with_key", "test1"},
	}
	for _, c := range cases {
		filename := "testdata/" + c.filename + ".yaml"
		content, err := ioutil.ReadFile(filename)
		assert.NoError(t, err)
		v3, err := OmniParseToV3(content)
		assert.NoError(t, err)
		got := v3.GetFirstSource().GetTopicOrURL()
		assert.Equal(t, c.expected, got)

	}
}
