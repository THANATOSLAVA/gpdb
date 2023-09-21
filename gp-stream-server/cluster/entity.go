package cluster

import (
	"fmt"
	gpss "github.com/pivotal/gp-stream-server"
	"time"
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

// InstanceEntity is instance data stored in etcd with key: /gpss/<cluster-id>/instances/<instance-id>
type InstanceEntity struct {
	Id   string `json:"id,omitempty"`
	Host string `json:"host,omitempty"`
	Port string `json:"port,omitempty"`
}

func (instanceEntity InstanceEntity) String() string {
	return fmt.Sprintf("[id:%s, host:%s, port:%s]",
		instanceEntity.Id, instanceEntity.Host, instanceEntity.Port)
}

// JobEntity is job data stored in etcd with key: /gpss/<cluster-id>/jobs/id/<job-id>
type JobEntity struct {
	Id               string `json:"id,omitempty"`
	Name             string `json:"name,omitempty"`
	Type             int    `json:"type,omitempty"`
	Content          string `json:"content,omitempty"`
	Status           int    `json:"status,omitempty"`
	StatusUpdateTime int64  `json:"statusUpdateTime,omitempty"`

	Schedule struct {
		Load     int    `json:"load,omitempty"`
		Instance string `json:"instance,omitempty"`
	} `json:"schedule,omitempty"`

	Options struct {
		QuitAtEOF   bool `json:"quitAtEOF,omitempty"`
		SkipExplain bool `json:"skipExplain,omitempty"`
	} `json:"options,omitempty"`

	StartTime int64  `json:"startTime,omitempty"`
	Message   string `json:"message,omitempty"`
}

func (job *JobEntity) IsRunningOrPending() bool {
	status := gpss.JobStatus(job.Status)
	return status == gpss.JobStatusPending || status == gpss.JobStatusRunning
}

func (job *JobEntity) ToSimpleJob() *gpss.SimpleJob {
	return &gpss.SimpleJob{
		Info:             job.ToJobInfo(),
		Status:           job.Status,
		StatusUpdateTime: job.StatusUpdateTime,
		Message:          job.Message,
	}
}

func (job *JobEntity) ToJobInfo() gpss.JobInfo {
	return gpss.JobInfo{
		ID:   job.Id,
		Name: job.Name,
		Yaml: []byte(job.Content),
		Type: gpss.JobType(job.Type),
	}
}

func (job *JobEntity) ToStatusDesc() gpss.StatusDesc {
	return gpss.StatusDesc{
		Status:    gpss.JobStatus(job.Status),
		UpdatedAt: time.UnixMilli(job.StatusUpdateTime),
		Msg:       job.Message,
	}
}
