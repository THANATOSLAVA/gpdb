package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

// OmniKafkaSource is corresponding to KafkaSource in proto
type OmniKafkaSource struct {
	Topic               string                       `yaml:"topic,omitempty" mapstructure:"topic"`
	Brokers             string                       `yaml:"brokers,omitempty" mapstructure:"brokers"`
	Partitions          string                       `yaml:"partitions,omitempty" mapstructure:"partitions"`
	KeyContent          *OmniForeignSourceDataFormat `yaml:"key_content,omitempty" mapstructure:"key_content"`
	ValueContent        *OmniForeignSourceDataFormat `yaml:"value_content,omitempty" mapstructure:"value_content"`
	Transformer         *OmniTransformer             `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Meta                *OmniForeignSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	Header              *OmniKafkaHeader             `yaml:"header,omitempty" mapstructure:"header"`
	RdkafkaProp         map[string]string            `yaml:"rdkafka_prop,omitempty" mapstructure:"rdkafka_prop"`
	Poll                *OmniKafkaPoll               `yaml:"poll,omitempty" mapstructure:"poll"`
	Task                *OmniKafkaTask               `yaml:"task,omitempty" mapstructure:"task"`
	SaveFailingBatch    bool                         `yaml:"save_failing_batch,omitempty" mapstructure:"save_failing_batch"`
	RecoverFailingBatch bool                         `yaml:"recover_failing_batch,omitempty" mapstructure:"recover_failing_batch"`
	Consistency         string                       `yaml:"consistency,omitempty" mapstructure:"consistency"`
	FallbackOffset      string                       `yaml:"fallback_offset,omitempty" mapstructure:"fallback_offset"`
	ReadBuffer          int                          `yaml:"read_buffer,omitempty" mapstructure:"read_buffer"`
}

func (k *OmniKafkaSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniKafkaSource check failed") }()
	if k.ValueContent == nil && k.KeyContent == nil {
		return errContentIsEmpty
	}
	if k.ValueContent != nil {
		if err = k.ValueContent.check(); err != nil {
			return err
		}
	}
	if k.KeyContent != nil {
		if err = k.KeyContent.check(); err != nil {
			return err
		}
	}
	if k.Meta != nil {
		if err = k.Meta.check(); err != nil {
			return err
		}
	}
	if k.Header != nil {
		if err = k.Header.check(); err != nil {
			return err
		}
	}
	if k.ReadBuffer < 0 {
		return errors.New("read_buffer can't be negative")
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

func (k *OmniKafkaSource) header2Format() shared.SourceDataFormatter {
	if nil == k.Header {
		return nil
	}
	return k.Header.getReal()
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

func (k *OmniKafkaSource) toConfigKafkaPoll() kafkaconfig.ConfigPoll {
	pollSize, pollTimeout := k.getPollFields()
	ckp := kafkaconfig.ConfigPoll{
		BatchSize: pollSize,
		Timeout:   int64(pollTimeout),
	}
	return ckp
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

func (k *OmniKafkaSource) getPollFields() (size int, timeout int) {
	size = kafkaconfig.DefaultPollBatchSizeSeed
	timeout = kafkaconfig.DefaultPollTimeoutMsSeed
	p := k.Poll

	if p == nil {
		return
	}
	// reset invalid value to default
	if p.ReaderPollSize <= 0 {
		p.ReaderPollSize = size
	}
	if p.TimeOut <= 0 {
		p.TimeOut = timeout
	}
	return p.ReaderPollSize, p.TimeOut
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

// OmniKafkaHeader is corresponding to Header in proto
type OmniKafkaHeader struct {
	OmniForeignSourceDataFormat `yaml:",inline" mapstructure:",squash"`
	BinaryHeaders               []string `yaml:"binary_headers,omitempty" mapstructure:"binary_headers"`
}
