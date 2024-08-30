package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

func Serialize(source *jobconfig.JobConfig, version shared.Version) (string, error) {
	var (
		target shared.Serializable
		err    error
	)
	switch version {
	case shared.Version2:
		// for v2 style, only kafka job is supported now...
		if source.IsForeignSourceKafka() {
			if target, err = kafkaconfig.BuildV2FromConfig(source.ForeignSourceKafka); err != nil {
				return "", err
			}
		} else {
			return "", errors.New("can't parse job config to v2 for current job")
		}
	case shared.Version3:
		if target, err = JobConfigToV3(source); err != nil {
			return "", err
		}
	default:
		return "", errors.Errorf("can't serialize config to version: %s style yaml string now", version)
	}
	return target.Serialize()
}

// ConfigConvert converts v1/v2 style config to new style config.
// 1. parse to JobConfig
// 2. JobConfig to V3
// 3. V3 to Yaml
func ConfigConvert(content []byte) (replacement []byte, err error) {
	defer func() { err = util.ErrWrapf(err, "ConfigConvert failed") }()
	b, err := parseContentByV3(content)
	if err != nil {
		return
	}
	if b.MatchStyle() {
		// there is no need to convert, it's already new style config
		return content, nil
	}
	// content to job config
	jc, err := parseContentByConfigV1AndV2(content)
	if err != nil {
		return
	}
	v3, err := JobConfigToV3(jc)
	if err != nil {
		return
	}

	replacement, err = v3.Yaml()
	return
}

//**************** begin of JobConfig to V3 ****************

// JobConfigToV3 converts JobConfig struct to v3 struct
func JobConfigToV3(config *jobconfig.JobConfig) (v3 *V3, err error) {
	// rabbitmq job uses v3 config directly, no need to covert
	if config.IsForeignSourceKafka() {
		return kafkaToV3(config.ForeignSourceKafka)
	} else if config.IsForeignSourceFile() {
		return fileToV3(config.ForeignSourceFile)
	} else if config.IsForeignSourceRabbitMQ() {
		return rabbitmqToV3(config.ForeignSourceRabbitMQ)
	} else {
		return nil, jobconfig.ErrNoSourcesFound
	}
}

func kafkaToV3(kafka *kafkaconfig.ForeignSourceJobConfig) (v3 *V3, err error) {
	t, err := kafka2Targets(kafka)
	if nil != err {
		return nil, err
	}
	s, err := kafka2Sources(kafka)
	if nil != err {
		return nil, err
	}
	op, err := kafka2JobOption(kafka)
	if nil != err {
		return nil, err
	}
	v3, err = newV3(t, s, op)
	return
}

func kafka2Targets(kafka *kafkaconfig.ForeignSourceJobConfig) (targets []*OmniTarget, err error) {
	// db info
	db := kafka.DBConnection
	target := sharedDB2Target(db)
	// work schema
	workSchema := kafka.GetMetaSchema()
	target.setWorkSchema(workSchema)
	// filter
	filter := kafka.GetFilter()
	target.setFilterExpression(filter)
	// encoding
	encoding := kafka.GetEncoding()
	target.setEncoding(encoding)
	// error limit
	errLimit := kafka.GetErrLimit()
	target.setErrorLimit(errLimit)
	// tables
	tables, err := kafka2TargetTables(kafka)
	if nil != err {
		return nil, err
	}
	target.Tables = tables // set tables
	err = target.check()
	if nil != err {
		return nil, err
	}
	targets = []*OmniTarget{{Gpdb: target}}
	return
}

func kafka2TargetTables(kafka *kafkaconfig.ForeignSourceJobConfig) (tables []*GpdbTargetTable, err error) {
	if nil != kafka.Output {
		tables, err = sharedOutput2Tables(kafka.GetGreenplumOutput())
	} else {
		tables, err = sharedOutputs2Tables(kafka.Outputs)
	}
	return
}

