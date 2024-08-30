// Package parse is a package to parse all gpss submit job config files to internal structs.
// All job yaml files should be parsed by this package.
// To be compitable with older config V1/V2, this package also provides some functions to convert these to new style config.
package parse

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"

	"github.com/mitchellh/mapstructure"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"

	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v2"
)

var _ shared.Serializable = (*V3)(nil)

const (
	fileTypeYaml = "yaml"
	versionV3    = "v3"
)

// errors
var (
	errNoMemberExists          = errors.New("no member exists")
	errMoreThanOneMemberExists = errors.New("more than one member exists")
	errContentIsEmpty          = errors.New("content is empty")
	errSourceTypeUnknown       = errors.New("unknown source type")
)

// property errors
var (
	propertyNotFoundErrMsg = "can not find property %v in config file"
	propertyNotSetErrMsg   = "property %v is not set"
)

// OmniParseToSubmitRequest parses file to pb submit raw request.
// compatible with config V1/V2 and new rpc style config file
// case-insensitive in yaml file.
// ForeignSourceJobConfig is not parsed when create request. Instead, it will be parsed when server recieved the request.
func OmniParseToSubmitRequest(filename string, properties map[string]string) (request *api.SubmitJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToSubmitRequest failed") }()
	configContent, err := ProcessPropertyAndGetContent(filename, properties)
	if err != nil {
		return
	}
	request = &api.SubmitJobRequest{
		YamlContent: string(configContent),
	}
	return
}

// OmniParseToDryRunRequest parses file to pb dry run raw request.
func OmniParseToDryRunRequest(filename string, properties map[string]string) (request *api.DryrunRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToDryRunRequest failed") }()
	configContent, err := ProcessPropertyAndGetContent(filename, properties)
	if err != nil {
		return
	}
	request = &api.DryrunRequest{
		YamlContent: string(configContent),
	}
	return
}

// process the properties in the config file, replace them with the value configured by --property
func ProcessPropertyAndGetContent(configFile string, propertyAndValue map[string]string) (data []byte, err error) {
	defer func() { err = util.ErrWrapf(err, "parse config file failed: %v", configFile) }()
	content, err := os.ReadFile(configFile)
	if err != nil {
		return
	}
	if propertyAndValue == nil {
		return content, nil
	}
	pmap := newPropertyMap(propertyAndValue)
	var buf = bytes.Buffer{}
	var line, newLine string
	scanner := bufio.NewScanner(bytes.NewBuffer(content))
	for scanner.Scan() {
		line = scanner.Text()
		newLine, err = pmap.replace(line)
		if nil != err {
			return nil, err
		}
		buf.WriteString(newLine)
		buf.WriteString(util.EOL)
	}
	if err = scanner.Err(); nil != err {
		return
	}
	if ok, fkey := pmap.isReplaceAll(); !ok {
		err = newPropertyNotFoundErr(fkey)
		return
	}
	data = buf.Bytes()
	return
}

func newPropertyNotFoundErr(property string) error {
	return fmt.Errorf(propertyNotFoundErrMsg, property)
}

func newPropertyNotSetErr(property string) error {
	return fmt.Errorf(propertyNotSetErrMsg, property)
}

type propertyMap struct {
	pmap map[string]string
	cmap map[string]bool
}

func newPropertyMap(pmap map[string]string) *propertyMap {
	pm := new(propertyMap)
	pm.pmap = make(map[string]string)
	pm.cmap = make(map[string]bool)
	var newKey string
	// convert map{"k": "v"} to map{"{{k}}": "v"}
	for k, v := range pmap {
		newKey = fmt.Sprintf("{{%v}}", k)
		pm.pmap[newKey] = v
		pm.cmap[newKey] = false
	}
	return pm
}

