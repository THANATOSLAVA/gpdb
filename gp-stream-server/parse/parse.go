// Package parse is a package to parse all gpss submit job config files to internal structs.
// All job yaml files should be parsed by this package.
// To be compitable with older config V1/V2, this package also provides some functions to convert these to new style config.
package parse

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"io/ioutil"
	"regexp"
	"strings"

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
// Config is not parsed when create request. Instead, it will be parsed when server recieved the request.
func OmniParseToSubmitRequest(filename string, properties map[string]string) (request *api.SubmitJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToSubmitRequest failed") }()
	configContent, err := processPropertyAndGetContent(filename, properties)
	if nil != err {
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
	configContent, err := processPropertyAndGetContent(filename, properties)
	if nil != err {
		return
	}
	request = &api.DryrunRequest{
		YamlContent: string(configContent),
	}
	return
}

// process the properties in the config file, replace them with the value configured by --property
func processPropertyAndGetContent(configFile string, propertyAndValue map[string]string) (data []byte, err error) {
	defer func() { err = util.ErrWrapf(err, "parse config file failed: %v", configFile) }()
	content, err := ioutil.ReadFile(configFile)
	if nil != err {
		return
	}
	if nil == propertyAndValue {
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
	if nil != err {
		return
	}
	if !v3.MatchStyle() {
		return parseContentByConfigV1AndV2(fileContent)
	}
	err = v3.check()
	if nil != err {
		return
	}
	jc, err = v3.toJobConfig()
	return
}

// OmniParseToV3 parses config file to v3
func OmniParseToV3(fileContent []byte) (v3 *V3, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToJobConfig failed") }()
	v3, err = parseContentByV3(fileContent)
	if nil != err {
		return
	}
	if v3.MatchStyle() {
		err = v3.check()
		return
	}
	jc, err := parseContentByConfigV1AndV2(fileContent)
	if nil != err {
		return nil, err
	}
	v3, err = JobConfigToV3(jc)
	return
}

// OmniParseFileToJobConfig parses any style config file to jobconfig.JobConfig
func OmniParseFileToJobConfig(filename string, properties map[string]string) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseFileToJobConfig failed") }()
	configContent, err := processPropertyAndGetContent(filename, properties)
	if nil != err {
		return
	}
	v3, err := parseContentByV3(configContent)
	if nil != err {
		return
	}
	if !v3.MatchStyle() {
		return parseContentByConfigV1AndV2(configContent)
	}
	err = v3.check()
	if nil != err {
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

func parseContentByV3(fileContent []byte) (v3 *V3, err error) {
	defer func() { err = util.ErrWrapf(err, "parseByV3 failed") }()
	v3 = &V3{}
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	v.SetConfigType(fileTypeYaml)
	err = v.ReadConfig(bytes.NewBuffer(fileContent))
	if err != nil {
		return
	}
	v3.yamlContent = fileContent
	err = v.Unmarshal(v3)
	return
}

// V3 is used to parse yaml files of version 3
type V3 struct {
	Version     string         `yaml:"version,omitempty" mapstructure:"version"`
	Targets     []*OmniTarget  `yaml:"targets,omitempty" mapstructure:"targets"`
	Sources     []*OmniSource  `yaml:"sources,omitempty" mapstructure:"sources"`
	JobOption   *OmniJobOption `yaml:"option,omitempty" mapstructure:"option"`
	yamlContent []byte

	// internal use only
	// use first one if there are multiple sources or targets
	firstGPDBTarget *GPDBTarget
	firstSource     *OmniSource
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
	err = b.checkSources()
	if nil != err {
		return err
	}
	err = b.checkTargets()
	if nil != err {
		return err
	}
	return
}

// only support one source currently.
// use the first one if there are multiple sources.
func (b *V3) checkSources() (err error) {
	defer func() { err = util.ErrWrap(err, "check sources failed") }()
	if 0 == len(b.Sources) {
		return errNoMemberExists
	}
	b.firstSource = b.Sources[0]
	err = b.firstSource.check()
	return
}

// only support one gpdb target with multiple tables currently.
// use the first one if there are multiple targets.
func (b *V3) checkTargets() (err error) {
	defer func() { err = util.ErrWrap(err, "check targets failed") }()
	if 0 == len(b.Targets) {
		return errNoMemberExists
	}
	firstTarget := b.Targets[0]
	b.firstGPDBTarget = firstTarget.GetGPDB()
	err = firstTarget.check()
	return
}

// converts to JobConfig
func (b *V3) toJobConfig() (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "V3 to jobConfig failed") }()
	kconf, err := b.toKafkaConfig()
	if nil != err {
		return nil, err
	}
	fconf, err := b.toFileConfig()
	if nil != err {
		return nil, err
	}
	rconf, err := b.toRabbitMQConfig()
	if nil != err {
		return nil, err
	}
	jc = jobconfig.NewJobConfig(kconf, fconf, rconf)
	jc.YamlContent = b.yamlContent
	return
}

func (b *V3) toKafkaConfig() (conf *kafkaconfig.Config, err error) {
	s := b.firstSource
	if !s.isKafka() {
		return nil, nil
	}
	dbConnection, err := b.toGreenplumConnection()
	if nil != err {
		return nil, err
	}
	source, err := b.toKafkaSource()
	if nil != err {
		return nil, err
	}
	input, err := b.toKafkaInput()
	if nil != err {
		return nil, err
	}
	output, err := b.toOutput()
	if nil != err {
		return nil, err
	}
	outputs, err := b.toOutputs()
	if nil != err {
		return nil, err
	}
	commit, err := b.toKafkaCommit()
	if nil != err {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if nil != err {
		return nil, err
	}
	task, err := b.toKafkaTask()
	if nil != err {
		return nil, err
	}
	properties, err := b.toKafkaProperties()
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
	conf = &kafkaconfig.Config{
		DBConnection: dbConnection,
		Source:       source,
		Input:        input,
		Output:       output,
		Outputs:      outputs,
		Commit:       commit,
		Metadata:     metadata,
		// no Poll here
		Task:       task,
		Properties: properties,
		Schedule:   schedule,
		Alert:      alert,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toFileConfig() (conf *fileconfig.Config, err error) {
	s := b.firstSource
	if !s.isFile() {
		return nil, nil
	}
	dbConnection, err := b.toGreenplumConnection()
	if nil != err {
		return nil, err
	}
	source, err := b.toFileSource()
	if nil != err {
		return nil, err
	}
	input, err := b.toFileInput()
	if nil != err {
		return nil, err
	}
	output, err := b.toOutputNoEmpty() // for file jobs, we must fill the output field
	if nil != err {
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
	task, err := b.toTask()
	if nil != err {
		return nil, err
	}
	conf = &fileconfig.Config{
		DBConnection: dbConnection,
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
func (b *V3) toS3Config() (conf *s3config.Config, err error) {
	s := b.firstSource
	if !s.isS3() {
		return nil, nil
	}
	dbConnection, err := b.toGreenplumConnection()
	if nil != err {
		return nil, err
	}
	source, err := b.toS3Source()
	if nil != err {
		return nil, err
	}
	input, err := b.toS3Input()
	if nil != err {
		return nil, err
	}
	output, err := b.toOutputNoEmpty() // for file jobs, we must fill the output field
	if nil != err {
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
	task, err := b.toS3Task()
	if nil != err {
		return nil, err
	}
	conf = &s3config.Config{
		DBConnection: dbConnection,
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

func (b *V3) toRabbitMQConfig() (conf *rabbitmqconfig.Config, err error) {
	s := b.firstSource
	if !s.isRabbitMQ() {
		return nil, nil
	}
	dbConnection, err := b.toGreenplumConnection()
	if nil != err {
		return nil, err
	}
	source, err := b.toRabbitMQSource()
	if nil != err {
		return nil, err
	}
	input, err := b.toRabbitMQInput()
	if nil != err {
		return nil, err
	}
	output, err := b.toOutput()
	if nil != err {
		return nil, err
	}
	outputs, err := b.toOutputs()
	if nil != err {
		return nil, err
	}
	commit, err := b.toRabbitMQCommit()
	if nil != err {
		return nil, err
	}
	metadata, err := b.toMetadata()
	if nil != err {
		return nil, err
	}
	task, err := b.toRabbitMQTask()
	if nil != err {
		return nil, err
	}
	properties, err := b.toRabbitMQProperties()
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
	conf = &rabbitmqconfig.Config{
		DBConnection: dbConnection,
		Source:       source,
		Input:        input,
		Output:       output,
		Outputs:      outputs,
		Commit:       commit,
		Metadata:     metadata,
		// no Poll here
		Task:       task,
		Properties: properties,
		Schedule:   schedule,
		Alert:      alert,
	}
	if err = conf.Validate(); err != nil {
		return nil, err
	}
	conf.Standardize()
	return conf, err
}

func (b *V3) toGreenplumConnection() (conn shared.GreenplumConnection, err error) {
	gpdb := b.GetFirstGPDBTarget()
	conn = shared.GreenplumConnection{
		Database: gpdb.Database,
		User:     gpdb.User,
		Password: gpdb.Password,
		Host:     gpdb.Host,
		Port:     gpdb.Port,
	}
	return conn, nil
}

// return nil if there are multiple tables
func (b *V3) toOutput() (output *shared.ConfigOutput, err error) {
	gpdb := b.GetFirstGPDBTarget()
	if gpdb.hasMultiple() {
		// should fill outputs
		return nil, nil
	}
	output, err = gpdb.getFirstTable().toConfigOutput()
	return
}

// the difference between toOutput and this function is that
// this fucntion will return the first output if there are multiple tables
func (b *V3) toOutputNoEmpty() (output *shared.ConfigOutput, err error) {
	output, err = b.GetFirstGPDBTarget().getFirstTable().toConfigOutput()
	return
}

func (b *V3) toOutputs() (outputs []*shared.ConfigOutput, err error) {
	gpdb := b.GetFirstGPDBTarget()
	if !gpdb.hasMultiple() {
		// should fill output
		return nil, nil
	}
	tables := gpdb.getTables()
	outputs = make([]*shared.ConfigOutput, len(tables))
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
	sche := b.GetFirstGPDBTarget().getFinalWorkSchema()
	metadata = shared.NewConfigMetadata(sche)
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

// file source related
func (b *V3) toFileSource() (fileSource fileconfig.ConfigFileSource, err error) {
	return b.firstSource.File.toConfigFileSource()
}

func (b *V3) toTask() (task fileconfig.ConfigTask, err error) {
	return b.firstSource.File.toConfigTask()
}

// S3 source related
func (b *V3) toS3Source() (s3Source s3config.ConfigS3Source, err error) {
	return b.firstSource.S3.toConfigS3Source()
}

func (b *V3) toS3Task() (s3Task s3config.ConfigS3Task, err error) {
	return b.firstSource.S3.toConfigS3Task()
}

func (b *V3) toS3Input() (s3config.ConfigInput, error) {
	input := &s3config.ConfigInput{}
	var err error
	errLimit, err := b.GetFirstGPDBTarget().toErrorLimit()
	if nil != err {
		return *input, err
	}
	s := b.firstSource.S3
	input.ErrorLimit = errLimit
	input.Encoding = b.GetFirstGPDBTarget().Encoding
	input.Filter = b.GetFirstGPDBTarget().getFilter()
	input.Content = s.content2Format()
	return *input, err
}

// file source related
func (b *V3) toFileInput() (fileconfig.ConfigInput, error) {
	input := &fileconfig.ConfigInput{}
	var err error
	errLimit, err := b.GetFirstGPDBTarget().toErrorLimit()
	if nil != err {
		return *input, err
	}
	s := b.firstSource.File
	input.ErrorLimit = errLimit
	input.Encoding = b.GetFirstGPDBTarget().Encoding
	input.Filter = b.GetFirstGPDBTarget().getFilter()
	input.Content = s.content2Format()
	input.Meta = s.meta2Format()
	return *input, err
}

// kafka source related
func (b *V3) toKafkaSource() (kafkaSource kafkaconfig.ConfigKafkaSource, err error) {
	return b.firstSource.Kafka.toConfigKafkaSource()
}

// kafka source related
func (b *V3) toKafkaInput() (kafkaconfig.ConfigInput, error) {
	input := &kafkaconfig.ConfigInput{}
	var err error
	errLimit, err := b.GetFirstGPDBTarget().toErrorLimit()
	if nil != err {
		return *input, err
	}
	s := b.firstSource.Kafka
	input.ErrorLimit = errLimit
	input.Encoding = b.GetFirstGPDBTarget().Encoding
	input.Filter = b.GetFirstGPDBTarget().getFilter()
	input.Key = s.key2Format()
	input.Value = s.value2Format()
	input.Meta = s.meta2Format()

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

// kafka source related
func (b *V3) toKafkaCommit() (kafkaCommit kafkaconfig.ConfigKafkaCommit, err error) {
	return b.firstSource.Kafka.toConfigKafkaCommit()
}

// kafka source related
func (b *V3) toKafkaTask() (kafkaTask kafkaconfig.ConfigTask, err error) {
	return b.firstSource.Kafka.toConfigTask()
}

// kafka source related
func (b *V3) toKafkaProperties() (kafkaProperties map[string]string, err error) {
	return b.firstSource.Kafka.RdkafkaProp, nil
}

// rabbitmq source related
func (b *V3) toRabbitMQSource() (source rabbitmqconfig.ConfigRabbitmqSource, err error) {
	return b.firstSource.RabbitMQ.toConfigRabbitMQSource()
}

func (b *V3) toRabbitMQInput() (rabbitmqconfig.ConfigInput, error) {
	input := &rabbitmqconfig.ConfigInput{}
	var err error
	errLimit, err := b.GetFirstGPDBTarget().toErrorLimit()
	if nil != err {
		return *input, err
	}
	s := b.firstSource.RabbitMQ
	input.ErrorLimit = errLimit
	input.Encoding = b.GetFirstGPDBTarget().Encoding
	input.Filter = b.GetFirstGPDBTarget().getFilter()
	input.Data = s.data2Format()
	input.Meta = s.meta2Format()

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

// rabbitmq source related
func (b *V3) toRabbitMQCommit() (rabbitmqconfig.ConfigRabbitmqCommit, error) {
	return b.firstSource.RabbitMQ.toConfigRabbitMQCommit()
}

// rabbitmq source related
func (b *V3) toRabbitMQTask() (rabbitmqconfig.ConfigTask, error) {
	return b.firstSource.RabbitMQ.toConfigTask()
}

// rabbitmq source related
func (b *V3) toRabbitMQProperties() (map[string]string, error) {
	return b.firstSource.RabbitMQ.Properties, nil
}

func (b *V3) getOptionSchedule() (schedule *OmniSchedule) {
	if option := b.JobOption; nil != option {
		schedule = option.Schedule
	}
	return
}

func (b *V3) getOptionAlert() (alert *OmniAlert) {
	if option := b.JobOption; nil != option {
		alert = option.Alert
	}
	return
}

// Yaml returns an yaml content
func (b *V3) Yaml() ([]byte, error) {
	return yaml.Marshal(b)
}

// GetFirstGPDBTarget shoule be called after check()
func (b *V3) GetFirstGPDBTarget() *GPDBTarget {
	return b.firstGPDBTarget
}

// GetFirstSource should be called after check()
func (b *V3) GetFirstSource() *OmniSource {
	return b.firstSource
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
	if nil != err {
		return
	}
	err = b.check()
	if nil != err {
		return
	}
	if !b.MatchStyle() || !b.Sources[0].isS3() {
		return
	}
	conf, err = b.toS3Config()
	if err != nil {
		return
	}
	ok = true
	return
}

// OmniParseToFile parse yaml content to fileconfig
func OmniParseToFile(content []byte) (conf *fileconfig.Config, err error) {
	b, err := parseContentByV3(content)
	if nil != err {
		return
	}
	err = b.check()
	if nil != err {
		return
	}
	if !b.MatchStyle() || !b.Sources[0].isFile() {
		return
	}
	conf, err = b.toFileConfig()
	if err != nil {
		return
	}
	return
}
