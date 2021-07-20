package common

import (
	"errors"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// This file is an intermediate approach to convert struct between protobuf types and the types defined by youself
// it is an intermediate step to keep compatible between new rpc types and self-defined types
//
// the submit job life cycle yaml file, job config struct and pb struct
//
// cli -> read a yaml file(1) -> parse to type -> jobconfig.JobConfig(2)
// cli -> convert jobconfig.JobConfig(2) to proto request type -> api.XxxRequest(3)
// server -> got ptroto request type api.XxxRequest(3) -> parse to type ->  jobconfig.JobConfig(2)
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
	errLackOfTarget              = errors.New("lack of target")
	errLackOfSource              = errors.New("lack of source")
	errOnlyOneUnitIsSupported    = errors.New("only one unit is supported")
	errRequestSourceContentEmpty = errors.New("source data format request is empty")
	errUnknownSourceDataFormat   = errors.New("unknown source data format")
)

// *********** begin of converting SubmitJobRequest(rpc) to jobconfig.JobConfig ***********

// SubmitJobRequest2JobConfig converts to JobConfig.
func SubmitJobRequest2JobConfig(req *api.SubmitJobRequest) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "SubmitJobRequest2JobConfig failed") }()
	if err = checkTarget(req.GetTarget()); nil != err {
		return
	}
	jc = jobconfig.NewJobConfig(nil, nil)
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

func checkTarget(target *api.Target) error {
	if nil == target || nil == target.GetGpdb() {
		return errLackOfTarget
	}
	return nil
}

// whichSourceUnit tells which source unit is inside rpc
func whichSourceUnit(source *api.Source) (whichUnit int) {
	if nil == source {
		whichUnit = emptySourceUnit
	} else if k := source.GetKafka(); nil != k {
		whichUnit = kafkaUnitExists
	} else if f := source.GetFile(); nil != f {
		whichUnit = fileUnitExists
	}
	return
}

func fillJobConfigWithSubmitRequestKafkaUnit(jc *jobconfig.JobConfig, req *api.SubmitJobRequest) (err error) {
	defer func() { err = util.ErrWrapf(err, "fillJobConfigWithSubmitRequestKafkaUnit failed") }()
	jc.Kafka, err = getKafkaJobConfigBySubmitRequest(req)
	if nil != err {
		return
	}
	jc.Kafka.Standardize()
	err = jc.Kafka.Validate()
	return
}

func fillJobConfigWithSubmitRequestFileUnit(jc *jobconfig.JobConfig, req *api.SubmitJobRequest) (err error) {
	defer func() { err = util.ErrWrapf(err, "fillJobConfigWithSubmitRequestFileUnit failed") }()
	jc.File, err = getFileJobConfigBySubmitRequest(req)
	if nil != err {
		return
	}
	jc.File.Standardize()
	err = jc.File.Validate()
	return
}

func getStaging(option *api.JobOption) bool {
	if option == nil {
		return false
	}
	return option.SaveFailingBatch
}

func getAutoRecover(option *api.JobOption) bool {
	if option == nil {
		return false
	}
	return option.RecoverFailingBatch
}
func getConsistency(option *api.JobOption) string {
	if option == nil {
		return kafkaconfig.ConsistencyEmpty
	}
	return option.Consistency
}

func getConfigSchedule(option *api.JobOption) (sche shared.ConfigSchedule, err error) {
	defer func() { err = util.ErrWrapf(err, "getConfigSchedule failed") }()
	if nil == option || nil == option.GetSchedule() {
		return
	}
	schedule := option.GetSchedule()
	sche = shared.ConfigSchedule{
		RetryInterval: schedule.GetRetryInterval(),
		MaxRetries:    int(schedule.GetMaxRetries()),
	}
	err = sche.Validate()
	return
}

func getBatchFromSubmitRequest(sjr *api.SubmitJobRequest) (maxCount int64, intervalMs int64, idleDuration int32) {
	channel := getChannelFromSubmitRequest(sjr)
	if nil == channel || nil == channel.GetBatchWindow() || nil == channel.GetBatchWindow().GetBatch() {
		return
	}
	batch := channel.GetBatchWindow().GetBatch()
	maxCount, intervalMs = batch.GetMaxCount(), batch.GetIntervalMs()
	idleDuration = batch.GetIdleDurationMs()
	return
}

