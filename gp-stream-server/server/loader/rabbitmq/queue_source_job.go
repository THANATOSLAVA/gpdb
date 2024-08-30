package rabbitmqload

import (
	"errors"
	"regexp"

	gpss "github.com/pivotal/gp-stream-server"
	gc "github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	amqp "github.com/rabbitmq/amqp091-go"
)

var _ common.ForeignSourceJob = (*QueueJob)(nil)

const prefetchCountPropertyName = "qos.prefetch.count"
const consumerExclusivePropertyName = "consumer.exclusive"

var queueJobSupportedProperties = map[string]struct{}{
	prefetchCountPropertyName:        {},
	consumerExclusivePropertyName:    {},
	consumerNamePropertyName:         {},
	eofWhenIdlePropertyName:          {},
	useSSLPropertyName:               {},
	sslOptionsServerNamePropertyName: {},
	sslOptionsCacertfilePropertyName: {},
	sslOptionsCertfilePropertyName:   {},
	sslOptionsKeyfilePropertyName:    {},
}

type QueueJob struct {
	RabbitMQBaseJob
}

func NewQueueJob(options *JobOptions, serverConfig *gc.Config, gpfdistServer gpfdist.Server) (job *common.ForeignSourceGreenplumTargetJob, err error) {
	info := NewJobInfo(options)
	jobConfig := options.Config
	base := RabbitMQBaseJob{
		jobConfig: jobConfig,
		info:      info,
	}
	delegated := &QueueJob{
		RabbitMQBaseJob: base,
	}
	job = common.NewGPTargetJob(info, serverConfig, gpfdistServer, delegated)
	return
}

func (job *QueueJob) InitSourceReader(initOptions gpss.JobInitOptions, _ common.OffsetHistoryStore) (reader common.SourceReader, err error) {
	// As all current ForeignSourceRabbitMQ queue types have destructive consume behaviour, messages are deleted from the queue
	// when a consumer is finished with them, it is not possible to re-read messages that have been consumed,
	// so force-reset-earliest|force-reset-latest|force-reset-timestamp flags will be ignored here
	if initOptions.OffsetType != gc.JobOffsetTypeNothing {
		job.Warnf("flags --force-reset-earliest | --force-reset-latest | --force-reset-timestamp are not supported by rabbitmq queue job and will be ignored")
	}

	var quitAtEofAfterTimestamp int64 = infiniteTime
	if q := job.jobConfig.Schedule.QuitAtEOFAfter; q != "" {
		if quitAtEofAfterTimestamp, err = job.parseTimestampByQuitAtEOFAfter(q); err != nil {
			return nil, err
		}
	}

	eofWhenIdle, err := job.getEofWhenIdle()
	if err != nil {
		return
	}

	job.warnUnSupportedProperties()

	var (
		conn   *amqp.Connection
		useSSL bool
	)
	if useSSL, err = job.getUseSSL(); err != nil {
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

			server := job.parseUris(amqpsUriTemplate, job.jobConfig.Source.Server, job.jobConfig.Source.VirtualHost)[0]
			conn, err = amqp.DialTLS_ExternalAuth(server, tlsConf)

			if err != nil {
				return nil, errors.New("connection failed")
			}
		} else {
			return nil, err
		}
	} else {
		server := job.parseUris(amqpUriTemplate, job.jobConfig.Source.Server, job.jobConfig.Source.VirtualHost)[0]
		conn, err = amqp.Dial(server)
	}

	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			if conn != nil {
				conn.Close()
			}
		}
	}()
	channel, err := conn.Channel()
	if err != nil {
		return
	}

	prefetch, err := job.getPrefetchCount()
	if err != nil {
		return nil, err
	}
	// prefetch size is unsupported by server now, always 0 means no limit
	if prefetch != 0 {
		if err = channel.Qos(prefetch, 0, false); err != nil {
			return nil, err
		}
	}

	exclusive, err := job.getExclusive()
	if err != nil {
		return nil, err
	}

	autoAck := false
	// if consistency is none, enable auto-ack for consumer
	if job.GetConsistency() == shared.ConsistencyNone {
		autoAck = true
	}

	consumerName := job.getConsumerName(job.info.ID)
	consumer, err := channel.Consume(job.jobConfig.Source.Queue, consumerName,
		autoAck,
		exclusive,
		false, // noLocal is not supported by rabbitmq, always false
		false, // noWait：false, wait the broker to response to this consumer subscribe request
		nil)
	if err != nil {
		return nil, err
	}

	if err = job.InitTransformer(); err != nil {
		return nil, err
	}

	pollSize, pollTimeout := job.getPollOptions()

	var transformerProperties map[string]string
	if job.jobConfig.Input.Transformer != nil {
		transformerProperties = job.jobConfig.Input.Transformer.Properties
	}

	reader = &QueueSourceReader{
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
		queue:      job.jobConfig.Source.Queue,
		connection: conn,
		channel:    channel,
		consumer:   consumer,
	}
	return
}

func (job *QueueJob) EstimateLoad() (int, error) {
	// partitions * (1 + transformers)
	// queue is considered as only 1 partition
	partitions := 1
	transformers := 0
	if job.jobConfig.Input.Transformer != nil {
		transformers = 1
	}
	return partitions * (1 + transformers), nil
}

func (job *QueueJob) GetReadBuffer() int {
	return job.jobConfig.Input.ReadBuffer
}

func (job *QueueJob) getPrefetchCount() (int, error) {
	s, ok := job.jobConfig.Properties[prefetchCountPropertyName]
	if !ok {
		return 0, nil
	}
	return job.parseIntProperty(prefetchCountPropertyName, s)
}

func (job *QueueJob) getExclusive() (bool, error) {
	s, ok := job.jobConfig.Properties[consumerExclusivePropertyName]
	if !ok {
		return false, nil
	}
	return job.parseBoolProperty(consumerExclusivePropertyName, s)
}

func (job *QueueJob) warnUnSupportedProperties() bool {
	warned := false
	for k := range job.jobConfig.Properties {
		_, ok := queueJobSupportedProperties[k]
		if !ok {
			warned = true
			job.Warnf("property:%s is not supported, ignore it", k)
			continue
		}
	}
	return warned
}