func kafka2Sources(kafka *kafkaconfig.ForeignSourceJobConfig) (sources []*OmniSource, err error) {
	// format data
	var (
		input  = kafka.Input
		key    *OmniForeignSourceDataFormat
		value  *OmniForeignSourceDataFormat
		meta   *OmniForeignSourceDataFormat
		header *OmniForeignSourceDataFormat
	)
	if key, err = formatConvert(input.Key); err != nil {
		return nil, err
	}
	if value, err = formatConvert(input.Value); err != nil {
		return nil, err
	}
	if meta, err = formatConvert(input.Meta); err != nil {
		return nil, err
	}
	if header, err = formatConvert(input.Header); err != nil {
		return nil, err
	}

	// value transformer
	var transformer *OmniTransformer
	if input.Transformer != nil {
		transformer = &OmniTransformer{
			Path:       input.Transformer.Path,
			OnInit:     input.Transformer.OnInit,
			Transform:  input.Transformer.Transform,
			Properties: input.Transformer.Properties,
		}
	}

	// flat fields
	topic := kafka.GetTopic()
	brokers := kafka.GetBrokers()
	partitions := kafka.GetPartitions()
	properties := kafka.GetProperties()
	saveFailingBatch := kafka.GetSaveFailingBatch()
	recoverFailingBatch := kafka.GetRecoverFailingBatch()
	consistency := kafka.GetConsistency()
	fallbackOffset := kafka.GetFallbackOffset()
	// batch window
	maxCount := kafka.GetMaxCount()
	interval := kafka.GetIntervalMs()
	idleDuration := kafka.GetIdleDurationMs()
	windowSize := kafka.GetWindowSize()
	windowStatement := kafka.GetWindowStatement()
	prepareStatement := kafka.GetPrepareStatement()
	teardownStatement := kafka.GetTeardownStatement()
	readerPollSize := kafka.GetReaderPollSize()
	timeOut := kafka.GetTimeout()
	poll := &OmniKafkaPoll{
		ReaderPollSize: readerPollSize,
		TimeOut:        timeOut,
	}
	task := &OmniKafkaTask{
		BatchSize: &OmniBatchSize{
			MaxCount:       maxCount,
			IntervalMs:     interval,
			IdleDurationMs: idleDuration,
		},
		WindowSize:        windowSize,
		WindowStatement:   windowStatement,
		PrepareStatement:  prepareStatement,
		TeardownStatement: teardownStatement,
	}

	var kafkaHeader *OmniKafkaHeader
	if header != nil {
		kafkaHeader = &OmniKafkaHeader{OmniForeignSourceDataFormat: *header, BinaryHeaders: input.BinaryHeaders}
	}
	kafkaSource := &OmniKafkaSource{
		Topic:               topic,
		Brokers:             brokers,
		Partitions:          partitions,
		RdkafkaProp:         properties,
		SaveFailingBatch:    saveFailingBatch,
		RecoverFailingBatch: recoverFailingBatch,
		Consistency:         consistency,
		FallbackOffset:      fallbackOffset,
		Poll:                poll,
		Task:                task,
		KeyContent:          key,
		ValueContent:        value,
		Meta:                meta,
		Header:              kafkaHeader,
		Transformer:         transformer,
		ReadBuffer:          input.ReadBuffer,
	}
	source := &OmniSource{Kafka: kafkaSource}
	if err = source.check(); err != nil {
		return nil, err
	}
	return []*OmniSource{source}, nil
}

func kafka2JobOption(kafka *kafkaconfig.ForeignSourceJobConfig) (option *OmniJobOption, err error) {
	sche := kafka.Schedule
	alert := kafka.Alert
	option, err = newOmniJobOption(sche.MaxRetries, sche.RetryInterval,
		sche.RunningDuration, sche.AutoStopRestartInterval,
		sche.MaxRestartTimes, sche.QuitAtEOFAfter,
		alert.Command, alert.Timeout, alert.Workdir)
	return
}

func fileToV3(file *fileconfig.ForeignSourceJobConfig) (v3 *V3, err error) {
	t, err := file2Targets(file)
	if nil != err {
		return nil, err
	}
	s, err := file2Sources(file)
	if nil != err {
		return nil, err
	}
	op, err := file2JobOption(file)
	if nil != err {
		return nil, err
	}
	v3, err = newV3(t, s, op)
	return
}

func file2Targets(file *fileconfig.ForeignSourceJobConfig) (targets []*OmniTarget, err error) {
	db := file.DBConnection
	target := sharedDB2Target(db)
	workSchema := file.GetMetaSchema()
	target.setWorkSchema(workSchema)
	// filter
	filter := file.GetFilter()
	target.setFilterExpression(filter)
	// encoding
	encoding := file.GetEncoding()
	target.setEncoding(encoding)
	// error limit
	errLimit := file.GetErrLimit()
	target.setErrorLimit(errLimit)
	tables, err := sharedOutput2Tables(file.GetGreenplumOutput())
	if nil != err {
		return nil, err
	}
	target.Tables = tables // set tables
	err = target.check()
	if nil != err {
		return nil, err
	}
	targets = []*OmniTarget{{Gpdb: target}}
	return
}