func getBatchWindowFromSubmitRequest(sjr *api.SubmitJobRequest) (windowSize uint64, windowStatement string) {
	channel := getChannelFromSubmitRequest(sjr)
	if nil == channel || nil == channel.GetBatchWindow() || nil == channel.GetBatchWindow().GetBatch() {
		return
	}
	window := channel.GetBatchWindow()
	windowSize, windowStatement = uint64(window.GetWindowSize()), window.GetWindowStatement()
	return
}

// getKafkaJobConfigSubmit coverts api request to kafkaconfig.Config
func getKafkaJobConfigBySubmitRequest(sjr *api.SubmitJobRequest) (config *kafkaconfig.Config, err error) {
	defer func() { err = util.ErrWrap(err, "getKafkaJobConfigBySubmitRequest failed") }()
	request := sjr.GetSource().GetKafka()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := getWorkSchemaFromSubmitRequest(sjr)
	output, err := getJobConfigOutput(sjr)
	if nil != err {
		return
	}
	// TODO: handle v3 config
	// outputs, err := getJobConfigOutputs(sjr)
	// if nil != err {
	// 	return
	// }
	input, err := getKafkaJobConfigInput(sjr)
	if nil != err {
		return
	}
	option := sjr.JobOption
	sche, err := getConfigSchedule(option)
	if nil != err {
		return
	}
	maxRow, interval, idleTime := getBatchFromSubmitRequest(sjr)
	batchInterval, batchSQL := getBatchWindowFromSubmitRequest(sjr)
	config = &kafkaconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},
		Source:  getJobConfigKafkaSource(request),
		Input:   input,
		Output:  &output,
		Outputs: nil,
		Commit: kafkaconfig.ConfigKafkaCommit{
			MaxRow:              maxRow,
			Interval:            interval,
			IdleDuration:        int(idleTime),
			SaveFailingBatch:    getStaging(option),
			RecoverFailingBatch: getAutoRecover(option),
			Consistency:         getConsistency(option),
		},
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
		Task: kafkaconfig.ConfigTask{
			BatchInterval: batchInterval,
			BatchSQL:      batchSQL,
		},
		Properties: request.GetRdkafkaProp(),
		Schedule:   sche,
	}
	err = config.Validate()
	return
}

// getJobConfigKafkaSource coverts api.KafkaSource to kafkaconfig.ConfigKafkaSource
func getJobConfigKafkaSource(source *api.KafkaSource) kafkaconfig.ConfigKafkaSource {
	return kafkaconfig.ConfigKafkaSource{
		Brokers:        source.GetBrokers(),
		Topic:          source.GetTopic(),
		Partitions:     source.GetPartitions(),
		FallbackOffset: GetFallbackOffsetFromSource(source),
	}
}

func GetFallbackOffsetFromSource(source *api.KafkaSource) string {
	fallback := source.GetFallbackOffset()
	if nil == fallback || nil == fallback.GetUnit() {
		return ""
	}
	switch fallback.GetUnit().(type) {
	case *api.KafkaFallbackOffset_Earliest:
		return kafkaconfig.FallbackEarliest
	case *api.KafkaFallbackOffset_Latest:
		return kafkaconfig.FallbackLatest
	default:
		return ""
	}
}

func getChannelFromSubmitRequest(request *api.SubmitJobRequest) (channel *api.GPDBExternalTable) {
	if nil == request.GetChannel() {
		return nil
	}
	return request.GetChannel().GetGpdbExternalTable()
}

