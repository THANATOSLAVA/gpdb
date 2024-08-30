package rabbitmqload

import (
	"crypto/tls"
	"fmt"
	"regexp"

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
	"github.com/pkg/errors"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/amqp"
	"github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
)

var _ common.ForeignSourceJob = (*SuperStreamJob)(nil)

// SuperStreamJob is the job to read data from rabbitmq super stream.
// The relationship of rabbitmq [super stream, stream] is similar with kafka [topic, partition],
// we may use terminology "partition" in this package, it is equivalent with stream.
type SuperStreamJob struct {
	RabbitMQBaseJob
	SuperStream string
}

func NewSuperStreamJob(options *JobOptions, serverConfig *gc.Config, gpfdistServer gpfdist.Server) (*common.ForeignSourceGreenplumTargetJob, error) {
	var (
		config      = options.Config
		superStream = config.GetSuperStream()
		info        = NewJobInfo(options)

		job = &SuperStreamJob{
			RabbitMQBaseJob: RabbitMQBaseJob{
				jobConfig: config,
				info:      info,
			},
			SuperStream: superStream,
		}
	)
	return common.NewGPTargetJob(info, serverConfig, gpfdistServer, job), nil
}

func (job *SuperStreamJob) InitOffsetHistoryStore(conn db.GPDBConnection) (common.OffsetHistoryStore, error) {
	var (
		consistency = job.jobConfig.Commit.Consistency
		err         error
	)
	if consistency == shared.ConsistencyStrong {
		job.Infof("initialize database history store for consistency: %v", consistency)
		hs := NewRabbitMQHistoryStore(job.jobConfig, conn)
		hs.SetLogger(job)
		if err = hs.Initialize(); err != nil {
			return nil, err
		}
		return hs, nil
	}
	job.Infof("initialize dummy history store for consistency: %v", consistency)
	return common.NewDummyOffsetHistoryStore(), nil
}

func (job *SuperStreamJob) InitSourceReader(initOptions gpss.JobInitOptions, offsetHistoryStore common.OffsetHistoryStore) (common.SourceReader, error) {
	var (
		config                        = job.jobConfig
		superStream                   = job.SuperStream
		quitAtEofAfterTimestamp int64 = infiniteTime
		eofWhenIdle             int64
		env                     *stream.Environment
		err                     error
	)
	if quitAtEOFAfter := config.Schedule.QuitAtEOFAfter; quitAtEOFAfter != "" {
		if quitAtEofAfterTimestamp, err = job.parseTimestampByQuitAtEOFAfter(quitAtEOFAfter); err != nil {
			return nil, err
		}
	}
	if eofWhenIdle, err = job.getEofWhenIdle(); err != nil {
		return nil, err
	}
	if env, err = job.createStreamEnvironment(); err != nil {
		return nil, err
	}
	defer func() {
		if err != nil && env != nil {
			env.Close()
		}
	}()

	var (
		startOffsets    map[string]stream.OffsetSpecification
		consumerName    = job.getConsumerName(job.info.ID)
		connectionName  = fmt.Sprintf("gpss-%s", job.info.Name)
		consumerOptions = stream.NewSuperStreamConsumerOptions()
		partitions      []string
	)
	if partitions, err = env.QueryPartitions(superStream); err != nil {
		return nil, err
	}
	if startOffsets, err = job.initStartOffsets(initOptions, offsetHistoryStore, env, partitions); err != nil {
		return nil, err
	}
	consumerOptions.SetConsumerName(consumerName)
	consumerOptions.SetClientProvidedName(connectionName)

	// if consistency is none, enable auto-commit for consumer
	if job.GetConsistency() == shared.ConsistencyNone {
		consumerOptions.SetAutoCommit(stream.NewAutoCommitStrategy())
	}

	pollSize, pollTimeout := job.getPollOptions()

	if err = job.InitTransformer(); err != nil {
		return nil, err
	}

	var (
		transformerProperties map[string]string
		input                 = config.Input
	)
	if input.Transformer != nil {
		transformerProperties = input.Transformer.Properties
	}

	reader := &SuperStreamSourceReader{
		RabbitMQBaseReader: RabbitMQBaseReader{
			formatter:               job.formatContainer,
			useMeta:                 input.Meta != nil,
			quitAtEof:               initOptions.QuitAtEOF,
			quitAtEofAfterTimestamp: quitAtEofAfterTimestamp,
			eofWhenIdleInMillis:     eofWhenIdle,
			pollSize:                pollSize,
			pollTimeout:             pollTimeout,
			transformer:             job.transformer,
			transformerProperties:   transformerProperties,
		},
		environment:     env,
		consumerOptions: consumerOptions,
		superStream:     config.Source.SuperStream,
		partitions:      partitions,
		currentOffsets:  map[string]int64{},
		startOffsets:    startOffsets,
	}
	reader.SetLogger(job)
	return reader, nil
}

