package rabbitmqload

import (
	"errors"
	"net/url"
	"regexp"
	"strings"

	"strconv"
	"sync/atomic"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	gc "github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ common.ForeignSourceJob = (*StreamJob)(nil)

var ErrOffsetGapDetected = errors.New("offset gap detected")

type StreamJob struct {
	RabbitMQBaseJob
}

const (
	tcpNoDelayPropertyName     = "tcp.nodelay"
	tcpReadBufferPropertyName  = "tcp.read.buffer"
	tcpWriteBufferPropertyName = "tcp.write.buffer"
)

var streamJobSupportedProperties = map[string]struct{}{
	tcpNoDelayPropertyName:           {},
	tcpReadBufferPropertyName:        {},
	tcpWriteBufferPropertyName:       {},
	consumerNamePropertyName:         {},
	eofWhenIdlePropertyName:          {},
	useSSLPropertyName:               {},
	sslOptionsServerNamePropertyName: {},
	sslOptionsCacertfilePropertyName: {},
	sslOptionsCertfilePropertyName:   {},
	sslOptionsKeyfilePropertyName:    {},
}

func NewStreamJob(options *JobOptions, serverConfig *gc.Config, gpfdistServer gpfdist.Server) (job *common.ForeignSourceGreenplumTargetJob, err error) {
	info := NewJobInfo(options)

	jobConfig := options.Config
	base := RabbitMQBaseJob{
		jobConfig: jobConfig,
		info:      info,
	}
	delegated := &StreamJob{
		RabbitMQBaseJob: base,
	}
	job = common.NewGPTargetJob(info, serverConfig, gpfdistServer, delegated)
	return
}

func (job *StreamJob) InitOffsetHistoryStore(conn db.GPDBConnection) (common.OffsetHistoryStore, error) {
	consistency := job.jobConfig.Commit.Consistency
	if consistency == shared.ConsistencyStrong {
		job.Infof("initialize database history store for consistency: %v", consistency)
		hs := NewRabbitMQHistoryStore(job.jobConfig, conn)
		hs.SetLogger(job)
		if err := hs.Initialize(); err != nil {
			return nil, err
		}
		return hs, nil
	} else {
		job.Infof("initialize dummy history store for consistency: %v", consistency)
		return common.NewDummyOffsetHistoryStore(), nil
	}
}

func (job *StreamJob) InitSourceReader(initOptions gpss.JobInitOptions, offsetHistoryStore common.OffsetHistoryStore) (common.SourceReader, error) {
	var err error
	var quitAtEofAfterTimestamp int64 = infiniteTime
	if job.jobConfig.Schedule.QuitAtEOFAfter != "" {
		quitAtEofAfterTimestamp, err = job.parseTimestampByQuitAtEOFAfter(job.jobConfig.Schedule.QuitAtEOFAfter)
		if err != nil {
			return nil, err
		}
	}

	eofWhenIdle, err := job.getEofWhenIdle()
	if err != nil {
		return nil, err
	}

	var options *stream.EnvironmentOptions
	useSSL, err := job.getUseSSL()
	if err != nil {
		return nil, err
	}

	if useSSL {
		certificate, err := job.getSSLCertificate()
		if err == nil {
			tlsConf, err := job.makeTLSConf(certificate)
			if err != nil {
				return nil, err
			}

			re := regexp.MustCompile("^.*:.*@.*:.*$")
			if re.MatchString(job.jobConfig.Source.Server) {
				return nil, errors.New("Username and password do not need to be specified for SSL connection")
			}

			brokers := job.parseUris(streamTLSUriTemplate, job.jobConfig.Source.Server, job.jobConfig.Source.VirtualHost)
			options = stream.NewEnvironmentOptions().SetUris(brokers).IsTLS(true).SetSaslConfiguration(stream.SaslConfigurationExternal).SetTLSConfig(tlsConf)
		} else {
			return nil, err
		}
	} else {
		brokers := job.parseUris(streamUriTemplate, job.jobConfig.Source.Server, job.jobConfig.Source.VirtualHost)
		options = stream.NewEnvironmentOptions().SetUris(brokers)
		// Due to a bug in rabbitmq library, in case of multiple brokers, only the values for first broker are populated while creating client.
		// here we manually populate values for the URIs in advance in case of multiple brokers
		err := job.populateEnvironmentOptions(brokers, options)
		if err != nil {
			return nil, err
		}
	}

	if err = job.applyProperties(options); err != nil {
		return nil, err
	}

	// this established a connection to server, if server is unavailable or auth failed, an error is returned
	environment, err := stream.NewEnvironment(options)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil && environment != nil {
			environment.Close()
		}
	}()

	startOffset, err := job.initStartOffset(initOptions, offsetHistoryStore, environment)
	if err != nil {
		return nil, err
	}

	consumerName := job.getConsumerName(job.info.ID)
	consumerOptions := stream.NewConsumerOptions().SetConsumerName(consumerName).
		SetOffset(startOffset).SetManualCommit()
	// if consistency is none, enable auto-commit for consumer
	if job.GetConsistency() == shared.ConsistencyNone {
		consumerOptions.SetAutoCommit(stream.NewAutoCommitStrategy())
	}

	if err = job.InitTransformer(); err != nil {
		return nil, err
	}

	pollSize, pollTimeout := job.getPollOptions()

	var transformerProperties map[string]string
	if job.jobConfig.Input.Transformer != nil {
		transformerProperties = job.jobConfig.Input.Transformer.Properties
	}

	reader := &StreamSourceReader{
		RabbitMQBaseReader: RabbitMQBaseReader{
			formatter:               job.formatContainer,
			useMeta:                 job.jobConfig.Input.Meta != nil,
			quitAtEof:               initOptions.QuitAtEOF,
			quitAtEofAfterTimestamp: quitAtEofAfterTimestamp,
			eofWhenIdleInMillis:     eofWhenIdle,
			pollSize:                pollSize,
			pollTimeout:             pollTimeout,
			transformer:             job.transformer,
			transformerProperties:   transformerProperties,
		},
		environment:     environment,
		consumerOptions: consumerOptions,
		stream:          job.jobConfig.Source.Stream,
		currentOffset:   -1,
	}
	reader.SetLogger(job)
	return reader, nil
}

