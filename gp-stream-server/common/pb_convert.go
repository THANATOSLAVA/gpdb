package common

import (
	"errors"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// This file is an intermediate approach to convert struct between protobuf types and the types defined by youself
// it is an intermediate step to keep compatible between new rpc types and self-defined types
//
// the submit job life cycle yaml file, job config struct and pb struct
//
// cli -> read a yaml file(1) -> parse to type -> jobconfig.JobConfig(2)
// cli -> convert jobconfig.JobConfig(2) to proto request type -> jobapi.XxxRequest(3)
// server -> got ptroto request type jobapi.XxxRequest(3) -> parse to type ->  jobconfig.JobConfig(2)
//
// But the node style in yaml file is different from struct type (2), need to assign carefully
// only one job type is supported, but there are two structs in type (3)
// so, you need to check which one is it
//
// And there is two version of yaml file V1, V2 and two jobs type File, Kafka
// you need to parse, convert between FileV1, FileV2, KafkaV1, KafkaV2
//
// The above is so complex and redudant. We will solve this step by step.
// What we have done:
// move all SubmitJobRequest convert logics including (2)_to_(3), (3)_to_(2) here

const (
	emptySourceUnit = iota
	kafkaUnitExists
	fileUnitExists
)

var (
	errLackOfSource                            = errors.New("lack of source")
	errOnlyOneUnitIsSupported                  = errors.New("only one unit is supported")
	errgLackOfKafkaUnit                        = errors.New("lack of kafka unit")
	errgLackOfFileUnit                         = errors.New("lack of file unit ")
	errgLackOfKafkaConfigInYaml                = errors.New("lack of kafka config in yaml file")
	errHistoryRequestMustHaveKafkaConfigInside = errors.New("history request must have kafka config inside")
)

// *********** begin of converting SubmitJobRequest(rpc) to jobconfig.JobConfig ***********

// SubmitJobRequest2JobConfig converts to JobConfig.
func SubmitJobRequest2JobConfig(req *jobapi.SubmitJobRequest) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "SubmitJobRequest2JobConfig failed") }()
	jc = jobconfig.NewJobConfig()
	sourceUnit := whichSourceUnit(req.GetSource())
	switch sourceUnit {
	case emptySourceUnit:
		err = errLackOfSource
		return
	case kafkaUnitExists:
		err = fillJobConfigWithSubmitRequestKafkaUnit(jc, req)
	case fileUnitExists:
		err = fillJobConfigWithSubmitRequestFileUnit(jc, req)
	}
	return
}

// whichSourceUnit tells which source unit is inside rpc
func whichSourceUnit(source *jobapi.Source) (whichUnit int) {
	if nil == source {
		whichUnit = emptySourceUnit
	} else if k := source.GetKafka(); nil != k {
		whichUnit = kafkaUnitExists
	} else if f := source.GetFile(); nil != f {
		whichUnit = fileUnitExists
	}
	return
}

func fillJobConfigWithSubmitRequestKafkaUnit(jc *jobconfig.JobConfig, req *jobapi.SubmitJobRequest) (err error) {
	jc.Kafka, err = getKafkaJobConfigBySubmitRequest(req)
	if nil != err {
		return
	}
	err = jc.Kafka.Validate()
	return
}

func fillJobConfigWithSubmitRequestFileUnit(jc *jobconfig.JobConfig, req *jobapi.SubmitJobRequest) (err error) {
	jc.File, err = getFileJobConfigBySubmitRequest(req)
	return
}

func getBatchFromSubmitRequest(sjr *jobapi.SubmitJobRequest) (maxCount int64, intervalMs int64) {
	channel := getChannelFromSubmitRequest(sjr)
	if nil == channel || nil == channel.GetWindow() || nil == channel.GetWindow().GetBatch() {
		return
	}
	batch := channel.GetWindow().GetBatch()
	maxCount, intervalMs = batch.GetMaxCount(), batch.GetIntervalMs()
	return
}