// replace all properties defined in the command line options (-p propertyName=value).
// ignore comments in yaml file
// if there is also syntax like {{var}} after replacing, an error is returned
func (pm *propertyMap) replace(input string) (got string, err error) {
	got = input
	if util.IsYamlComment(input) {
		return
	}
	for p, v := range pm.pmap {
		if !strings.Contains(input, p) {
			continue
		}
		got = strings.ReplaceAll(input, p, v)
		pm.count(p)
	}
	reg := regexp.MustCompile(`{{\w+}}`)
	if p := reg.FindString(got); "" != p {
		return "", newPropertyNotSetErr(p)
	}
	return
}

func (pm *propertyMap) count(key string) {
	pm.cmap[key] = true
}

func (pm *propertyMap) isReplaceAll() (ok bool, firstMissingKey string) {
	for k, v := range pm.cmap {
		if !v {
			firstMissingKey = k
			return
		}
	}
	ok = true
	return
}

// OmniParseToJobConfig parses any style config file content to jobconfig.JobConfig
// compatible with config V1/V2 and new rpc style config file
// case-insensitive in yaml file.
func OmniParseToJobConfig(fileContent []byte) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToJobConfig failed") }()
	v3, err := parseContentByV3(fileContent)
	if err != nil {
		return
	}
	if !v3.MatchStyle() {
		return parseContentByConfigV1AndV2(fileContent)
	}
	if err = v3.check(); err != nil {
		return
	}
	jc, err = v3.toJobConfig()
	return
}

// OmniParseToV3 parses config file to v3
func OmniParseToV3(fileContent []byte) (v3 *V3, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToJobConfig failed") }()
	if v3, err = parseContentByV3(fileContent); err != nil {
		return
	}
	if v3.MatchStyle() {
		err = v3.check()
		return
	}
	jc, err := parseContentByConfigV1AndV2(fileContent)
	if err != nil {
		return nil, err
	}
	v3, err = JobConfigToV3(jc)
	return
}

// OmniParseFileToJobConfig parses any style config file to jobconfig.JobConfig
func OmniParseFileToJobConfig(filename string, properties map[string]string) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseFileToJobConfig failed") }()
	configContent, err := ProcessPropertyAndGetContent(filename, properties)
	if err != nil {
		return
	}
	v3, err := parseContentByV3(configContent)
	if err != nil {
		return
	}
	if !v3.MatchStyle() {
		return parseContentByConfigV1AndV2(configContent)
	}
	if err = v3.check(); err != nil {
		return
	}
	jc, err = v3.toJobConfig()
	return
}

func parseContentByConfigV1AndV2(fileContent []byte) (jc *jobconfig.JobConfig, err error) {
	defer func() {
		err = util.ErrWrapf(err, "parseContentByConfigV1AndV2 failed, content:\n %s\n", string(fileContent))
	}()
	jc, err = jobconfig.ParseConfigContent(fileContent)
	return
}

var decodeHook = viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
	mapstructure.StringToTimeDurationHookFunc(),
	mapstructure.StringToSliceHookFunc(","),
	decodeColumnMappings(),
))

func parseContentByV3(fileContent []byte) (v3 *V3, err error) {
	defer func() { err = util.ErrWrapf(err, "parseByV3 failed") }()
	v3 = &V3{}
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	v.SetConfigType(fileTypeYaml)
	if err = v.ReadConfig(bytes.NewBuffer(fileContent)); err != nil {
		return
	}
	v3.yamlContent = fileContent
	err = v.Unmarshal(v3, decodeHook)
	return
}

// ColumnMappings is an alias of shared.ColumnMappings
// we redefine this type because we want to customize its yaml marshal and unmarshal behavior
// v3 style config uses different frameworks for marshal and unmarshal
// 1.marshal: https://gopkg.in/yaml.v2, we customize the marshal behavior by implementing interface Marshaler
// 2.unmarshal: https://github.com/spf13/viper, we customize the unmarshal behavior by providing a DecodeHookFunc
type ColumnMappings shared.ColumnMappings