func (job *SuperStreamJob) EstimateLoad() (int, error) {
	var (
		partitions   int
		transformers int
		load         int
		err          error
	)
	if partitions, err = job.queryPartitionCount(); err != nil {
		return 0, err
	}
	if job.jobConfig.Input.Transformer != nil {
		transformers = 1
	}
	load = partitions * (1 + transformers)
	job.Infof("job load estimated, job: %s, load: %d", job.info.Name, load)
	return load, nil
}

func (job *SuperStreamJob) GetReadBuffer() int {
	return job.jobConfig.Input.ReadBuffer
}

// createStreamEnvironment creates an environment(connection) with stream broker
func (job *SuperStreamJob) createStreamEnvironment() (*stream.Environment, error) {
	var (
		options *stream.EnvironmentOptions
		env     *stream.Environment
		useSSL  bool
		source  = job.jobConfig.Source
		brokers []string
		err     error
	)
	defer func() {
		// if some err happens, ensure the connection is closed
		if err != nil {
			if env != nil {
				env.Close()
			}
		}
	}()
	if useSSL, err = job.getUseSSL(); err != nil {
		return nil, err
	}
	if useSSL {
		var (
			certificate SSLCertificate
			tlsConfig   *tls.Config
		)
		if certificate, err = job.getSSLCertificate(); err != nil {
			return nil, err
		}
		if tlsConfig, err = job.makeTLSConf(certificate); err != nil {
			return nil, err
		}

		re := regexp.MustCompile("^.*:.*@.*:.*$")
		if re.MatchString(job.jobConfig.Source.Server) {
			return nil, errors.New("Username and password do not need to be specified for SSL connection")
		}

		brokers = job.parseUris(streamTLSUriTemplate, source.Server, source.VirtualHost)
		options = stream.NewEnvironmentOptions().SetUris(brokers).IsTLS(true).
			SetSaslConfiguration(stream.SaslConfigurationExternal).
			SetTLSConfig(tlsConfig)
	} else {
		brokers = job.parseUris(streamUriTemplate, source.Server, source.VirtualHost)
		options = stream.NewEnvironmentOptions().SetUris(brokers)
	}

	if err = job.applyProperties(options); err != nil {
		return nil, err
	}
	// this established a connection to server, if server is unavailable or auth failed, an error is returned
	env, err = stream.NewEnvironment(options)
	return env, err
}

// queryPartitionCount returns the count of the partitions(streams) belongs to current super stream
func (job *SuperStreamJob) queryPartitionCount() (int, error) {
	var (
		superStream = job.jobConfig.Source.SuperStream
		env         *stream.Environment
		partitions  []string
		err         error
	)
	if env, err = job.createStreamEnvironment(); err != nil {
		return 0, err
	}
	defer env.Close()
	if partitions, err = env.QueryPartitions(superStream); err != nil {
		return 0, err
	}
	return len(partitions), nil
}

// applyProperties passes the custom properties to stream client transparently
// If the property is unsupported yet, a warning message is logged
func (job *SuperStreamJob) applyProperties(options *stream.EnvironmentOptions) (err error) {
	for k, v := range job.jobConfig.Properties {
		if _, ok := streamJobSupportedProperties[k]; !ok {
			job.Warnf("property: %s is not supported, ignore it", k)
			continue
		}
		if err = job.applyProperty(options, k, v); err != nil {
			return err
		}
	}
	return
}

// applyProperty applies a k-v property to environment options
func (job *SuperStreamJob) applyProperty(options *stream.EnvironmentOptions, key, value string) error {
	var (
		tcpNoDelay      bool
		readBufferSize  int
		writeBufferSize int
		err             error
	)
	switch key {
	case tcpNoDelayPropertyName:
		if tcpNoDelay, err = job.parseBoolProperty(key, value); err != nil {
			return err
		}
		options.SetNoDelay(tcpNoDelay)
	case tcpReadBufferPropertyName:
		if readBufferSize, err = job.parseIntProperty(key, value); err != nil {
			return err
		}
		options.SetReadBuffer(readBufferSize)
	case tcpWriteBufferPropertyName:
		if writeBufferSize, err = job.parseIntProperty(key, value); err != nil {
			return err
		}
		options.SetWriteBuffer(writeBufferSize)
	}
	return nil
}