// get work_schema from request
// if it's empty, use Target.Schema
func getWorkSchemaFromSubmitRequest(request *api.SubmitJobRequest) (workSchema string) {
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
func getErrorLimitFromSubmitRequest(request *api.SubmitJobRequest) (errorLimit shared.ErrorLimit, err error) {
	defer func() { err = util.ErrWrap(err, "getErrorLimitFromSubmitRequest failed") }()
	channel := getChannelFromSubmitRequest(request)
	if nil == channel {
		errorLimit, err = shared.NewErrorLimit("")
		return
	}
	errorLimit, err = shared.NewErrorLimit(channel.GetErrorLimit())
	return
}

func getModeFromSubmitRequest(request *api.SubmitJobRequest) *api.Mode {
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
func getFilterExpressionFromMode(mode *api.Mode) (filterExpression string) {
	var fg filterGetter
	if nil == mode || nil == mode.GetUnit() {
		return
	}
	switch mode.GetUnit().(type) {
	case *api.Mode_Insert:
		fg = mode.GetInsert()
	case *api.Mode_Update:
		fg = mode.GetUpdate()
	case *api.Mode_Merge:
		fg = mode.GetMerge()
	default:
		return
	}

	return fg.GetFilterExpression()
}

func getFilterExpressionFromSubmitRequest(request *api.SubmitJobRequest) (filterExpression string) {
	mode := getModeFromSubmitRequest(request)
	filterExpression = getFilterExpressionFromMode(mode)
	return
}

// getKafkaJobConfigInput coverts api.InputConfig to shared.ConfigInput
func getKafkaJobConfigInput(request *api.SubmitJobRequest) (input kafkaconfig.ConfigInput, err error) {
	defer func() { err = util.ErrWrap(err, "getKafkaJobConfigInput failed") }()
	errorLimit, err := getErrorLimitFromSubmitRequest(request)
	if nil != err {
		return
	}
	k, v, m, err := getSourceKafkaContentFromPb(request)
	if nil != err {
		return
	}
	keyContent, err := pb2sourceDataFormatter(k)
	if nil != err {
		return
	}
	valueContent, err := pb2sourceDataFormatter(v)
	if nil != err {
		return
	}
	meta, err := pb2sourceDataFormatter(m)
	if nil != err {
		return
	}
	input = kafkaconfig.ConfigInput{
		Filter:     getFilterExpressionFromSubmitRequest(request),
		ErrorLimit: errorLimit,
		Key:        keyContent,
		Value:      valueContent,
		Meta:       meta,
	}
	return
}

// getJobConfigOutput get shared.ConfigOutput from request
func getJobConfigOutput(request *api.SubmitJobRequest) (shared.ConfigOutput, error) {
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
	err := setOutputOptionByMode(op, mode) // set mode stuff
	if err != nil {
		return shared.ConfigOutput{}, err
	}
	channel := getChannelFromSubmitRequest(request)
	op.Mapping = getConfigOutputMappingFromChannelMapping(channel)
	return *op, nil
}

// rpc mapping to config mapping
func getConfigOutputMappingFromChannelMapping(channel *api.GPDBExternalTable) (mapping []shared.ColumnMap) {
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
func setOutputOptionByMode(op *shared.ConfigOutput, mode *api.Mode) (err error) {
	switch mode.GetUnit().(type) {
	case *api.Mode_Insert:
		setOutputOptionByModeInsert(op, mode.GetInsert())
	case *api.Mode_Update:
		setOutputOptionByModeUpdate(op, mode.GetUpdate())
	case *api.Mode_Merge:
		setOutputOptionByModeMerge(op, mode.GetMerge())
	default:
		err = shared.ErrUnknownMode
	}
	return
}

func setOutputOptionByModeInsert(op *shared.ConfigOutput, im *api.InsertMode) {
	op.Mode = shared.ModeInsert
}

func setOutputOptionByModeUpdate(op *shared.ConfigOutput, um *api.UpdateMode) {
	op.Mode = shared.ModeUpdate
	op.MatchColumns = um.MatchColumns
	op.UpdateColumns = um.UpdateColumns
	op.OrderColumns = um.OrderColumns
	op.UpdateCondition = um.UpdateCondition
}

func setOutputOptionByModeMerge(op *shared.ConfigOutput, mm *api.MergeMode) {
	op.Mode = shared.ModeMerge
	op.MatchColumns = mm.MatchColumns
	op.UpdateColumns = mm.UpdateColumns
	op.OrderColumns = mm.OrderColumns
	op.UpdateCondition = mm.UpdateCondition
	op.DeleteCondition = mm.DeleteCondition
}

func getSourceKafkaContentFromPb(request *api.SubmitJobRequest) (key, value, meta *api.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, " getSourceFileContentFromPb failed") }()
	kafka := request.GetSource().GetKafka()
	if nil == kafka {
		err = errRequestSourceContentEmpty
		return
	}
	key, value, meta = kafka.GetKeyContent(), kafka.GetValueContent(), kafka.GetMeta()
	return
}

func getSourceFileContentFromPb(request *api.SubmitJobRequest) (content, meta *api.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, " getSourceFileContentFromPb failed") }()
	if nil == request.GetSource().GetFile() || nil == request.GetSource().GetFile().GetContent() {
		err = errRequestSourceContentEmpty
		return
	}
	content = request.GetSource().GetFile().GetContent()
	meta = request.GetSource().GetFile().GetMeta()
	return
}