func (job *StreamJob) EstimateLoad() (int, error) {
	// partitions * (1 + transformers)
	// stream is considered as only 1 partition now, super stream is multi partitioned stream as kafka topic,
	// but we don't support super stream now
	partitions := 1
	transformers := 0
	if job.jobConfig.Input.Transformer != nil {
		transformers = 1
	}
	return partitions * (1 + transformers), nil
}

func (job *StreamJob) GetReadBuffer() int {
	return job.jobConfig.Input.ReadBuffer
}

// applyProperties passes the custom properties to stream client transparently
// If the property is unsupported yet, a warning message is logged
func (job *StreamJob) applyProperties(options *stream.EnvironmentOptions) (err error) {
	for k, v := range job.jobConfig.Properties {
		_, ok := streamJobSupportedProperties[k]
		if !ok {
			job.Warnf("property:%s is not supported, ignore it", k)
			continue
		}

		switch k {
		case tcpNoDelayPropertyName:
			var tcpNoDelay bool
			if tcpNoDelay, err = job.parseBoolProperty(k, v); err != nil {
				return err
			}
			options.SetNoDelay(tcpNoDelay)
		case tcpReadBufferPropertyName:
			var readBufferSize int
			if readBufferSize, err = job.parseIntProperty(k, v); err != nil {
				return err
			}
			options.SetReadBuffer(readBufferSize)
		case tcpWriteBufferPropertyName:
			var writeBufferSize int
			if writeBufferSize, err = job.parseIntProperty(k, v); err != nil {
				return err
			}
			options.SetWriteBuffer(writeBufferSize)
		}
	}
	return
}

