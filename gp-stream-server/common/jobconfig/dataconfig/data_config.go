package dataconfig

import (
	"errors"
	"strconv"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var _ shared.ConfigCommonContainer = (*Config)(nil)

// ConfigInput is config input file
type ConfigInput struct {
	Content    shared.SourceDataFormatter
	Filter     string
	Encoding   string
	ErrorLimit shared.ErrorLimit
}

// Config is the internal struct for data config
type Config struct {
	DBConnection shared.GreenplumConnection
	Input        ConfigInput
	Output       shared.ConfigGreenplumOutput
	Metadata     shared.ConfigMetadata
}

var (
	errInvalidMode = errors.New("Invalid operation mode")
)

func (c *Config) GetForeignInput() *shared.ConfigForeignInput {
	return &shared.ConfigForeignInput{
		//Columns: getColumns(c.Input),
		Filter:     c.Input.Filter,
		Encoding:   c.Input.Encoding,
		ErrorLimit: c.Input.ErrorLimit,
	}
}

// GetGreenplumOutput gets ConfigGreenplumOutput, part of ConfigContainer
func (c *Config) GetGreenplumOutput() *shared.ConfigGreenplumOutput {
	return &c.Output
}

// GetGreenplumOutputs returns ConfigGreenplumOutput for data config
func (c *Config) GetGreenplumOutputs() []*shared.ConfigGreenplumOutput {
	return []*shared.ConfigGreenplumOutput{&c.Output}
}

func (c *Config) GetGreenplumInputs() []*shared.ConfigGreenplumInput {
	panic("unsupported by foreign source job")
}

// GetMetadata gets ConfigMetadata, part of ConfigContainer
func (c *Config) GetMetadata() *shared.ConfigMetadata {
	return &c.Metadata
}

// GetSchedule gets ConfigSchedule, not available for data API
func (c *Config) GetSchedule() *shared.ConfigSchedule {
	return nil
}

// GetAlert gets ConfigAlert, not available for data API
func (c *Config) GetAlert() *shared.ConfigAlert {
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

func getDataConfigOutput(req *api.OpenRequest) (output shared.ConfigGreenplumOutput, err error) {
	output = shared.ConfigGreenplumOutput{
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
		return shared.ConfigGreenplumOutput{}, errInvalidMode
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

func getColumns(cols []*api.IntermediateColumn) (column []shared.Column) {
	column = make([]shared.Column, len(cols))
	for i, c := range cols {
		column[i].Name = c.Name
		column[i].Type = c.Type
	}
	return
}

func transformAvro(avro *api.FormatAvro, inputoption *shared.ConfigInputOption) {
	inputoption.AvroOption.SchemaCaOnGpdb = avro.SchemaCaOnGpdb
	inputoption.AvroOption.SchemaKeyOnGpdb = avro.SchemaKeyOnGpdb
	inputoption.AvroOption.SchemaCertOnGpdb = avro.SchemaCertOnGpdb
	inputoption.AvroOption.IgnoreDeserializeError = avro.IgnoreDeserializeError
	inputoption.AvroOption.BytesToBase64 = avro.BytesToBase64
	inputoption.AvroOption.SchemaMinTlsVersion = avro.SchemaMinTlsVersion
	inputoption.AvroOption.ShadowPasswd = avro.ShadowPasswd
	inputoption.AvroOption.SchemaPathOnGpdb = avro.SchemaPathOnGpdb
	inputoption.AvroOption.SchemaURL = avro.SchemaUrl
}

func getDataConfigInput(req *api.OpenRequest) (input ConfigInput, err error) {
	inputOption := &shared.ConfigInputOption{}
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

	// set format as protobuf by default
	if req.Format == nil {
		req.Format = &api.OpenRequest_Proto{
			Proto: "PROTOBUF",
		}
	}

	switch dataType := req.Format.(type) {
	case *api.OpenRequest_Proto:
		inputOption.Format = "PROTOBUF"
	case *api.OpenRequest_Csv:
		inputOption.Format = "CSV"
		inputOption.CSVOption.Delimiter = req.GetCsv().Delimiter
		inputOption.CSVOption.Escape = req.GetCsv().Escape
		inputOption.CSVOption.FillMissingFields = req.GetCsv().FillMissingFields
		inputOption.CSVOption.Header = req.GetCsv().Header
		inputOption.CSVOption.ForceNotNull = req.GetCsv().ForceNotNull
		inputOption.CSVOption.NewLine = req.GetCsv().Newline
		inputOption.CSVOption.Null = req.GetCsv().Null
		inputOption.CSVOption.Quote = req.GetCsv().Quote
		inputOption.CSVOption.FormatJob = "dataAPI"
		inputOption.Columns = getColumns(req.GetCsv().Columns)
	case *api.OpenRequest_Delimited:
		inputOption.Format = "DELIMITED"
		inputOption.DelimitedOption.Delimiter = req.GetDelimited().Delimiter
		inputOption.Columns = getColumns(req.GetDelimited().Columns)
	case *api.OpenRequest_Avro:
		transformAvro(req.GetAvro(), inputOption)
		inputOption.Format = "AVRO"
		if req.GetAvro().SourceColumnName != "" {
			column := make([]shared.Column, 1)
			column[0].Name = req.GetAvro().SourceColumnName
			inputOption.Columns = column
		}
	case *api.OpenRequest_Json:
		inputOption.Format = "JSON"
		column := make([]shared.Column, 1)
		column[0].Name = req.GetJson().Column.Name
		column[0].Type = req.GetJson().Column.Type
		inputOption.Columns = column
	case *api.OpenRequest_Binary:
		inputOption.Format = "BINARY"
		if req.GetBinary().SourceColumnName != "" {
			column := make([]shared.Column, 1)
			column[0].Name = req.GetBinary().SourceColumnName
			inputOption.Columns = column
		}
	case *api.OpenRequest_Custom:
		inputOption.Format = "CUSTOM"
		inputOption.Columns = getColumns(req.GetCustom().Columns)
		inputOption.CustomOption.Name = req.GetCustom().Name
		params := strings.Join(req.GetCustom().Options, ",")
		inputOption.CustomOption.ParamStr = params
	default:
		gpss.Glogger.Errorf("%s formatter is not supported!", dataType)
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
