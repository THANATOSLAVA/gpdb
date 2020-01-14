package testutil

import (
	"context"
	"errors"
	"flag"
	"os/exec"
	"regexp"

	"github.com/pivotal/gp-stream-server/cmd"
	"github.com/pivotal/gp-stream-server/server/job"
)

const (
	// GpsscliProgramForTest is the binary name which used in end to end tests
	GpsscliProgramForTest = "../../../gpsscli"
	// GinkgoFlagType is the flag name for ginkgo
	GinkgoFlagType = "type"
)

// gpsscli subcmd name
const (
	cliSubcmdSubmit = "submit"
	cliSubcmdStart  = "start"
	cliSubcmdStatus = "status"
	cliSubcmdList   = "list"
	cliSubcmdStop   = "stop"
	cliSubcmdRemove = "remove"
	cliSubcmdWait   = "wait"
	cliSubcmdLoad   = "load"
)

// loader type
const (
	TypeLoad     = "load"
	TypeSeparate = "separate"
)

const (
	// MsgUsingLoadCmd represents current is load command.
	MsgUsingLoadCmd = "using load command"
	// MsgUsingSeparateCmd represents current is separate command.
	MsgUsingSeparateCmd = "using separate command"
)

const (
	//JobIDPattern is the regexp pattern of job ID.
	JobIDPattern = "([0-9a-fA-F]*)"
)

var (
	// LoaderType controls which JobLoader to use in e2e case
	// The load command is a wrapper of submit, start, stop command.
	// So same test case needs to be run by both ways to ensure behavior
	// is same.
	// Currently gpsscli can do loading in 2 ways:
	// 1. gpsscli load
	// 2. gpsscli submit + gpsscli start
	// To run with 1st way: ginkgo -- -type=load
	// To run with 2nd way: ginkgo -- -type=separate
	LoaderType string
)

var (
	// ErrUnknownLoaderType is unsupported type
	ErrUnknownLoaderType = errors.New("unkonw loader type")
	errJobIDNotFound     = errors.New("job id not found")
)

// JobInfo presents the information of a job.
type JobInfo struct {
	id string
}

func newJobInfo(id string) *JobInfo {
	return &JobInfo{id: id}
}

// GetID return the job's ID.
func (j *JobInfo) GetID() string {
	return j.id
}

// GetLoader return the JobLoader by LoaderType
func GetLoader() (JobLoader, error) {
	switch LoaderType {
	case TypeLoad:
		return newLoad()
	case TypeSeparate:
		return newSeparate()
	default:
		return nil, ErrUnknownLoaderType
	}
}

// JobLoader provides a method to start a job quickly.
// It's only for job loading.Other operations such as Wait(), Stop() should be called separately
type JobLoader interface {
	// Load loads a job until the job has started.
	Load(ctx context.Context, flag Flager) (*JobInfo, error)
	// Wait waits for the JobLoader to exit and return the err if exists.
	Wait() error
	// WhoAmI tells which actual loader it is.
	WhoAmI() string
}

// Load use load command to handle job
// kafkaLoaderEof load with flag qeof
// kafkaLoader load and wait for job's start(list job and wait job status)
// wait() : stop with qeof, and wait this process of load
type Load struct {
	command  *exec.Cmd
	finalErr chan error
}

func newLoad() (l *Load, err error) {
	l = &Load{finalErr: make(chan error, 1)}
	return
}

// Load loads a job until the job has started.
func (l *Load) Load(ctx context.Context, flag Flager) (jobInfo *JobInfo, err error) {
	command, stdout, _, err := startCommand(ctx, GpsscliProgramForTest, flag.Strings()...)
	if err != nil {
		return nil, err
	}
	var done = make(chan struct{})
	var id string
	var ok bool
	stdoutChan := readerToChan(stdout)
	go func() {
		defer func() {
			done <- struct{}{}
		}()
		for msg := range stdoutChan {
			// fetch job id
			if id, ok = fetchJobID(msg); ok {
				jobInfo = newJobInfo(id)
				return
			}
		}
		err = errJobIDNotFound
	}()
	go func() {
		err = command.Wait()
		l.finalErr <- err
		done <- struct{}{}
	}()
	<-done
	return
}