// getFileJobConfigInput coverts api.InputConfig to shared.ConfigInput
func getFileJobConfigInput(request *api.SubmitJobRequest) (input fileconfig.ConfigInput, err error) {
	defer func() { err = util.ErrWrap(err, "getFileJobConfigInput failed") }()
	errorLimit, err := getErrorLimitFromSubmitRequest(request)
	if nil != err {
		return
	}
	fileSourceContent, fileSourceMeta, err := getSourceFileContentFromPb(request)
	if nil != err {
		return
	}
	content, err := pb2sourceDataFormatter(fileSourceContent)
	if nil != err {
		return
	}
	meta, err := pb2sourceDataFormatter(fileSourceMeta)
	if nil != err {
		return
	}
	input = fileconfig.ConfigInput{
		Filter:     getFilterExpressionFromSubmitRequest(request),
		ErrorLimit: errorLimit,
		Content:    content,
		Meta:       meta,
	}
	return
}

// getFileJobConfigBySubmitRequest coverts api request to fileconfig.Config
func getFileJobConfigBySubmitRequest(sjr *api.SubmitJobRequest) (config *fileconfig.Config, err error) {
	defer func() { err = util.ErrWrap(err, "getFileJobConfigBySubmitRequest failed") }()
	request := sjr.GetSource().GetFile()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := getWorkSchemaFromSubmitRequest(sjr)
	output, err := getJobConfigOutput(sjr)
	if nil != err {
		return
	}
	input, err := getFileJobConfigInput(sjr)
	if nil != err {
		return
	}
	sche, err := getConfigSchedule(sjr.GetJobOption())
	if nil != err {
		return
	}
	config = &fileconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: getJobConfigFileSource(request),
		Input:  input,
		Output: output,
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
		Schedule: sche,
	}
	err = config.Validate()
	return
}

// getJobConfigFileSource coverts api.FileSource to fileconfig.ConfigFileSource
func getJobConfigFileSource(source *api.FileSource) fileconfig.ConfigFileSource {
	// use first uri as file config source
	// TODO enable multiple uri later
	var uri string
	if len(source.Uri) != 0 {
		uri = source.Uri[0]
	}
	return fileconfig.ConfigFileSource{
		URL: uri,
	}
}

// *********** end of converting SubmitJobRequest(rpc) to jobconfig.JobConfig ***********

// *********** begin of converting jobconfig.JobConfig to SubmitJobRequest(rpc) ***********

// JobConfig2SubmitJobRequest converts to SubmitJobRequest.
func JobConfig2SubmitJobRequest(jc *jobconfig.JobConfig) (req *api.SubmitJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "JobConfig2SubmitJobRequest failed") }()
	req = &api.SubmitJobRequest{}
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

func fillSubmitJobRequestJobOptionKafka(req *api.SubmitJobRequest, kconfig *kafkaconfig.Config) {
	if kconfig.Commit.SaveFailingBatch || kconfig.Commit.Consistency != kafkaconfig.ConsistencyEmpty {
		req.JobOption = &api.JobOption{
			SaveFailingBatch:    kconfig.Commit.SaveFailingBatch,
			RecoverFailingBatch: kconfig.Commit.RecoverFailingBatch,
			Consistency:         kconfig.Commit.Consistency,
		}
	}
	fillSubmitJobRequestSchedule(req, kconfig.Schedule)
}

func fillSubmitJobRequestWithJobConfigKafka(req *api.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	schema := jc.Kafka.GetKafkaOutputSchema()
	table := jc.Kafka.GetKafkaOutputTable()
	fillSubmitJobRequestTarget(req, jc.Kafka.DBConnection, schema, table)
	fillSubmitJobRequestJobOptionKafka(req, jc.Kafka)
	err = fillSubmitJobRequestUnitKafka(req, jc)
	if nil != err {
		return
	}
	kafkaConf := jc.Kafka
	output := kafkaConf.GetOutput()
	err = fillSubmitJobRequestChannel(req, *output, kafkaConf.Input.Filter, kafkaConf.Input.ErrorLimit.String(), kafkaConf.Metadata.Schema)
	if nil != err {
		return
	}
	err = fillSubmitJobRequestChannelBatchWindowByKafka(req, jc.Kafka)
	return
}

