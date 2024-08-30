package parse

import (
	"errors"

	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

// OmniRabbitMQSource is corresponding to ForeignSourceRabbitMQ source.
type OmniRabbitMQSource struct {
	Server         string                       `yaml:"server,omitempty" mapstructure:"server"`
	Vhost          string                       `yaml:"vhost,omitempty" mapstructure:"vhost"`
	SuperStream    string                       `yaml:"super_stream,omitempty" mapstructure:"super_stream"`
	Stream         string                       `yaml:"stream,omitempty" mapstructure:"stream"`
	Queue          string                       `yaml:"queue,omitempty" mapstructure:"queue"`
	Properties     map[string]string            `yaml:"properties,omitempty" mapstructure:"properties"`
	Meta           *OmniForeignSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	DataContent    *OmniForeignSourceDataFormat `yaml:"data_content,omitempty" mapstructure:"data_content"`
	Transformer    *OmniTransformer             `yaml:"transformer,omitempty" mapstructure:"transformer"`
	Poll           *OmniRabbitMQPoll            `yaml:"poll,omitempty" mapstructure:"poll"`
	Task           *OmniRabbitMQTask            `yaml:"task,omitempty" mapstructure:"task"`
	Consistency    string                       `yaml:"consistency,omitempty" mapstructure:"consistency"`
	FallbackOffset string                       `yaml:"fallback_offset,omitempty" mapstructure:"fallback_offset"`
	ReadBuffer     int                          `yaml:"read_buffer,omitempty" mapstructure:"read_buffer"`
}

// OmniRabbitMQPoll is corresponding to Poll in proto
type OmniRabbitMQPoll struct {
	ReaderPollSize int `yaml:"reader_poll_size,omitempty" mapstructure:"reader_poll_size"`
	TimeOut        int `yaml:"time_out,omitempty" mapstructure:"time_out"`
}

// OmniRabbitMQTask is corresponding to Task in proto
type OmniRabbitMQTask struct {
	BatchSize         *OmniBatchSize `yaml:"batch_size,omitempty" mapstructure:"batch_size"`
	WindowSize        int            `yaml:"window_size,omitempty" mapstructure:"window_size"`
	WindowStatement   string         `yaml:"window_statement,omitempty" mapstructure:"window_statement"`
	PrepareStatement  string         `yaml:"prepare_statement,omitempty" mapstructure:"prepare_statement"`
	TeardownStatement string         `yaml:"teardown_statement,omitempty" mapstructure:"teardown_statement"`
}

func (r *OmniRabbitMQSource) getPollFields() (size int, timeout int) {
	size = shared.DefaultPollBatchSizeSeed
	timeout = shared.DefaultPollTimeoutMsSeed
	p := r.Poll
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

func (r *OmniRabbitMQSource) check() (err error) {
	if r.Meta != nil {
		if err = r.Meta.check(); err != nil {
			return
		}
	}
	if r.DataContent != nil {
		if err = r.DataContent.check(); err != nil {
			return
		}
	}
	if r.ReadBuffer < 0 {
		return errors.New("read_buffer can't be negative")
	}
	return
}

func (r *OmniRabbitMQSource) toConfigRabbitMQSource() (rabbitmqconfig.ConfigRabbitmqSource, error) {
	c := rabbitmqconfig.ConfigRabbitmqSource{
		Server:         r.Server,
		SuperStream:    r.SuperStream,
		Stream:         r.Stream,
		Queue:          r.Queue,
		VirtualHost:    r.Vhost,
		FallbackOffset: r.FallbackOffset,
	}
	return c, nil
}

func (r *OmniRabbitMQSource) data2Format() shared.SourceDataFormatter {
	if r.DataContent == nil {
		return nil
	}
	return r.DataContent.getReal()
}

func (r *OmniRabbitMQSource) meta2Format() shared.SourceDataFormatter {
	if r.Meta == nil {
		return nil
	}
	return r.Meta.getReal()
}

func (r *OmniRabbitMQSource) toConfigRabbitMQCommit() (shared.ConfigCommit, error) {
	maxCount, intervalMs := r.getBatchSizeFields()
	c := shared.ConfigCommit{
		MaxRow:      int64(maxCount),
		Interval:    int64(intervalMs),
		Consistency: r.Consistency,
	}
	return c, nil
}

func (r *OmniRabbitMQSource) toConfigRabbitMQPoll() shared.ConfigPoll {
	pollSize, pollTimeout := r.getPollFields()
	ckp := shared.ConfigPoll{
		BatchSize: pollSize,
		Timeout:   int64(pollTimeout),
	}
	return ckp
}

func (r *OmniRabbitMQSource) getBatchSize() *OmniBatchSize {
	if r.Task != nil {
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

func (r *OmniRabbitMQSource) toConfigTask() (shared.ConfigTask, error) {
	size, statement := r.getWindowFields()
	task := shared.ConfigTask{
		BatchInterval: uint64(size),
		BatchSQL:      statement,
		PrepareSQL:    r.getPrepareStatement(),
		TeardownSQL:   r.getTeardownStatement(),
	}
	return task, nil
}

func (r *OmniRabbitMQSource) getWindowFields() (size int, statement string) {
	w := r.Task
	if w == nil {
		return 0, ""
	}
	return w.WindowSize, w.WindowStatement
}

func (r *OmniRabbitMQSource) getPrepareStatement() (statement string) {
	w := r.Task
	if w == nil {
		return ""
	}
	return w.PrepareStatement
}

func (r *OmniRabbitMQSource) getTeardownStatement() (statement string) {
	w := r.Task
	if w == nil {
		return ""
	}
	return w.TeardownStatement
}