func getBatchWindowFromSubmitRequest(sjr *jobapi.SubmitJobRequest) (windowSize uint64, windowStatement string) {
	channel := getChannelFromSubmitRequest(sjr)
	if nil == channel || nil == channel.GetWindow() || nil == channel.GetWindow().GetBatch() {
		return
	}
	window := channel.GetWindow()
	windowSize, windowStatement = uint64(window.GetWindowSize()), window.GetWindowStatement()
	return
}

// getKafkaJobConfigSubmit coverts jobapi request to kafkaconfig.Config
func getKafkaJobConfigBySubmitRequest(sjr *jobapi.SubmitJobRequest) (*kafkaconfig.Config, error) {
	request := sjr.GetSource().GetKafka()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := getWorkSchemaFromSubmitRequest(sjr)
	output, err := getJobConfigOutput(sjr)
	if nil != err {
		return nil, err
	}
	maxRow, interval := getBatchFromSubmitRequest(sjr)
	batchInterval, batchSQL := getBatchWindowFromSubmitRequest(sjr)
	config := kafkaconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: getJobConfigKafkaSource(request),
		Input:  getJobConfigInput(request.Input, sjr),
		Output: output,
		Commit: kafkaconfig.ConfigKafkaCommit{
			MaxRow:   maxRow,
			Interval: interval,
		},
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
		Task: kafkaconfig.ConfigTask{
			BatchInterval: batchInterval,
			BatchSQL:      batchSQL,
		},
		Properties: request.GetRdkafkaProp(),
	}

	err = config.Validate()
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// getJobConfigKafkaSource coverts jobapi.KafkaSource to kafkaconfig.ConfigKafkaSource
func getJobConfigKafkaSource(source *jobapi.KafkaSource) kafkaconfig.ConfigKafkaSource {
	return kafkaconfig.ConfigKafkaSource{
		Brokers: source.Brokers,
		Topic:   source.Topic,
	}
}

func getChannelFromSubmitRequest(request *jobapi.SubmitJobRequest) (channel *jobapi.GreenplumChannel) {
	if nil == request.GetChannel() {
		return nil
	}
	return request.GetChannel().GetGpdbChannel()
}

// get work_schema from request
// if it's empty, use Target.Schema
func getWorkSchemaFromSubmitRequest(request *jobapi.SubmitJobRequest) (workSchema string) {
	channel := getChannelFromSubmitRequest(request)
	if nil == channel {
		return ""
	}
	workSchema = channel.GetWorkSchema()
	if "" != workSchema {
		return
	}
	// use target.schema
	workSchema = request.GetTarget().GetGpdb().GetSchema()
	if "" != workSchema {
		return
	}
	// use db dafault schema
	workSchema = shared.DefaultSchemaName
	return
}

// error limit
func getErrorLimitFromSubmitRequest(request *jobapi.SubmitJobRequest) (errorLimit string) {
	channel := getChannelFromSubmitRequest(request)
	if nil == channel {
		return ""
	}
	return channel.GetErrorLimit()
}

func getModeFromSubmitRequest(request *jobapi.SubmitJobRequest) *jobapi.Mode {
	channel := getChannelFromSubmitRequest(request)
	if nil == channel {
		return nil
	}
	return channel.GetMode()
}

// special for mode get filter
type filterGetter interface {
	GetFilterExpression() string
}

// get filter expression from mode
func getFilterExpressionFromMode(mode *jobapi.Mode) (filterExpression string) {
	var fg filterGetter
	if nil == mode || nil == mode.GetUnit() {
		return
	}
	switch mode.GetUnit().(type) {
	case *jobapi.Mode_Insert:
		fg = mode.GetInsert()
	case *jobapi.Mode_Update:
		fg = mode.GetUpdate()
	case *jobapi.Mode_Merge:
		fg = mode.GetMerge()
	}
	return fg.GetFilterExpression()
}

