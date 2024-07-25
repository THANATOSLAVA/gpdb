package jobs

import (
	"context"
	"errors"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/parse"
	lc "github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/server/loader/fileload"
	"github.com/pivotal/gp-stream-server/server/loader/fileunload"
	"github.com/pivotal/gp-stream-server/server/loader/kafkaload"
	rabbitmqload "github.com/pivotal/gp-stream-server/server/loader/rabbitmq"
	"github.com/pivotal/gp-stream-server/server/loader/s3load"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"github.com/pivotal/gp-stream-server/utils/util"
)

var (
	errHashInShadowIsEmpty = errors.New("hash string in shadow is empty")
	errBuildJob            = errors.New("build job instance failed, check the config")
)

type Option func(*builder)

type builder struct {
	id            string
	gpfdistServer gpfdist.Server
	serverConfig  *common.Config
	intelligence  gpss.IntelligenceService
}

// Create creates a job with name and content(job yaml config file content)
// if the job is going to be executed later, the options are necessary;
// otherwise, e.g. just as a return value of "query"/"list" operation, the options are not necessary
func Create(name, content string, opts ...Option) (gpss.Job, error) {
	var (
		bs      = []byte(content)
		builder = &builder{}
		job     gpss.Job
		err     error
	)

	// apply options
	for _, op := range opts {
		op(builder)
	}

	if config, ok := parse.OmniParseToS3(bs); ok {
		if job, err = createForeignSourceS3Job(name, config, bs, builder); err == nil {
			return job, err
		}
	}

	config, err := parse.OmniParseToJobConfig(bs)
	if err != nil {
		return nil, err
	}

	if builder.serverConfig != nil && builder.intelligence != nil {
		if err = unshadowIfShadowed(config, builder); err != nil {
			return nil, err
		}
	}
	return createByConfig(name, config, builder)
}

func createForeignSourceS3Job(name string, config *s3config.Config, yaml []byte, builder *builder) (*s3load.S3Job, error) {
	options := &s3load.JobOptions{
		Config:        config,
		ServerConfig:  builder.serverConfig,
		GpfdistServer: builder.gpfdistServer,
		Id:            builder.id,
		Name:          name,
		Yaml:          yaml,
	}
	return s3load.NewJob(options)
}

func createByConfig(name string, config *jobconfig.JobConfig, builder *builder) (gpss.Job, error) {
	switch {
	case config.IsForeignSourceFile():
		return createForeignSourceFileJob(name, config, builder)
	case config.IsForeignSourceKafka():
		return createForeignSourceKafkaJob(name, config, builder)
	case config.IsForeignSourceRabbitMQ():
		return createForeignSourceRabbitMQJob(name, config, builder)
	case config.IsForeignTargetFile():
		return createForeignTargetFileJob(name, config, builder)
	default:
		return nil, errBuildJob
	}
}

// return a foreign source file job implementation.
func createForeignSourceFileJob(name string, config *jobconfig.JobConfig, builder *builder) (*fileload.FileJob, error) {
	options := &fileload.JobOptions{
		Config:        config.ForeignSourceFile,
		ServerConfig:  builder.serverConfig,
		GpfdistServer: builder.gpfdistServer,
		Id:            builder.id,
		Name:          name,
		Yaml:          config.GetYamlContent(),
	}
	return fileload.NewJob(options)
}

// return a foreign source kafka job implementation.
func createForeignSourceKafkaJob(name string, config *jobconfig.JobConfig, builder *builder) (*kafkaload.KafkaJob, error) {
	options := &kafkaload.JobOptions{
		Config:        config.ForeignSourceKafka,
		ServerConfig:  builder.serverConfig,
		GpfdistServer: builder.gpfdistServer,
		Id:            builder.id,
		Name:          name,
		Yaml:          config.GetYamlContent(),
	}
	return kafkaload.NewJob(options)
}