// Wait waits for the JobLoader to exit and return the err if exists.
func (l *Load) Wait() error {
	return <-l.finalErr
}

// WhoAmI tells which actual loader it is.
func (l *Load) WhoAmI() string {
	return MsgUsingLoadCmd
}

// Separate uses submit + start command to handle job
// kafkaLoaderEof submit + start + wait
// kafkaLoader submit + start
// wait() : stop with qeof
type Separate struct{}

func newSeparate() (s *Separate, err error) {
	s = new(Separate)
	return
}

// Load loads a job until the job has started.
func (s *Separate) Load(ctx context.Context, flag Flager) (jobInfo *JobInfo, err error) {
	// submit job
	output, err := RunCliSubmit(ctx, flag)
	if err != nil {
		return
	}
	// fetch job id
	var jobID string
	var ok bool
	if jobID, ok = fetchJobID(string(output)); !ok {
		err = errJobIDNotFound
		return
	}
	jobInfo = newJobInfo(jobID)
	// start job
	flag = insertArgumentBeforeFlags(jobID, flag)
	_, err = RunCliStart(ctx, flag)
	return jobInfo, err
}

// Wait waits for the JobLoader to exit and return the err if exists.
// Separate error is returned when Load, so no need to block and check here.
func (s *Separate) Wait() error {
	return nil
}

// WhoAmI tells which actual loader it is.
func (s *Separate) WhoAmI() string {
	return MsgUsingSeparateCmd
}

// RunCliSubmit execute the gpsscli submit command
func RunCliSubmit(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdSubmit, flags)
}

// RunCliStart execute the gpsscli start command
func RunCliStart(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdStart, flags)
}

// RunCliList execute the gpsscli list command
func RunCliList(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdList, flags)
}

// RunCliStatus execute the gpsscli status command
func RunCliStatus(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdStatus, flags)
}

// RunCliRemove execute the gpsscli remove command
func RunCliRemove(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdRemove, flags)
}

// RunCliStop execute the gpsscli stop command
func RunCliStop(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdStop, flags)
}

// RunCliWait execute the gpsscli wait command
func RunCliWait(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdWait, flags)
}

// RunCliLoad execute the gpsscli load command
func RunCliLoad(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, cliSubcmdLoad, flags)
}

func insertArgumentBeforeFlags(name string, flags Flager) Flager {
	if "" == name {
		return flags
	}
	return CombineFlagers(WithArgument(EmptyFlag(), name), flags)
}

func runCmd(ctx context.Context, commandName string, subCommandName string, flags Flager) (got []byte, err error) {
	flags = insertArgumentBeforeFlags(subCommandName, flags)
	return exec.CommandContext(ctx, commandName, flags.Strings()...).CombinedOutput()
}

func fetchJobID(input string) (jobID string, ok bool) {
	reg := regexp.MustCompile(cmd.MessageJobIDPrefix + JobIDPattern)
	if index := reg.FindStringIndex(input); index != nil {
		jobID = input[index[0]+len(cmd.MessageJobIDPrefix) : index[1]]
		ok = true
	}
	return
}

// GpsscliLoad executes job with load command and wait for eof.
func GpsscliLoad(ctx context.Context, configFile string) ([]byte, error) {
	var cmdarg Flager = EmptyFlag()
	jobid := job.NewJobID()
	cmdarg = WithArgument(cmdarg, configFile)
	cmdarg = WithJobName(cmdarg, jobid)
	cmdarg = WithQeof(cmdarg)

	return RunCliLoad(ctx, cmdarg)
}

func init() {
	// used for ginkgo
	flag.StringVar(&LoaderType, GinkgoFlagType, "load", "type is used to control loader type, valid value: load/separate")
}