// MarshalYAML is a method defined in yaml.Marshaler, we implement this interface to custom yaml encode for ColumnMappings
// It is mainly used in parse.V3
//
//	func (b *V3) Yaml() ([]byte, error) {
//		return yaml.Marshal(b)
//	}
//
// We make sure ColumnMappings to be encoded as a map to compatible old test
func (c ColumnMappings) MarshalYAML() (interface{}, error) {
	var m []map[string]string
	for _, v := range c {
		m = append(m, map[string]string{v.Name: v.Expression})
	}
	return m, nil
}

// decodeColumnMappings is used to decode table column mapping expression into ColumnMap
// It can process the two following cases:
//
//  1. if the config is like:
//     id: id
//     name: name
//     It'll be treated as a map and hence the order is not guaranteed after parsed to shared.ColumnMappings
//  2. if the config is like:
//     - id: id
//     - name: name
//     It'll be treated as a slice and the order is kept same as the config file after parsed to shared.ColumnMappings
func decodeColumnMappings() mapstructure.DecodeHookFunc {
	return func(f reflect.Type, t reflect.Type, data interface{}) (interface{}, error) {
		if t.Kind() != reflect.Slice || t != reflect.TypeOf((ColumnMappings)(nil)) {
			return data, nil
		}
		var mappings ColumnMappings
		switch d := data.(type) {
		case map[string]interface{}:
			for k, v := range d {
				mappings = append(mappings, shared.ColumnMap{Name: k, Expression: toString(v)})
			}
		case []interface{}:
			for _, m := range d {
				for k, v := range m.(map[string]interface{}) {
					mappings = append(mappings, shared.ColumnMap{Name: k, Expression: toString(v)})
				}
			}
		}
		return mappings, nil
	}
}

// toString cast v to string
func toString(v interface{}) string {
	switch s := v.(type) {
	// string is most common, return immediately to avoid invoking fmt.Sprintf()
	case string:
		return s
	default:
		// numbers etc...
		return fmt.Sprintf("%v", v)
	}
}

// V3 is used to parse yaml files of version 3
type V3 struct {
	Version     string         `yaml:"version,omitempty" mapstructure:"version"`
	Targets     []*OmniTarget  `yaml:"targets,omitempty" mapstructure:"targets"`
	Sources     []*OmniSource  `yaml:"sources,omitempty" mapstructure:"sources"`
	JobOption   *OmniJobOption `yaml:"option,omitempty" mapstructure:"option"`
	yamlContent []byte
}

func newV3(t []*OmniTarget, s []*OmniSource, op *OmniJobOption) (v3 *V3, err error) {
	v3 = &V3{
		Version:   versionV3,
		Targets:   t,
		Sources:   s,
		JobOption: op,
	}
	err = v3.check()
	return
}

// MatchStyle returns true if the config style matches v3
func (b *V3) MatchStyle() bool {
	return versionV3 == strings.ToLower(b.Version)
}

// check verifies the config and set default values if required
// all default files must be set here.
func (b *V3) check() (err error) {
	defer func() { err = util.ErrWrap(err, "V3 check failed") }()
	if err = b.checkSources(); err != nil {
		return err
	}
	if err = b.checkTargets(); err != nil {
		return err
	}
	return
}

func (b *V3) checkSources() (err error) {
	defer func() { err = util.ErrWrap(err, "check sources failed") }()
	if len(b.Sources) == 0 {
		return errNoMemberExists
	}
	for _, source := range b.Sources {
		if err = source.check(); err != nil {
			return
		}
	}
	return
}

// only support one gpdb target with multiple tables currently.
// use the first one if there are multiple targets.
func (b *V3) checkTargets() (err error) {
	defer func() { err = util.ErrWrap(err, "check targets failed") }()
	if len(b.Targets) == 0 {
		return errNoMemberExists
	}
	for _, target := range b.Targets {
		if err = target.check(); err != nil {
			return
		}
	}
	return
}

