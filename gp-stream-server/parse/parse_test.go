package parse

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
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
		{"v2_source_kafka_with_transformer", nil},
		{"v2_source_kafka_with_udf_transformer", nil},
		{"v2_source_kafka_with_header", nil},
		{"v2_source_rabbitmq_with_udf_transformer", nil},
		{"v2_with_properties", map[string]string{"max_row_int": "1000"}},
		{"v2_with_csv_option", nil},
		{"v3_source_file", nil},
		{"v3_source_kafka_with_avro_options", nil},
		{"v3_source_kafka_with_avro_options_ss", nil},
		{"v3_source_kafka_with_meta", nil},
		{"v3_complex_example", nil},
		{"v3_with_csv_option", nil},
		{"v3_source_kafka_with_csv_option", nil},
		{"v2_source_kafka_with_poll", nil},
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

func TestParseS3(t *testing.T) {
	filename := "testdata/v3_simple_correct_s3.yaml"
	content, err := os.ReadFile(filename)
	assert.NoError(t, err)
	rc, ok := OmniParseToS3(content)
	assert.True(t, ok)
	t.Logf("S3 config: Database: %+v, Host: %+v, Port: %+v \n", rc.DBConnection.Database,
		rc.DBConnection.Host, rc.DBConnection.Port)

	_, suc := rc.Input.Content.(*shared.CSVSourceDataFormat)
	assert.True(t, suc)

	sql := rc.GetPrepareStatement()
	assert.Equal(t, sql, "PREPARE_STATEMENT")
	sql = rc.GetTeardownStatement()
	assert.Equal(t, sql, "TEARDOWN_STATEMENT")

	input := rc.GetForeignInput()
	assert.NotEqual(t, input, nil)
	assert.Equal(t, shared.ErrorLimit("25"), input.ErrorLimit)
	output := rc.GetGreenplumOutput()
	assert.Equal(t, "s3_target", output.Table)
	assert.Equal(t, "public", output.Schema)
	//Use default value
	assert.Equal(t, "s3://s3.amazonaws.com/s3test2.pivotal.io/regress/small17/data0000 config=/home/zhaorui/workspace/6_greenplum/gpdb/gpcloud.conf",
		rc.Source.URL)
	uid := rc.GetConfigKey()
	assert.NotEmpty(t, uid)
	uid1 := rc.GetConfigKeyByID(0)
	assert.Equal(t, uid, uid1)

	config, err := OmniParseFileToJobConfig(filename, nil)
	assert.Nil(t, err)
	assert.Nil(t, config.ForeignSourceFile)
	assert.Nil(t, config.ForeignSourceKafka)
}
func TestS3SourceGetSection(t *testing.T) {
	cases := []struct {
		url string
		re  string
	}{
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000", "default"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 ", "default"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 section=", "default"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 section= ", "default"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 section=default", "default"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 section=hello", "hello"},
		{"s3://s3.amazonaws.com/s3test2.pivotal.io/0000 section=hello ", "hello"},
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
	pb2, err := OmniParseToDryRunRequest(yml, properties)
	assert.NoError(t, err, yml)
	conf1, err := OmniParseToJobConfig([]byte(pb0.YamlContent))
	assert.NoError(t, err, yml)
	conf2, err := OmniParseToJobConfig([]byte(pb1.YamlContent))
	assert.NoError(t, err, yml)
	conf3, err := OmniParseToJobConfig([]byte(pb2.YamlContent))
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf1)
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf2)
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf3)
	assert.NoError(t, err, yml)
	// conf is equal except the YamlContent
	assert.Equal(t, conf1.ForeignSourceKafka, conf2.ForeignSourceKafka, yml)
	assert.Equal(t, conf1.ForeignSourceFile, conf2.ForeignSourceFile, yml)
	assert.Equal(t, conf1.ForeignSourceRabbitMQ, conf2.ForeignSourceRabbitMQ, yml)
}

// Due to the nature of yaml lists, the list is not ordered. To make the config comparison succeed, sort the slice
// before comparing.
func stabilizeConfigSlice(cnf *jobconfig.JobConfig) error {
	// There is probably more slices need to be sorted. Add them when needed later.
	c, err := cnf.GetContainer()
	if nil != err {
		return err
	}
	m := c.GetGreenplumOutput().Mapping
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
		content, err := os.ReadFile(filename)
		assert.NoError(t, err)
		v3, err := OmniParseToV3(content)
		assert.NoError(t, err)
		got := v3.GetEffectiveSource().GetTopicOrURL()
		assert.Equal(t, c.expected, got)

	}
}

func TestCleanPassword(t *testing.T) {
	s1 := &OmniGPDBSource{Password: "x"}
	s2 := &OmniGPDBSource{Password: "y"}
	t1 := &OmniGPDBTarget{Password: "x"}
	t2 := &OmniGPDBTarget{Password: "y"}
	v := &V3{
		Sources: []*OmniSource{{Gpdb: s1}, {Gpdb: s2}},
		Targets: []*OmniTarget{{Gpdb: t1}, {Gpdb: t2}},
	}
	v.ClearGreenplumPassword()
	assert.True(t, s1.Password == "")
	assert.True(t, s2.Password == "")
	assert.True(t, t1.Password == "")
	assert.True(t, t2.Password == "")
}

