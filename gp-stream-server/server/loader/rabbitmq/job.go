package rabbitmqload

import (
	"context"
	"fmt"
	amqp "github.com/rabbitmq/amqp091-go"
	_ "github.com/rabbitmq/rabbitmq-stream-go-client/pkg/stream"
	"google.golang.org/grpc"
	"sync"

	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/format"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"

	gpss "github.com/pivotal/gp-stream-server"
)

const gpRabbitMQPrefix = "gprabbitmqload"

var _ gpss.Job = (*Job)(nil)

// Job represents RabbitMQ job
type Job struct {
	mu *sync.Mutex
	// info and configuration
	info         *gpss.JobInfo
	config       *parse.RabbitMQConfig
	serverConfig *common.Config

	factory Factory    // factory to create dependency
	session *mqsession // amqp session

	// flow and flow manager
	stream      flow.ValveFlow
	flowManager flow.FlowManager

	// data format
	formatter format.Container
	fpool     *format.FPool

	// external table channel service
	extRequest gpss.ExtChannelRequest
	extChannel gpss.ExternalTableChannelService

	totalAffectedRows int64
	totalRejectedRows int64
}

// Options represent RabbitMQ job options.
type Options struct {
	Name         string
	JobConfig    *parse.RabbitMQConfig
	ServerConfig *common.Config
	FlowManager  flow.FlowManager
	Factory      Factory
}

// NewJob returns RabbitMQ job.
func NewJob(options *Options) (j *Job, err error) {
	info := newJobInfo(options.Name, options.JobConfig)
	factory := options.Factory
	j = &Job{
		info:              info,
		config:            options.JobConfig,
		fpool:             format.NewFPool(),
		mu:                &sync.Mutex{},
		serverConfig:      options.ServerConfig,
		flowManager:       options.FlowManager,
		factory:           factory,
		totalAffectedRows: gpss.UnknownRows,
		totalRejectedRows: gpss.UnknownRows,
	}
	flow, err := factory.CreateFlow()
	if nil != err {
		return
	}
	j.stream = flow
	formatContainer, err := factory.CreateFormatContainer()
	if nil != err {
		return
	}
	j.formatter = formatContainer
	return j, nil
}

// Prepare returns error as early as possible before job is doing real work.
func (j *Job) Prepare(ctx context.Context, opt interface{}) (err error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	// register the flow in flow manager
	j.flowManager.Add(gpRabbitMQPrefix, j.getID(), j.stream)
	// create ExtChannel(connect to DB) when job is started.
	extChannel, err := j.factory.CreateExtChannel(*j.config)
	if nil != err {
		return
	}
	j.extChannel = extChannel
	j.initExtChannelRequest()
	err = j.extChannel.CreateExternalTable(ctx, j.extRequest)
	if err != nil {
		return
	}
	err = j.initMQSession()
	return
}

// Do will do the real work until job is stopped or an error is encountered.
func (j *Job) Do(ctx context.Context) (err error) {
	defer j.clean()
	msgs := j.session.consumer
	var batchDone = make(chan struct{})
	for {
		select {
		case <-ctx.Done():
			return gpss.ErrStoppedByUser
		case d := <-msgs:
			data := d.Body
			fdata, err := j.formatter.FormatData(j.fpool, nil, data, nil, "")
			if err != nil {
				return err
			}
			flowData := &flow.DefaultFlowData{Data: []*format.FData{fdata}}
			go func() {
				_ = j.extChannel.InsertFromExternalTable(ctx, j.extRequest)
				batchDone <- struct{}{}
			}()
			j.stream.TurnOn()
			// commit each message from rabbitmq
			j.stream.Put(ctx, flowData)
			j.stream.Close()
			<-batchDone
		}
	}
}

func newJobInfo(name string, rc *parse.RabbitMQConfig) (info *gpss.JobInfo) {
	id := rc.GetConfigKey()
	if "" == name {
		name = id
	}
	info = &gpss.JobInfo{
		Type: gpss.JobTypeRabbitMQ,
		Name: name,
		ID:   id,
		Yaml: rc.YamlContent,
	}
	return
}

