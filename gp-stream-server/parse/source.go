package parse

import (
	"github.com/pivotal/gp-stream-server/utils/util"
)

// currently, only support one source
const (
	sourceTypeUnknown int = iota
	sourceTypeKafka
	sourceTypeFile
	sourceTypeRabbitMQ
	sourceTypeS3
	sourceTypeGPDB
)

// OmniSource is corresponding to Source in proto
type OmniSource struct {
	Kafka      *OmniKafkaSource    `yaml:"kafka,omitempty" mapstructure:"kafka"`
	File       *OmniFileSource     `yaml:"file,omitempty" mapstructure:"file"`
	S3         *OmniS3Source       `yaml:"s3,omitempty" mapstructure:"s3"`
	RabbitMQ   *OmniRabbitMQSource `yaml:"rabbitmq,omitempty" mapstructure:"rabbitmq"`
	Gpdb       *OmniGPDBSource     `yaml:"gpdb,omitempty" mapstructure:"gpdb"`
	sourceType int                 // internal use
}

// check the fields and sets the default value if nessary.
func (s *OmniSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource check failed") }()
	var sourceType int
	switch {
	case s.Kafka != nil:
		sourceType = sourceTypeKafka
		err = s.Kafka.check()
	case s.File != nil:
		sourceType = sourceTypeFile
		err = s.File.check()
	case s.S3 != nil:
		sourceType = sourceTypeS3
		err = s.S3.check()
	case s.RabbitMQ != nil:
		sourceType = sourceTypeRabbitMQ
		err = s.RabbitMQ.check()
	case s.Gpdb != nil:
		sourceType = sourceTypeGPDB
		err = s.Gpdb.Check()
	default:
		sourceType = sourceTypeUnknown
		err = errSourceTypeUnknown
	}
	s.sourceType = sourceType
	return err
}

// must be called after check()
func (s *OmniSource) isKafka() bool {
	return sourceTypeKafka == s.sourceType
}

// must be called after check()
func (s *OmniSource) isFile() bool {
	return sourceTypeFile == s.sourceType
}

// must be called after check()
func (s *OmniSource) isS3() bool {
	return sourceTypeS3 == s.sourceType
}

// must be called after check()
func (s *OmniSource) isRabbitMQ() bool {
	return sourceTypeRabbitMQ == s.sourceType
}

// must be called after check()
func (s *OmniSource) isGpdb() bool {
	return sourceTypeGPDB == s.sourceType
}

// GetTopicOrURL returns kafka.Topic or file.URL, it must be called after check()
func (s *OmniSource) GetTopicOrURL() string {
	switch {
	case s.isKafka():
		return s.Kafka.Topic
	case s.isFile():
		return s.File.getFirstURI()
	case s.isRabbitMQ():
		fallthrough
	default:
		return ""
	}
}

type OmniTask struct {
	PrepareStatement  string `yaml:"prepare_statement,omitempty" mapstructure:"prepare_statement"`
	TeardownStatement string `yaml:"teardown_statement,omitempty" mapstructure:"teardown_statement"`
}

// OmniBatchSize is corresponding to Batch in proto
type OmniBatchSize struct {
	MaxCount       int `yaml:"max_count,omitempty" mapstructure:"max_count"`
	IntervalMs     int `yaml:"interval_ms,omitempty" mapstructure:"interval_ms"`
	IdleDurationMs int `yaml:"idle_duration_ms,omitempty" mapstructure:"idle_duration_ms"`
}

// OmniTransformer is corresponding to Transformer in proto
type OmniTransformer struct {
	Path       string            `yaml:"path,omitempty" mapstructure:"path"`
	OnInit     string            `yaml:"on_init,omitempty" mapstructure:"on_init"`
	Transform  string            `yaml:"transform,omitempty" mapstructure:"transform"`
	Properties map[string]string `yaml:"properties,omitempty" mapstructure:"properties"`
}

// UserDefinedFunctionTransformer inside GpdbSourceTable/GpdbTargetTable
type UserDefinedFunctionTransformer struct {
	Transform  string            `yaml:"transform,omitempty" mapstructure:"transform"`
	Properties map[string]string `yaml:"properties,omitempty" mapstructure:"properties"`
	Columns    []string          `yaml:"columns,omitempty" mapstructure:"columns"`
}