func file2Sources(file *fileconfig.ForeignSourceJobConfig) (sources []*OmniSource, err error) {
	input := file.Input
	url := file.Source.URL
	exec := file.Source.EXEC
	content, err := formatConvert(input.Content)
	if nil != err {
		return nil, err
	}
	meta, err := formatConvert(input.Meta)
	if nil != err {
		return nil, err
	}

	var task *OmniTask
	if file.Task.PrepareSQL != "" || file.Task.TeardownSQL != "" {
		task = &OmniTask{
			PrepareStatement:  file.Task.PrepareSQL,
			TeardownStatement: file.Task.TeardownSQL,
		}
	} else {
		task = nil
	}

	fileSource := &OmniFileSource{
		Content: content,
		Meta:    meta,
		Task:    task,
	}

	if url != "" {
		fileSource.URI = []string{url}
	}
	if exec.Command != "" {
		fileSource.EXEC = (*OmniExecSource)(&exec)
	}

	source := &OmniSource{File: fileSource}
	sources = []*OmniSource{source}
	return sources, nil
}

func file2JobOption(file *fileconfig.ForeignSourceJobConfig) (option *OmniJobOption, err error) {
	sche := file.Schedule
	alert := file.Alert
	option, err = newOmniJobOption(sche.MaxRetries, sche.RetryInterval,
		sche.RunningDuration, sche.AutoStopRestartInterval,
		sche.MaxRestartTimes, sche.QuitAtEOFAfter,
		alert.Command, alert.Timeout, alert.Workdir)
	return
}

func rabbitmqToV3(rabbitmq *rabbitmqconfig.ForeignSourceJobConfig) (*V3, error) {
	var (
		sources []*OmniSource
		targets []*OmniTarget
		option  *OmniJobOption
		err     error
	)
	if sources, err = rabbitmq2Sources(rabbitmq); err != nil {
		return nil, err
	}
	if targets, err = rabbitmq2Targets(rabbitmq); err != nil {
		return nil, err
	}
	if option, err = rabbitmq2JobOption(rabbitmq); err != nil {
		return nil, err
	}
	return newV3(targets, sources, option)
}

func rabbitmq2Targets(rabbitmq *rabbitmqconfig.ForeignSourceJobConfig) (targets []*OmniTarget, err error) {
	db := rabbitmq.DBConnection
	target := sharedDB2Target(db)
	workSchema := rabbitmq.GetMetaSchema()
	target.setWorkSchema(workSchema)
	// filter
	filter := rabbitmq.Input.Filter
	target.setFilterExpression(filter)
	// encoding
	encoding := rabbitmq.GetEncoding()
	target.setEncoding(encoding)
	// error limit
	errLimit := rabbitmq.GetErrLimit()
	target.setErrorLimit(errLimit)
	tables, err := sharedOutput2Tables(rabbitmq.GetGreenplumOutput())
	if nil != err {
		return nil, err
	}
	target.Tables = tables // set tables
	err = target.check()
	if nil != err {
		return nil, err
	}
	targets = []*OmniTarget{{Gpdb: target}}
	return
}

