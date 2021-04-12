// Package parse is a package to parse all gpss submit job config files to internal structs.
// All job yaml files should be parsed by this package.
// To be compitable with older config V1/V2, this package also provides some functions to convert these to new style config.
package parse

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/ioutil"
	"regexp"
	"strings"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v2"
)

const fileTypeYaml = "yaml"

// errors
var (
	errNoMemberExists             = errors.New("no member exists")
	errMoreThanOneMemberExists    = errors.New("more than one member exists")
	ErrInvalidTargetSourceChannel = errors.New("target/source/channel must be set")
	errContentIsEmpty             = errors.New("content is empty")
)

// property errors
var (
	propertyNotFoundErrMsg = "can not find property %v in config file"
	propertyNotSetErrMsg   = "property %v is not set"
)

// OmniParseToSubmitRawRequest pasres file to pb submit raw request.
// compatible with config V1/V2 and new rpc style config file
// case-insensitive in yaml file.
// Config is not parsed when create request. Instead, it will be parsed when server recieved the request.
func OmniParseToSubmitRawRequest(filename string, properties map[string]string) (request *jobapi.SubmitRawJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseToSubmitRawRequest failed") }()
	configContent, err := processPropertyAndGetContent(filename, properties)
	if nil != err {
		return
	}
	request = &jobapi.SubmitRawJobRequest{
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

//replace all properties defined in the command line options (-p propertyName=value).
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
	b, err := parseContentByBootstrap(fileContent)
	if nil != err {
		return
	}
	if !b.MatchStyle() {
		return parseContentByConfigV1AndV2(fileContent)
	}
	jc, err = b.jobConfig()
	return
}

// OmniParseFileToJobConfig parses any style config file to jobconfig.JobConfig
func OmniParseFileToJobConfig(filename string, properties map[string]string) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniParseFileToJobConfig failed") }()
	configContent, err := processPropertyAndGetContent(filename, properties)
	if nil != err {
		return
	}

	b, err := parseContentByBootstrap(configContent)
	if nil != err {
		return
	}
	if !b.MatchStyle() {
		return parseContentByConfigV1AndV2(configContent)
	}
	jc, err = b.jobConfig()
	return
}

func parseContentByConfigV1AndV2(fileContent []byte) (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "parseContentByConfigV1AndV2 failed") }()
	jc, err = jobconfig.ParseConfigContent(fileContent)
	return
}

func parseContentByBootstrap(fileContent []byte) (b *Bootstrap, err error) {
	defer func() { err = util.ErrWrapf(err, "parseByBootstrap failed") }()
	b = &Bootstrap{}
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	v.SetConfigType(fileTypeYaml)
	err = v.ReadConfig(bytes.NewBuffer(fileContent))
	if err != nil {
		return
	}
	b.yamlContent = fileContent
	err = v.Unmarshal(b)
	return
}

func newBootstrap(t *OmniTarget, s *OmniSource, c *OmniChannel, o *OmniJobOption) (b *Bootstrap, err error) {
	return &Bootstrap{
		Target:    t,
		Source:    s,
		Channel:   c,
		JobOption: o,
	}, nil

}

// Bootstrap is used to parse yaml files
type Bootstrap struct {
	Target      *OmniTarget    `yaml:"target,omitempty" mapstructure:"target"`
	Source      *OmniSource    `yaml:"source,omitempty" mapstructure:"source"`
	Channel     *OmniChannel   `yaml:"channel,omitempty" mapstructure:"channel"`
	JobOption   *OmniJobOption `yaml:"job_option,omitempty" mapstructure:"job_option"`
	yamlContent []byte
}

// MatchStyle returns true if the config style matches
func (b *Bootstrap) MatchStyle() bool {
	return b.Target != nil || b.Source != nil || b.Channel != nil || b.JobOption != nil
}

// verifyAndSetDefault verifies the config and set default values if required
// all default files must be set here.
// this function must be called before calling pb
func (b *Bootstrap) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "Bootstrap VerifyAndSetDefault failed") }()
	if nil == b.Target || nil == b.Source || nil == b.Channel {
		return ErrInvalidTargetSourceChannel
	}
	return
}