func TestFileUnloadingConfig(t *testing.T) {
	filename := "testdata/" + "fileunload_simple.yaml"
	content, err := os.ReadFile(filename)
	assert.NoError(t, err)
	assert.NoError(t, err)
	v3, err := OmniParseToV3(content)
	assert.NoError(t, err)
	assert.True(t, v3.GetSources() != nil)

	target, err := v3.toForeignTargetFileConfig()
	assert.NoError(t, err)
	assert.True(t, target != nil)

	expected := fileconfig.ForeignTargetJobConfig{
		DBConnection: shared.GreenplumConnection{
			Database: "testdb",
			User:     "gpadmin",
			Host:     "localhost",
			Port:     15432,
		},
		Inputs: []*shared.ConfigGreenplumInput{
			{
				Table:  "tbl_file_unload",
				Schema: "public",
				Mapping: shared.ColumnMappings([]shared.ColumnMap{
					{Name: "id", Expression: "id"},
					{Name: "name", Expression: "name"},
					{Name: "age", Expression: "age"},
				}),
				Filter: "id<5",
			},
			{
				Query: "select id,name,age from tbl_1",
			},
			{
				Query: "select id,name,age from tbl_2",
			},
		},
		Outputs: []fileconfig.ConfigOutput{
			{
				Target: fileconfig.ConfigFileTarget{URL: "/tmp/end2end_file_unload_single_table_to_single_csv.csv"},
				Content: &shared.CSVTargetDataFormat{
					Columns: []shared.Column{
						{Name: "id", Alias: "ID"},
						{Name: "name", Alias: "NAME"},
						{Name: "age", Alias: "AGE"},
					},
					Delimiter:  ",",
					Quote:      "'",
					NewLine:    "LF",
					Header:     true,
					ForceQuote: false,
				},
			},
			{
				Target: fileconfig.ConfigFileTarget{URL: "/tmp/end2end_file_unload_single_table_to_single_csv.json"},
				Content: &shared.JSONTargetDataFormat{
					Columns: []shared.Column{
						{Name: "id", Alias: "ID"},
						{Name: "name", Alias: "NAME"},
						{Name: "age", Alias: "AGE"},
					},
					IsJsonLines: true,
					NewLine:     "\n",
				},
			},
		},
		Metadata: shared.ConfigMetadata{Schema: "public"},
	}
	assert.Equal(t, *target, expected)
}

func TestV2Mapping(t *testing.T) {
	cases := []struct {
		filename       string
		guaranteeOrder bool
		expected       []shared.ColumnMappings
	}{
		{"v2_mapping_style1", true, []shared.ColumnMappings{
			[]shared.ColumnMap{
				{Name: "id", Expression: "c1"},
				{Name: "id2", Expression: "c2"},
			},
			[]shared.ColumnMap{
				{Name: "id3", Expression: "c1"},
				{Name: "id4", Expression: "c2"},
			},
		}},
		{"v2_mapping_style2", false, []shared.ColumnMappings{
			[]shared.ColumnMap{
				{Name: "id", Expression: "c1"},
				{Name: "id2", Expression: "c2"},
			},
			[]shared.ColumnMap{
				{Name: "id3", Expression: "c1"},
				{Name: "id4", Expression: "c2"},
			},
		}},
		{"v2_mapping_style3", true, []shared.ColumnMappings{
			[]shared.ColumnMap{
				{Name: "id", Expression: "c1"},
				{Name: "id2", Expression: "c2"},
			},
			[]shared.ColumnMap{
				{Name: "id3", Expression: "c1"},
				{Name: "id4", Expression: "c2"},
			},
		}},
	}
	for _, c := range cases {
		filename := "testdata/" + c.filename + ".yaml"
		content, err := os.ReadFile(filename)
		assert.NoError(t, err)
		v2, err := parseContentByConfigV1AndV2(content)
		assert.NoError(t, err)
		outputs := v2.ForeignSourceKafka.Outputs
		assert.Equal(t, len(outputs), len(c.expected))
		for i := 0; i < len(outputs); i++ {
			// if the writing style does not guarantee orders, then we should sort first before comparing them
			assert.Equal(t, columnMappingsEqual(outputs[i].Mapping, c.expected[i], !c.guaranteeOrder), true)
		}
	}
}

func columnMappingsEqual(x, y shared.ColumnMappings, sortBeforeCompare bool) bool {
	if sortBeforeCompare {
		sort.Slice(x, func(i, j int) bool {
			if x[i].Name < x[j].Name {
				return true
			}
			return x[i].Expression < x[j].Expression
		})
		sort.Slice(y, func(i, j int) bool {
			if y[i].Name < y[j].Name {
				return true
			}
			return y[i].Expression < y[j].Expression
		})
	}
	for i := 0; i < len(x); i++ {
		if !reflect.DeepEqual(x[i], y[i]) {
			return false
		}
	}
	return true
}

func TestV3ReadBuffer(t *testing.T) {
	filename := "testdata/" + "v3_kafka_illegal_read_buffer.yaml"
	content, err := os.ReadFile(filename)
	assert.NoError(t, err)
	_, err = OmniParseToV3(content)
	assert.Error(t, err)
	assert.Equal(t, true, strings.Contains(err.Error(), "read_buffer can't be negative"))

	filename = "testdata/" + "v3_rabbitmq_illegal_read_buffer.yaml"
	content, err = os.ReadFile(filename)
	assert.NoError(t, err)
	_, err = OmniParseToV3(content)
	assert.Error(t, err)
	assert.Equal(t, true, strings.Contains(err.Error(), "read_buffer can't be negative"))
}

func TestV3RabbitMQPollOptions(t *testing.T) {
	filename := "testdata/" + "v3_source_rabbitmq_with_poll_options.yaml"
	content, err := os.ReadFile(filename)
	assert.NoError(t, err)
	v3, err := OmniParseToV3(content)
	assert.NoError(t, err)
	r := v3.Sources[0].RabbitMQ
	assert.Equal(t, r.Poll.ReaderPollSize, 51)
	assert.Equal(t, r.Poll.TimeOut, 101)
}
