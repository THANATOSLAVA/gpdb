package kafkaload

import (
	"sort"
	"testing"

	"github.com/confluentinc/confluent-kafka-go/kafka"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

func TestSetOffsetWithPriority(t *testing.T) {
	cases := []struct {
		input     []map[int]int
		jobReader *KafkaReader
		wantErr   error
		want      map[int]int
	}{
		{nil, nil, errOffsetsEmpty, nil},
		{[]map[int]int{map[int]int{1: 10, 2: 20}}, nil, errorJobReaderIsNil, nil},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}}, &KafkaReader{}, nil, map[int]int{1: 10, 2: 20, 3: 30}},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, map[int]int{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int]int{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, map[int]int{}, map[int]int{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int]int{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, nil, map[int]int{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int]int{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, map[int]int{4: 40}, map[int]int{1: 11, 4: 41, 5: 50}}, &KafkaReader{}, nil, map[int]int{1: 10, 2: 20, 3: 30, 4: 40, 5: 50}},
	}
	job := &KafkaJob{}
	for i, c := range cases {
		var offsets [][]kafka.TopicPartition
		for _, v := range c.input {
			offsets = append(offsets, genKafkaTopicPartitionSlice(v))
		}
		job.Reader = c.jobReader
		got := job.setOffsetWithPriority(offsets...)
		// check err
		if !util.ErrMessageContains(got, c.wantErr) {
			t.Errorf("err got: %v != want: %v\n", got, c.wantErr)
			continue
		}
		// if err != nil, no need to check
		if nil != got {
			continue
		}
		result := genKafkaTopicPartitionSlice(c.want)
		if !checkPartitionAndOffset(job.Reader.Offsets, result) {
			// need a func to check Partition and Offsets
			t.Errorf("case: %v, got reader : %+v != want offsets: %+v\n", i, job.Reader.Offsets, result)
		}
	}
}

func checkPartitionAndOffset(a, b []kafka.TopicPartition) bool {
	if len(a) != len(b) {
		return false
	}
	var data []kafka.TopicPartition
	sortByPartitionFunc := func(i, j int) bool {
		return data[i].Partition < data[j].Partition
	}
	data = a
	sort.Slice(a, sortByPartitionFunc)
	data = b
	sort.Slice(b, sortByPartitionFunc)
	for i := 0; i < len(a); i++ {
		if a[i].Partition != b[i].Partition {
			return false
		}
		if a[i].Offset != b[i].Offset {
			return false
		}
	}
	return true
}

func TestSetOffsetWithoutForce(t *testing.T) {
	cases := []struct {
		input     []map[int]int
		jobReader *KafkaReader
		wantErr   error
		want      map[int]int
	}{
		{nil, nil, errorJobReaderIsNil, nil},
		{nil, &KafkaReader{}, errOffsetsEmpty, nil},
		{[]map[int]int{map[int]int{1: 10, 2: 20}}, &KafkaReader{}, errOffsetsEmpty, nil},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, map[int]int{1: 11}, map[int]int{4: 40}}, &KafkaReader{}, errEarliestLatestNotMatch, nil},
		{[]map[int]int{map[int]int{1: 10, 2: 20, 3: 30}, map[int]int{1: 11}, map[int]int{1: 17}}, &KafkaReader{}, ErrOffsetGapDetected, nil},
		{[]map[int]int{nil, map[int]int{1: 11, 2: 23}, map[int]int{1: 17, 2: 34}}, &KafkaReader{}, nil, map[int]int{1: 11, 2: 23}},
		{[]map[int]int{map[int]int{3: 34, 5: 23}, map[int]int{1: 11, 2: 23}, map[int]int{1: 17, 2: 34}}, &KafkaReader{}, nil, map[int]int{1: 11, 2: 23}},
		{[]map[int]int{map[int]int{1: 14, 5: 23}, map[int]int{1: 11, 2: 23}, map[int]int{1: 17, 2: 34}}, &KafkaReader{}, nil, map[int]int{1: 14, 2: 23}},
	}

	job := &KafkaJob{}
	for i, c := range cases {
		job.Reader = c.jobReader
		// earliest, latest, dbOffsets
		var offsets = make([][]kafka.TopicPartition, 3)
		for i, v := range c.input {
			offsets[i] = genKafkaTopicPartitionSlice(v)
		}
		dbOffsets, earliest, latest := offsets[0], offsets[1], offsets[2]
		got := job.setOffsetWithoutForce(dbOffsets, earliest, latest)
		if !util.ErrMessageContains(got, c.wantErr) {
			t.Errorf("case: %v, err got: %v != want: %v\n", i, got, c.wantErr)
			continue
		}
		if nil != got {
			continue
		}
		result := genKafkaTopicPartitionSlice(c.want)
		if !checkPartitionAndOffset(job.Reader.Offsets, result) {
			t.Errorf("case: %v, got reader : %+v != want offsets: %+v\n", i, job.Reader.Offsets, result)
		}
	}
}

