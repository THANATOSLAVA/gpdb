package parse

import (
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"

	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// currently, only support one source
const (
	sourceTypeUnknown int = iota
	sourceTypeKafka
	sourceTypeFile
	sourceTypeRabbitMQ
	sourceTypeS3
)

// OmniSource is corresponding to Source in proto
type OmniSource struct {
	Kafka    *OmniKafkaSource    `yaml:"kafka,omitempty" mapstructure:"kafka"`
	File     *OmniFileSource     `yaml:"file,omitempty" mapstructure:"file"`
	S3       *OmniS3Source       `yaml:"s3,omitempty" mapstructure:"s3"`
	RabbitMQ *OmniRabbitMQSource `yaml:"rabbitmq,omitempty" mapstructure:"rabbitmq"`
	typ      int                 // internal use
}

// check the fields and sets the default value if nessary.
func (s *OmniSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniSource check failed") }()
	var typ int
	switch {
	case nil != s.Kafka:
		typ = sourceTypeKafka
		err = s.Kafka.check()
	case nil != s.File:
		typ = sourceTypeFile
		err = s.File.check()
	case nil != s.S3:
		typ = sourceTypeS3
		err = s.S3.check()
	case nil != s.RabbitMQ:
		typ = sourceTypeRabbitMQ
		err = s.RabbitMQ.check()
	default:
		typ = sourceTypeUnknown
		err = errSourceTypeUnknown
	}
	s.typ = typ
	return err
}

// must be called after check()
func (s *OmniSource) isKafka() bool {
	return sourceTypeKafka == s.typ
}

// must be called after check()
func (s *OmniSource) isFile() bool {
	return sourceTypeFile == s.typ
}

// must be called after check()
func (s *OmniSource) isS3() bool {
	return sourceTypeS3 == s.typ
}

// must be called after check()
func (s *OmniSource) isRabbitMQ() bool {
	return sourceTypeRabbitMQ == s.typ
}

// must be called after check()
// GetTopicOrURL returns kafka.Topic or file.URL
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

// OmniFileSource is corresponding to FileSource in proto
type OmniFileSource struct {
	URI     []string              `yaml:"uri,omitempty" mapstructure:"uri"`
	EXEC    *OmniExecSource       `yaml:"exec,omitempty" mapstructure:"exec"`
	Content *OmniSourceDataFormat `yaml:"content,omitempty" mapstructure:"content"`
	Meta    *OmniSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	Task    *OmniTask             `yaml:"task,omitempty" mapstructure:"task"`
}

type OmniExecSource struct {
	Command      string `yaml:"command,omitempty" mapstructure:"command"`
	Workdir      string `yaml:"workdir,omitempty" mapstructure:"workdir"`
	StderrAsFail bool   `yaml:"stderr_as_fail,omitempty" mapstructure:"stderr_as_fail"`
}

type OmniTask struct {
	PrepareStatement  string `yaml:"prepare_statement,omitempty" mapstructure:"prepare_statement"`
	TeardownStatement string `yaml:"teardown_statement,omitempty" mapstructure:"teardown_statement"`
}

func (f *OmniFileSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource check failed") }()
	if nil == f.Content {
		return errContentIsEmpty
	}
	err = f.Content.check()
	if nil != err {
		return err
	}
	if nil != f.Meta {
		err = f.Meta.check()
	}
	return
}

func (f *OmniFileSource) content2Format() shared.SourceDataFormatter {
	if nil == f.Content {
		return nil
	}
	return f.Content.getReal()
}

func (f *OmniFileSource) meta2Format() shared.SourceDataFormatter {
	if nil == f.Meta {
		return nil
	}
	return f.Meta.getReal()
}

func (f *OmniFileSource) toConfigFileSource() (fileconfig.ConfigFileSource, error) {
	var fileconf fileconfig.ConfigFileSource

	if len(f.URI) != 0 {
		fileconf.URL = f.URI[0]
	}
	if f.EXEC != nil && len(f.EXEC.Command) != 0 {
		exec := fileconfig.ConfigExec{
			Command:      f.EXEC.Command,
			Workdir:      f.EXEC.Workdir,
			StderrAsFail: f.EXEC.StderrAsFail,
		}
		fileconf.EXEC = exec
	}
	return fileconf, nil

}

func (f *OmniFileSource) toConfigTask() (fileconfig.ConfigTask, error) {
	var pre, teardown string
	if nil != f.Task {
		pre = f.Task.PrepareStatement
		teardown = f.Task.TeardownStatement
	}

	return fileconfig.ConfigTask{
		PrepareSQL:  pre,
		TeardownSQL: teardown,
	}, nil
}

func (f *OmniFileSource) getFirstURI() string {
	uris := f.URI
	if len(uris) > 0 {
		return uris[0]
	}
	if f.EXEC != nil {
		return f.EXEC.Command
	}
	return ""
}

// OmniS3Source is corresponding to S3Source in proto
type OmniS3Source struct {
	URI     []string              `yaml:"uri,omitempty" mapstructure:"uri"`
	Content *OmniSourceDataFormat `yaml:"content,omitempty" mapstructure:"content"`
	S3Param *s3config.S3Param     `yaml:"s3param,omitempty" mapstructure:"s3param"`
	Task    *OmniTask             `yaml:"task,omitempty" mapstructure:"task"`
}

// Get section from URI :("s3://xxxx/xxx section=ddddd/ddd ") then return "ddddd/ddd"
func (f *OmniS3Source) GetSection() string {
	section := "default"
	URI := f.getFirstURI()
	if start := strings.Index(URI, "section="); start != -1 {
		start += len("section=")
		URI = URI[start:]
		end := strings.Index(URI, " ")
		if end != -1 {
			section = URI[:end]
		} else {
			section = URI
		}
	}
	if section == "" {
		return "default"
	}
	return section
}

func (f *OmniS3Source) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniS3Source check failed") }()
	if nil == f.Content {
		return errContentIsEmpty
	}
	err = f.Content.check()
	if nil != err {
		return err
	}

	section := f.GetSection()
	err = f.S3Param.Check(section)
	if nil != err {
		return err
	}
	return
}