// GetInfo returns job info
func (j *Job) GetInfo() gpss.JobInfo {
	return *j.info
}

func (j *Job) GetJobExecSummary() gpss.JobExecSummary {
	return gpss.JobExecSummary{
		TotalAffectedRows: j.totalAffectedRows,
		TotalRejectedRows: j.totalRejectedRows,
	}
}

func (j *Job) getID() string {
	return j.info.ID
}

func (j *Job) getName() string {
	return j.info.Name
}

func (j *Job) initExtChannelRequest() {
	config := j.config
	jobID := j.getID()
	targetTable := config.Target.GetTable()
	extTable := "ext_" + jobID
	addr := j.serverConfig.GpfdistAddress()
	location := fmt.Sprintf("gpfdist://%s/%s/%s", addr, gpRabbitMQPrefix, jobID)
	format := "csv" // TODO: enable more formats
	j.extRequest = gpss.ExtChannelRequest{
		TargetTable: targetTable,
		ExtTable:    extTable,
		Location:    location,
		Format:      format,
	}
}

func (j *Job) initMQSession() error {
	uri := j.config.GetURI()
	mqconn, err := amqp.Dial(uri)
	if err != nil {
		return err
	}
	mqch, err := mqconn.Channel()
	if err != nil {
		mqconn.Close() // close connection
		return err
	}
	queue := j.config.Source.Queue
	consumer, err := mqch.Consume(
		queue,                 // queue
		"consumer_"+j.getID(), // consumer
		true,                  // auto-ack
		false,                 // exclusive
		false,                 // no-local
		false,                 // no-wait
		nil,                   // args
	)
	if nil != err {
		return err
	}
	j.session = &mqsession{
		conn:     mqconn,
		ch:       mqch,
		consumer: consumer,
	}
	return nil
}

// amqp session
type mqsession struct {
	conn     *amqp.Connection
	ch       *amqp.Channel
	consumer <-chan amqp.Delivery
}

// if we should close the connection when job is ended ?
func (s *mqsession) clean() (err error) {
	err = s.conn.Close()
	return
}

// clean resources
// no need to clean steam
func (j *Job) clean() {
	j.extChannel.Clean()
	_ = j.session.clean()
	j.flowManager.Delete(gpRabbitMQPrefix, j.getID())
}

// PBInfo returns proto JobInfo.
func (j *Job) PBInfo() (info *api.JobInfo, err error) {
	defer func() { err = util.ErrWrap(err, "RabbitMQJob GetPBInfo failed") }()
	v3, err := parse.OmniParseToV3(j.GetInfo().Yaml)
	if nil != err {
		return nil, err
	}
	t := v3.GetFirstGPDBTarget()
	t.Password = "" // remove the password
	yaml, err := v3.Yaml()
	if err != nil {
		return nil, err
	}
	return &api.JobInfo{
		Id:                j.getID(),
		Name:              j.getName(),
		YamlContent:       string(yaml),
		TotalAffectedRows: j.totalAffectedRows,
		TotalRejectedRows: j.totalRejectedRows,
	}, nil
}

// DryRun provide an empty DryRun result for rabbitmq
func (j *Job) DryRun(req interface{}, stream grpc.ServerStream) (err error) {
	info := j.GetInfo()
	desc := gpss.Description{
		JobID:   info.ID,
		JobName: info.Name,
		JobType: "RabbitmqJob",
		Result:  "Not implemented",
	}
	description, err := desc.Yaml()
	if err != nil {
		return
	}
	resp := &api.DryrunResponse{Description: description}
	err = stream.SendMsg(resp)
	return
}

func (j *Job) addTotalAffectedRows(rows int64) {
	if j.totalAffectedRows == gpss.UnknownRows {
		j.totalAffectedRows = rows
	} else {
		j.totalAffectedRows += rows
	}
}

func (j *Job) addTotalRejectedRows(rows int64) {
	if j.totalRejectedRows == gpss.UnknownRows {
		j.totalRejectedRows = rows
	} else {
		j.totalRejectedRows += rows
	}
}