// converts to JobConfig
func (b *V3) toJobConfig() (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "V3 to jobConfig failed") }()
	foreignSourceKafka, err := b.toForeignSourceKafkaConfig()
	if err != nil {
		return nil, err
	}
	foreignSourceFile, err := b.toForeignSourceFileConfig()
	if err != nil {
		return nil, err
	}
	foreignSourceRabbitMQ, err := b.toForeignSourceRabbitMQConfig()
	if err != nil {
		return nil, err
	}

	foreignTargetFile, err := b.toForeignTargetFileConfig()
	if err != nil {
		return nil, err
	}

	jc = jobconfig.NewJobConfig(foreignSourceKafka, foreignSourceFile, foreignSourceRabbitMQ, foreignTargetFile)
	jc.SetYamlContent(b.yamlContent)
	return
}

func (b *V3) GetSources() []*OmniSource {
	return b.Sources
}

// GetEffectiveSource returns the effective source
// currently we only support one source, even if there are multi sources, only the first one is effective
func (b *V3) GetEffectiveSource() *OmniSource {
	return b.Sources[0]
}

func (b *V3) GetTargets() []*OmniTarget {
	return b.Targets
}

// GetEffectiveTarget returns the effective target
// currently we only support one target, even if there are multi targets, only the first one is effective
func (b *V3) GetEffectiveTarget() *OmniTarget {
	return b.Targets[0]
}