// initStartOffset returns the starting offset to consume
// see:https://blog.rabbitmq.com/posts/2021/09/rabbitmq-streams-offset-tracking/ for details of first/next/timestamp
func (job *StreamJob) initStartOffset(initOptions gpss.JobInitOptions, offsetHistoryStore common.OffsetHistoryStore, environment *stream.Environment) (stream.OffsetSpecification, error) {
	// try to apply force offset first
	if offset, useForce, err := job.tryForceOffset(initOptions); err != nil || useForce {
		return offset, err
	}

	jobName, streamName := job.info.Name, job.jobConfig.Source.Stream
	job.Infof("no force offset options for job:%s, stream:%s, load from history store", jobName, streamName)
	offsets, err := offsetHistoryStore.QueryOffset()
	if err != nil {
		job.Errorf("error load offset history from history store,err:%v", err)
		return stream.OffsetSpecification{}, err
	}

	// can't find from offset history store,if consistency is at-least/at-most, try to query from broker
	if len(offsets) == 0 {
		if job.GetConsistency() == shared.ConsistencyAtLeast || job.GetConsistency() == shared.ConsistencyAtMost {
			offsetFromBroker, err := environment.QueryOffset(job.getConsumerName(job.info.ID), streamName)
			if err != nil {
				if errors.Is(err, stream.OffsetNotFoundError) {
					job.Infof("offset not found from broker, start from earliest")
					return stream.OffsetSpecification{}.First(), nil
				} else {
					job.Errorf("error find offset from broker,error:%v", err)
					return stream.OffsetSpecification{}, err
				}
			}
			job.Infof("start rabbitmq stream reader from offset:%v", offsetFromBroker+1)
			return stream.OffsetSpecification{}.Offset(offsetFromBroker + 1), nil
		}
		// offset not found anywhere, just start from the beginning
		return stream.OffsetSpecification{}.First(), nil
	}

	offset := offsets[0].GetOffset(streamName)
	earliest, latest, err := job.queryEarliestAndLatest(streamName, environment)
	job.Infof("history store offset:%d, broker [earliest,latest):[%d,%d)", offset, earliest, latest)
	if err != nil {
		job.Errorf("error query earliest and latest offset for stream:%s,err:%v", streamName, err)
		return stream.OffsetSpecification{}, err
	}

	within, err := util.IsWithinRangeInt64(offset, earliest, latest)
	if err != nil {
		return stream.OffsetSpecification{}, err
	}

	// stream has no message or offset is not in range [earliest,latest]
	if earliest == -1 || !within {
		switch job.jobConfig.Source.FallbackOffset {
		case shared.FallbackEarliest:
			job.Infof("rabbitmq stream offset gap detected,fallback to earliest offset of stream %v", streamName)
			return stream.OffsetSpecification{}.First(), nil
		case shared.FallbackLatest:
			job.Infof("rabbitmq stream offset gap detected,fallback to latest offset of stream %v", streamName)
			return stream.OffsetSpecification{}.Next(), nil
		default:
			return stream.OffsetSpecification{}, util.ErrWrapf(ErrOffsetGapDetected, "history stream %v offset: %v  out of range [%v, %v]",
				streamName, offset, earliest, latest)
		}
	}

	// there should be only one entry, stream has only one partition, partition name is same as stream name
	return stream.OffsetSpecification{}.Offset(offset), nil
}

// tryForceOffset tries if we should force reset the offset according to job init options
func (job *StreamJob) tryForceOffset(initOptions gpss.JobInitOptions) (offset stream.OffsetSpecification, useForce bool, err error) {
	jobName, streamName := job.info.Name, job.jobConfig.Source.Stream
	switch initOptions.OffsetType {
	case gc.JobOffsetTypeFromEarliest:
		job.Infof("force rabbitmq stream offset to earliest, job:%s, stream:%s", jobName, streamName)
		return stream.OffsetSpecification{}.First(), true, nil
	case gc.JobOffsetTypeFromLatest:
		job.Infof("force rabbitmq stream offset to latest, job:%s, stream:%s", jobName, streamName)
		return stream.OffsetSpecification{}.Next(), true, nil
	case gc.JobOffsetTypeFromTimestamp:
		timestampInMilliseconds, err := strconv.ParseInt(initOptions.OffsetValue, 10, 64)
		if err != nil {
			job.Errorf("error parse timestamp offset value:%s,job:%s", initOptions.OffsetValue, jobName)
			return stream.OffsetSpecification{}, false, err
		}
		job.Infof("force rabbitmq stream offset to timestamp, job:%s, stream:%s, offset:%d",
			jobName, streamName, timestampInMilliseconds)
		return stream.OffsetSpecification{}.Timestamp(timestampInMilliseconds), true, nil
	default:
		return stream.OffsetSpecification{}, false, nil
	}
}