// pb return protocol buffer request
func (b *Bootstrap) pb() (req *jobapi.SubmitJobRequest, err error) {
	defer func() { err = util.ErrWrapf(err, "ToPB converts failed") }()
	if err = b.verifyAndSetDefault(); nil != err {
		return
	}
	target, err := b.Target.PB()
	if nil != err {
		return
	}
	channel, err := b.Channel.pb()
	if nil != err {
		return
	}
	source, err := b.Source.pb()
	if nil != err {
		return
	}
	option, err := b.optionPB()
	if nil != err {
		return
	}
	req = &jobapi.SubmitJobRequest{
		Target:    target,
		Source:    source,
		Channel:   channel,
		JobOption: option,
	}
	return
}

func (b *Bootstrap) optionPB() (pb *jobapi.JobOption, err error) {
	defer func() { err = util.ErrWrapf(err, "optionPB") }()
	if nil == b.JobOption {
		return
	}
	pb = b.JobOption.pb()
	return
}

// jobConfig converts to JobConfig
func (b *Bootstrap) jobConfig() (jc *jobconfig.JobConfig, err error) {
	defer func() { err = util.ErrWrapf(err, "jobConfig failed") }()
	req, err := b.pb()
	if nil != err {
		return
	}
	jc, err = common.SubmitJobRequest2JobConfig(req)
	jc.YamlContent = b.yamlContent
	return
}

// Yaml returns an yaml content
func (b *Bootstrap) Yaml() ([]byte, error) {
	return yaml.Marshal(b)
}

// NewOmniTarget new an OmniTarget
func NewOmniTarget(host, user, password, database, schema, table string, port int) (*OmniTarget, error) {
	return &OmniTarget{
		Host:     host,
		Port:     port,
		User:     user,
		Password: password,
		Database: database,
		Schema:   schema,
		Table:    table,
	}, nil
}

// OmniTarget is corresponding to Target in proto
type OmniTarget struct {
	Host     string `yaml:"host,omitempty" mapstructure:"host"`
	Port     int    `yaml:"port,omitempty" mapstructure:"port"`
	User     string `yaml:"user,omitempty" mapstructure:"user"`
	Password string `yaml:"password,omitempty" mapstructure:"password"`
	Database string `yaml:"database,omitempty" mapstructure:"database"`
	Schema   string `yaml:"schema,omitempty" mapstructure:"schema"`
	Table    string `yaml:"table,omitempty" mapstructure:"table"`
}

func (ot *OmniTarget) verifyAndSetDefault() (err error) {
	var field string
	defer func() {
		if "" != field {
			err = fmt.Errorf("OmniTarget verifyAndSetDefault failed, field: %s is invalid", field)
		}
	}()
	switch {
	case "" == ot.Host:
		field = "host"
	case 0 >= ot.Port:
		field = "port"
	case "" == ot.User:
		field = "user"
	case "" == ot.Database:
		field = "database"
	case "" == ot.Table:
		field = "table"
	}
	return
}

// PB returns the pb Target
func (ot *OmniTarget) PB() (*jobapi.Target, error) {
	if err := ot.verifyAndSetDefault(); nil != err {
		return nil, err
	}
	return &jobapi.Target{
		Unit: &jobapi.Target_Gpdb{
			Gpdb: &jobapi.GPDBTarget{
				Host:     ot.Host,
				Port:     int32(ot.Port),
				User:     ot.User,
				Password: ot.Password,
				Database: ot.Database,
				Schema:   ot.Schema,
				Table:    ot.Table,
			},
		},
	}, nil
}

// OmniSource is corresponding to Source in proto
type OmniSource struct {
	pbTS  *jobapi.Source   // temporary storage for pb struct, for function pb
	File  *OmniFileSource  `yaml:"file,omitempty" mapstructure:"file"`
	Kafka *OmniKafkaSource `yaml:"kafka,omitempty" mapstructure:"kafka"`
}

// VerifyAndSetDefault verifies the fields and sets the default value if nessary.
// this function must be called before calling pb.
func (o *OmniSource) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource verifyAndSetDefault failed") }()
	if err = o.checkExactlyOne(); nil != err {
		return
	}
	switch {
	case nil != o.Kafka:
		err = o.setKafkaUnit()
	case nil != o.File:
		err = o.setFileUnit()
	}
	return
}

