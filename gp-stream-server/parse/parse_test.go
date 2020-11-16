package parse

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/stretchr/testify/assert"
)

func TestParseYaml(t *testing.T) {
	cases := []struct {
		filename string
	}{
		{"v1_source_kafka"},
		{"v1_without_error_limit"},
		{"v2_source_file"},
		{"v2_without_error_limit"},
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
	pb0, err := OmniParseToSubmitRawRequest(yml, properties)
	assert.NoError(t, err, yml)
	pb1, err := OmniParseToSubmitRawRequest(golden, nil)
	assert.NoError(t, err, yml)
	conf1, err := OmniParseToJobConfig([]byte(pb0.YamlContent))
	assert.NoError(t, err, yml)
	conf2, err := OmniParseToJobConfig([]byte(pb1.YamlContent))
	assert.NoError(t, err, yml)

	err = stabilizeConfigSlice(conf1)
	assert.NoError(t, err, yml)
	err = stabilizeConfigSlice(conf2)
	assert.NoError(t, err, yml)

	assert.Equal(t, conf1, conf2, yml)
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
