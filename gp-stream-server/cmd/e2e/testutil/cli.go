package testutil

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"github.com/pivotal/gp-stream-server/cmd/cli"
	"io"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/onsi/gomega/format"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/utils/util"
)

const (
	// GinkgoFlagType is the flag name for ginkgo
	GinkgoFlagType     = "type"
	GinkgoFlagConsumer = "consumer"
)

var (
	// GpsscliProgramForTest is the binary name which used in end to end tests
	GpsscliProgramForTest = ""
)

func init() {
	gpsssrc, ok := os.LookupEnv("GPSS_SRC_PATH")
	if !ok {
		panic("GPSS_SRC_PATH environment variable not set")
	}
	GpsscliProgramForTest = path.Join(gpsssrc, "gpsscli")
}

// gpsscli subcmd name
const (
	cliSubcmdSubmit       = "submit"
	cliSubcmdStart        = "start"
	cliSubcmdStatus       = "status"
	cliSubcmdList         = "list"
	cliSubcmdListInstance = "instance"
	cliSubcmdStop         = "stop"
	cliSubcmdRemove       = "remove"
	cliSubcmdWait         = "wait"
	cliSubcmdLoad         = "load"
	cliSubcmdConvert      = "convert"
	cliSubcmdPut          = "put"
	cliSubcmdDryRun       = "dryrun"
	cliSubcmdProgress     = "progress"
	cliSubcmdAutofill     = "autofill"
)

var (
	// JobStoppedMsg is string of JOB_STOPPED
	JobStoppedMsg = api.JobStatusCode_JOB_STOPPED.String()
	// JobRunningMsg is string of JOB_RUNNING
	JobRunningMsg = api.JobStatusCode_JOB_RUNNING.String()
	// JobErrorMsg is string of JOB_ERROR
	JobErrorMsg = api.JobStatusCode_JOB_ERROR.String()
	// JobSubmmitedMsg is string of JOB_SUBMITTED
	JobSubmmitedMsg = api.JobStatusCode_JOB_SUBMITTED.String()
	// JobSuccessMsg is string of JOB_SUCCESS
	JobSuccessMsg = api.JobStatusCode_JOB_SUCCESS.String()
)

// loader type
const (
	TypeLoad          = "load"
	TypeSeparate      = "separate"
	LegacyConsumer    = "legacy"
	HighLevelConsumer = "highlevel"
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
	// ConsumerType controls the kafka consumer's type in e2e case
	// The default consumer is legacy shared consumer
	// To run with high-level consumer: ginkgo -- -consumer=highlevel
	ConsumerType string
)