func getFilterExpressionFromSubmitRequest(request *jobapi.SubmitJobRequest) (filterExpression string) {
	mode := getModeFromSubmitRequest(request)
	filterExpression = getFilterExpressionFromMode(mode)
	return
}

// getJobConfigInput coverts jobapi.InputConfig to shared.ConfigInput
func getJobConfigInput(input *jobapi.InputConfig, request *jobapi.SubmitJobRequest) shared.ConfigInput {
	return shared.ConfigInput{
		Option:     getJobConfigKafkaInputOption(input.Option),
		ErrorLimit: getErrorLimitFromSubmitRequest(request),
		Filter:     getFilterExpressionFromSubmitRequest(request),
	}
}

// getJobConfigOutput get shared.ConfigOutput from request
func getJobConfigOutput(request *jobapi.SubmitJobRequest) (shared.ConfigOutput, error) {
	target := request.GetTarget().GetGpdb()
	schema := target.GetSchema()
	if "" == schema {
		// db default schema
		schema = shared.DefaultSchemaName
	}
	op := &shared.ConfigOutput{
		Table:  target.GetTable(),
		Schema: schema,
	}
	mode := getModeFromSubmitRequest(request)
	// if empty, return default mode
	if nil == mode || nil == mode.GetUnit() {
		op.Mode = shared.ModeInsert
		return *op, nil
	}
	setOutputOptionByMode(op, mode) // set mode stuff
	channel := getChannelFromSubmitRequest(request)
	op.Mapping = getConfigOutputMappingFromChannelMapping(channel)
	return *op, nil
}

// rpc mapping to config mapping
func getConfigOutputMappingFromChannelMapping(channel *jobapi.GreenplumChannel) (mapping []shared.ColumnMap) {
	if nil == channel {
		return
	}
	maps := channel.GetMapping()
	length := len(maps)
	if 0 == length {
		return
	}
	mapping = make([]shared.ColumnMap, length)
	var i int
	for name, expression := range maps {
		mapping[i].Name = name
		mapping[i].Expression = expression
		i++
	}
	return
}

// config mapping to rpc mapping
func getChannelMappingFromConfigOutputMapping(maps []shared.ColumnMap) (channelMap map[string]string) {
	channelMap = make(map[string]string, len(maps))
	for _, m := range maps {
		channelMap[m.Name] = m.Expression
	}
	return
}

// set jobconfig Output Mode
func setOutputOptionByMode(op *shared.ConfigOutput, mode *jobapi.Mode) (err error) {
	switch mode.GetUnit().(type) {
	case *jobapi.Mode_Insert:
		setOutputOptionByModeInsert(op, mode.GetInsert())
	case *jobapi.Mode_Update:
		setOutputOptionByModeUpdate(op, mode.GetUpdate())
	case *jobapi.Mode_Merge:
		setOutputOptionByModeMerge(op, mode.GetMerge())
	default:
		err = shared.ErrUnknownMode
	}
	return
}

func setOutputOptionByModeInsert(op *shared.ConfigOutput, im *jobapi.InsertMode) {
	op.Mode = shared.ModeInsert
}

func setOutputOptionByModeUpdate(op *shared.ConfigOutput, um *jobapi.UpdateMode) {
	op.Mode = shared.ModeUpdate
	op.MatchColumns = um.MatchColumns
	op.UpdateColumns = um.UpdateColumns
	op.OrderColumns = um.OrderColumns
	op.UpdateCondition = um.UpdateCondition
}

func setOutputOptionByModeMerge(op *shared.ConfigOutput, mm *jobapi.MergeMode) {
	op.Mode = shared.ModeMerge
	op.MatchColumns = mm.MatchColumns
	op.UpdateColumns = mm.UpdateColumns
	op.OrderColumns = mm.OrderColumns
	op.UpdateCondition = mm.UpdateCondition
	op.DeleteCondition = mm.DeleteCondition
}