func rabbitmq2Sources(rabbitmq *rabbitmqconfig.ForeignSourceJobConfig) (sources []*OmniSource, err error) {
	// format data
	input := rabbitmq.Input
	data, err := formatConvert(input.Data)
	if err != nil {
		return nil, err
	}
	meta, err := formatConvert(input.Meta)
	if err != nil {
		return nil, err
	}

	// value transformer
	var transformer *OmniTransformer
	if input.Transformer != nil {
		transformer = &OmniTransformer{
			Path:       input.Transformer.Path,
			OnInit:     input.Transformer.OnInit,
			Transform:  input.Transformer.Transform,
			Properties: input.Transformer.Properties,
		}
	}

	// flat fields
	maxCount := rabbitmq.GetMaxCount()
	interval := rabbitmq.GetIntervalMs()
	prepareStatement := rabbitmq.Task.PrepareSQL
	teardownStatement := rabbitmq.Task.TeardownSQL
	task := &OmniRabbitMQTask{
		BatchSize: &OmniBatchSize{
			MaxCount:   maxCount,
			IntervalMs: interval,
		},
		PrepareStatement:  prepareStatement,
		TeardownStatement: teardownStatement,
	}

	readerPollSize := rabbitmq.Poll.BatchSize
	timeOut := rabbitmq.Poll.Timeout
	poll := &OmniRabbitMQPoll{
		ReaderPollSize: readerPollSize,
		TimeOut:        int(timeOut),
	}

	rabbitmqSource := &OmniRabbitMQSource{
		Server:         rabbitmq.GetServer(),
		Vhost:          rabbitmq.GetVirtualHost(),
		SuperStream:    rabbitmq.GetSuperStream(),
		Stream:         rabbitmq.GetStream(),
		Queue:          rabbitmq.GetQueue(),
		Properties:     rabbitmq.Properties,
		Meta:           meta,
		DataContent:    data,
		Task:           task,
		Transformer:    transformer,
		Poll:           poll,
		Consistency:    rabbitmq.Commit.Consistency,
		FallbackOffset: rabbitmq.Source.FallbackOffset,
		ReadBuffer:     input.ReadBuffer,
	}
	source := &OmniSource{RabbitMQ: rabbitmqSource}
	if err = source.check(); err != nil {
		return nil, err
	}
	sources = []*OmniSource{source}
	return sources, nil
}

func rabbitmq2JobOption(rabbitmq *rabbitmqconfig.ForeignSourceJobConfig) (option *OmniJobOption, err error) {
	schedule := rabbitmq.Schedule
	alert := rabbitmq.Alert
	option, err = newOmniJobOption(schedule.MaxRetries, schedule.RetryInterval,
		schedule.RunningDuration, schedule.AutoStopRestartInterval,
		schedule.MaxRestartTimes, schedule.QuitAtEOFAfter,
		alert.Command, alert.Timeout, alert.Workdir)
	return
}

func sharedOutput2Tables(output *shared.ConfigGreenplumOutput) (tables []*GpdbTargetTable, err error) {
	table, err := sharedOutput2Table(output)
	if err != nil {
		return nil, err
	}
	tables = []*GpdbTargetTable{table} // new tables with only one member
	return
}

func sharedOutputs2Tables(outputs []*shared.ConfigGreenplumOutput) (tables []*GpdbTargetTable, err error) {
	l := len(outputs)
	tables = make([]*GpdbTargetTable, l)
	for i, output := range outputs {
		if tables[i], err = sharedOutput2Table(output); err != nil {
			return nil, err
		}
	}
	return tables, nil
}

func sharedOutput2Table(output *shared.ConfigGreenplumOutput) (table *GpdbTargetTable, err error) {
	mode, err := newModeBySharedOutput(output)
	if err != nil {
		return nil, err
	}
	table = &GpdbTargetTable{
		Table:  output.Table,
		Schema: output.Schema,
		Mode:   mode,
		Filter: output.Filter,
	}
	if len(output.Mapping) != 0 {
		table.Mapping = ColumnMappings(output.Mapping)
	}
	if output.Transformer != nil {
		table.Transformer = newTransformerBySharedTransformer(output.Transformer)
	}
	return table, nil
}

// shared.GreenplumConnection to OmniGPDBTarget
func sharedDB2Target(db shared.GreenplumConnection) (target *OmniGPDBTarget) {
	target = &OmniGPDBTarget{
		Database: db.Database,
		User:     db.User,
		Password: db.Password,
		Host:     db.Host,
		Port:     db.Port,
	}
	return
}

func newModeBySharedOutput(output *shared.ConfigGreenplumOutput) (mode *OmniMode, err error) {
	mode = &OmniMode{}
	modeType := output.Mode
	switch modeType {
	case shared.ModeInsert, "":
		mode.Insert = &OmniInsertMode{}
	case shared.ModeUpdate:
		mode.Update = &OmniUpdateMode{
			MatchColumns:    output.MatchColumns,
			UpdateColumns:   output.UpdateColumns,
			OrderColumns:    output.OrderColumns,
			UpdateCondition: output.UpdateCondition,
		}
	case shared.ModeMerge:
		mode.Merge = &OmniMergeMode{
			MatchColumns:    output.MatchColumns,
			UpdateColumns:   output.UpdateColumns,
			OrderColumns:    output.OrderColumns,
			UpdateCondition: output.UpdateCondition,
			DeleteCondition: output.DeleteCondition,
		}
	default:
		return nil, shared.ErrUnknownMode
	}
	return mode, nil
}