var (
	// ErrUnknownLoaderType is unsupported type
	ErrUnknownLoaderType = errors.New("unkonw loader type")
	errCallLoadFirst     = errors.New("call load first")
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

// CliOutput contains all cli command output, including stdout and stderr
type CliOutput []string

// CliOutputMatcher implements GomegaMatcher, it can be used for regexp
// matching in CliOutput
type CliOutputMatcher struct {
	re      *regexp.Regexp
	pattern string
}

// MatchPattern creates regexp matcher for CliOutput
func MatchPattern(pattern string) *CliOutputMatcher {
	return &CliOutputMatcher{
		re:      regexp.MustCompile(pattern),
		pattern: pattern,
	}
}

// Match goes through each output and try to do regexp match, returns true for any match.
func (matcher *CliOutputMatcher) Match(actual interface{}) (success bool, err error) {
	output, ok := actual.(CliOutput)
	if !ok {
		return false, fmt.Errorf("CliOutputMatcher requires a CliOutput.  Got:\n%s", format.Object(actual, 1))
	}
	for _, s := range output {
		if matcher.re.MatchString(s) {
			return true, nil
		}
	}

	return false, nil
}

// FailureMessage produces message when match failed
func (matcher *CliOutputMatcher) FailureMessage(actual interface{}) (message string) {
	return format.Message(actual, "to match", matcher.pattern)
}

// NegatedFailureMessage produces message when match didn't fail as expected
func (matcher *CliOutputMatcher) NegatedFailureMessage(actual interface{}) (message string) {
	return format.Message(actual, "not to match", matcher.pattern)
}

// JobLoader provides a method to start a job quickly.
// It's only for job loading.Other operations such as Stop(), List() should be called separately
// Wait() should be called after the Load() method to wait for the process finished.
// Even you don't care about the process, you should call Wait() to free resources.
//
//	example:
//	loader.Load()
//	defer loader.Wait()
type JobLoader interface {
	// Load loads a job until the job has started.
	Load(ctx context.Context, flag Flager) (JobInfo, error)
	// Wait waits for the JobLoader to exit and return the err if exists.
	Wait(ctx context.Context) (CliOutput, error)
	// WhoAmI tells which actual loader it is.
	WhoAmI() string
}

// Load uses load command to handle job
type Load struct {
	finalErr chan error
	outputs  []string
}

func newLoad() (l *Load, err error) {
	l = new(Load)
	l.resetFinalErr()
	return
}

func (l *Load) resetFinalErr() {
	l.finalErr = make(chan error, 1)
}

// Load loads a job until the job has started.
// cmd error maybe from stdout, stderr, and wait error.
func (l *Load) Load(ctx context.Context, flag Flager) (jobInfo JobInfo, err error) {
	l.resetFinalErr() // clear finalErr
	flag = WithShow(flag)
	flag = insertArgumentBeforeFlags(cliSubcmdLoad, flag)
	command, stdout, stderr, err := startCommand(ctx, GpsscliProgramForTest, flag.Strings()...)
	if err != nil {
		return
	}

	var done = make(chan struct{})
	var id string
	var ok bool
	var waitErr error
	pipe := make(chan string)

	stdoutChan := readerToChan(stdout)
	stderrChan := readerToChan(stderr)
	go drainAllTo(pipe, stdoutChan, stderrChan)
	go func() {
		waitErr = command.Wait()
		l.finalErr <- waitErr
	}()
	go func() {
		defer func() {
			done <- struct{}{}
		}()
		// fetch job id
		for msg := range pipe {
			l.outputs = append(l.outputs, msg)
			if id, ok = FetchJobID(msg); ok {
				jobInfo = *newJobInfo(id)
			}
		}
	}()
	<-done
	return
}

// Wait waits for the JobLoader to exit and return the err if exists.
func (l *Load) Wait(ctx context.Context) (output CliOutput, err error) {
	select {
	case <-ctx.Done():
		err = ctx.Err()
	case err = <-l.finalErr:
	}
	output = l.outputs
	l.outputs = nil
	l.resetFinalErr()
	return
}

// WhoAmI tells which actual loader it is.
func (l *Load) WhoAmI() string {
	return MsgUsingLoadCmd
}

// Separate uses submit + start command to handle job
type Separate struct {
	ji      *JobInfo
	outputs []string
}

func newSeparate() (s *Separate, err error) {
	s = new(Separate)
	return
}

// Load loads a job until the job has started.
func (s *Separate) Load(ctx context.Context, flag Flager) (jobInfo JobInfo, err error) {
	// submit job
	output, err := RunCliSubmit(ctx, flag)
	if err != nil {
		return
	}
	s.outputs = append(s.outputs, string(output))

	// fetch job id
	var jobID string
	var ok bool
	if jobID, ok = FetchJobID(string(output)); !ok {
		err = errors.New(string(output))
		return
	}
	s.ji = newJobInfo(jobID)
	// start job
	// the first arg in flag is config file path, it should be removed
	flags := filterFlagsOnly(flag.Strings())
	got, err := runCliStartWithJobID(ctx, jobID, flags)
	s.outputs = append(s.outputs, string(got))

	err = util.ErrWrapf(err, "output: %s", got)
	jobInfo = *s.ji
	return jobInfo, err
}

// Wait waits for the JobLoader to exit and return the err if exists.
// Should call Load() first before calling Wait()
func (s *Separate) Wait(ctx context.Context) (CliOutput, error) {
	if nil == s.ji {
		return nil, errCallLoadFirst
	}
	jobID := s.ji.GetID()
	flag := WithArgument(EmptyFlag(), jobID)
	got, err := RunCliWait(ctx, flag)
	outputs := append(s.outputs, string(got))
	s.outputs = nil
	return outputs, err
}

// WhoAmI tells which actual loader it is.
func (s *Separate) WhoAmI() string {
	return MsgUsingSeparateCmd
}

// RunCliSubmit execute the gpsscli submit command
func RunCliSubmit(ctx context.Context, flags Flager) (got []byte, err error) {
	submitFlags := cli.GetSubmitCmdFlagNames()
	f := filterFlags(submitFlags, flags.Strings()) // filter flags, use only the subcmd defined, drop others.
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdSubmit}, f)
}

// RunCliProgress execute the gpsscli progress command
func RunCliProgress(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdProgress}, flags.Strings())
}

// RunCliStart execute the gpsscli start command
func RunCliStart(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdStart}, flags.Strings())
}

// runCliStart execute the gpsscli start command with jobID
func runCliStartWithJobID(ctx context.Context, jobID string, flags []string) (got []byte, err error) {
	args := append([]string{jobID}, flags...)
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdStart}, args)
}

// RunCliList execute the gpsscli list command
func RunCliList(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdList}, flags.Strings())
}

// RunCliListInstance execute the gpsscli list instance command
func RunCliListInstance(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdList, cliSubcmdListInstance}, flags.Strings())
}

// RunCliStatus execute the gpsscli status command
func RunCliStatus(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdStatus}, flags.Strings())
}

// RunCliRemove execute the gpsscli remove command
func RunCliRemove(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdRemove}, flags.Strings())
}

