package kafkaload

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/pivotal/gp-stream-server/utils/gpfdist"

	"github.com/confluentinc/confluent-kafka-go/kafka"

	"github.com/golang/mock/gomock"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	mock "github.com/pivotal/gp-stream-server/mocks"
	"github.com/pivotal/gp-stream-server/parse"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload/rdkafka"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/stretchr/testify/assert"
)

func TestSetOffsetWithPriority(t *testing.T) {
	cases := []struct {
		input     []map[int32]int64
		jobReader *KafkaReader
		wantErr   error
		want      map[int32]int64
	}{
		{nil, nil, errOffsetsEmpty, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20}}, nil, errorJobReaderIsNil, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}}, &KafkaReader{}, nil, map[int32]int64{1: 10, 2: 20, 3: 30}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int32]int64{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{}, map[int32]int64{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int32]int64{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, nil, map[int32]int64{1: 11, 4: 40}}, &KafkaReader{}, nil, map[int32]int64{1: 10, 2: 20, 3: 30, 4: 40}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{4: 40}, map[int32]int64{1: 11, 4: 41, 5: 50}}, &KafkaReader{}, nil, map[int32]int64{1: 10, 2: 20, 3: 30, 4: 40, 5: 50}},
	}
	job := &KafkaJob{}
	for i, c := range cases {
		var offsets []map[int32]int64
		offsets = append(offsets, c.input...)

		job.Reader = c.jobReader
		resultMap, got := job.setOffsetWithPriority(offsets...)
		// check err
		if !util.ErrMessageContains(got, c.wantErr) {
			t.Errorf("err got: %v != want: %v\n", got, c.wantErr)
			continue
		}
		// if err != nil, no need to check
		if nil != got {
			continue
		}
		if !checkPartitionAndOffset(resultMap, c.want) {
			// need a func to check Partition and Offsets
			t.Errorf("case: %v, got reader : %+v != want offsets: %+v\n", i, resultMap, c.want)
		}
	}
}

func checkPartitionAndOffset(a, b map[int32]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for k, va := range a {
		vb, ok := b[k]
		if !ok {
			return false
		}
		if va != vb {
			return false
		}
	}
	return true
}

func TestSetOffsetWithoutForce(t *testing.T) {
	cases := []struct {
		input          []map[int32]int64
		jobReader      *KafkaReader
		fallbackOffset string
		wantErr        error
		want           map[int32]int64
	}{
		{nil, nil, "", errorJobReaderIsNil, nil},
		{nil, &KafkaReader{}, "", errOffsetsEmpty, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20}}, &KafkaReader{}, "", errOffsetsEmpty, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11}, map[int32]int64{4: 40}}, &KafkaReader{}, "", errEarliestLatestNotMatch, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11}, map[int32]int64{1: 17}}, &KafkaReader{}, "", ErrOffsetGapDetected, nil},
		{[]map[int32]int64{nil, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "", nil, map[int32]int64{1: 11, 2: 23}},
		{[]map[int32]int64{map[int32]int64{3: 34, 5: 23}, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "", nil, map[int32]int64{1: 11, 2: 23}},
		{[]map[int32]int64{map[int32]int64{1: 14, 5: 23}, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "", nil, map[int32]int64{1: 14, 2: 23}},
		{nil, nil, "earliest", errorJobReaderIsNil, nil},
		{nil, &KafkaReader{}, "earliest", errOffsetsEmpty, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20}}, &KafkaReader{}, "earliest", errOffsetsEmpty, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11}, map[int32]int64{4: 40}}, &KafkaReader{}, "earliest", errEarliestLatestNotMatch, nil},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11}, map[int32]int64{1: 17}}, &KafkaReader{}, "earliest", nil, map[int32]int64{1: 11}},
		{[]map[int32]int64{nil, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "earliest", nil, map[int32]int64{1: 11, 2: 23}},
		{[]map[int32]int64{map[int32]int64{3: 34, 5: 23}, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "earliest", nil, map[int32]int64{1: 11, 2: 23}},
		{[]map[int32]int64{map[int32]int64{1: 14, 5: 23}, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 17, 2: 34}}, &KafkaReader{}, "earliest", nil, map[int32]int64{1: 14, 2: 23}},
		{[]map[int32]int64{map[int32]int64{1: 100, 2: 25}, map[int32]int64{1: 11, 2: 23}, map[int32]int64{1: 20, 2: 34}}, &KafkaReader{}, "earliest", nil, map[int32]int64{1: 11, 2: 25}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11}, map[int32]int64{1: 17}}, &KafkaReader{}, "latest", nil, map[int32]int64{1: 17}},
		{[]map[int32]int64{map[int32]int64{1: 10, 2: 20, 3: 30}, map[int32]int64{1: 11, 2: 5}, map[int32]int64{1: 17, 2: 25}}, &KafkaReader{}, "latest", nil, map[int32]int64{1: 17, 2: 20}},
	}

	job := &KafkaJob{}
	config := &kafkaconfig.ForeignSourceJobConfig{
		Source: kafkaconfig.ConfigKafkaSource{},
	}
	job.config = config
	for i, c := range cases {
		job.Reader = c.jobReader
		job.config.Source.FallbackOffset = c.fallbackOffset
		// earliest, latest, dbOffsets
		var offsets = make([]map[int32]int64, 3)
		copy(offsets, c.input)
		dbOffsets, earliest, latest := offsets[0], offsets[1], offsets[2]
		resultMap, got := job.setOffsetWithoutForce(dbOffsets, earliest, latest)
		if !util.ErrMessageContains(got, c.wantErr) {
			t.Errorf("case: %v, err got: %v != want: %v\n", i, got, c.wantErr)
			continue
		}
		if nil != got {
			continue
		}
		if !checkPartitionAndOffset(resultMap, c.want) {
			t.Errorf("case: %v, got reader : %+v != want offsets: %+v\n", i, resultMap, c.want)
		}
	}
}