func fillSubmitJobRequestWithJobConfigFile(req *api.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	fillSubmitJobRequestTarget(req, jc.File.DBConnection, jc.File.Output.Schema, jc.File.Output.Table)
	fillSubmitJobRequestSchedule(req, jc.File.Schedule)
	err = fillSubmitJobRequestUnitFile(req, jc)
	if err != nil {
		return
	}
	fileConf := jc.File
	err = fillSubmitJobRequestChannel(req, fileConf.Output, fileConf.Input.Filter, fileConf.Input.ErrorLimit.String(), fileConf.Metadata.Schema)
	return
}

func fillSubmitJobRequestTarget(req *api.SubmitJobRequest, dbconf shared.GreenplumConnection, schema string, table string) {
	targetDB := getPbTargetUnitByDBConf(dbconf, schema, table)
	req.Target = &api.Target{Unit: targetDB}
}

func fillSubmitJobRequestSchedule(req *api.SubmitJobRequest, schedule shared.ConfigSchedule) {
	if schedule.MaxRetries == 0 {
		return
	}
	jobSchedule := &api.Schedule{
		RetryInterval: schedule.RetryInterval,
		MaxRetries:    int64(schedule.MaxRetries),
	}
	if nil != req.JobOption {
		req.JobOption.Schedule = jobSchedule
		return
	}
	req.JobOption = &api.JobOption{
		Schedule: jobSchedule,
	}
}

// BatchWindow
func getBatchWindowFromConfigCommitAndTask(c kafkaconfig.ConfigKafkaCommit, t kafkaconfig.ConfigTask) (bw *api.BatchWindow) {
	batch := &api.Batch{
		MaxCount:       c.MaxRow,
		IntervalMs:     c.Interval,
		IdleDurationMs: int32(c.IdleDuration),
	}
	bw = &api.BatchWindow{
		Batch:           batch,
		WindowSize:      int64(t.BatchInterval),
		WindowStatement: t.BatchSQL,
	}
	return
}

// the channel must be set before
func fillSubmitJobRequestChannelBatchWindowByKafka(req *api.SubmitJobRequest, kf *kafkaconfig.Config) (err error) {
	batchWindow := getBatchWindowFromConfigCommitAndTask(kf.Commit, kf.Task)
	gpdbChannel := req.GetChannel().GetGpdbExternalTable()
	gpdbChannel.BatchWindow = batchWindow
	return
}

func fillSubmitJobRequestChannel(req *api.SubmitJobRequest, output shared.ConfigOutput, filter, errorLimit, workSchema string) (err error) {
	mode, err := getModeFromConfig(filter, output)
	if nil != err {
		return
	}
	maps := getChannelMappingFromConfigOutputMapping(output.Mapping)
	channel := &api.Channel_GpdbExternalTable{
		GpdbExternalTable: &api.GPDBExternalTable{
			ErrorLimit: errorLimit,
			Mode:       mode,
			Mapping:    maps,
			WorkSchema: workSchema,
		},
	}
	req.Channel = &api.Channel{Unit: channel}
	return
}

func getModeFromConfig(filter string, output shared.ConfigOutput) (mode *api.Mode, err error) {
	mode, err = modeFactory(output, filter)
	return
}

// make a mode
func modeFactory(op shared.ConfigOutput, filter string) (mode *api.Mode, err error) {
	modeType := op.Mode
	switch {
	case "" == modeType, strings.EqualFold(modeType, shared.ModeInsert):
		mode = &api.Mode{Unit: newInsertMode(filter, op)}
	case strings.EqualFold(modeType, shared.ModeUpdate):
		mode = &api.Mode{Unit: newUpdateMode(filter, op)}
	case strings.EqualFold(modeType, shared.ModeMerge):
		mode = &api.Mode{Unit: newMergeMode(filter, op)}
	default:
		err = util.ErrWrapf(shared.ErrUnknownMode, modeType)
	}
	return
}

func newInsertMode(filterExpression string, op shared.ConfigOutput) *api.Mode_Insert {
	return &api.Mode_Insert{
		Insert: &api.InsertMode{
			FilterExpression: filterExpression,
		},
	}
}