func (f *OmniS3Source) content2Format() shared.SourceDataFormatter {
	if nil == f.Content {
		return nil
	}
	return f.Content.getReal()
}

func (f *OmniS3Source) toConfigS3Task() (s3config.ConfigS3Task, error) {
	var pre, teardown string
	if nil != f.Task {
		pre = f.Task.PrepareStatement
		teardown = f.Task.TeardownStatement
	}

	return s3config.ConfigS3Task{
		PrepareStatement:  pre,
		TeardownStatement: teardown,
	}, nil
}

func (f *OmniS3Source) toConfigS3Source() (s3config.ConfigS3Source, error) {
	return s3config.ConfigS3Source{
		URL:     f.getFirstURI(),
		S3Param: f.S3Param,
	}, nil
}

func (f *OmniS3Source) getFirstURI() string {
	uris := f.URI
	if 0 == len(uris) {
		return ""
	}
	return uris[0]
}

// OmniKafkaSource is corresponding to KafkaSource in proto
type OmniKafkaSource struct {
	Topic               string                `yaml:"topic,omitempty" mapstructure:"topic"`
	Brokers             string                `yaml:"brokers,omitempty" mapstructure:"brokers"`
	Partitions          string                `yaml:"partitions,omitempty" mapstructure:"partitions"`
	KeyContent          *OmniSourceDataFormat `yaml:"key_content,omitempty" mapstructure:"key_content"`
	ValueContent        *OmniSourceDataFormat `yaml:"value_content,omitempty" mapstructure:"value_content"`
	Transformer         *OmniTransformer      `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Meta                *OmniSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	RdkafkaProp         map[string]string     `yaml:"rdkafka_prop,omitempty" mapstructure:"rdkafka_prop"`
	Poll                *OmniKafkaPoll        `yaml:"poll,omitempty" mapstructure:"poll"`
	Task                *OmniKafkaTask        `yaml:"task,omitempty" mapstructure:"task"`
	SaveFailingBatch    bool                  `yaml:"save_failing_batch,omitempty" mapstructure:"save_failing_batch"`
	RecoverFailingBatch bool                  `yaml:"recover_failing_batch,omitempty" mapstructure:"recover_failing_batch"`
	Consistency         string                `yaml:"consistency,omitempty" mapstructure:"consistency"`
	FallbackOffset      string                `yaml:"fallback_offset,omitempty" mapstructure:"fallback_offset"`
}

func (k *OmniKafkaSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniKafkaSource check failed") }()
	if nil == k.ValueContent && nil == k.KeyContent {
		return errContentIsEmpty
	}
	if nil != k.ValueContent {
		err = k.ValueContent.check()
	}
	if nil != k.KeyContent {
		err = k.KeyContent.check()
	}
	if nil != k.Meta {
		err = k.Meta.check()
	}
	return err
}

func (k *OmniKafkaSource) key2Format() shared.SourceDataFormatter {
	if nil == k.KeyContent {
		return nil
	}
	return k.KeyContent.getReal()
}

func (k *OmniKafkaSource) value2Format() shared.SourceDataFormatter {
	if nil == k.ValueContent {
		return nil
	}
	return k.ValueContent.getReal()
}

func (k *OmniKafkaSource) meta2Format() shared.SourceDataFormatter {
	if nil == k.Meta {
		return nil
	}
	return k.Meta.getReal()
}

func (k *OmniKafkaSource) toConfigKafkaSource() (kafkaconfig.ConfigKafkaSource, error) {
	cks := kafkaconfig.ConfigKafkaSource{
		Brokers:        k.Brokers,
		Topic:          k.Topic,
		Partitions:     k.Partitions,
		FallbackOffset: k.FallbackOffset,
	}
	return cks, nil
}

func (k *OmniKafkaSource) toConfigKafkaCommit() (kafkaconfig.ConfigKafkaCommit, error) {
	maxCount, intervalMs, idleDuration := k.getBatchSizeFields()
	ckc := kafkaconfig.ConfigKafkaCommit{
		MaxRow:              int64(maxCount),
		Interval:            int64(intervalMs),
		IdleDuration:        idleDuration,
		SaveFailingBatch:    k.SaveFailingBatch,
		RecoverFailingBatch: k.RecoverFailingBatch,
		Consistency:         k.Consistency,
	}
	return ckc, nil
}

func (k *OmniKafkaSource) getBatchSize() *OmniBatchSize {
	if nil != k.Task {
		return k.Task.BatchSize
	}
	return nil
}

func (k *OmniKafkaSource) getBatchSizeFields() (maxCount, intervalMs, idleDuration int) {
	bs := k.getBatchSize()
	if nil == bs {
		return 0, 0, 0
	}
	return bs.MaxCount, bs.IntervalMs, bs.IdleDurationMs
}

func (k *OmniKafkaSource) toConfigTask() (kafkaconfig.ConfigTask, error) {
	size, statement := k.getWindowFields()
	task := kafkaconfig.ConfigTask{
		BatchInterval: uint64(size),
		BatchSQL:      statement,
		PrepareSQL:    k.getPrepareStatement(),
		TeardownSQL:   k.getTeardownStatement(),
	}
	return task, nil
}

func (k *OmniKafkaSource) getWindowFields() (size int, statement string) {
	w := k.Task
	if nil == w {
		return 0, ""
	}
	return w.WindowSize, w.WindowStatement
}

func (k *OmniKafkaSource) getPrepareStatement() (statement string) {
	w := k.Task
	if nil == w {
		return ""
	}
	return w.PrepareStatement
}

func (k *OmniKafkaSource) getTeardownStatement() (statement string) {
	w := k.Task
	if nil == w {
		return ""
	}
	return w.TeardownStatement
}

// OmniKafkaPoll is corresponding to Poll in proto
type OmniKafkaPoll struct {
	ReaderPollSize int `yaml:"reader_poll_size,omitempty" mapstructure:"reader_poll_size"`
	TimeOut        int `yaml:"time_out,omitempty" mapstructure:"time_out"`
}

// OmniKafkaTask is corresponding to Task in proto
type OmniKafkaTask struct {
	BatchSize         *OmniBatchSize `yaml:"batch_size,omitempty" mapstructure:"batch_size"`
	WindowSize        int            `yaml:"window_size,omitempty" mapstructure:"window_size"`
	WindowStatement   string         `yaml:"window_statement,omitempty" mapstructure:"window_statement"`
	PrepareStatement  string         `yaml:"prepare_statement,omitempty" mapstructure:"prepare_statement"`
	TeardownStatement string         `yaml:"teardown_statement,omitempty" mapstructure:"teardown_statement"`
}

// OmniBatchSize is corresponding to Batch in proto
type OmniBatchSize struct {
	MaxCount       int `yaml:"max_count,omitempty" mapstructure:"max_count"`
	IntervalMs     int `yaml:"interval_ms,omitempty" mapstructure:"interval_ms"`
	IdleDurationMs int `yaml:"idle_duration_ms,omitempty" mapstructure:"idle_duration_ms"`
}

// OmniRabbitMQSource is corresponding to RabbitMQ source.
type OmniRabbitMQSource struct {
	Server         string                `yaml:"server,omitempty" mapstructure:"server"`
	Vhost          string                `yaml:"vhost,omitempty" mapstructure:"vhost"`
	Stream         string                `yaml:"stream,omitempty" mapstructure:"stream"`
	Queue          string                `yaml:"queue,omitempty" mapstructure:"queue"`
	Properties     map[string]string     `yaml:"properties,omitempty" mapstructure:"properties"`
	Meta           *OmniSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	DataContent    *OmniSourceDataFormat `yaml:"data_content,omitempty" mapstructure:"data_content"`
	Transformer    *OmniTransformer      `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Task           *OmniRabbitMQTask     `yaml:"task,omitempty" mapstructure:"task"`
	Consistency    string                `yaml:"consistency,omitempty" mapstructure:"consistency"`
	FallbackOffset string                `yaml:"fallback_offset,omitempty" mapstructure:"fallback_offset"`
}