func (o *OmniSource) checkExactlyOne() error {
	if nil == o.File && nil == o.Kafka {
		return errNoMemberExists
	}
	if nil != o.File && nil != o.Kafka {
		return errMoreThanOneMemberExists
	}
	return nil
}

func (o *OmniSource) pb() (source *jobapi.Source, err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource pb failed") }()
	if err = o.verifyAndSetDefault(); nil != err {
		return
	}
	source = o.pbTS
	return
}

func (o *OmniSource) setFileUnit() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource setFileUnit failed") }()
	unit, err := o.File.pb()
	if nil != err {
		return
	}
	o.pbTS = &jobapi.Source{Unit: unit}
	return
}

func (o *OmniSource) setKafkaUnit() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource setKafkaUnit failed") }()
	unit, err := o.Kafka.pb()
	if nil != err {
		return
	}
	o.pbTS = &jobapi.Source{Unit: unit}
	return
}

// OmniFileSource is corresponding to FileSource in proto
type OmniFileSource struct {
	URI     []string              `yaml:"uri,omitempty" mapstructure:"uri"`
	Content *OmniSourceDataFormat `yaml:"content,omitempty" mapstructure:"content"`
	Meta    *OmniSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
}

func (f *OmniFileSource) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource verifyAndSetDefault failed") }()
	if nil == f.Content {
		return errContentIsEmpty
	}
	return
}

func (f *OmniFileSource) pb() (unit *jobapi.Source_File, err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource pb failed") }()
	if err = f.verifyAndSetDefault(); nil != err {
		return
	}
	content, err := f.contentPB()
	if nil != err {
		return
	}
	meta, err := f.metaPB()
	if nil != err {
		return
	}
	unit = &jobapi.Source_File{
		File: &jobapi.FileSource{
			Uri:     f.URI,
			Content: content,
			Meta:    meta,
		},
	}
	return
}

func (f *OmniFileSource) contentPB() (pb *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource contentPB failed") }()
	if nil == f.Content {
		return
	}
	pb, err = f.Content.pb()
	return
}

func (f *OmniFileSource) metaPB() (pb *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource contentPB failed") }()
	if nil == f.Meta {
		return
	}
	pb, err = f.Meta.pb()
	return
}

// OmniKafkaSource is corresponding to KafkaSource in proto
type OmniKafkaSource struct {
	Topic        string                `yaml:"topic,omitempty" mapstructure:"topic"`
	Brokers      string                `yaml:"brokers,omitempty" mapstructure:"brokers"`
	Partitions   string                `yaml:"partitions,omitempty" mapstructure:"partitions"`
	KeyContent   *OmniSourceDataFormat `yaml:"key_content,omitempty" mapstructure:"key_content"`
	ValueContent *OmniSourceDataFormat `yaml:"value_content,omitempty" mapstructure:"value_content"`
	Meta         *OmniSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	RdkafkaProp  map[string]string     `yaml:"rdkafka_prop,omitempty" mapstructure:"rdkafka_prop"`
}

func (k *OmniKafkaSource) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniKafkaSource verifyAndSetDefault failed") }()
	if nil == k.ValueContent && nil == k.KeyContent {
		return errContentIsEmpty
	}
	return
}

func (k *OmniKafkaSource) pb() (unit *jobapi.Source_Kafka, err error) {
	defer func() { err = util.ErrWrap(err, "OmniKafkaSource pb failed") }()
	if err = k.verifyAndSetDefault(); nil != err {
		return
	}
	keyContent, err := k.keyContentPB()
	if nil != err {
		return
	}
	valueContent, err := k.valueContentPB()
	if nil != err {
		return
	}
	meta, err := k.metaPB()
	if nil != err {
		return
	}
	unit = &jobapi.Source_Kafka{
		Kafka: &jobapi.KafkaSource{
			Topic:        k.Topic,
			Brokers:      k.Brokers,
			Partitions:   k.Partitions,
			KeyContent:   keyContent,
			ValueContent: valueContent,
			Meta:         meta,
			RdkafkaProp:  k.RdkafkaProp,
		},
	}
	return
}

