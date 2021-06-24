package dataconfig

import (
	"errors"
	"strconv"

	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// ConfigInput is config input file
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Filter     string
	ErrorLimit shared.ErrorLimit
}

// Config is the internal struct for data config
type Config struct {
	DBConnection shared.GreenplumConnection
	Input        ConfigInput
	Output       shared.ConfigOutput
	Metadata     shared.ConfigMetadata
}

var (
	errInvalidMode = errors.New("Invalid operation mode")
)

func (c *Config) GetInput() *shared.ConfigInput {
	return &shared.ConfigInput{
		//Columns: getColumns(c.Input),
		Filter:     c.Input.Filter,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetOutput gets ConfigOutput, part of ConfigContainer
func (c *Config) GetOutput() *shared.ConfigOutput {
	return &c.Output
}

// GetOutputs returns ConfigOutput for data config
func (c *Config) GetOutputs() []*shared.ConfigOutput {
	return []*shared.ConfigOutput{&c.Output}
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule gets ConfigSchedule, not available for data API
func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return nil
}

// GetConfigKeyByID is empty for data config
func (c *Config) GetConfigKeyByID(id int) string {
	return ""
}

// GetDBConfigByConnectRequest gets GPDB connection config from connect reqeust
func GetDBConfigByConnectRequest(req *api.ConnectRequest) (gpConn shared.GreenplumConnection) {
	gpConn = shared.GreenplumConnection{
		Database: req.GetDB(),
		User:     req.GetUsername(),
		Password: req.GetPassword(),
		Host:     req.GetHost(),
		Port:     int(req.GetPort()),
	}
	return
	// TODO: handle UseSSL. It is not used in current implementation
}

func getDataConfigOutput(req *api.OpenRequest) (output shared.ConfigOutput, err error) {
	output = shared.ConfigOutput{
		Table:  req.GetTableName(),
		Schema: req.GetSchemaName(),
	}

	switch option := req.Option.(type) {
	case *api.OpenRequest_InsertOption:
		output.Mode = shared.ModeInsert
	case *api.OpenRequest_UpdateOption:
		output.Mode = shared.ModeUpdate
		output.MatchColumns = option.UpdateOption.GetMatchColumns()
		output.UpdateColumns = option.UpdateOption.GetUpdateColumns()
		output.UpdateCondition = option.UpdateOption.GetCondition()
	case *api.OpenRequest_MergeOption:
		output.Mode = shared.ModeMerge
		output.MatchColumns = option.MergeOption.GetMatchColumns()
		output.UpdateColumns = option.MergeOption.GetUpdateColumns()
		output.UpdateCondition = option.MergeOption.Condition
	default:
		return shared.ConfigOutput{}, errInvalidMode
	}

	return
}

func convertErrorLimit(count int64, percentage int32) (errorLimit string) {
	if count != 0 {
		errorLimit = strconv.FormatInt(count, 10)
	} else if percentage != 0 {
		errorLimit = strconv.Itoa(int(percentage)) + "%"
	} else {
		errorLimit = "0"
	}
	return
}

// input columns for data API only have name, so set dummy type
// for load engine compatible
func getInputColumns(cols []string) (column []shared.Column) {
	column = make([]shared.Column, len(cols))
	for i, c := range cols {
		column[i].Name = c
		column[i].Type = shared.KeywordIgnored
	}
	return
}

func getDataConfigInput(req *api.OpenRequest) (input ConfigInput, err error) {
	inputOption := &shared.ConfigInputOption{
		Format: "PROTOBUF",
	}
	errorLimit := ""
	switch option := req.Option.(type) {
	case *api.OpenRequest_InsertOption:
		errorLimit = convertErrorLimit(option.InsertOption.GetErrorLimitCount(), option.InsertOption.GetErrorLimitPercentage())
		inputOption.Columns = getInputColumns(option.InsertOption.GetInsertColumns())
	case *api.OpenRequest_UpdateOption:
		errorLimit = convertErrorLimit(option.UpdateOption.GetErrorLimitCount(), option.UpdateOption.GetErrorLimitPercentage())
	case *api.OpenRequest_MergeOption:
		errorLimit = convertErrorLimit(option.MergeOption.GetErrorLimitCount(), option.MergeOption.GetErrorLimitPercentage())
		inputOption.Columns = getInputColumns(option.MergeOption.GetInsertColumns())
	}

	input.Content, err = shared.NewSourceDataFormatterFromConfigInputOption(inputOption)
	if err != nil {
		return
	}

	input.ErrorLimit, err = shared.NewErrorLimit(errorLimit)
	return
}

// GetDataConfigByOpenRequest gets data config from open request for load engine
func GetDataConfigByOpenRequest(req *api.OpenRequest) (config *Config, err error) {
	defer func() { err = util.ErrWrap(err, "GetDataConfigByOpenRequest failed") }()

	output, err := getDataConfigOutput(req)
	if err != nil {
		return
	}
	input, err := getDataConfigInput(req)
	if err != nil {
		return
	}

	config = &Config{
		Input:  input,
		Output: output,
		Metadata: shared.ConfigMetadata{
			Schema: req.GetStagingSchema(),
		},
	}
	return config, nil
}
