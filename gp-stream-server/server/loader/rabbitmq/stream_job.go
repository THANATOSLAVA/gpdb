package rabbitmqload

import (
	"errors"
	gpss "github.com/pivotal/gp-stream-server"
	gc "github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
	"strconv"
)

var _ common.Job = (*StreamJob)(nil)

type StreamJob struct {
	RabbitMQBaseJob
}

const (
	tcpNoDelayPropertyName     = "tcp.nodelay"
	tcpReadBufferPropertyName  = "tcp.read.buffer"
	tcpWriteBufferPropertyName = "tcp.write.buffer"
)

var streamJobSupportedProperties = map[string]struct{}{
	tcpNoDelayPropertyName:     {},
	tcpReadBufferPropertyName:  {},
	tcpWriteBufferPropertyName: {},
	consumerNamePropertyName:   {},
	eofWhenIdlePropertyName:    {},
}

func NewStreamJob(options *common.JobOptions) (job *common.BatchedJob, err error) {
	info := common.NewJobInfo(options)

	jobConfig := options.Config
	base := RabbitMQBaseJob{
		jobConfig: jobConfig,
		info:      info,
	}
	delegated := &StreamJob{
		RabbitMQBaseJob: base,
	}
	job = common.NewBatchedJob(info, options, delegated)
	return
}

func (job *StreamJob) InitSourceReader(initOptions gpss.JobInitOptions, offsetHistoryStore common.OffsetHistoryStore) (reader common.SourceReader, err error) {
	var quitAtEofAfterTimestamp int64 = infiniteTime
	if job.jobConfig.Schedule.QuitAtEOFAfter != "" {
		quitAtEofAfterTimestamp, err = parseTimestampByQuitAtEOFAfter(job.jobConfig.Schedule.QuitAtEOFAfter)
		if err != nil {
			return nil, err
		}
	}

	eofWhenIdle, err := job.getEofWhenIdle()
	if err != nil {
		return
	}

	brokers := parseUris(streamUriTemplate, job.jobConfig.Source.Server, job.jobConfig.Source.VirtualHost)
	options := stream.NewEnvironmentOptions().SetUris(brokers)
	if err = job.applyProperties(options); err != nil {
		return
	}

	// this established a connection to server, if server is unavailable or auth failed, an error is returned
	environment, err := stream.NewEnvironment(options)
	if err != nil {
		return
	}
	defer func() {
		if err != nil && environment != nil {
			environment.Close()
		}
	}()

	startOffset, err := job.initStartOffset(initOptions, offsetHistoryStore, environment)
	if err != nil {
		return
	}

	consumerName := job.getConsumerName(job.info.ID)
	consumerOptions := stream.NewConsumerOptions().SetConsumerName(consumerName).
		SetOffset(startOffset).SetManualCommit()

	if err = job.InitTransformer(); err != nil {
		return nil, err
	}

	var transformerProperties map[string]string
	if job.jobConfig.Input.Transformer != nil {
		transformerProperties = job.jobConfig.Input.Transformer.Properties
	}

	reader = &StreamSourceReader{
		RabbitMQBaseReader: RabbitMQBaseReader{
			formatter:               job.formatContainer,
			useMeta:                 job.jobConfig.Input.Meta != nil,
			quitAtEof:               initOptions.QuitAtEOF,
			quitAtEofAfterTimestamp: quitAtEofAfterTimestamp,
			eofWhenIdleInMillis:     eofWhenIdle,
			transformer:             job.transformer,
			transformerProperties:   transformerProperties,
		},
		environment:     environment,
		consumerOptions: consumerOptions,
		stream:          job.jobConfig.Source.Stream,
		currentOffset:   -1,
	}
	return
}

