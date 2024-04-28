package cluster

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/manager"
	"github.com/pkg/errors"
	v3 "go.etcd.io/etcd/client/v3"
)

type Path struct {
	ClusterId string
}

func (p Path) Cluster() string {
	return fmt.Sprintf("/gpss/%s/", p.ClusterId)
}

func (p Path) Config(config string) string {
	return fmt.Sprintf("/gpss/%s/configs/%s", p.ClusterId, config)
}

func (p Path) Configs() string {
	return p.Config("")
}

func (p Path) Instance(instanceId string) string {
	return fmt.Sprintf("/gpss/%s/instances/%s", p.ClusterId, instanceId)
}

func (p Path) Instances() string {
	return p.Instance("")
}

func (p Path) Coordinator() string {
	return fmt.Sprintf("/gpss/%s/coordinator", p.ClusterId)
}

func (p Path) Job(jobId string) string {
	return fmt.Sprintf("/gpss/%s/jobs/id/%s", p.ClusterId, jobId)
}

func (p Path) Jobs() string {
	return p.Job("")
}

func (p Path) JobName(jobName string) string {
	return fmt.Sprintf("/gpss/%s/jobs/name/%s", p.ClusterId, jobName)
}

func (p Path) JobLease(jobId string) string {
	return fmt.Sprintf("/gpss/%s/jobs/lease/%s", p.ClusterId, jobId)
}

func (p Path) JobLeases() string {
	return p.JobLease("")
}

// InstanceEntity is instance data stored in etcd with key: /gpss/<cluster-id>/instances/<instance-id>
type InstanceEntity struct {
	Id          string `json:"id,omitempty"`
	Host        string `json:"host,omitempty"`
	Port        int32  `json:"port,omitempty"`
	GpfdistPort int32  `json:"gpfdistPort,omitempty"`
	ClusterPort int32  `json:"clusterPort,omitempty"`
	DebugPort   int32  `json:"debugPort,omitempty"`
	CreateTime  int64  `json:"createTime,omitempty"`

	// Jobs are mainly used by scheduler and should be ignored when serialize json
	Jobs      []*JobEntity `json:"-"`
	totalLoad int
}

func (instance *InstanceEntity) TotalLoad() int {
	if instance.totalLoad != 0 {
		return instance.totalLoad
	}
	totalLoad := 0
	for _, job := range instance.Jobs {
		totalLoad += job.Schedule.Load
	}
	instance.totalLoad = totalLoad
	return totalLoad
}

func (instance *InstanceEntity) String() string {
	return fmt.Sprintf("[id:%s, host:%s, port:%d]", instance.Id, instance.Host, instance.Port)
}

type JobSchedule struct {
	Load     int    `json:"load,omitempty"`
	Instance string `json:"instance,omitempty"`
}

// JobEntity is job data stored in etcd with key: /gpss/<cluster-id>/jobs/id/<job-id>
type JobEntity struct {
	Id      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Type    int    `json:"type,omitempty"`
	Content string `json:"content,omitempty"`
	Status  int    `json:"status,omitempty"`
	// unix timestamp milliseconds
	StatusUpdateTime int64 `json:"statusUpdateTime,omitempty"`

	Schedule JobSchedule `json:"schedule,omitempty"`

	Options struct {
		QuitAtEOF   bool `json:"quitAtEOF,omitempty"`
		SkipExplain bool `json:"skipExplain,omitempty"`
	} `json:"options,omitempty"`

	StartTime int64  `json:"startTime,omitempty"`
	Message   string `json:"message,omitempty"`

	Revision int64 `json:"-"`
}

func (job *JobEntity) IsRunningOrPending() bool {
	status := gpss.JobStatus(job.Status)
	return status == gpss.JobStatusPending || status == gpss.JobStatusRunning
}

func (job *JobEntity) IsRunning() bool {
	status := gpss.JobStatus(job.Status)
	return status == gpss.JobStatusRunning
}

func (job *JobEntity) IsPending() bool {
	status := gpss.JobStatus(job.Status)
	return status == gpss.JobStatusPending
}

func (job *JobEntity) String() string {
	return fmt.Sprintf("[id:%s, name:%s]", job.Id, job.Name)
}

func (job *JobEntity) SetStatus(status gpss.JobStatus) {
	job.Status = int(status)
	job.StatusUpdateTime = time.Now().UnixMilli()
}

func queryJobById(ctx context.Context, etcd *v3.Client, path Path, jobId string) (*JobEntity, int64, error) {
	var (
		result *v3.GetResponse
		err    error
		job    JobEntity
	)
	if result, err = etcd.Get(ctx, path.Job(jobId)); err != nil {
		return nil, 0, err
	}
	if result.Count == 0 {
		return nil, 0, manager.ErrJobNotFound
	}
	if err = json.Unmarshal(result.Kvs[0].Value, &job); err != nil {
		log.Errorf("error deserialize job, id:%s, error:%v", jobId, err)
		return nil, 0, errors.Errorf("deserialize job error, id:%s", jobId)
	}
	return &job, result.Kvs[0].ModRevision, nil
}
