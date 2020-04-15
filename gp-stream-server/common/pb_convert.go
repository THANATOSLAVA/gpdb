package common

import (
	"errors"
	"strconv"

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
// Besides, the history command also need yaml file, but only Kafka job is supported.
//
// The above is so complex and redudant. We will solve this step by step.
// What we have done:
// move all SubmitJobRequest convert logics including (2)_to_(3), (3)_to_(2) here
// move all HistoryRequest convert logics including (2)_to_(3), (3)_to_(2) here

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
	return
}

func fillJobConfigWithSubmitRequestFileUnit(jc *jobconfig.JobConfig, req *jobapi.SubmitJobRequest) (err error) {
	jc.File, err = getFileJobConfigBySubmitRequest(req)
	return
}

// getKafkaJobConfigSubmit coverts jobapi request to kafkaconfig.Config
func getKafkaJobConfigBySubmitRequest(sjr *jobapi.SubmitJobRequest) (*kafkaconfig.Config, error) {
	request := sjr.GetSource().GetKafka()
	dbconf := sjr.GetTarget().GetGpdb()
	schema := sjr.GetOption().GetMetadata().GetSchema()
	return getKafkaJobConfig(request, dbconf, schema)
}

// getKafkaJobConfig coverts jobapi request to kafkaconfig.Config
func getKafkaJobConfig(request *jobapi.KafkaSource, dbconf *jobapi.GreenplumTarget, schema string) (*kafkaconfig.Config, error) {
	maxRow, err := strconv.ParseInt(request.Commit.MaxRow, 10, 64)
	if err != nil {
		return nil, err
	}
	interval, err := strconv.ParseInt(request.Commit.Interval, 10, 64)
	if err != nil {
		return nil, err
	}
	timeout, err := strconv.ParseInt(request.Poll.Timeout, 10, 64)
	if err != nil {
		return nil, err
	}
	batchSize, err := strconv.Atoi(request.Poll.BatchSize)
	if err != nil {
		return nil, err
	}

	config := kafkaconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: getJobConfigKafkaSource(request),
		Input:  getJobConfigInput(request.Input),
		Output: getJobConfigOutput(request.Output),
		Commit: kafkaconfig.ConfigKafkaCommit{
			MaxRow:   maxRow,
			Interval: interval,
		},
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
		Poll: kafkaconfig.ConfigPoll{
			Timeout:   timeout,
			BatchSize: batchSize,
		},
		Task: kafkaconfig.ConfigTask{
			BatchSQL:      request.Task.BatchSql,
			BatchInterval: request.Task.BatchInterval,
		},
		Properties: request.Properties.Prop,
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

// getJobConfigInput coverts jobapi.InputConfig to shared.ConfigInput
func getJobConfigInput(input *jobapi.InputConfig) shared.ConfigInput {
	return shared.ConfigInput{
		Option:     getJobConfigKafkaInputOption(input.Option),
		ErrorLimit: input.ErrorLimit,
		Filter:     input.Filter,
	}
}

// getJobConfigOutput coverts jobapi.OutputConfig to shared.ConfigOutput
func getJobConfigOutput(output *jobapi.OutputConfig) shared.ConfigOutput {
	outputOption := shared.ConfigOutput{
		Table:  output.Table,
		Schema: output.Schema,
	}
	mapping := make([]shared.ColumnMap, len(output.Mappings))
	for i := range output.Mappings {
		mapping[i].Name = output.Mappings[i].Name
		mapping[i].Expression = output.Mappings[i].Expression
	}
	outputOption.Mapping = mapping

	outputOption.Mode = output.Mode
	outputOption.MatchColumns = output.MatchColumns
	outputOption.UpdateColumns = output.UpdateColumns
	outputOption.UpdateCondition = output.UpdateCondition

	return outputOption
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
	schema := sjr.GetOption().GetMetadata().GetSchema()
	config := fileconfig.Config{
		DBConnection: shared.GreenplumConnection{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int(dbconf.Port),
		},

		Source: getJobConfigFileSource(request),
		Input:  getJobConfigInput(request.Input),
		Output: getJobConfigOutput(request.Output),
		Metadata: shared.ConfigMetadata{
			Schema: schema,
		},
	}
	err := config.Validate()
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

// HistoryRequest2KafkaConfig gets Kafka Config from HistoryRequest
func HistoryRequest2KafkaConfig(req *jobapi.GetLoadHistoryRequest) (kconf *kafkaconfig.Config, err error) {
	defer func() { err = util.ErrWrapf(err, "HistoryRequest2KafkaConfig failed") }()
	// Caution:
	// A File job cannot be used for history api Currently.
	// So just return job config whih kafka config inside.
	sourceUnit := whichSourceUnit(req.GetConfig())
	if sourceUnit != kafkaUnitExists {
		err = errHistoryRequestMustHaveKafkaConfigInside
		return
	}
	targetDB := req.GetTarget().GetGpdb()
	kconf, err = getKafkaJobConfig(req.GetConfig().GetKafka(), targetDB, "")
	if nil != err {
		return
	}
	kconf.Metadata.Schema = req.GetMetadata().GetSchema() //set config.Metadata.Schema here because Metadata has been removed from config.Kafka/File
	return
}

// *********** begin of converting jobconfig.JobConfig to GetLoadHistoryRequest(rpc) ***********

// JobConfig2GetLoadHistoryRequest converts to GetLoadHistoryRequest
func JobConfig2GetLoadHistoryRequest(jc *jobconfig.JobConfig) (req *jobapi.GetLoadHistoryRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "JobConfig2GetLoadHistoryRequest failed") }()
	req = &jobapi.GetLoadHistoryRequest{}
	// Caution:
	// A File job cannot be used for history api Currently.
	// So there must be kafka config inside.
	if jc.Kafka == nil {
		err = errgLackOfKafkaUnit
		return
	}
	fillGetLoadHistoryRequestTarget(req, jc.Kafka.DBConnection)
	fillGetLoadHistoryRequestMetadata(req, jc.Kafka.Metadata.Schema)
	err = fillGetLoadHistoryRequestUnitKafka(req, jc)
	return
}