// return a foreign source rabbitmq job implementation.
func createForeignSourceRabbitMQJob(name string, conf *jobconfig.JobConfig, builder *builder) (*lc.ForeignSourceGreenplumTargetJob, error) {
	config := conf.ForeignSourceRabbitMQ
	options := &rabbitmqload.JobOptions{
		Config: config,
		Id:     builder.id,
		Name:   name,
		Yaml:   conf.GetYamlContent(),
	}
	if config.Source.Queue != "" {
		return rabbitmqload.NewQueueJob(options, builder.serverConfig, builder.gpfdistServer)
	} else if config.Source.Stream != "" {
		return rabbitmqload.NewStreamJob(options, builder.serverConfig, builder.gpfdistServer)
	} else {
		return rabbitmqload.NewSuperStreamJob(options, builder.serverConfig, builder.gpfdistServer)
	}
}

// return a foreign target file job implementation.
func createForeignTargetFileJob(name string, conf *jobconfig.JobConfig, builder *builder) (*lc.GreenplumSourceForeignTargetJob, error) {
	config := conf.ForeignTargetFile
	options := &fileunload.JobOptions{
		Config: config,
		Id:     builder.id,
		Name:   name,
		Yaml:   conf.GetYamlContent(),
	}
	return fileunload.NewJob(options, builder.serverConfig, builder.gpfdistServer)
}

func unshadowIfShadowed(jobConfig *jobconfig.JobConfig, builder *builder) (err error) {
	defer func() { err = util.ErrWrap(err, "fail to unshadow password") }()
	// 1. unshadow database password if it's shadowed
	if err = unshadowDatabasePasswordIfShadowed(jobConfig, builder); err != nil {
		return err
	}
	// 2. unshadow kafka password if it's shadowed
	if err = unshadowKafkaPasswordIfShadowed(jobConfig, builder); err != nil {
		return err
	}
	return
}

func unshadowDatabasePasswordIfShadowed(jobConfig *jobconfig.JobConfig, builder *builder) (err error) {
	if conn := jobConfig.GetGreenplumConnection(); conn != nil && conn.IsPasswordShadowed() {
		var (
			shadowed   string
			unshadowed string
			key        = builder.serverConfig.GetShadowKey()
		)
		if shadowed = conn.GetPassword(); len(shadowed) == 0 {
			return errHashInShadowIsEmpty
		}
		if unshadowed, err = unshadow(context.Background(), gpss.NewKeyText(key, shadowed), builder); err != nil {
			return err
		}
		conn.SetPassword(unshadowed)
	}
	return
}

func unshadowKafkaPasswordIfShadowed(jobConfig *jobconfig.JobConfig, builder *builder) (err error) {
	if !jobConfig.IsForeignSourceKafka() {
		return
	}
	properties := jobConfig.ForeignSourceKafka.Properties
	if saslPassword, ok := properties["sasl.password"]; ok && shared.IsPasswordShadowed(saslPassword) {
		var (
			newPwd string
			key    = builder.serverConfig.GetShadowKey()
		)
		if newPwd, err = unshadow(context.Background(), gpss.NewKeyText(key, shared.GetPassword(saslPassword)), builder); err != nil {
			return err
		}
		if err == nil && saslPassword != newPwd {
			properties["sasl.password"] = newPwd
		}
	}
	return
}

// unshadowed decrypts the password using key.
func unshadow(ctx context.Context, kt *gpss.KeyText, builder *builder) (string, error) {
	if len(kt.GetText()) == 0 {
		return "", errHashInShadowIsEmpty
	}
	return builder.intelligence.Decrypt(ctx, kt)
}

func WithGpfdistServer(gpfdistServer gpfdist.Server) Option {
	return func(builder *builder) {
		builder.gpfdistServer = gpfdistServer
	}
}

func WithServerConfig(serverConfig *common.Config) Option {
	return func(builder *builder) {
		builder.serverConfig = serverConfig
	}
}

func WithIntelligence(intelligence gpss.IntelligenceService) Option {
	return func(builder *builder) {
		builder.intelligence = intelligence
	}
}

func WithId(id string) Option {
	return func(builder *builder) {
		builder.id = id
	}
}