// getJobConfigKafkaInputOption coverts jobapi.OptionConfig to shared.ConfigInputOption
func getJobConfigKafkaInputOption(option *jobapi.OptionConfig) shared.ConfigInputOption {
	columns := make([]shared.Column, len(option.Columns))
	for i := range option.Columns {
		columns[i].Name = option.Columns[i].Name
		columns[i].Type = option.Columns[i].Type
	}
	formatOption := shared.ConfigInputOption{
		Columns:  columns,
		Format:   option.Format,
		Location: int(option.Location),
	}
	switch option.Format {
	case "KEYVALUE":
		key := getJobConfigKafkaInputOption(option.KeyValueOption.Key)
		formatOption.KeyValueOption.KeyOption = &key
		value := getJobConfigKafkaInputOption(option.KeyValueOption.Value)
		formatOption.KeyValueOption.ValueOption = &value
	case "AVRO":
		formatOption.AvroOption.SchemaURL = option.AvroOption.SchemaUrl
	case "DELIMITED":
		formatOption.DelimitedOption.Delimiter = option.DelimitedOption.Delimiter
	case "CUSTOM":
		formatOption.CustomOption.Name = option.CustomOption.Name
		formatOption.CustomOption.ParamStr = option.CustomOption.ParamStr
	}

	return formatOption
}

// getFileJobConfigBySubmitRequest coverts jobapi request to fileconfig.Config
func getFileJobConfigBySubmitRequest(sjr *jobapi.SubmitJobRequest) (*fileconfig.Config, error) {
	request := sjr.GetSource().GetFile()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := getWorkSchemaFromSubmitRequest(sjr)
	output, err := getJobConfigOutput(sjr)
	if nil != err {
		return nil, err
	}
	config := fileconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: getJobConfigFileSource(request),
		Input:  getJobConfigInput(request.Input, sjr),
		Output: output,
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
	}
	err = config.Validate()
	if err != nil {
		return nil, err
	}
	return &config, nil
}

// getJobConfigFileSource coverts jobapi.FileSource to fileconfig.ConfigFileSource
func getJobConfigFileSource(source *jobapi.FileSource) fileconfig.ConfigFileSource {
	// use first uri as file config source
	// TODO enable multiple uri later
	var uri string
	if len(source.Uri) != 0 {
		uri = source.Uri[0]
	}
	return fileconfig.ConfigFileSource{
		Url: uri,
	}
}

// *********** end of converting SubmitJobRequest(rpc) to jobconfig.JobConfig ***********

// *********** begin of converting jobconfig.JobConfig to SubmitJobRequest(rpc) ***********

// JobConfig2SubmitJobRequest converts to SubmitJobRequest.
func JobConfig2SubmitJobRequest(jc *jobconfig.JobConfig) (req *jobapi.SubmitJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "JobConfig2SubmitJobRequest failed") }()
	req = &jobapi.SubmitJobRequest{}
	kunit, funit := jc.Kafka, jc.File
	switch {
	case nil == kunit && nil == funit:
		err = errLackOfSource
	case nil != kunit && nil != funit:
		err = errOnlyOneUnitIsSupported
	case nil != kunit:
		err = fillSubmitJobRequestWithJobConfigKafka(req, jc)
	case nil != funit:
		err = fillSubmitJobRequestWithJobConfigFile(req, jc)
	}
	return
}

func fillSubmitJobRequestWithJobConfigKafka(req *jobapi.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	fillSubmitJobRequestTarget(req, jc.Kafka.DBConnection, jc.Kafka.Output.Schema, jc.Kafka.Output.Table)
	fillSubmitJobRequestSchedule(req, jc.Kafka.Schedule)
	fillSubmitJobRequestUnitKafka(req, jc)
	err = fillSubmitJobRequestChannel(req, jc.Kafka.Input, jc.Kafka.Output, jc.Kafka.Metadata.Schema)
	if nil != err {
		return
	}
	err = fillSubmitJobRequestChannelBatchWindowByKafka(req, jc.Kafka)
	return
}