func newUpdateMode(filterExpression string, op shared.ConfigOutput) *api.Mode_Update {
	return &api.Mode_Update{
		Update: &api.UpdateMode{
			FilterExpression: filterExpression,
			MatchColumns:     op.MatchColumns,
			UpdateColumns:    op.UpdateColumns,
			OrderColumns:     op.OrderColumns,
			UpdateCondition:  op.UpdateCondition,
		},
	}
}

func newMergeMode(filterExpression string, op shared.ConfigOutput) *api.Mode_Merge {
	return &api.Mode_Merge{
		Merge: &api.MergeMode{
			FilterExpression: filterExpression,
			MatchColumns:     op.MatchColumns,
			UpdateColumns:    op.UpdateColumns,
			OrderColumns:     op.OrderColumns,
			UpdateCondition:  op.UpdateCondition,
			DeleteCondition:  op.DeleteCondition,
		},
	}
}

func fillSubmitJobRequestUnitKafka(req *api.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	k, err := kafkaConfig2KafkaUnit(jc.Kafka)
	if nil != err {
		return
	}
	req.Source = &api.Source{Unit: &api.Source_Kafka{Kafka: k}}
	return
}

func fillSubmitJobRequestUnitFile(req *api.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	f, err := fileConfig2FileUnit(jc.File)
	if nil != err {
		return
	}
	req.Source = &api.Source{Unit: &api.Source_File{File: f}}
	return
}