// OmniRabbitMQTask is corresponding to Task in proto
type OmniRabbitMQTask struct {
	BatchSize         *OmniBatchSize `yaml:"batch_size,omitempty" mapstructure:"batch_size"`
	WindowSize        int            `yaml:"window_size,omitempty" mapstructure:"window_size"`
	WindowStatement   string         `yaml:"window_statement,omitempty" mapstructure:"window_statement"`
	PrepareStatement  string         `yaml:"prepare_statement,omitempty" mapstructure:"prepare_statement"`
	TeardownStatement string         `yaml:"teardown_statement,omitempty" mapstructure:"teardown_statement"`
}

func (r *OmniRabbitMQSource) check() (err error) {
	if r.Meta != nil {
		err = r.Meta.check()
		if err != nil {
			return
		}
	}
	if r.DataContent != nil {
		err = r.DataContent.check()
		if err != nil {
			return
		}
	}
	return
}

func (r *OmniRabbitMQSource) toConfigRabbitMQSource() (rabbitmqconfig.ConfigRabbitmqSource, error) {
	c := rabbitmqconfig.ConfigRabbitmqSource{
		Server:         r.Server,
		Stream:         r.Stream,
		Queue:          r.Queue,
		VirtualHost:    r.Vhost,
		FallbackOffset: r.FallbackOffset,
	}
	return c, nil
}