// initStartOffsets returns the starting offset to consume
// see:https://blog.rabbitmq.com/posts/2021/09/rabbitmq-streams-offset-tracking/ for details of first/next/timestamp
func (job *SuperStreamJob) initStartOffsets(initOptions gpss.JobInitOptions, offsetHistoryStore common.OffsetHistoryStore, env *stream.Environment, partitions []string) (map[string]stream.OffsetSpecification, error) {
	var (
		superStream = job.SuperStream
		// partition -> offset
		partitionOffsets = map[string]stream.OffsetSpecification{}
		useForce         bool
		offset           stream.OffsetSpecification
		err              error
	)
	defer func() {
		if err != nil {
			job.Errorf("error init start offsets, super stream: %s, err: %v", superStream, err)
			return
		}
		for partition, offset := range partitionOffsets {
			job.Infof("init start offset,super stream: %s, partition: %s, offset: %s", superStream, partition, offset)
		}
	}()
	// try to apply force offset first
	if offset, useForce, err = job.tryForceOffset(initOptions); err != nil {
		return nil, err
	}
	if useForce {
		for _, partition := range partitions {
			partitionOffsets[partition] = offset
		}
		return partitionOffsets, nil
	}
	var (
		jobName = job.info.Name
		offsets []common.TableOffsets
	)
	job.Infof("no force offset options for job: %s, super stream: %s, load from history store", jobName, superStream)
	if offsets, err = offsetHistoryStore.QueryOffset(); err != nil {
		job.Errorf("error load offset history from history store,err: %v", err)
		return nil, err
	}
	for _, partition := range partitions {
		if offset, err = job.initStartOffset(partition, offsets, env); err != nil {
			return nil, err
		}
		partitionOffsets[partition] = offset
	}
	return partitionOffsets, nil
}

// tryForceOffset tries if we should force reset the offset according to job init options
func (job *SuperStreamJob) tryForceOffset(initOptions gpss.JobInitOptions) (offset stream.OffsetSpecification, useForce bool, err error) {
	var (
		jobName         = job.info.Name
		superStreamName = job.jobConfig.Source.SuperStream
	)

	switch initOptions.OffsetType {
	case gc.JobOffsetTypeFromEarliest:
		job.Infof("force rabbitmq super stream offset to earliest, job: %s, super stream: %s", jobName, superStreamName)
		return stream.OffsetSpecification{}.First(), true, nil
	case gc.JobOffsetTypeFromLatest:
		job.Infof("force rabbitmq super stream offset to latest, job: %s, super stream: %s", jobName, superStreamName)
		return stream.OffsetSpecification{}.Next(), true, nil
	case gc.JobOffsetTypeFromTimestamp:
		timestampInMilliseconds, err := strconv.ParseInt(initOptions.OffsetValue, 10, 64)
		if err != nil {
			job.Errorf("error parse timestamp offset value: %s,job: %s", initOptions.OffsetValue, jobName)
			return stream.OffsetSpecification{}, false, err
		}
		job.Infof("force rabbitmq super stream offset to timestamp, job: %s, super stream: %s, offset: %d",
			jobName, superStreamName, timestampInMilliseconds)
		return stream.OffsetSpecification{}.Timestamp(timestampInMilliseconds), true, nil
	default:
		return stream.OffsetSpecification{}, false, nil
	}
}