func getPbTargetUnitByDBConf(dbconf shared.GreenplumConnection, schema string, table string) *api.Target_Gpdb {
	targetDB := &api.Target_Gpdb{
		Gpdb: &api.GPDBTarget{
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

func kafkaConfig2KafkaUnit(config *kafkaconfig.Config) (req *api.KafkaSource, err error) {
	defer func() { err = util.ErrWrap(err, "kafkaConfig2FileUnit failed") }()
	keyContent, err := sourceDataFormatter2pb(config.Input.Key)
	if nil != err {
		return
	}
	valueContent, err := sourceDataFormatter2pb(config.Input.Value)
	if nil != err {
		return
	}
	meta, err := sourceDataFormatter2pb(config.Input.Meta)
	if nil != err {
		return
	}
	fallbackOffset, err := SourceFallbackOffset2pb(config.Source.FallbackOffset)
	if nil != err {
		return
	}
	req = &api.KafkaSource{
		Topic:          config.Source.Topic,
		Brokers:        config.Source.Brokers,
		Partitions:     config.Source.Partitions,
		KeyContent:     keyContent,
		ValueContent:   valueContent,
		Meta:           meta,
		RdkafkaProp:    config.Properties,
		FallbackOffset: fallbackOffset,
	}
	return
}

func SourceFallbackOffset2pb(reset string) (pbReset *api.KafkaFallbackOffset, err error) {
	switch {
	case reset == "":
		return
	case strings.EqualFold(reset, kafkaconfig.FallbackEarliest):
		return &api.KafkaFallbackOffset{
			Unit: &api.KafkaFallbackOffset_Earliest{
				Earliest: true,
			},
		}, nil
	case strings.EqualFold(reset, kafkaconfig.FallbackLatest):
		return &api.KafkaFallbackOffset{
			Unit: &api.KafkaFallbackOffset_Latest{
				Latest: true,
			},
		}, nil
	default:
		return nil, kafkaconfig.ErrFallbackOffsetInvalid
	}
}

func fileConfig2FileUnit(config *fileconfig.Config) (req *api.FileSource, err error) {
	defer func() { err = util.ErrWrap(err, "fileConfig2FileUnit failed") }()
	content, err := sourceDataFormatter2pb(config.Input.Content)
	if nil != err {
		return
	}
	meta, err := sourceDataFormatter2pb(config.Input.Meta)
	if nil != err {
		return
	}
	req = &api.FileSource{
		Uri:     []string{config.Source.URL},
		Content: content,
		Meta:    meta,
	}
	return
}

// *********** end of converting jobconfig.JobConfig to SubmitJobRequest(rpc) ***********

/*
************ begin of SourceDataFormat 2 pb ************
 */

func avroFormat2pb(af *shared.AvroFormat) *api.SourceDataFormat_Avro {
	return &api.SourceDataFormat_Avro{
		Avro: &api.FormatAvro{
			SourceColumnName:       af.SourceColumnName,
			SchemaUrl:              af.SchemaURL,
			SchemaPathOnGpdb:       af.SchemaPathOnGpdb,
			SchemaCaOnGpdb:         af.SchemaCaOnGpdb,
			SchemaCertOnGpdb:       af.SchemaCertOnGpdb,
			SchemaKeyOnGpdb:        af.SchemaKeyOnGpdb,
			SchemaMinTlsVersion:    af.SchemaMinTlsVersion,
			BytesToBase64:          af.BytesToBase64,
			IgnoreDeserializeError: af.IgnoreDeserializeError,
		},
	}
}

func binaryFormat2pb(bf *shared.BinaryFormat) *api.SourceDataFormat_Binary {
	return &api.SourceDataFormat_Binary{
		Binary: &api.FormatBinary{
			SourceColumnName: bf.SourceColumnName,
		},
	}
}

func csvFormat2pb(cf *shared.CSVFormat) *api.SourceDataFormat_Csv {
	return &api.SourceDataFormat_Csv{
		Csv: &api.FormatCSV{
			Columns:           columns2pb(cf.Columns),
			Delimiter:         cf.Delimiter,
			Quote:             cf.Quote,
			Null:              cf.Null,
			Escape:            cf.Escape,
			ForceNotNull:      cf.ForceNotNull,
			Newline:           cf.NewLine,
			FillMissingFields: cf.FillMissingFields,
			Header:            cf.Header,
		},
	}
}

func delimitedFormat2pb(df *shared.DelimitedFormat) *api.SourceDataFormat_Delimited {
	return &api.SourceDataFormat_Delimited{
		Delimited: &api.FormatDelimited{
			Columns:   columns2pb(df.Columns),
			Delimiter: df.Delimiter,
		},
	}
}

func jsonFormat2pb(jf *shared.JSONFormat) *api.SourceDataFormat_Json {
	return &api.SourceDataFormat_Json{
		Json: &api.FormatJSON{
			Column: column2pb(jf.Column),
		},
	}
}

func customFormat2pb(cf *shared.CustomFormat) *api.SourceDataFormat_Custom {
	return &api.SourceDataFormat_Custom{
		Custom: &api.FormatCustom{
			Columns: columns2pb(cf.Columns),
			Name:    cf.Name,
			Options: cf.Options,
		},
	}
}

func columns2pb(columns []shared.Column) []*api.IntermediateColumn {
	got := make([]*api.IntermediateColumn, len(columns))
	for i, column := range columns {
		if c := column2pb(column); nil != c {
			got[i] = c

		}
	}
	return got
}

func column2pb(column shared.Column) *api.IntermediateColumn {
	if "" == column.Name || "" == column.Type {
		return nil
	}
	return &api.IntermediateColumn{
		Name: column.Name,
		Type: column.Type,
	}
}

// converts share.SourceDataFormatter interface to pb SourceDataFormat
func sourceDataFormatter2pb(dft shared.SourceDataFormatter) (got *api.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "sourceDataFormatter2pb failed") }()
	if nil == dft {
		return
	}
	got = new(api.SourceDataFormat)
	switch df := dft.(type) {
	case *shared.AvroFormat:
		got.Unit = avroFormat2pb(df)
	case *shared.BinaryFormat:
		got.Unit = binaryFormat2pb(df)
	case *shared.CSVFormat:
		got.Unit = csvFormat2pb(df)
	case *shared.DelimitedFormat:
		got.Unit = delimitedFormat2pb(df)
	case *shared.JSONFormat:
		got.Unit = jsonFormat2pb(df)
	case *shared.CustomFormat:
		got.Unit = customFormat2pb(df)
	default:
		err = shared.ErrorUnknownDataFormat
	}
	return
}

/*
************ end of SourceDataFormat 2 pb ************
 */

/*
************ begin of pb 2 SourceDataFormat ************
 */

func pb2Columns(columns []*api.IntermediateColumn) []shared.Column {
	got := make([]shared.Column, len(columns))
	for i, column := range columns {
		if c, ok := pb2Column(column); ok {
			got[i] = c
		}
	}
	return got
}

func pb2Column(column *api.IntermediateColumn) (got shared.Column, ok bool) {
	if nil == column {
		return
	}
	got = shared.Column{
		Name: column.GetName(),
		Type: column.GetType(),
	}
	ok = true
	return
}

func pb2AvroFormat(af *api.FormatAvro) (*shared.AvroFormat, error) {
	return shared.NewAvroFormat(
		&shared.AvroFormatOpts{
			SourceColumnName:       af.GetSourceColumnName(),
			SchemaURL:              af.GetSchemaUrl(),
			SchemaPathOnGpdb:       af.GetSchemaPathOnGpdb(),
			BytesToBase64:          af.GetBytesToBase64(),
			IgnoreDeserializeError: af.GetIgnoreDeserializeError(),
			SchemaCaOnGpdb:         af.GetSchemaCaOnGpdb(),
			SchemaCertOnGpdb:       af.GetSchemaCertOnGpdb(),
			SchemaKeyOnGpdb:        af.GetSchemaKeyOnGpdb(),
			SchemaMinTlsVersion:    af.GetSchemaMinTlsVersion(),
		})
}

func pb2BinaryFormat(bf *api.FormatBinary) (*shared.BinaryFormat, error) {
	return shared.NewBinaryFormat(bf.GetSourceColumnName())
}

func pb2CSVFormat(cf *api.FormatCSV) (*shared.CSVFormat, error) {
	columns := pb2Columns(cf.GetColumns())
	return shared.NewCSVFormat(columns,
		&shared.CSVFormatOpts{
			Delimiter:         cf.GetDelimiter(),
			Quote:             cf.GetQuote(),
			Null:              cf.GetNull(),
			Escape:            cf.GetEscape(),
			ForceNotNull:      cf.GetForceNotNull(),
			NewLine:           cf.GetNewline(),
			FillMissingFields: cf.GetFillMissingFields(),
			Header:            cf.GetHeader(),
		})
}

func pb2DelimitedFormat(df *api.FormatDelimited) (*shared.DelimitedFormat, error) {
	columns := pb2Columns(df.GetColumns())
	delimiter := df.GetDelimiter()
	return shared.NewDelimitedFormat(columns, delimiter)
}

func pb2JSONFormat(jf *api.FormatJSON) (*shared.JSONFormat, error) {
	column, _ := pb2Column(jf.GetColumn()) // Is it valid to config empty column when format is json?
	return shared.NewJSONFormat(column.Name, column.Type)
}

func pb2CustomFormat(cf *api.FormatCustom) (*shared.CustomFormat, error) {
	columns := pb2Columns(cf.GetColumns())
	name := cf.GetName()
	options := cf.GetOptions()
	return shared.NewCustomFormat(columns, name, strings.Join(options, ","))
}

// converts pb SourceDataFormat to share.SourceDataFormatter interface.
func pb2sourceDataFormatter(df *api.SourceDataFormat) (got shared.SourceDataFormatter, err error) {
	defer func() { err = util.ErrWrap(err, "pb2sourceDataFormatter failed") }()
	if nil == df || nil == df.GetUnit() {
		return
	}
	switch {
	case nil != df.GetAvro():
		got, err = pb2AvroFormat(df.GetAvro())
	case nil != df.GetBinary():
		got, err = pb2BinaryFormat(df.GetBinary())
	case nil != df.GetCsv():
		got, err = pb2CSVFormat(df.GetCsv())
	case nil != df.GetDelimited():
		got, err = pb2DelimitedFormat(df.GetDelimited())
	case nil != df.GetJson():
		got, err = pb2JSONFormat(df.GetJson())
	case nil != df.GetCustom():
		got, err = pb2CustomFormat(df.GetCustom())
	default:
		err = errUnknownSourceDataFormat
	}
	return
}

/*
************ end of pb 2 SourceDataFormat ************
 */

// GetJobNameFromPb returns optional job name from pb request.
func GetJobNameFromPb(request *api.SubmitJobRequest) (name string) {
	if nil != request.GetJobOption() {
		name = request.GetJobOption().GetName()
	}
	return
}

// GetTatgetFromPBJobInfo fetchs GreenplumTarget from JobInfo
func GetTatgetFromPBJobInfo(info *api.JobInfo) *api.GPDBTarget {
	t := info.GetTarget()
	if nil == t {
		return nil
	}
	return t.GetGpdb()
}

// GetTopicOrURLFromJobInfo fetchs topic or url from JobInfo
func GetTopicOrURLFromJobInfo(info *api.JobInfo) (topicOrURL string) {
	source := info.GetSource()
	switch {
	case source.GetKafka() != nil:
		topicOrURL = source.GetKafka().GetTopic()
	case source.GetFile() != nil:
		topicOrURL = strings.Join(source.GetFile().GetUri(), ",")
	}
	return
}