func fillSubmitJobRequestWithJobConfigFile(req *jobapi.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	fillSubmitJobRequestTarget(req, jc.File.DBConnection, jc.File.Output.Schema, jc.File.Output.Table)
	fillSubmitJobRequestSchedule(req, jc.File.Schedule)
	fillSubmitJobRequestUnitFile(req, jc)
	err = fillSubmitJobRequestChannel(req, jc.File.Input, jc.File.Output, jc.File.Metadata.Schema)
	return
}

func fillSubmitJobRequestTarget(req *jobapi.SubmitJobRequest, dbconf shared.GreenplumConnection, schema string, table string) {
	targetDB := getPbTargetUnitByDBConf(dbconf, schema, table)
	req.Target = &jobapi.Target{Unit: targetDB}
}

func fillSubmitJobRequestSchedule(req *jobapi.SubmitJobRequest, schedule shared.ConfigSchedule) {
	if schedule.MaxRetries == 0 {
		return
	}
	jobSchedule := &jobapi.JobSchedule{
		RetryInterval: schedule.RetryInterval,
		MaxRetries:    int32(schedule.MaxRetries),
	}
	if nil != req.Option {
		req.Option.Schedule = jobSchedule
		return
	}
	req.Option = &jobapi.JobOption{
		Schedule: jobSchedule,
	}
	return
}

// BatchWindow
func getBatchWindowFromConfigCommitAndTask(maxCount int64, intervalMs int64, windowSize int64, windowStatement string) (bw *jobapi.BatchWindow) {
	batch := &jobapi.Batch{
		MaxCount:   maxCount,
		IntervalMs: intervalMs,
	}
	bw = &jobapi.BatchWindow{
		Batch:           batch,
		WindowSize:      windowSize,
		WindowStatement: windowStatement,
	}
	return
}

// the channel must be set before
func fillSubmitJobRequestChannelBatchWindowByKafka(req *jobapi.SubmitJobRequest, kf *kafkaconfig.Config) (err error) {
	batchWindow := getBatchWindowFromConfigCommitAndTask(kf.Commit.MaxRow, kf.Commit.Interval, int64(kf.Task.BatchInterval), kf.Task.BatchSQL)
	gpdbChannel := req.GetChannel().GetGpdbChannel()
	gpdbChannel.Window = batchWindow
	return
}

func fillSubmitJobRequestChannel(req *jobapi.SubmitJobRequest, input shared.ConfigInput, output shared.ConfigOutput, workSchema string) (err error) {
	mode, err := getModeFromConfig(input, output)
	if nil != err {
		return
	}
	maps := getChannelMappingFromConfigOutputMapping(output.Mapping)
	channel := &jobapi.Channel_GpdbChannel{
		GpdbChannel: &jobapi.GreenplumChannel{
			ErrorLimit: input.ErrorLimit,
			Mode:       mode,
			Mapping:    maps,
			WorkSchema: workSchema,
		},
	}
	req.Channel = &jobapi.Channel{Unit: channel}
	return
}

func getModeFromConfig(input shared.ConfigInput, output shared.ConfigOutput) (mode *jobapi.Mode, err error) {
	mode, err = modeFactory(output, input.Filter)
	return
}

// make a mode
func modeFactory(op shared.ConfigOutput, filter string) (mode *jobapi.Mode, err error) {
	modeType := op.Mode
	switch {
	case "" == modeType, strings.EqualFold(modeType, shared.ModeInsert):
		mode = &jobapi.Mode{Unit: newInsertMode(filter, op)}
	case strings.EqualFold(modeType, shared.ModeUpdate):
		mode = &jobapi.Mode{Unit: newUpdateMode(filter, op)}
	case strings.EqualFold(modeType, shared.ModeMerge):
		mode = &jobapi.Mode{Unit: newMergeMode(filter, op)}
	default:
		err = util.ErrWrapf(shared.ErrUnknownMode, modeType)
	}
	return
}

func newInsertMode(filterExpression string, op shared.ConfigOutput) *jobapi.Mode_Insert {
	return &jobapi.Mode_Insert{
		Insert: &jobapi.InsertMode{
			FilterExpression: filterExpression,
		},
	}
}