// RunCliStop execute the gpsscli stop command
func RunCliStop(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdStop}, flags.Strings())
}

// RunCliWait execute the gpsscli wait command
func RunCliWait(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdWait}, flags.Strings())
}

// RunCliLoad execute the gpsscli load command
func RunCliLoad(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdLoad}, flags.Strings())
}

// RunCliConvert executes the gpsscli convert command
func RunCliConvert(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdConvert}, flags.Strings())
}

// RunCliPut executes the gpsscli put command
func RunCliPut(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdPut}, flags.Strings())
}

// RunCliDryRun executes the gpsscli dryrun command
func RunCliDryRun(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdDryRun}, flags.Strings())
}

// RunCliAutofill executes the gpsscli autofill command
func RunCliAutofill(ctx context.Context, flags Flager) (got []byte, err error) {
	return runCmd(ctx, GpsscliProgramForTest, []string{cliSubcmdAutofill}, flags.Strings())
}

func insertArgumentBeforeFlags(name string, flags Flager) Flager {
	if "" == name {
		return flags
	}
	return CombineFlagers(WithArgument(EmptyFlag(), name), flags)
}

func runCmd(ctx context.Context, commandName string, subCommandName []string, flags []string) (got []byte, err error) {
	flags = append(subCommandName, flags...)
	return exec.CommandContext(ctx, commandName, flags...).CombinedOutput()
}

func FetchJobID(input string) (jobID string, ok bool) {
	reg := regexp.MustCompile(cli.MessageJobIDPrefix + JobIDPattern)
	if index := reg.FindStringIndex(input); index != nil {
		jobID = input[index[0]+len(cli.MessageJobIDPrefix) : index[1]]
		ok = true
	}
	return
}

// filterFlags keep the flag names which is in dict form originFlagNames, drop others
// flag is defined as the name in originFlagNames with prefix "--", others will be kept as arguments and not be filtered
func filterFlags(dict map[string]bool, originFlagNames []string) (newFlagNames []string) {
	newFlagNames = make([]string, 0)
	for _, o := range originFlagNames {
		if !strings.HasPrefix(o, flagIdentifier) || dict[o] {
			newFlagNames = append(newFlagNames, o)
		}
	}
	return
}

// filterFlagsOnly filters the flags excluding args from originFlagNames
func filterFlagsOnly(originFlagNames []string) (flags []string) {
	flags = make([]string, 0)
	for _, o := range originFlagNames {
		if strings.HasPrefix(o, flagIdentifier) {
			flags = append(flags, o)
		}
	}
	return
}

// NewJobID generates a random job id
func NewJobID() string {
	buffer := make([]byte, 16)
	n, err := rand.Read(buffer)
	if n != 16 || err != nil {
		panic("Can't generate ID")
	}
	return hex.EncodeToString(buffer)
}

// GpsscliLoad executes job with load command.
func GpsscliLoad(ctx context.Context, configFile string) (string, []byte, error) {
	start := time.Now()
	defer func() {
		end := time.Now()
		if cost := end.Sub(start).Milliseconds(); cost > 2000 {
			fmt.Printf("[slow event] gpsscli load costs: %dms\n", cost)
		}
	}()
	cmdarg := EmptyFlag()
	jobid := NewJobID()
	cmdarg = WithArgument(cmdarg, configFile)
	cmdarg = WithJobName(cmdarg, jobid)
	cmdarg = WithQeof(cmdarg)
	cmdarg = WithShow(cmdarg)
	output, err := RunCliLoad(ctx, cmdarg)
	return jobid, output, err
}

func StopAll(ctx context.Context) ([]byte, error) {
	flag := WithAll(EmptyFlag())
	return RunCliStop(ctx, flag)
}

func WaitJob(ctx context.Context, nameOrID string) ([]byte, error) {
	flag := EmptyFlag()
	flag = WithArgument(flag, nameOrID)
	return RunCliWait(ctx, flag)
}

func init() {
	// used for ginkgo
	flag.StringVar(&LoaderType, GinkgoFlagType, TypeLoad, "type is used to control loader type, valid value: load/separate")
	flag.StringVar(&ConsumerType, GinkgoFlagConsumer, LegacyConsumer, "consumer is used to control kafka consumer type, valid value: legacy/highlevel")
}

func StreamProgress(jobID string, enablePartition bool) (*exec.Cmd, io.Reader, error) {
	var command *exec.Cmd
	if enablePartition {
		command = exec.Command(GpsscliProgramForTest, "progress", "--partition", "--scrolling", jobID)
	} else {
		command = exec.Command(GpsscliProgramForTest, "progress", "--scrolling", jobID)
	}
	stdout, _ := command.StdoutPipe()
	if err := command.Start(); err != nil {
		return command, stdout, err
	}
	return command, stdout, nil
}