func (b *V3) toForeignSourceKafkaConfig() (conf *kafkaconfig.ForeignSourceJobConfig, err error) {
	s := b.GetEffectiveSource()
	if !s.isKafka() {
		return nil, nil
	}

	source, err := s.Kafka.toConfigKafkaSource()
	if err != nil {
		return nil, err
	}
	input, err := b.toKafkaInput()
	if err != nil {
		return nil, err
	}
	output, err := b.toGreenplumOutput()
	if err != nil {
		return nil, err
	}
	outputs, err := b.toGreenplumOutputs()
	if err != nil {
		return nil, err
	}
	commit, err := s.Kafka.toConfigKafkaCommit()
	if err != nil {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if err != nil {
		return nil, err
	}
	task, err := s.Kafka.toConfigTask()
	if err != nil {
		return nil, err
	}
	schedule, err := b.toSchedule()
	if err != nil {
		return nil, err
	}
	alert, err := b.toAlert()
	if err != nil {
		return nil, err
	}
	conf = &kafkaconfig.ForeignSourceJobConfig{
		DBConnection: b.toGreenplumConnection(),
		Source:       source,
		Input:        input,
		Output:       output,
		Outputs:      outputs,
		Commit:       commit,
		Metadata:     metadata,
		Poll:         s.Kafka.toConfigKafkaPoll(),
		Task:         task,
		Properties:   s.Kafka.RdkafkaProp,
		Schedule:     schedule,
		Alert:        alert,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toForeignSourceFileConfig() (conf *fileconfig.ForeignSourceJobConfig, err error) {
	s := b.GetEffectiveSource()
	if !s.isFile() {
		return nil, nil
	}

	source, err := s.File.toConfigFileSource()
	if err != nil {
		return nil, err
	}
	input, err := b.toFileInput()
	if err != nil {
		return nil, err
	}
	output, err := b.toGreenplumOutputNoEmpty() // for file jobs, we must fill the output field
	if err != nil {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if err != nil {
		return nil, err
	}
	schedule, err := b.toSchedule()
	if err != nil {
		return nil, err
	}
	alert, err := b.toAlert()
	if err != nil {
		return nil, err
	}
	task, err := s.File.toConfigTask()
	if err != nil {
		return nil, err
	}
	conf = &fileconfig.ForeignSourceJobConfig{
		DBConnection: b.toGreenplumConnection(),
		Source:       source,
		Input:        input,
		Output:       *output,
		Metadata:     metadata,
		Schedule:     schedule,
		Alert:        alert,
		Task:         task,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}
func (b *V3) toForeignSourceS3Config() (conf *s3config.Config, err error) {
	s := b.GetEffectiveSource()
	if !s.isS3() {
		return nil, nil
	}
	source, err := s.S3.toConfigS3Source()
	if err != nil {
		return nil, err
	}
	input, err := b.toS3Input()
	if err != nil {
		return nil, err
	}
	output, err := b.toGreenplumOutputNoEmpty() // for file jobs, we must fill the output field
	if err != nil {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if err != nil {
		return nil, err
	}
	schedule, err := b.toSchedule()
	if err != nil {
		return nil, err
	}
	alert, err := b.toAlert()
	if err != nil {
		return nil, err
	}
	task, err := s.S3.toConfigS3Task()
	if err != nil {
		return nil, err
	}
	conf = &s3config.Config{
		DBConnection: b.toGreenplumConnection(),
		Source:       source,
		Input:        input,
		Output:       *output,
		Metadata:     metadata,
		Schedule:     schedule,
		Alert:        alert,
		Task:         task,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toForeignSourceRabbitMQConfig() (conf *rabbitmqconfig.ForeignSourceJobConfig, err error) {
	s := b.GetEffectiveSource()
	if !s.isRabbitMQ() {
		return nil, nil
	}
	source, err := s.RabbitMQ.toConfigRabbitMQSource()
	if err != nil {
		return nil, err
	}
	input, err := b.toRabbitMQInput()
	if err != nil {
		return nil, err
	}
	output, err := b.toGreenplumOutput()
	if err != nil {
		return nil, err
	}
	outputs, err := b.toGreenplumOutputs()
	if err != nil {
		return nil, err
	}
	commit, err := s.RabbitMQ.toConfigRabbitMQCommit()
	if err != nil {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if err != nil {
		return nil, err
	}
	task, err := s.RabbitMQ.toConfigTask()
	if err != nil {
		return nil, err
	}
	schedule, err := b.toSchedule()
	if err != nil {
		return nil, err
	}
	alert, err := b.toAlert()
	if err != nil {
		return nil, err
	}
	conf = &rabbitmqconfig.ForeignSourceJobConfig{
		DBConnection: b.toGreenplumConnection(),
		Source:       source,
		Input:        input,
		Output:       output,
		Outputs:      outputs,
		Commit:       commit,
		Metadata:     metadata,
		Poll:         s.RabbitMQ.toConfigRabbitMQPoll(),
		Task:         task,
		Properties:   s.RabbitMQ.Properties,
		Schedule:     schedule,
		Alert:        alert,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toForeignTargetFileConfig() (conf *fileconfig.ForeignTargetJobConfig, err error) {
	for _, t := range b.GetTargets() {
		if !t.IsFileTarget() {
			return nil, nil
		}
	}

	inputs, err := b.toGreenplumInputs()
	if err != nil {
		return nil, err
	}

	outputs, err := b.toFileOutputs()
	if err != nil {
		return nil, err
	}

	commit, err := b.GetEffectiveSource().Gpdb.toConfigCommit()
	if err != nil {
		return nil, err
	}

	metadata, err := b.toMetadata()
	if nil != err {
		return nil, err
	}

	schedule, err := b.toSchedule()
	if nil != err {
		return nil, err
	}
	alert, err := b.toAlert()
	if nil != err {
		return nil, err
	}
	conf = &fileconfig.ForeignTargetJobConfig{
		DBConnection: b.toGreenplumConnection(),
		Inputs:       inputs,
		Outputs:      outputs,
		Commit:       commit,
		Metadata:     metadata,
		Schedule:     schedule,
		Alert:        alert,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toGreenplumConnection() shared.GreenplumConnection {
	target := b.GetEffectiveTarget()
	if gpdb := target.Gpdb; gpdb != nil {
		return shared.GreenplumConnection{
			Database: gpdb.Database,
			User:     gpdb.User,
			Password: gpdb.Password,
			Host:     gpdb.Host,
			Port:     gpdb.Port,
		}
	}

	source := b.GetEffectiveSource()
	gpdb := source.Gpdb
	return shared.GreenplumConnection{
		Database: gpdb.Database,
		User:     gpdb.User,
		Password: gpdb.Password,
		Host:     gpdb.Host,
		Port:     gpdb.Port,
	}
}

func (b *V3) toGreenplumInputs() (inputs []*shared.ConfigGreenplumInput, err error) {
	gpdb := b.GetEffectiveSource().Gpdb
	tables := gpdb.GetTables()
	queries := gpdb.GetQueries()
	inputs = make([]*shared.ConfigGreenplumInput, len(tables)+len(queries))

	inputIndex := 0
	for _, table := range tables {
		if inputs[inputIndex], err = table.toConfigInput(); err != nil {
			return nil, err
		}
		inputIndex++
	}

	for _, query := range queries {
		inputs[inputIndex] = &shared.ConfigGreenplumInput{Query: query}
		inputIndex++
	}
	return
}

// return nil if there are multiple tables
func (b *V3) toGreenplumOutput() (output *shared.ConfigGreenplumOutput, err error) {
	gpdb := b.GetEffectiveTarget().Gpdb
	if gpdb.hasMultipleTables() {
		// should fill outputs
		return nil, nil
	}
	output, err = gpdb.getFirstTable().toConfigOutput()
	return
}

// the difference between toGreenplumOutput and this function is that
// this function will return the first output if there are multiple tables
func (b *V3) toGreenplumOutputNoEmpty() (*shared.ConfigGreenplumOutput, error) {
	return b.GetEffectiveTarget().Gpdb.getFirstTable().toConfigOutput()
}

func (b *V3) toGreenplumOutputs() (outputs []*shared.ConfigGreenplumOutput, err error) {
	gpdb := b.GetEffectiveTarget().Gpdb
	if !gpdb.hasMultipleTables() {
		// should fill output
		return nil, nil
	}
	tables := gpdb.getTables()
	outputs = make([]*shared.ConfigGreenplumOutput, len(tables))
	for i, table := range tables {
		if outputs[i], err = table.toConfigOutput(); err != nil {
			return nil, err
		}
	}
	return
}

// metadata.schema
// use work_schema if set
// use target schema if set
// NewConfigMetadata uses default "public" if empty
func (b *V3) toMetadata() (metadata shared.ConfigMetadata, err error) {
	defer func() { err = util.ErrWrap(err, "V3 toMetadata failed") }()
	var schema string
	if gpdb := b.GetEffectiveTarget().Gpdb; gpdb != nil {
		schema = gpdb.getFinalWorkSchema()
	} else {
		schema = b.GetEffectiveSource().Gpdb.GetFinalWorkSchema()
	}
	metadata = shared.NewConfigMetadata(schema)
	return
}

func (b *V3) toSchedule() (schedule shared.ConfigSchedule, err error) {
	defer func() { err = util.ErrWrap(err, "V3 toSchedule failed") }()
	if sche := b.getOptionSchedule(); nil != sche {
		schedule = shared.ConfigSchedule{
			RetryInterval:           sche.RetryInterval,
			MaxRetries:              int(sche.MaxRetries),
			RunningDuration:         sche.RunningDuration,
			AutoStopRestartInterval: sche.AutoStopRestartInterval,
			MaxRestartTimes:         sche.MaxRestartTimes,
			QuitAtEOFAfter:          sche.QuitAtEOFAfter,
		}
		err = schedule.Validate()
	}
	return
}

func (b *V3) toAlert() (alert shared.ConfigAlert, err error) {
	defer func() { err = util.ErrWrap(err, "V3 toAlert failed") }()
	if al := b.getOptionAlert(); nil != al {
		alert = shared.ConfigAlert{
			Command: al.Command,
			Timeout: al.Timeout,
			Workdir: al.Workdir,
		}
		err = alert.Validate()
	}
	return
}

func (b *V3) toS3Input() (s3config.ConfigInput, error) {
	gpdb := b.GetEffectiveTarget().Gpdb
	input := &s3config.ConfigInput{}
	var err error
	errLimit, err := gpdb.toErrorLimit()
	if err != nil {
		return *input, err
	}
	s := b.GetEffectiveSource().S3
	input.ErrorLimit = errLimit
	input.Encoding = gpdb.Encoding
	input.Filter = gpdb.getFilter()
	input.Content = s.content2Format()
	return *input, err
}

// file source related
func (b *V3) toFileInput() (fileconfig.ConfigInput, error) {
	gpdb := b.GetEffectiveTarget().Gpdb
	input := &fileconfig.ConfigInput{}
	var err error
	errLimit, err := gpdb.toErrorLimit()
	if err != nil {
		return *input, err
	}
	s := b.GetEffectiveSource().File
	input.ErrorLimit = errLimit
	input.Encoding = gpdb.Encoding
	input.Filter = gpdb.getFilter()
	input.Content = s.content2Format()
	input.Meta = s.meta2Format()
	return *input, err
}

// file target related
func (b *V3) toFileOutputs() ([]fileconfig.ConfigOutput, error) {
	var outputs []fileconfig.ConfigOutput
	for _, target := range b.GetTargets() {
		output := fileconfig.ConfigOutput{}
		output.Target = fileconfig.ConfigFileTarget{URL: target.File.Url}
		output.Content = target.File.Content.getReal()
		outputs = append(outputs, output)
	}
	return outputs, nil
}

// kafka source related
func (b *V3) toKafkaInput() (kafkaconfig.ConfigInput, error) {
	gpdb := b.GetEffectiveTarget().Gpdb
	input := &kafkaconfig.ConfigInput{}
	var err error
	errLimit, err := gpdb.toErrorLimit()
	if err != nil {
		return *input, err
	}
	s := b.GetEffectiveSource().Kafka
	input.ErrorLimit = errLimit
	input.Encoding = gpdb.Encoding
	input.Filter = gpdb.getFilter()
	input.Key = s.key2Format()
	input.Value = s.value2Format()
	input.Meta = s.meta2Format()
	input.Header = s.header2Format()
	input.ReadBuffer = s.ReadBuffer
	if s.Header != nil {
		input.BinaryHeaders = s.Header.BinaryHeaders
	}
	if s.Transformer != nil {
		input.Transformer = &shared.ConfigTransformer{
			Path:       s.Transformer.Path,
			OnInit:     s.Transformer.OnInit,
			Transform:  s.Transformer.Transform,
			Properties: s.Transformer.Properties,
		}
	}
	return *input, err
}

func (b *V3) toRabbitMQInput() (rabbitmqconfig.ConfigInput, error) {
	var (
		gpdb     = b.GetEffectiveTarget().Gpdb
		input    = &rabbitmqconfig.ConfigInput{}
		errLimit shared.ErrorLimit
		err      error
	)
	if errLimit, err = gpdb.toErrorLimit(); err != nil {
		return *input, err
	}
	s := b.GetEffectiveSource().RabbitMQ
	input.ErrorLimit = errLimit
	input.Encoding = gpdb.Encoding
	input.Filter = gpdb.getFilter()
	input.Data = s.data2Format()
	input.Meta = s.meta2Format()
	input.ReadBuffer = s.ReadBuffer

	if s.Transformer != nil {
		input.Transformer = &shared.ConfigTransformer{
			Path:       s.Transformer.Path,
			OnInit:     s.Transformer.OnInit,
			Transform:  s.Transformer.Transform,
			Properties: s.Transformer.Properties,
		}
	}
	return *input, err
}

func (b *V3) getOptionSchedule() (schedule *OmniSchedule) {
	if option := b.JobOption; option != nil {
		schedule = option.Schedule
	}
	return
}

func (b *V3) getOptionAlert() (alert *OmniAlert) {
	if option := b.JobOption; option != nil {
		alert = option.Alert
	}
	return
}

// Yaml returns an yaml content
func (b *V3) Yaml() ([]byte, error) {
	return yaml.Marshal(b)
}

func (b *V3) Serialize() (string, error) {
	bs, err := b.Yaml()
	if err != nil {
		return "", err
	}
	return string(bs), nil
}

// ClearGreenplumPassword will clear all greenplum passwords in sources and targets to prevent privacy leak
func (b *V3) ClearGreenplumPassword() {
	for _, source := range b.GetSources() {
		if source.Gpdb != nil {
			source.Gpdb.Password = ""
		}
	}
	for _, target := range b.GetTargets() {
		if target.Gpdb != nil {
			target.Gpdb.Password = ""
		}
	}
}

// OmniJobOption is corresponding to JobOption in proto
type OmniJobOption struct {
	// TODO: remove name
	Name     string        `yaml:"name,omitempty" mapstructure:"name"` // not used
	Schedule *OmniSchedule `yaml:"schedule,omitempty" mapstructure:"schedule"`
	Alert    *OmniAlert    `yaml:"alert,omitempty" mapstructure:"alert"`
}

func newOmniJobOption(maxRetries int, retryInterval string, runningDuration string,
	autoStopRestartInterval string, maxRestartTimes int, quitAtEOFAfter string,
	command string, timeout string, workdir string) (op *OmniJobOption, err error) {
	op = &OmniJobOption{
		Schedule: &OmniSchedule{
			MaxRetries:              maxRetries,
			RetryInterval:           retryInterval,
			RunningDuration:         runningDuration,
			AutoStopRestartInterval: autoStopRestartInterval,
			MaxRestartTimes:         maxRestartTimes,
			QuitAtEOFAfter:          quitAtEOFAfter,
		},
		Alert: &OmniAlert{
			Command: command,
			Timeout: timeout,
			Workdir: workdir,
		},
	}
	return
}

// OmniAlert is corresponding to JobAlert in proto
type OmniAlert struct {
	Command string `yaml:"command,omitempty" mapstructure:"command"`
	Timeout string `yaml:"timeout,omitempty" mapstructure:"timeout"`
	Workdir string `yaml:"workdir,omitempty" mapstructure:"workdir"`
}

// OmniSchedule is corresponding to JobSchedule in proto
type OmniSchedule struct {
	MaxRetries              int    `yaml:"max_retries,omitempty" mapstructure:"max_retries"`
	RetryInterval           string `yaml:"retry_interval,omitempty" mapstructure:"retry_interval"`
	RunningDuration         string `yaml:"running_duration,omitempty" mapstructure:"running_duration"`
	AutoStopRestartInterval string `yaml:"auto_stop_restart_interval,omitempty" mapstructure:"auto_stop_restart_interval"`
	MaxRestartTimes         int    `yaml:"max_restart_times,omitempty" mapstructure:"max_restart_times"`
	QuitAtEOFAfter          string `yaml:"quit_at_eof_after,omitempty" mapstructure:"quit_at_eof_after"`
}

// OmniParseToS3 parse yaml content to s3config
func OmniParseToS3(content []byte) (conf *s3config.Config, ok bool) {
	b, err := parseContentByV3(content)
	if err != nil {
		return
	}
	if err = b.check(); err != nil {
		return
	}
	if !b.MatchStyle() || !b.Sources[0].isS3() {
		return
	}
	if conf, err = b.toForeignSourceS3Config(); err != nil {
		return
	}
	ok = true
	return
}

// OmniParseToFile parse yaml content to fileconfig
func OmniParseToFile(content []byte) (conf *fileconfig.ForeignSourceJobConfig, err error) {
	b, err := parseContentByV3(content)
	if err != nil {
		return
	}
	if err = b.check(); err != nil {
		return
	}
	if !b.MatchStyle() || !b.Sources[0].isFile() {
		return
	}
	if conf, err = b.toForeignSourceFileConfig(); err != nil {
		return
	}
	return
}