// applyProperties passes the custom properties to stream client transparently
// If the property is unsupported yet, a warning message is logged
func (job *StreamJob) applyProperties(options *stream.EnvironmentOptions) (err error) {
	for k, v := range job.jobConfig.Properties {
		_, ok := streamJobSupportedProperties[k]
		if !ok {
			gpss.Glogger.Warnf("property:%s is not supported, ignore it", k)
			continue
		}

		switch k {
		case tcpNoDelayPropertyName:
			var tcpNoDelay bool
			if tcpNoDelay, err = parseBoolProperty(k, v); err != nil {
				return err
			}
			options.SetNoDelay(tcpNoDelay)
		case tcpReadBufferPropertyName:
			var readBufferSize int
			if readBufferSize, err = parseIntProperty(k, v); err != nil {
				return err
			}
			options.SetReadBuffer(readBufferSize)
		case tcpWriteBufferPropertyName:
			var writeBufferSize int
			if writeBufferSize, err = parseIntProperty(k, v); err != nil {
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
	offset, useForce, err := job.tryForceOffset(initOptions)
	if err != nil || useForce {
		return offset, err
	}

	jobName, streamName := job.info.Name, job.jobConfig.Source.Stream
	gpss.Glogger.Infof("no force offset options for job:%s, stream:%s, load from history store", jobName, streamName)
	offsets, err := offsetHistoryStore.QueryOffset()
	if err != nil {
		gpss.Glogger.Errorf("error load offset history from history store,err:%v", err)
		return stream.OffsetSpecification{}, err
	}

	// can't find from offset history store,if consistency is at-least/at-most, try to query from broker
	if offsets == nil {
		if job.GetConsistency() == shared.ConsistencyAtLeast || job.GetConsistency() == shared.ConsistencyAtMost {
			offsetFromBroker, err := environment.QueryOffset(job.getConsumerName(job.info.ID), job.jobConfig.Source.Stream)
			if err != nil {
				if errors.Is(err, stream.OffsetNotFoundError) {
					gpss.Glogger.Infof("offset not found from broker, start from earliest")
					return stream.OffsetSpecification{}.First(), nil
				} else {
					gpss.Glogger.Errorf("error find offset from broker,error:%v", err)
					return stream.OffsetSpecification{}, err
				}
			}
			gpss.Glogger.Infof("start rabbitmq stream reader from offset:%v", offsetFromBroker+1)
			return stream.OffsetSpecification{}.Offset(offsetFromBroker + 1), nil
		}
		// offset not found anywhere, just start from the beginning
		return stream.OffsetSpecification{}.First(), nil
	}

	// TODO query first and next offsets from broker and apply fall back strategies,
	// rabbitmq does not support to query first and next now

	// there should be only one entry, stream has only one partition, partition name is same as stream name
	return stream.OffsetSpecification{}.Offset(offsets[job.jobConfig.Source.Stream]), nil
}

func (job *StreamJob) tryForceOffset(initOptions gpss.JobInitOptions) (offset stream.OffsetSpecification, useForce bool, err error) {
	jobName, streamName := job.info.Name, job.jobConfig.Source.Stream
	switch initOptions.OffsetType {
	case gc.JobOffsetTypeFromEarliest:
		gpss.Glogger.Infof("force rabbitmq stream offset to earliest, job:%s, stream:%s", jobName, streamName)
		return stream.OffsetSpecification{}.First(), true, nil
	case gc.JobOffsetTypeFromLatest:
		gpss.Glogger.Infof("force rabbitmq stream offset to latest, job:%s, stream:%s", jobName, streamName)
		return stream.OffsetSpecification{}.Next(), true, nil
	case gc.JobOffsetTypeFromTimestamp:
		timestampInMilliseconds, err := strconv.ParseInt(initOptions.OffsetValue, 10, 64)
		if err != nil {
			gpss.Glogger.Errorf("error parse timestamp offset value:%s,job:%s", initOptions.OffsetValue, jobName)
			return stream.OffsetSpecification{}, false, err
		}
		gpss.Glogger.Infof("force rabbitmq stream offset to timestamp, job:%s, stream:%s, offset:%d",
			jobName, streamName, timestampInMilliseconds)
		return stream.OffsetSpecification{}.Timestamp(timestampInMilliseconds), true, nil
	default:
		return stream.OffsetSpecification{}, false, nil
	}
}