func (k *OmniKafkaSource) keyContentPB() (pb *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "keyContentPB failed") }()
	if nil == k.KeyContent {
		return
	}
	pb, err = k.KeyContent.pb()
	return
}

func (k *OmniKafkaSource) valueContentPB() (pb *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "keyContentPB failed") }()
	if nil == k.ValueContent {
		return
	}
	pb, err = k.ValueContent.pb()
	return
}

func (k *OmniKafkaSource) metaPB() (pb *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "keyContentPB failed") }()
	if nil == k.Meta {
		return
	}
	pb, err = k.Meta.pb()
	return
}

// OmniSourceDataFormat is corresponding to SourceDataFormat in proto
type OmniSourceDataFormat struct {
	pbTS      *jobapi.SourceDataFormat // temporary storage for pb struct, for function pb
	Avro      *OmniFormatAvro          `yaml:"avro,omitempty" mapstructure:"avro"`
	Binary    *OmniFormatBinary        `yaml:"binary,omitempty" mapstructure:"binary"`
	CSV       *OmniFormatCSV           `yaml:"csv,omitempty" mapstructure:"csv"`
	Delimited *OmniFormatDelimited     `yaml:"delimited,omitempty" mapstructure:"delimited"`
	JSON      *OmniFormatJSON          `yaml:"json,omitempty" mapstructure:"json"`
	Custom    *OmniFormatCustom        `yaml:"custom,omitempty" mapstructure:"custom"`
}

// VerifyAndSetDefault verifies the fields and sets the default value if nessary.
// this function must be called after parsing.
func (of *OmniSourceDataFormat) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSourceDataFormat verifyAndSetDefault failed") }()
	if err = of.checkExactlyOne(); nil != err {
		return
	}
	switch {
	case nil != of.Avro:
		err = of.setAvroUnit()
	case nil != of.Binary:
		err = of.setBinaryUnit()
	case nil != of.CSV:
		err = of.setCSVUnit()
	case nil != of.Delimited:
		err = of.setDelimitedUnit()
	case nil != of.JSON:
		err = of.setJSONUnit()
	case nil != of.Custom:
		err = of.setCustomUnit()
	}
	return
}

func (of *OmniSourceDataFormat) checkExactlyOne() error {
	var count int
	if nil != of.Avro {
		count++
	}
	if nil != of.Binary {
		count++
	}
	if nil != of.CSV {
		count++
	}
	if nil != of.Delimited {
		count++
	}
	if nil != of.JSON {
		count++
	}
	if nil != of.Custom {
		count++
	}
	if 0 == count {
		return errNoMemberExists
	}
	if 1 < count {
		return errMoreThanOneMemberExists
	}
	return nil
}

func (of *OmniSourceDataFormat) pb() (df *jobapi.SourceDataFormat, err error) {
	defer func() { err = util.ErrWrap(err, "OmniSourceDataFormat pb failed") }()
	if err = of.verifyAndSetDefault(); nil != err {
		return
	}
	df = of.pbTS
	return
}