func fillGetLoadHistoryRequestUnitKafka(req *jobapi.GetLoadHistoryRequest, jc *jobconfig.JobConfig) (err error) {
	k, err := kafkaConfig2KafkaUnit(jc.Kafka)
	if nil != err {
		return
	}
	req.Config = &jobapi.Source{Unit: &jobapi.Source_Kafka{Kafka: k}}
	return
}

func fillGetLoadHistoryRequestTarget(req *jobapi.GetLoadHistoryRequest, dbconf shared.GreenplumConnection) {
	targetDB := getPbTargetUnitByDBConf(dbconf)
	req.Target = &jobapi.Target{Unit: targetDB}
}

func fillGetLoadHistoryRequestMetadata(req *jobapi.GetLoadHistoryRequest, schema string) {
	req.Metadata = &jobapi.MetadataConfig{Schema: schema}
}

// *********** end of converting jobconfig.JobConfig to GetLoadHistoryRequest(rpc) ***********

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
	fillSubmitJobRequestTarget(req, jc.Kafka.DBConnection)
	fillSubmitJobRequestMetadata(req, jc.Kafka.Metadata.Schema)
	fillSubmitJobRequestSchedule(req, jc.Kafka.Schedule)
	fillSubmitJobRequestUnitKafka(req, jc)
	return
}

func fillSubmitJobRequestWithJobConfigFile(req *jobapi.SubmitJobRequest, jc *jobconfig.JobConfig) (err error) {
	fillSubmitJobRequestTarget(req, jc.File.DBConnection)
	fillSubmitJobRequestMetadata(req, jc.File.Metadata.Schema)
	fillSubmitJobRequestSchedule(req, jc.File.Schedule)
	fillSubmitJobRequestUnitFile(req, jc)
	return
}

func fillSubmitJobRequestTarget(req *jobapi.SubmitJobRequest, dbconf shared.GreenplumConnection) {
	targetDB := getPbTargetUnitByDBConf(dbconf)
	req.Target = &jobapi.Target{Unit: targetDB}
}

func fillSubmitJobRequestMetadata(req *jobapi.SubmitJobRequest, schema string) {
	metadata := &jobapi.MetadataConfig{Schema: schema}
	if nil != req.Option {
		req.Option.Metadata = metadata
		return
	}
	req.Option = &jobapi.JobOption{Metadata: metadata}
}

func fillSubmitJobRequestSchedule(req *jobapi.SubmitJobRequest, schedule shared.ConfigSchedule) {
	if schedule.MaxRetries != 0 {
		req.Option.Schedule = &jobapi.JobSchedule{
			RetryInterval: schedule.RetryInterval,
			MaxRetries:    int32(schedule.MaxRetries),
		}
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

func getPbTargetUnitByDBConf(dbconf shared.GreenplumConnection) *jobapi.Target_Gpdb {
	targetDB := &jobapi.Target_Gpdb{
		Gpdb: &jobapi.GreenplumTarget{
			Database: dbconf.Database,
			User:     dbconf.User,
			Password: dbconf.Password,
			Host:     dbconf.Host,
			Port:     int32(dbconf.Port),
		},
	}
	return targetDB
}

func kafkaConfig2KafkaUnit(config *kafkaconfig.Config) (*jobapi.KafkaSource, error) {
	req := &jobapi.KafkaSource{
		Topic:   config.Source.Topic,
		Brokers: config.Source.Brokers,
		Input: &jobapi.InputConfig{
			Option:     getInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: getOutput(&config.Output),
		Commit: &jobapi.CommitConfig{
			MaxRow:   strconv.FormatInt(config.Commit.MaxRow, 10),
			Interval: strconv.FormatInt(config.Commit.Interval, 10),
		},
		Poll: &jobapi.PollConfig{
			Timeout:   strconv.FormatInt(config.Poll.Timeout, 10),
			BatchSize: strconv.Itoa(config.Poll.BatchSize),
		},
		Task: &jobapi.TaskConfig{
			BatchSql:      config.Task.BatchSQL,
			BatchInterval: config.Task.BatchInterval,
		},
		Properties: &jobapi.PropertyConfig{
			Prop: config.Properties,
		},
	}
	return req, nil
}

func fileConfig2FileUnit(config *fileconfig.Config) (*jobapi.FileSource, error) {
	req := &jobapi.FileSource{
		Uri: []string{config.Source.Url},
		Input: &jobapi.InputConfig{
			Option:     getInputOption(&config.Input.Option),
			Filter:     config.Input.Filter,
			ErrorLimit: config.Input.ErrorLimit,
		},
		Output: getOutput(&config.Output),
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

func getOutput(output *shared.ConfigOutput) *jobapi.OutputConfig {
	config := &jobapi.OutputConfig{
		Table:  output.Table,
		Schema: output.Schema,
	}

	for i := range output.Mapping {
		config.Mappings = append(config.Mappings, &jobapi.ColumnMap{
			Name:       output.Mapping[i].Name,
			Expression: output.Mapping[i].Expression,
		})
	}

	config.Mode = output.Mode
	config.MatchColumns = output.MatchColumns
	config.UpdateColumns = output.UpdateColumns
	config.UpdateCondition = output.UpdateCondition
	return config
}

// *********** end of converting jobconfig.JobConfig to SubmitJobRequest(rpc) ***********
