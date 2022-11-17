package rabbitmqload

import (
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/plugin"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	dataLocation             = 0
	streamUriTemplate        = "rabbitmq-stream://%s/%s"
	amqpUriTemplate          = "amqp://%s/%s"
	consumerNamePropertyName = "consumer.name"
	eofWhenIdlePropertyName  = "eof.when.idle"
	externalTablePrefix      = "gprabbitmqload"
	defaultEofWhenIdle       = 5000 // 5000ms
	infiniteTime             = math.MaxInt64
)

var (
	// this is used for test
	timeNow = time.Now
)

type RabbitMQBaseJob struct {
	jobConfig       *rabbitmqconfig.Config
	info            *gpss.JobInfo
	formatContainer format.Container
	transformer     plugin.Transformer
}

func (job *RabbitMQBaseJob) GetConfigCommonContainer() shared.ConfigCommonContainer {
	return job.jobConfig
}

func (job *RabbitMQBaseJob) GetExternalTablePrefix() string {
	return externalTablePrefix
}

func (job *RabbitMQBaseJob) GetConfigKey() string {
	return job.jobConfig.GetConfigKey()
}

func (job *RabbitMQBaseJob) InitFormatContainer() (jobFmt format.Container, err error) {
	meta := job.jobConfig.Input.Meta
	data := job.jobConfig.Input.Data
	if meta != nil {
		job.formatContainer, err = format.NewMultiFormatContainer(nil, data, meta)
		return job.formatContainer, err
	}
	if _, ok := data.(*shared.CustomFormat); ok {
		job.formatContainer, err = format.NewMultiFormatContainerFromSingleSource(nil, data)
	} else {
		job.formatContainer, err = format.NewSingleFormatContainer(data, dataLocation)
	}
	return job.formatContainer, err
}

func (job *RabbitMQBaseJob) InitOffsetHistoryStore() (common.OffsetHistoryStore, error) {
	return &common.DummyOffsetHistoryStore{}, nil
}

func (job *RabbitMQBaseJob) InitTransformer() (err error) {
	config := job.jobConfig.Input.Transformer
	if config == nil {
		gpss.Glogger.Infof("transformer for job:%v is nil, ignore it", job.info.Name)
		return
	}
	transformer := plugin.QueryTransformer(config.Path)
	if transformer == nil {
		transformer, err = plugin.AddTransformer(config)
		if err != nil {
			return err
		}
	}
	job.transformer = transformer
	return
}

func (job *RabbitMQBaseJob) GetDatabaseConnectionConfig() shared.GreenplumConnection {
	return job.jobConfig.DBConnection
}

func (job *RabbitMQBaseJob) GetBatchCommitOptions() rabbitmqconfig.ConfigRabbitmqCommit {
	return job.jobConfig.Commit
}

func (job *RabbitMQBaseJob) GetConsistency() string {
	return job.jobConfig.Commit.Consistency
}

func (job *RabbitMQBaseJob) GetPrepareTeardownTaskOptions() rabbitmqconfig.ConfigTask {
	return job.jobConfig.Task
}

type RabbitMQBaseReader struct {
	// nolint
	mu sync.Mutex
	// nolint
	closed     bool
	downstream flow.PutFlow
	formatter  format.Container
	useMeta    bool
	// if true: quit immediately at eof
	quitAtEof bool
	// if now > quitAtEofAfterTimestamp, quit immediately at eof
	quitAtEofAfterTimestamp int64
	// rabbitmq client doesn't support an eof event now
	// As a workaround,reader is considered to reach the eof if the reader is idle for eofWhenIdleInMillis ms
	// the property can be set via property: eof.when.idle
	eofWhenIdleInMillis int64

	transformer           plugin.Transformer
	transformerProperties map[string]string
}

func (reader *RabbitMQBaseReader) LinkDownstream(downstream flow.PutFlow) {
	reader.downstream = downstream
}

// getConsumerName return consumer name used for stream client
// if property: consumer.name is specified, then use the value of it, otherwise use a generated name according to job id
func (job *RabbitMQBaseJob) getConsumerName(jobId string) string {
	consumerName, ok := job.jobConfig.Properties[consumerNamePropertyName]
	if ok {
		return consumerName
	} else {
		return "gpss_rabbitmq_consumer_" + jobId
	}
}

func (job *RabbitMQBaseJob) getEofWhenIdle() (int64, error) {
	v, ok := job.jobConfig.Properties[eofWhenIdlePropertyName]
	if !ok {
		return defaultEofWhenIdle, nil
	}
	eofWhenIdle, err := parseIntProperty(eofWhenIdlePropertyName, v)
	return int64(eofWhenIdle), err
}

type StreamFlowData struct {
	Data   []*format.FData
	Offset int64
}

func (data *StreamFlowData) GetData() []*format.FData {
	return data.Data
}

type QueueFlowData struct {
	Data        []*format.FData
	DeliveryTag uint64
}

func (data *QueueFlowData) GetData() []*format.FData {
	return data.Data
}

func parseUris(template string, server string, vhost string) []string {
	if vhost == "/" {
		vhost = ""
	}
	servers := strings.Split(server, ",")
	results := make([]string, len(servers))
	for i, s := range servers {
		results[i] = fmt.Sprintf(template, strings.TrimSpace(s), vhost)
	}
	return results
}

func parseBoolProperty(key, value string) (bool, error) {
	result, err := strconv.ParseBool(value)
	if err != nil {
		gpss.Glogger.Errorf("illegal property value, name:%s, value:%s, please use true or false", key, value)
	}
	return result, err
}

func parseIntProperty(key, value string) (int, error) {
	result, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		gpss.Glogger.Errorf("illegal property value, name:%s, value:%s, please use a valid integer number", key, value)
	}
	return int(result), err
}

func parseTimestampByQuitAtEOFAfter(quitAtEOFAfter string) (int64, error) {
	date := timeNow().Format("2006-01-02")
	quitAtEOFAfter = strings.Join([]string{date, quitAtEOFAfter}, " ")
	datetime, err := time.ParseInLocation("2006-01-02 15:04:05", quitAtEOFAfter, time.Local)
	if err != nil {
		gpss.Glogger.Info("ParseInLocation time error %v", err)
		return 0, err
	}
	return datetime.UnixMilli(), nil
}