func (of *OmniSourceDataFormat) setAvroUnit() (err error) {
	unit, err := of.Avro.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

func (of *OmniSourceDataFormat) setBinaryUnit() (err error) {
	unit, err := of.Binary.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

func (of *OmniSourceDataFormat) setCSVUnit() (err error) {
	unit, err := of.CSV.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

func (of *OmniSourceDataFormat) setDelimitedUnit() (err error) {
	unit, err := of.Delimited.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

func (of *OmniSourceDataFormat) setJSONUnit() (err error) {
	unit, err := of.JSON.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

func (of *OmniSourceDataFormat) setCustomUnit() (err error) {
	unit, err := of.Custom.pb()
	if nil != err {
		return
	}
	of.pbTS = &jobapi.SourceDataFormat{Unit: unit}
	return
}

// OmniFormatAvro is corresponding to FormatAvro in proto
type OmniFormatAvro struct {
	SourceColumnName       string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
	SchemaURL              string `yaml:"schema_url,omitempty" mapstructure:"schema_url"`
	BytesToBase64          bool   `yaml:"bytes_to_base64,omitempty" mapstructure:"bytes_to_base64"`
	IgnoreDeserializeError bool   `yaml:"ignore_deserialize_error,omitempty" mapstructure:"ignore_deserialize_error"`
	SchemaPathOnGpdb       string `yaml:"schema_path_on_gpdb,omitempty" mapstructure:"schema_path_on_gpdb"`
}

func (oa *OmniFormatAvro) pb() (*jobapi.SourceDataFormat_Avro, error) {
	return &jobapi.SourceDataFormat_Avro{
		Avro: &jobapi.FormatAvro{
			SourceColumnName:       oa.SourceColumnName,
			SchemaUrl:              oa.SchemaURL,
			SchemaPathOnGpdb:       oa.SchemaPathOnGpdb,
			BytesToBase64:          oa.BytesToBase64,
			IgnoreDeserializeError: oa.IgnoreDeserializeError,
		},
	}, nil
}

// OmniFormatBinary is corresponding to FormatBinary in proto
type OmniFormatBinary struct {
	SourceColumnName string `yaml:"source_column_name,omitempty" mapstructure:"source_column_name"`
}

func (ob *OmniFormatBinary) pb() (*jobapi.SourceDataFormat_Binary, error) {
	return &jobapi.SourceDataFormat_Binary{
		Binary: &jobapi.FormatBinary{
			SourceColumnName: ob.SourceColumnName,
		},
	}, nil
}

// OmniFormatCSV is corresponding to FormatCSV in proto
type OmniFormatCSV struct {
	Columns []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
}

func (oc *OmniFormatCSV) pb() (csv *jobapi.SourceDataFormat_Csv, err error) {
	columns, err := batchIntermediateColumn2PB(oc.Columns)
	if nil != err {
		return
	}
	csv = &jobapi.SourceDataFormat_Csv{
		Csv: &jobapi.FormatCSV{
			Columns: columns,
		},
	}
	return
}

// OmniFormatDelimited is corresponding to FormatDelimited in proto
type OmniFormatDelimited struct {
	Columns   []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
	Delimiter string                    `yaml:"delimiter,omitempty" mapstructure:"delimiter"`
}

func (od *OmniFormatDelimited) pb() (d *jobapi.SourceDataFormat_Delimited, err error) {
	columns, err := batchIntermediateColumn2PB(od.Columns)
	if nil != err {
		return
	}
	d = &jobapi.SourceDataFormat_Delimited{
		Delimited: &jobapi.FormatDelimited{
			Columns:   columns,
			Delimiter: od.Delimiter,
		},
	}
	return
}

// OmniFormatJSON is corresponding to FormatJSON in proto
type OmniFormatJSON struct {
	Column *OmniIntermediateColumn `yaml:"column,omitempty" mapstructure:"column"`
}

func (oj *OmniFormatJSON) pb() (j *jobapi.SourceDataFormat_Json, err error) {
	column, err := oj.columnPB()
	if nil != err {
		return
	}
	j = &jobapi.SourceDataFormat_Json{
		Json: &jobapi.FormatJSON{
			Column: column,
		},
	}
	return
}

type OmniFormatCustom struct {
	Columns []*OmniIntermediateColumn `yaml:"columns" mapstructure:"columns"`
	Name    string                    `yaml:"name,omitempty" mapstructure:"name"`
	Options []string                  `yaml:"options,omitempty" mapstructure:"options"`
}

func (ofc *OmniFormatCustom) pb() (j *jobapi.SourceDataFormat_Custom, err error) {
	columns, err := batchIntermediateColumn2PB(ofc.Columns)
	if nil != err {
		return
	}
	j = &jobapi.SourceDataFormat_Custom{
		Custom: &jobapi.FormatCustom{
			Columns: columns,
			Name:    ofc.Name,
			Options: ofc.Options,
		},
	}
	return
}

func (oj *OmniFormatJSON) columnPB() (pb *jobapi.IntermediateColumn, err error) {
	defer func() { err = util.ErrWrap(err, "OmniFormatJSON columnPB failed") }()
	if nil == oj.Column {
		return
	}
	return oj.Column.pb()
}

// OmniIntermediateColumn is corresponding to IntermediateColumn in proto
type OmniIntermediateColumn struct {
	Name string `yaml:"name,omitempty" mapstructure:"name"`
	Type string `yaml:"type,omitempty" mapstructure:"type"`
}

func (oic *OmniIntermediateColumn) pb() (*jobapi.IntermediateColumn, error) {
	return &jobapi.IntermediateColumn{
		Name: oic.Name,
		Type: oic.Type,
	}, nil
}

func batchIntermediateColumn2PB(columns []*OmniIntermediateColumn) (cols []*jobapi.IntermediateColumn, err error) {
	cols = make([]*jobapi.IntermediateColumn, len(columns))
	var col *jobapi.IntermediateColumn
	for i, column := range columns {
		col, err = column.pb()
		if nil != err {
			return
		}
		cols[i] = col
	}
	return
}

// OmniChannel is corresponding to Channel in proto
type OmniChannel struct {
	GpdbChannel *OmniGreenplumChannel `yaml:"gpdb_channel,omitempty" mapstructure:"gpdb_channel"`
}

// a nil channel
func (oc *OmniChannel) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniChannel verifyAndSetDefault failed") }()
	ch := oc.GpdbChannel
	if nil == ch {
		return
	}
	if nil == ch.Mode {
		ch.Mode = &OmniMode{}
	}
	return
}

func (oc *OmniChannel) pb() (channel *jobapi.Channel, err error) {
	if err = oc.verifyAndSetDefault(); nil != err {
		return
	}
	gpdbChannel, err := oc.gpdbChannelPB()
	if nil != err {
		return
	}
	channel = &jobapi.Channel{
		Unit: &jobapi.Channel_GpdbExternalTable{
			GpdbExternalTable: gpdbChannel,
		},
	}
	return
}

func (oc *OmniChannel) gpdbChannelPB() (pb *jobapi.GPDBExternalTable, err error) {
	defer func() { err = util.ErrWrap(err, "gpdbChannelPB failed") }()
	if nil == oc.GpdbChannel {
		return
	}
	pb, err = oc.GpdbChannel.pb()
	return
}

// OmniGreenplumChannel is corresponding to GreenplumChannel in proto
type OmniGreenplumChannel struct {
	Mode        *OmniMode         `yaml:"mode,omitempty" mapstructure:"mode"`
	WorkSchema  string            `yaml:"work_schema,omitempty" mapstructure:"work_schema"`
	ErrorLimit  string            `yaml:"error_limit,omitempty" mapstructure:"error_limit"`
	BatchWindow *OmniBatchWindow  `yaml:"batch_window,omitempty" mapstructure:"batch_window"`
	Mapping     map[string]string `yaml:"mapping,omitempty" mapstructure:"mapping"`
}

func (channel *OmniGreenplumChannel) pb() (gpdbChannel *jobapi.GPDBExternalTable, err error) {
	defer func() { err = util.ErrWrap(err, "OmniGreenplumChannel pb failed") }()
	mode, err := channel.modePB()
	if nil != err {
		return
	}
	window, err := channel.windowPB()
	if nil != err {
		return
	}
	gpdbChannel = &jobapi.GPDBExternalTable{
		Mode:        mode,
		WorkSchema:  channel.WorkSchema,
		ErrorLimit:  channel.ErrorLimit,
		BatchWindow: window,
		Mapping:     channel.Mapping,
	}
	return
}

func (channel *OmniGreenplumChannel) modePB() (pb *jobapi.Mode, err error) {
	defer func() { err = util.ErrWrap(err, " OmniGreenplumChannel modePB failed") }()
	if nil == channel.Mode {
		return
	}
	pb, err = channel.Mode.pb()
	return
}

func (channel *OmniGreenplumChannel) windowPB() (pb *jobapi.BatchWindow, err error) {
	defer func() { err = util.ErrWrap(err, " OmniGreenplumChannel windowPB failed") }()
	if nil == channel.BatchWindow {
		return
	}
	pb = channel.BatchWindow.pb()
	return
}

// OmniMode is corresponding to Mode in proto
type OmniMode struct {
	pbTS   *jobapi.Mode
	Insert *OmniInsertMode `yaml:"insert,omitempty" mapstructure:"insert"`
	Update *OmniUpdateMode `yaml:"update,omitempty" mapstructure:"update"`
	Merge  *OmniMergeMode  `yaml:"merge,omitempty" mapstructure:"merge"`
}

func (m *OmniMode) pb() (mode *jobapi.Mode, err error) {
	defer func() { err = util.ErrWrapf(err, "OmniMode pb failed, mode: %+v", m) }()
	if err = m.verifyAndSetDefault(); nil != err {
		return
	}
	return m.pbTS, nil
}

// this function must be called after parsing
func (m *OmniMode) verifyAndSetDefault() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniMode verifyAndSetDefault failed") }()
	count, err := m.checkAtMostOne()
	if nil != err {
		return
	}
	if 0 == count {
		m.Insert = newOmniInsertMode("")
		err = m.setInsertUnit()
		return
	}
	switch {
	case nil != m.Insert:
		err = m.setInsertUnit()
	case nil != m.Update:
		err = m.setUpdateUnit()
	case nil != m.Merge:
		err = m.setMergeUnit()
	}
	return
}

func (m *OmniMode) checkAtMostOne() (count int, err error) {
	if nil != m.Insert {
		count++
	}
	if nil != m.Update {
		count++
	}
	if nil != m.Merge {
		count++
	}
	if count > 1 {
		err = errMoreThanOneMemberExists
	}
	return
}

func (m *OmniMode) setInsertUnit() (err error) {
	unit := m.Insert.pb()
	m.pbTS = &jobapi.Mode{Unit: unit}
	return
}

func (m *OmniMode) setUpdateUnit() (err error) {
	unit := m.Update.pb()
	m.pbTS = &jobapi.Mode{Unit: unit}
	return
}

func (m *OmniMode) setMergeUnit() (err error) {
	unit := m.Merge.pb()
	m.pbTS = &jobapi.Mode{Unit: unit}
	return
}

// OmniInsertMode is corresponding to InsertMode in proto
type OmniInsertMode struct {
	FilterExpression string `yaml:"filter_expression,omitempty" mapstructure:"filter_expression"`
}

func newOmniInsertMode(filterExpression string) *OmniInsertMode {
	return &OmniInsertMode{
		FilterExpression: filterExpression,
	}
}

func (insertMode *OmniInsertMode) pb() *jobapi.Mode_Insert {
	return &jobapi.Mode_Insert{
		Insert: &jobapi.InsertMode{
			FilterExpression: insertMode.FilterExpression,
		},
	}
}

// OmniUpdateMode is corresponding to UpdateMode in proto
type OmniUpdateMode struct {
	FilterExpression string   `yaml:"filter_expression,omitempty" mapstructure:"filter_expression"`
	MatchColumns     []string `yaml:"match_columns,flow,omitempty" mapstructure:"match_columns"`
	UpdateColumns    []string `yaml:"update_columns,flow,omitempty" mapstructure:"update_columns"`
	OrderColumns     []string `yaml:"order_columns,flow,omitempty" mapstructure:"order_columns"`
	UpdateCondition  string   `yaml:"update_condition,omitempty" mapstructure:"update_condition"`
}

func (updateMode *OmniUpdateMode) pb() *jobapi.Mode_Update {
	return &jobapi.Mode_Update{
		Update: &jobapi.UpdateMode{
			FilterExpression: updateMode.FilterExpression,
			MatchColumns:     updateMode.MatchColumns,
			UpdateColumns:    updateMode.UpdateColumns,
			OrderColumns:     updateMode.OrderColumns,
			UpdateCondition:  updateMode.UpdateCondition,
		},
	}
}

// OmniMergeMode is corresponding to MergeMode in proto
type OmniMergeMode struct {
	FilterExpression string   `yaml:"filter_expression,omitempty" mapstructure:"filter_expression"`
	MatchColumns     []string `yaml:"match_columns,flow,omitempty" mapstructure:"match_columns"`
	UpdateColumns    []string `yaml:"update_columns,flow,omitempty" mapstructure:"update_columns"`
	OrderColumns     []string `yaml:"order_columns,flow,omitempty" mapstructure:"order_columns"`
	UpdateCondition  string   `yaml:"update_condition,omitempty" mapstructure:"update_condition"`
	DeleteCondition  string   `yaml:"delete_condition,omitempty" mapstructure:"delete_condition"`
}

func (mergeMode *OmniMergeMode) pb() *jobapi.Mode_Merge {
	return &jobapi.Mode_Merge{
		Merge: &jobapi.MergeMode{
			FilterExpression: mergeMode.FilterExpression,
			MatchColumns:     mergeMode.MatchColumns,
			UpdateColumns:    mergeMode.UpdateColumns,
			OrderColumns:     mergeMode.OrderColumns,
			UpdateCondition:  mergeMode.UpdateCondition,
			DeleteCondition:  mergeMode.DeleteCondition,
		},
	}
}

// OmniBatchWindow is corresponding to BatchWindow in proto
type OmniBatchWindow struct {
	Batch           *OmniBatch `yaml:"batch,omitempty" mapstructure:"batch"`
	WindowSize      int        `yaml:"window_size,omitempty" mapstructure:"window_size"`
	WindowStatement string     `yaml:"window_statement,omitempty" mapstructure:"window_statement"`
}

func (batchWindow *OmniBatchWindow) pb() *jobapi.BatchWindow {
	var batch *jobapi.Batch
	if nil != batchWindow.Batch {
		batch = batchWindow.Batch.pb()
	}
	return &jobapi.BatchWindow{
		Batch:           batch,
		WindowSize:      int64(batchWindow.WindowSize),
		WindowStatement: batchWindow.WindowStatement,
	}
}

// OmniBatch is corresponding to Batch in proto
type OmniBatch struct {
	MaxCount       int `yaml:"max_count,omitempty" mapstructure:"max_count"`
	IntervalMs     int `yaml:"interval_ms,omitempty" mapstructure:"interval_ms"`
	IdleDurationMs int `yaml:"idle_duration_ms,omitempty" mapstructure:"idle_duration_ms"`
}

func (batch *OmniBatch) pb() *jobapi.Batch {
	return &jobapi.Batch{
		MaxCount:       int64(batch.MaxCount),
		IntervalMs:     int64(batch.IntervalMs),
		IdleDurationMs: int32(batch.IdleDurationMs),
	}
}

// OmniJobOption is corresponding to JobOption in proto
type OmniJobOption struct {
	Name                string        `yaml:"name,omitempty" mapstructure:"name"`
	Schedule            *OmniSchedule `yaml:"schedule,omitempty" mapstructure:"schedule"`
	SaveFailingBatch    bool          `yaml:"save_failing_batch,omitempty" mapstructure:"save_failing_batch"`
	RecoverFailingBatch bool          `yaml:"recover_failing_batch,omitempty" mapstructure:"recover_failing_batch"`
	Consistency         string        `yaml:"consistency,omitempty" mapstructure:"consistency"`
}

func (ojp *OmniJobOption) pb() *jobapi.JobOption {
	var schedule *jobapi.Schedule
	if nil != ojp.Schedule {
		schedule = ojp.Schedule.pb()
	}
	return &jobapi.JobOption{
		Name:                ojp.Name,
		Schedule:            schedule,
		SaveFailingBatch:    ojp.SaveFailingBatch,
		RecoverFailingBatch: ojp.RecoverFailingBatch,
		Consistency:         ojp.Consistency,
	}
}

// OmniSchedule is corresponding to JobSchedule in proto
type OmniSchedule struct {
	MaxRetries    int    `yaml:"max_retries,omitempty" mapstructure:"max_retries"`
	RetryInterval string `yaml:"retry_interval,omitempty" mapstructure:"retry_interval"`
}

func (ojs *OmniSchedule) pb() *jobapi.Schedule {
	return &jobapi.Schedule{
		MaxRetries:    int64(ojs.MaxRetries),
		RetryInterval: ojs.RetryInterval,
	}
}