func newTransformerBySharedTransformer(source *shared.ConfigUDFTransformer) *UserDefinedFunctionTransformer {
	return &UserDefinedFunctionTransformer{Transform: source.Transform, Properties: source.Properties, Columns: source.Columns}
}

func formatConvert(ft shared.SourceDataFormatter) (got *OmniForeignSourceDataFormat, err error) {
	if ft == nil {
		return
	}
	got = &OmniForeignSourceDataFormat{}
	switch f := ft.(type) {
	case *shared.AvroSourceDataFormat:
		got.Avro, err = avroFormatConvert(f)
	case *shared.BinarySourceDataFormat:
		got.Binary, err = binaryFormatConvert(f)
	case *shared.CSVSourceDataFormat:
		got.CSV, err = csvFormatConvert(f)
	case *shared.DelimitedSourceDataFormat:
		got.Delimited, err = delimitedFormatConvert(f)
	case *shared.JSONSourceDataFormat:
		got.JSON, err = jsonFormatConvert(f)
	case *shared.CustomSourceDataFormat:
		got.Custom, err = customFormatConvert(f)
	default:
		err = shared.ErrorUnknownDataFormat
	}
	return
}

func avroFormatConvert(input *shared.AvroSourceDataFormat) (*OmniForeignSourceFormatAvro, error) {
	return &OmniForeignSourceFormatAvro{
		SourceColumnName:       input.SourceColumnName,
		SchemaURL:              input.SchemaURL,
		BytesToBase64:          input.BytesToBase64,
		IgnoreDeserializeError: input.IgnoreDeserializeError,
		SchemaPathOnGpdb:       input.SchemaPathOnGpdb,
		SchemaCaOnGpdb:         input.SchemaCaOnGpdb,
		SchemaCertOnGpdb:       input.SchemaCertOnGpdb,
		SchemaKeyOnGpdb:        input.SchemaKeyOnGpdb,
		SchemaMinTlsVersion:    input.SchemaMinTlsVersion,
		ShadowPasswd:           input.ShadowPasswd,
	}, nil
}

func binaryFormatConvert(input *shared.BinarySourceDataFormat) (*OmniForeignSourceFormatBinary, error) {
	return &OmniForeignSourceFormatBinary{input.SourceColumnName}, nil
}

func csvFormatConvert(in *shared.CSVSourceDataFormat) (*OmniForeignSourceFormatCSV, error) {
	return &OmniForeignSourceFormatCSV{
		Delimiter:         in.Delimiter,
		Columns:           batchToOmniColumns(in.Columns),
		Quote:             in.Quote,
		Null:              in.Null,
		Escape:            in.Escape,
		ForceNotNull:      in.ForceNotNull,
		NewLine:           in.NewLine,
		FillMissingFields: in.FillMissingFields,
		Header:            in.Header,
	}, nil
}

func delimitedFormatConvert(input *shared.DelimitedSourceDataFormat) (*OmniForeignSourceFormatDelimited, error) {
	return &OmniForeignSourceFormatDelimited{
		Delimiter: input.Delimiter,
		EolPrefix: input.EolPrefix,
		Quote:     input.Quote,
		Escape:    input.Escape,
		Columns:   batchToOmniColumns(input.Columns),
	}, nil
}

func jsonFormatConvert(input *shared.JSONSourceDataFormat) (*OmniForeignSourceFormatJSON, error) {
	return &OmniForeignSourceFormatJSON{
		Column: &OmniForeignSourceColumn{
			Name: input.Column.Name,
			Type: input.Column.Type,
		},
		IsJsonLines: input.IsJsonl,
		NewLine:     input.NewLine,
	}, nil
}

func customFormatConvert(input *shared.CustomSourceDataFormat) (*OmniForeignSourceFormatCustom, error) {
	return &OmniForeignSourceFormatCustom{
		Columns: batchToOmniColumns(input.Columns),
		Name:    input.Name,
		Options: input.Options,
	}, nil
}

func batchToOmniColumns(input []shared.Column) (got []*OmniForeignSourceColumn) {
	l := len(input)
	re := make([]*OmniForeignSourceColumn, l)
	for i, c := range input {
		re[i] = &OmniForeignSourceColumn{
			Name: c.Name,
			Type: c.Type,
		}
	}
	return re
}

//**************** end of JobConfig to V3 ****************