// queryEarliestAndLatest returns the earliest and latest offset of current job's stream
func (job *StreamJob) queryEarliestAndLatest(streamName string, environment *stream.Environment) (int64, int64, error) {
	consumerName := job.getConsumerName(job.info.ID) + util.RandomString(10)
	earliest, err := job.queryEarliest(environment, streamName, consumerName, 500)
	if err != nil {
		return -1, -1, err
	}
	// stream has no message
	if earliest == -1 {
		return -1, -1, nil
	}
	latest, err := job.queryLatest(environment, streamName, consumerName, 500)
	if err != nil {
		return -1, -1, err
	}
	return earliest, latest, nil
}

// queryEarliest returns the first available message offset
// e.g. if there are 3 messages with offset 0,1,2, then queryLatest will return 0
func (job *StreamJob) queryEarliest(env *stream.Environment, streamName, consumerName string, timeoutInInMillis int) (int64, error) {
	consumerOptions := stream.NewConsumerOptions().SetConsumerName(consumerName).
		SetOffset(stream.OffsetSpecification{}.First()).SetManualCommit()

	var earliest int64 = -1
	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		// Although we invoke Close() to close the consumer here immediately after we consume the first message,
		// this message handler will still be invoked several times before the consumer is totally closed,
		// The reason may be messages are transferred by chunk, which may contain several messages.
		// So we use a CAS operation to ensure earliest is updated only once
		atomic.CompareAndSwapInt64(&earliest, -1, consumerContext.Consumer.GetOffset())
		consumerContext.Consumer.Close()
	}

	// this consumer will be closed finally when env is closed
	consumer, err := env.NewConsumer(streamName, messageHandler, consumerOptions)
	if err != nil {
		return -1, err
	}
	defer consumer.Close()
	// In general,consumer will consume the first message and then close.
	// However, if stream has 0 message,the consumer will wait forever,so we add a timeout here.
	timeout := time.NewTimer(time.Duration(timeoutInInMillis) * time.Millisecond)
	defer timeout.Stop()
	select {
	case <-timeout.C:
		return -1, nil
	case <-consumer.NotifyClose():
		return atomic.LoadInt64(&earliest), nil
	}
}

// queryLatest returns the next available offset
// e.g. if there are 3 messages with offset 0,1,2, then queryLatest will return 3
func (job *StreamJob) queryLatest(env *stream.Environment, streamName, consumerName string, timeoutInInMillis int) (int64, error) {
	// stream.OffsetSpecification{}.Last() indicates the first message in last chunk
	// see: https://blog.rabbitmq.com/posts/2021/09/rabbitmq-streams-offset-tracking/
	// So we continue to consume timeoutInInMillis to try to reach the last message in last chunk
	consumerOptions := stream.NewConsumerOptions().SetConsumerName(consumerName).
		SetOffset(stream.OffsetSpecification{}.Last()).SetManualCommit()

	var latest int64 = -1
	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		atomic.StoreInt64(&latest, consumerContext.Consumer.GetOffset())
	}
	// this consumer will be closed finally when env is closed
	consumer, err := env.NewConsumer(streamName, messageHandler, consumerOptions)
	if err != nil {
		return -1, err
	}
	defer consumer.Close()
	timeout := time.NewTimer(time.Duration(timeoutInInMillis) * time.Millisecond)
	defer timeout.Stop()
	<-timeout.C
	return atomic.LoadInt64(&latest) + 1, nil
}

func (job *StreamJob) populateEnvironmentOptions(brokers []string, options *stream.EnvironmentOptions) error {
	if len(brokers) > 1 {
		for _, parameter := range options.ConnectionParameters {
			if parameter.Uri != "" {
				u, err := url.Parse(parameter.Uri)
				if err != nil {
					return err
				}
				parameter.Scheme = u.Scheme
				// populate username password only for rabbitmq-stream and not for tls
				if u.Scheme == "rabbitmq-stream" {
					parameter.User = u.User.Username()
					parameter.Password, _ = u.User.Password()
				}
				parameter.Host = u.Host
				parameter.Port = u.Port()
				if vhost := strings.TrimPrefix(u.Path, "/"); len(vhost) > 0 {
					parameter.Vhost = vhost
				}
			}
		}
	}
	return nil
}