func newUpdateMode(filterExpression string, op shared.ConfigOutput) *jobapi.Mode_Update {
	return &jobapi.Mode_Update{
		Update: &jobapi.UpdateMode{
			FilterExpression: filterExpression,
			MatchColumns:     op.MatchColumns,
			UpdateColumns:    op.UpdateColumns,
			OrderColumns:     op.OrderColumns,
			UpdateCondition:  op.UpdateCondition,
		},
	}
}

func newMergeMode(filterExpression string, op shared.ConfigOutput) *jobapi.Mode_Merge {
	return &jobapi.Mode_Merge{
		Merge: &jobapi.MergeMode{
			FilterExpression: filterExpression,
			MatchColumns:     op.MatchColumns,
			UpdateColumns:    op.UpdateColumns,
			OrderColumns:     op.OrderColumns,
			UpdateCondition:  op.UpdateCondition,
			DeleteCondition:  op.DeleteCondition,
		},
	}
}

func fillSubmitJobRequestUnitKafka(req *jobapi.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	k, err := kafkaConfig2KafkaUnit(jc.Kafka)
	if nil != err {
		return
	}
	req.Source = &jobapi.Source{Unit: &jobapi.Source_Kafka{Kafka: k}}
	return
}

func fillSubmitJobRequestUnitFile(req *jobapi.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	f, err := fileConfig2FileUnit(jc.File)
	if nil != err {
		return
	}
	req.Source = &jobapi.Source{Unit: &jobapi.Source_File{File: f}}
	return
}

func getPbTargetUnitByDBConf(dbconf shared.GreenplumConnection, schema string, table string) *jobapi.Target_Gpdb {
	targetDB := &jobapi.Target_Gpdb{
		Gpdb: &jobapi.GreenplumTarget{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int32(dbconf.Port),
			Schema:   schema,
			Table:    table,
		},
	}
	return targetDB
}

func kafkaConfig2KafkaUnit(config *kafkaconfig.Config) (*jobapi.KafkaSource, error) {
	req := &jobapi.KafkaSource{
		Topic:   config.Source.Topic,
		Brokers: config.Source.Brokers,
		Input: &jobapi.InputConfig{
			Option: getInputOption(&config.Input.Option),
		},
		RdkafkaProp: config.Properties,
	}
	return req, nil
}

func fileConfig2FileUnit(config *fileconfig.Config) (*jobapi.FileSource, error) {
	req := &jobapi.FileSource{
		Uri: []string{config.Source.Url},
		Input: &jobapi.InputConfig{
			Option: getInputOption(&config.Input.Option),
		},
	}
	return req, nil
}

func getInputOption(option *shared.ConfigInputOption) *jobapi.OptionConfig {
	config := &jobapi.OptionConfig{
		Format:   option.Format,
		Location: int32(option.Location),
	}
	for i := range option.Columns {
		config.Columns = append(config.Columns, &jobapi.Column{
			Name: option.Columns[i].Name,
			Type: option.Columns[i].Type,
		})
	}
	switch option.Format {
	case "KEYVALUE":
		config.KeyValueOption = &jobapi.KeyValueOption{
			Key:   getInputOption(option.KeyValueOption.KeyOption),
			Value: getInputOption(option.KeyValueOption.ValueOption),
		}
	case "AVRO":
		config.AvroOption = &jobapi.AvroOption{
			SchemaUrl: option.AvroOption.SchemaURL,
		}
	case "DELIMITED":
		config.DelimitedOption = &jobapi.DelimitedOption{
			Delimiter: option.DelimitedOption.Delimiter,
		}
	case "CUSTOM":
		config.CustomOption = &jobapi.CustomOption{
			Name:     option.CustomOption.Name,
			ParamStr: option.CustomOption.ParamStr,
		}
	}
	return config
}

// *********** end of converting jobconfig.JobConfig to SubmitJobRequest(rpc) ***********
