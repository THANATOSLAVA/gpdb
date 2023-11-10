package cluster

import (
	"math"
)

type Scheduler struct {
	workers                   map[string]*InstanceEntity
	globalRescheduleThreshold int
	pending                   []*JobEntity
	runningOrPending          []*JobEntity
}

// Add adds a job to current scheduler, the job should have pending/running status
// when we perform greedy scheduling, we consider pending jobs
// when we perform global rescheduling, we consider pending and running jobs together
func (s *Scheduler) Add(job *JobEntity) {
	if job.IsRunning() {
		worker, ok := s.workers[job.Schedule.Instance]
		if !ok {
			// there's a job running on unknown instance, we should never reach here in normal case,
			// because job running on unknown instance should be switched to pending status.
			// add a warn log here to help find possible bugs
			log.Warnf("job%s is running on an unknown instance %s", job, job.Schedule.Instance)
			return
		}
		worker.Jobs = append(worker.Jobs, job)
		s.runningOrPending = append(s.runningOrPending, job)
		return
	}
	if job.IsPending() {
		s.pending = append(s.pending, job)
		s.runningOrPending = append(s.runningOrPending, job)
		return
	}
	log.Warnf("job%s is ignored by scheduler", job)
}

func (s *Scheduler) Schedule() (needGlobalReschedule bool, plans []*JobEntity) {
	log.Info("start to generate schedule plan")
	if len(s.workers) == 0 {
		log.Infof("there are no available workers, so skip scheduling")
		return
	}
	if len(s.runningOrPending) == 0 {
		log.Infof("there are no pending/running jobs, so skip scheduling")
		return
	}
	// force trigger a global rescheduling
	threshold := s.globalRescheduleThreshold
	if threshold <= 0 {
		plans, _ /* we don't care about the skew score here */ = s.globalSchedule()
		return true, plans
	}

	// try greedy policy
	greedyPlans, greedySkew := s.greedySchedule()
	// try global policy
	globalPlans, globalSkew := s.globalSchedule()

	// compare with threshold to see if we need a global rescheduling
	if 100*(greedySkew-globalSkew)/greedySkew > float64(threshold) {
		log.Infof("[cluster event] global reschedule, current:%.2f, optimal:%.2f, threshold:%d",
			greedySkew, globalSkew, threshold)
		return true, globalPlans
	}
	return false, greedyPlans
}

// greedySchedule will schedule pending jobs to workers with greedy policy,
// that is to schedule the job to the worker with min load one by one
func (s *Scheduler) greedySchedule() (plans []*JobEntity, skewScore float64) {
	workers := duplicateWorkers(s.workers)
	pending := duplicateJobs(s.pending)
	for _, job := range pending {
		target := workers[0]
		for i := 1; i < len(workers); i++ {
			if workers[i].TotalLoad() < target.TotalLoad() {
				target = workers[i]
			}
		}
		target.Jobs = append(target.Jobs, job)
		job.Schedule.Instance = target.Id
		plans = append(plans, job)
	}
	return plans, skew(workers)
}

// globalSchedule will schedule all pending and running jobs to workers with optimal policy,
func (s *Scheduler) globalSchedule() (plans []*JobEntity, skewScore float64) {
	workers := duplicateWorkers(s.workers)
	runningOrPending := duplicateJobs(s.runningOrPending)

	// partition all jobs to #workers subsets
	partition := KarmarkarKarp(runningOrPending, len(workers))
	// assign each subset to each worker
	for i, subset := range partition.Subsets() {
		worker := workers[i]
		// clear original jobs
		worker.Jobs = nil
		for _, job := range subset.Jobs {
			job.Schedule.Instance = worker.Id
			plans = append(plans, job)
			// add job to worker jobs list wo we can calculate skew later
			worker.Jobs = append(worker.Jobs, job)
		}
	}
	return plans, skew(workers)
}

func skew(workers []*InstanceEntity) float64 {
	var (
		length         = len(workers)
		sum    float64 = 0
		avg    float64 = 0
	)
	if length == 0 {
		return 0
	}
	for _, worker := range workers {
		sum += float64(worker.TotalLoad())
	}
	avg = sum / float64(length)
	sum = 0
	for _, worker := range workers {
		sum += math.Pow(float64(worker.TotalLoad())-avg, 2)
	}
	return math.Pow(sum/float64(length), 0.5)
}

func duplicateWorkers(sources map[string]*InstanceEntity) (targets []*InstanceEntity) {
	for _, source := range sources {
		// dereference pointer to copy struct
		c := *source
		c.Jobs = duplicateJobs(source.Jobs)
		targets = append(targets, &c)
	}
	return
}

func duplicateJobs(sources []*JobEntity) (targets []*JobEntity) {
	for _, source := range sources {
		// dereference pointer to copy struct
		c := *source
		targets = append(targets, &c)
	}
	return
}

func NewScheduler(workers []*InstanceEntity, globalRescheduleThreshold int) *Scheduler {
	m := make(map[string]*InstanceEntity)
	for _, worker := range workers {
		m[worker.Id] = worker
	}
	return &Scheduler{
		workers:                   m,
		globalRescheduleThreshold: globalRescheduleThreshold,
	}
}