func genKafkaTopicPartitionSlice(partitionID2Offset map[int]int) (data []kafka.TopicPartition) {
	count := len(partitionID2Offset)
	if 0 == count {
		return
	}
	var i int
	data = make([]kafka.TopicPartition, count)
	for k, v := range partitionID2Offset {
		data[i] = kafka.TopicPartition{
			Partition: int32(k),
			Offset:    kafka.Offset(v),
		}
		i++
	}
	return
}

func TestComposeProgressName(t *testing.T) {
	cases := []struct {
		name string
		id   string
		want string
	}{
		{"", "", proregssLogPrefix + "_" + unknownName + "_" + unknownID},
		{"", "id", proregssLogPrefix + "_" + unknownName + "_id"},
		{"name", "", proregssLogPrefix + "_name_" + unknownID},
		{"xmen", "001", proregssLogPrefix + "_xmen_001"},
		{"supermen", "002", proregssLogPrefix + "_supermen_002"},
		{"batmen", "003", proregssLogPrefix + "_batmen_003"},
		{"first8characters", "123456789", proregssLogPrefix + "_first8ch_12345678"},
		{"中文字符", "中文ID", proregssLogPrefix + "_中文字符_中文ID"},
		{"中文字符长度大于8", "中文ID长度大于8", proregssLogPrefix + "_中文字符长度大于_中文ID长度大于"},
	}
	for i, c := range cases {
		got := composeProgressName(c.name, c.id)
		if got != c.want {
			t.Errorf("case %v got: %v != want: %v\n", i, got, c.want)
		}
	}
}

func TestGetJobKey(t *testing.T) {
	cases := []struct {
		jobKey string
		parts  []int
		want   string
	}{
		{"testKey", []int{}, "24afda34e3f74e54b61a8e4cbe921650"},
		{"testKey", []int{1, 2}, "d8c75d109dc573093fd47764ca9a47df"},
		{"testKey", []int{12}, "597e41000489ec001a4324f24b00fe9c"},
		{"testKey", []int{0}, "a90cb130cd7a9ad207f079d055d9edab"},
	}
	for i, c := range cases {
		got := generateJobkey(c.jobKey, c.parts)
		if got != c.want {
			t.Errorf("case %v got: %v != want: %v\n", i, got, c.want)
		}
	}
}

func TestInitPlogger(t *testing.T) {
	job := &KafkaJob{
		name:         "job0",
		serverConfig: common.NewDefaultConfig(),
		config:       &kafkaconfig.Config{},
	}
	err := job.initPlogger()
	assert.NoError(t, err)
	first := job.plogger
	assert.NotNil(t, first)
	// init multiple times, got the same object
	err = job.initPlogger()
	assert.NoError(t, err)
	assert.NotNil(t, job.plogger)
	err = job.initPlogger()
	assert.NoError(t, err)
	assert.Equal(t, job.plogger, first)
}