func (r *OmniRabbitMQSource) data2Format() shared.SourceDataFormatter {
	if nil == r.DataContent {
		return nil
	}
	return r.DataContent.getReal()
}

func (r *OmniRabbitMQSource) meta2Format() shared.SourceDataFormatter {
	if nil == r.Meta {
		return nil
	}
	return r.Meta.getReal()
}

func (r *OmniRabbitMQSource) toConfigRabbitMQCommit() (rabbitmqconfig.ConfigRabbitmqCommit, error) {
	maxCount, intervalMs := r.getBatchSizeFields()
	c := rabbitmqconfig.ConfigRabbitmqCommit{
		MaxRow:      int64(maxCount),
		Interval:    int64(intervalMs),
		Consistency: r.Consistency,
	}
	return c, nil
}

func (r *OmniRabbitMQSource) getBatchSize() *OmniBatchSize {
	if nil != r.Task {
		return r.Task.BatchSize
	}
	return nil
}

func (r *OmniRabbitMQSource) getBatchSizeFields() (maxCount, intervalMs int) {
	if bs := r.getBatchSize(); bs == nil {
		return 0, 0
	} else {
		return bs.MaxCount, bs.IntervalMs
	}
}

func (r *OmniRabbitMQSource) toConfigTask() (rabbitmqconfig.ConfigTask, error) {
	size, statement := r.getWindowFields()
	task := rabbitmqconfig.ConfigTask{
		BatchInterval: uint64(size),
		BatchSQL:      statement,
		PrepareSQL:    r.getPrepareStatement(),
		TeardownSQL:   r.getTeardownStatement(),
	}
	return task, nil
}

func (r *OmniRabbitMQSource) getWindowFields() (size int, statement string) {
	w := r.Task
	if nil == w {
		return 0, ""
	}
	return w.WindowSize, w.WindowStatement
}

func (r *OmniRabbitMQSource) getPrepareStatement() (statement string) {
	w := r.Task
	if nil == w {
		return ""
	}
	return w.PrepareStatement
}

func (r *OmniRabbitMQSource) getTeardownStatement() (statement string) {
	w := r.Task
	if nil == w {
		return ""
	}
	return w.TeardownStatement
}

// OmniTransformer is corresponding to Transformer in proto
type OmniTransformer struct {
	Path       string            `yaml:"path,omitempty" mapstructure:"path"`
	OnInit     string            `yaml:"on_init,omitempty" mapstructure:"on_init"`
	Transform  string            `yaml:"transform,omitempty" mapstructure:"transform"`
	Properties map[string]string `yaml:"properties,omitempty" mapstructure:"properties"`
}