func TestComposeProgressName(t *testing.T) {
	cases := []struct {
		name string
		id   string
		want string
	}{
		{"", "", progressLogPrefix + "_" + unknownName + "_" + unknownID},
		{"", "id", progressLogPrefix + "_" + unknownName + "_id"},
		{"name", "", progressLogPrefix + "_name_" + unknownID},
		{"xmen", "001", progressLogPrefix + "_xmen_001"},
		{"supermen", "002", progressLogPrefix + "_supermen_002"},
		{"batmen", "003", progressLogPrefix + "_batmen_003"},
		{"longjobnamecharacters", "123456789", progressLogPrefix + "_longjobnamecharacters_12345678"},
		{"中文字符", "中文ID", progressLogPrefix + "_中文字符_中文ID"},
		{"中文字符长度大于8", "中文ID长度大于8", progressLogPrefix + "_中文字符长度大于8_中文ID长度大于"},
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
		info:         &gpss.JobInfo{Name: "job0"},
		serverConfig: common.NewDefaultConfig(),
		config:       &kafkaconfig.ForeignSourceJobConfig{},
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

func TestNewJob(t *testing.T) {
	columns := []shared.Column{
		{
			Name: "c1",
			Type: "int",
		},
	}
	cf, err := shared.NewCustomSourceDataFormat(columns, "test_in", `a="1"`)
	assert.NoError(t, err)
	options := JobOptions{
		Config: &kafkaconfig.ForeignSourceJobConfig{
			Input: kafkaconfig.ConfigInput{
				Key:   cf,
				Value: cf,
			},
		},
	}
	kj, err := NewJob(&options)
	assert.NoError(t, err)
	f, ok := kj.Format.(*format.MultiFormatContainer)
	assert.True(t, ok)
	assert.NotNil(t, f)
	fmt.Println(f.GetFormat())
}

func TestKafkaJob_PBInfo(t *testing.T) {
	const yml = `version: v3
targets:
  - gpdb:
      host: localhost
      port: 15432
      user: gpadmin
      password: pass123
      database: testdb
      work_schema: public
      error_limit: "25"
      tables:
        - table: tbl_transformer_test
          schema: public
          mode:
            merge:
              match_columns:
                - a
              update_columns:
                - b
                - ab
          transformer:
            transform: simple_add
            properties:
              base: 10
              prefix: p_
            columns:
              - a
              - b
              - ab
              - c
sources:
  - kafka:
      topic: testTopic
      brokers: localhost:9092
      value_content:
        csv:
          columns:
            - name: c0
              type: int
            - name: c1
              type: int
            - name: c2
              type: text
          delimiter: "|"
          quote: "'"
          escape: '\'
          header: false
option:
  schedule: {}
`
	const ymlWithoutPassword = `version: v3
targets:
- gpdb:
    host: localhost
    port: 15432
    user: gpadmin
    database: testdb
    work_schema: public
    error_limit: "25"
    tables:
    - table: tbl_transformer_test
      schema: public
      mode:
        merge:
          match_columns: [a]
          update_columns: [b, ab]
      transformer:
        transform: simple_add
        properties:
          base: "10"
          prefix: p_
        columns:
        - a
        - b
        - ab
        - c
sources:
- kafka:
    topic: testTopic
    brokers: localhost:9092
    value_content:
      csv:
        columns:
        - name: c0
          type: int
        - name: c1
          type: int
        - name: c2
          type: text
        delimiter: '|'
        quote: ''''
        escape: \
    poll:
      reader_poll_size: 200
      time_out: 200
    task:
      batch_size:
        interval_ms: 5000
option:
  schedule: {}
  alert: {}
`
	info := &gpss.JobInfo{
		Yaml: []byte(yml),
		Name: "name",
		ID:   "id",
	}
	config, err := parse.OmniParseToJobConfig([]byte(yml))
	assert.Equal(t, err, nil)
	j := &KafkaJob{
		info:   info,
		config: config.ForeignSourceKafka,
	}
	assert.Equal(t, j.config.DBConnection.Password, "pass123")
	got, err := j.PBInfo()
	assert.Equal(t, err, nil)
	assert.Equal(t, got.YamlContent, ymlWithoutPassword)
	// the password in original config is not changed
	assert.Equal(t, j.config.DBConnection.Password, "pass123")
}

func TestDryrunDo(t *testing.T) {
	ctx, canl := context.WithCancel(context.Background())
	defer canl()
	filename := "../../../parse/testdata/v2_source_kafka_with_key.yaml"
	config, err := parse.OmniParseFileToJobConfig(filename, nil)
	assert.NoError(t, err)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// mockdb
	mockdb := mock.NewMockGPDBConnection(ctrl)
	mockdb.EXPECT().Close().Return(nil).AnyTimes()
	// CheckTableExist in function NewKafkaMetaStore
	mockdb.EXPECT().CheckTableExist(gomock.Any(), gomock.Any()).Return(true, nil)
	sid := "124421564593376826"
	sql := fmt.Sprintf("SELECT pg_try_advisory_lock(%s)", sid)
	// lock history
	mockdb.EXPECT().Select(gomock.Any(), sql).Do(func(s interface{}, sql string, args ...interface{}) {
		locked := s.(*[]bool)
		*locked = append(*locked, true)
	})
	// load history
	mockdb.EXPECT().Select(gomock.Any(), gomock.Any()).Return(nil)
	// mock metadata consumer
	mconsumer := mock.NewMockkafkaMetadataConsumer(ctrl)
	topic := "test1"
	nu := 1
	kafkaMetadata := &kafka.Metadata{
		Topics: map[string]kafka.TopicMetadata{topic: {Partitions: make([]kafka.PartitionMetadata, nu)}},
	}
	mconsumer.EXPECT().GetMetadata(gomock.Any(), gomock.Any(), gomock.Any()).Return(kafkaMetadata, nil)
	var low, high int64 = 0, 0
	mconsumer.EXPECT().QueryWatermarkOffsets(gomock.Any(), gomock.Any(), gomock.Any()).Return(low, high, nil)
	mconsumer.EXPECT().Close().Return(nil).AnyTimes()

	// mock consumer
	consumer := mock.NewMockkafkaConsumer(ctrl)
	consumer.EXPECT().StartConsume(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil).AnyTimes()
	var events = []rdkafka.Message{
		{Topic: &topic, Key: []byte("key0"), Value: []byte("value0")},
		{Topic: &topic, Key: []byte("key1"), Value: []byte("value1")},
		{Topic: &topic, Key: []byte("key2"), Value: []byte("value2")},
	}
	consumer.EXPECT().PollBatch(gomock.Any(), gomock.Any(), gomock.Any()).Return(events).AnyTimes()
	consumer.EXPECT().Close().Return(nil).AnyTimes()

	// mock engine
	uid := "uid"
	mockEngine := mock.NewMockLoadEngine(ctrl)
	mockEngine.EXPECT().GetEngineUniqueID().Return(uid, nil).AnyTimes()

	// mock flow
	gpfdistServer := gpfdist.NewServer("")
	valve := flow.NewValve()
	segNum := 3
	var dryrunMock = &dryrunMock{
		mc:        mconsumer,
		consumers: []kafkaConsumer{consumer},
		segNum:    segNum,
		flow:      valve,
	}
	dryrunMock.mc = mconsumer

	// newJob
	options := &JobOptions{
		Config: config.ForeignSourceKafka,
		Name:   "xmen",
		DB:     mockdb,
	}
	job, err := NewJob(options)
	assert.NoError(t, err)
	job.Engine = mockEngine
	job.dryrunM = dryrunMock
	job.gpfdistServer = gpfdistServer

	originFunc := brokerDial
	brokerDial = func(string) error {
		return nil
	}
	defer func() {
		brokerDial = originFunc
	}()

	go func() {
		var session gpfdist.Session
		attached := false
		sessionKey := fmt.Sprintf("/%s/%s", gpkafkaPrefix, uid)
		for ; !attached; session, attached = gpfdistServer.SessionAlreadyAttached(sessionKey) {
		}
		valve := session.GetInput().(*flow.Valve)
		valve.TurnOn()
		for j := 0; j < segNum+1; j++ {
			d := valve.Get(ctx)
			if nil != d {
				gpss.Glogger.Infof("got data from valve: %+v", d)
			} else {
				gpss.Glogger.Infof("got EOF from valve: %+v", d)
			}
		}
		canl()
	}()
	got := job.dryrunDo(ctx)
	assert.Equal(t, ctx.Err(), got)
}

func TestDo(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	// newJob
	options := &JobOptions{Name: "testDo", Config: &kafkaconfig.ForeignSourceJobConfig{}}
	job := &KafkaJob{info: newJobInfo(options)}
	job.mockReader = true
	job.mu = &sync.Mutex{}

	err := job.Do(ctx)
	assert.Equal(t, gpss.ErrStoppedByUser, err)
}

func TestAddAndGetRows(t *testing.T) {
	columns := []shared.Column{
		{
			Name: "c1",
			Type: "int",
		},
	}
	cf, err := shared.NewCustomSourceDataFormat(columns, "test_in", `a="1"`)
	assert.NoError(t, err)
	options := JobOptions{
		Config: &kafkaconfig.ForeignSourceJobConfig{
			Input: kafkaconfig.ConfigInput{
				Key:   cf,
				Value: cf,
			},
		},
	}
	job, err := NewJob(&options)
	assert.NoError(t, err)
	assert.Equal(t, job.totalAffectedRows, int64(gpss.UnknownRows))
	assert.Equal(t, job.totalRejectedRows, int64(gpss.UnknownRows))

	job.addTotalAffectedRows(10)
	job.addTotalRejectedRows(5)

	assert.Equal(t, job.totalAffectedRows, int64(10))
	assert.Equal(t, job.totalRejectedRows, int64(5))

	job.addTotalAffectedRows(10)
	job.addTotalRejectedRows(5)

	assert.Equal(t, job.totalAffectedRows, int64(20))
	assert.Equal(t, job.totalRejectedRows, int64(10))
}

func init() {
	l, _ := services.NewLogger(&services.LoggerOption{ProgramName: gpss.ProgramNameKafkaJob, Dir: "./"})
	gpss.InitGlobalLogger(l)
}