// initStartOffset will query the proper start offset for single partition of super stream
func (job *SuperStreamJob) initStartOffset(partition string, offsets []common.TableOffsets, env *stream.Environment) (stream.OffsetSpecification, error) {
	var (
		superStream = job.SuperStream
		err         error
	)
	// can't find from offset history store,if consistency is at-least/at-most, try to query from broker
	if len(offsets) == 0 {
		if job.GetConsistency() == shared.ConsistencyAtLeast || job.GetConsistency() == shared.ConsistencyAtMost {
			offsetFromBroker, err := env.QueryOffset(job.getConsumerName(job.info.ID), partition)
			if err != nil {
				if errors.Is(err, stream.OffsetNotFoundError) {
					job.Infof("offset not found from broker, start from earliest")
					return stream.OffsetSpecification{}.First(), nil
				} else {
					job.Errorf("error find offset from broker,error: %v", err)
					return stream.OffsetSpecification{}, err
				}
			}
			job.Infof("start rabbitmq stream reader from offset: %v", offsetFromBroker+1)
			return stream.OffsetSpecification{}.Offset(offsetFromBroker + 1), nil
		}
		// offset not found anywhere, just start from the beginning
		return stream.OffsetSpecification{}.First(), nil
	}

	var (
		// all offsets from different tables are aligned, so it's ok to get the 0th offset
		offset   = offsets[0].GetOffset(partition)
		earliest int64
		latest   int64
		within   bool
	)
	if earliest, latest, err = job.queryEarliestAndLatest(env, partition); err != nil {
		job.Errorf("error query earliest and latest offset for super stream: %s,stream: %s,err: %v", superStream, partition, err)
		return stream.OffsetSpecification{}, err
	}
	job.Infof("super stream: %s, partition: %s, history store offset: %d, broker [earliest,latest):[%d,%d)",
		superStream, partition, offset, earliest, latest)
	if within, err = util.IsWithinRangeInt64(offset, earliest, latest); err != nil {
		return stream.OffsetSpecification{}, err
	}

	// stream has no message or offset is not in range [earliest,latest]
	if earliest == -1 || !within {
		switch job.jobConfig.Source.FallbackOffset {
		case shared.FallbackEarliest:
			job.Infof("rabbitmq stream offset gap detected,fallback to earliest offset of super stream: %s, partition: %s", superStream, partition)
			return stream.OffsetSpecification{}.First(), nil
		case shared.FallbackLatest:
			job.Infof("rabbitmq stream offset gap detected,fallback to latest offset of super stream: %s, partition: %s", superStream, partition)
			return stream.OffsetSpecification{}.Next(), nil
		default:
			return stream.OffsetSpecification{}, util.ErrWrapf(ErrOffsetGapDetected, "history super stream %s partition: %s offset: %v  out of range [%v, %v]",
				superStream, partition, offset, earliest, latest)
		}
	}
	return stream.OffsetSpecification{}.Offset(offset), nil
}

// queryEarliestAndLatest returns the earliest and latest offset of current partition of super stream
func (job *SuperStreamJob) queryEarliestAndLatest(env *stream.Environment, partition string) (int64, int64, error) {
	var (
		consumerName      = job.getConsumerName(job.info.ID) + util.RandomString(10)
		earliest          int64
		latest            int64
		timeoutInInMillis = 500
		err               error
	)
	if earliest, err = job.queryEarliest(env, partition, consumerName, timeoutInInMillis); err != nil {
		return -1, -1, err
	}
	// stream has no message
	if earliest == -1 {
		return -1, -1, nil
	}
	if latest, err = job.queryLatest(env, partition, consumerName, timeoutInInMillis); err != nil {
		return -1, -1, err
	}
	return earliest, latest, nil
}

// queryEarliest returns the first available message offset
// e.g. if there are 3 messages with offset 0,1,2, then queryEarliest will return 0
func (job *SuperStreamJob) queryEarliest(env *stream.Environment, partition, consumerName string, timeoutInInMillis int) (int64, error) {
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

	var (
		consumer *stream.Consumer
		err      error
	)
	if consumer, err = env.NewConsumer(partition, messageHandler, consumerOptions); err != nil {
		return -1, err
	}
	defer func() {
		// ensure the consumer is closed finally
		if consumer != nil {
			consumer.Close()
		}
	}()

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
func (job *SuperStreamJob) queryLatest(env *stream.Environment, partition, consumerName string, timeoutInInMillis int) (int64, error) {
	// stream.OffsetSpecification{}.Last() indicates the first message in last chunk
	// see: https://blog.rabbitmq.com/posts/2021/09/rabbitmq-streams-offset-tracking/
	// So we continue to consume timeoutInInMillis to try to reach the last message in last chunk
	consumerOptions := stream.NewConsumerOptions().SetConsumerName(consumerName).
		SetOffset(stream.OffsetSpecification{}.Last()).SetManualCommit()

	var latest int64 = -1
	messageHandler := func(consumerContext stream.ConsumerContext, d *amqp.Message) {
		atomic.StoreInt64(&latest, consumerContext.Consumer.GetOffset())
	}

	var (
		consumer *stream.Consumer
		err      error
	)
	if consumer, err = env.NewConsumer(partition, messageHandler, consumerOptions); err != nil {
		return -1, err
	}
	defer func() {
		// ensure the consumer is closed finally
		if consumer != nil {
			consumer.Close()
		}
	}()
	timeout := time.NewTimer(time.Duration(timeoutInInMillis) * time.Millisecond)
	defer timeout.Stop()
	<-timeout.C
	return atomic.LoadInt64(&latest) + 1, nil
}
