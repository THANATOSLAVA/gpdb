package ui

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

const (
	StreamNotStarted = iota
	StreamRunning
	StreamPaused
	StreamDiscard
)

var (
	ParseStreamResponse = ParseStreamResponseFn
)

// StreamController represents a controller for managing a stream.
// The stream can be controlled with the help of 4 states:
//   - streamNotStarted: indicates that the stream has not been started yet
//   - streamRunning: indicates that the stream is currently running
//   - streamPaused: indicates that the stream is currently paused
//   - streamDiscard: discard any responses we have got except any errors
type StreamController struct {
	mu                    sync.Mutex
	state                 int
	paused                chan struct{}
	resume                chan struct{}
	hasPartialFailures    bool
	partialFailureDetails []string
}

// NewStreamController creates a new instance of StreamController.
// It initializes the state to streamNotStarted and creates channels for pausing and resuming the stream.
func NewStreamController() *StreamController {
	return &StreamController{
		state:  StreamNotStarted,
		paused: make(chan struct{}, 1),
		resume: make(chan struct{}, 1),
	}
}

// SetState sets the state of the StreamController to the specified state.
// If the state is set to streamRunning or streamDiscard, it sends a signal to the resume channel.
func (s *StreamController) SetState(state int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if (s.state != StreamNotStarted && state == StreamRunning) || state == StreamDiscard {
		s.resume <- struct{}{}
	}

	s.state = state
}

// State returns the current state of the StreamController.
func (s *StreamController) State() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// Paused indicates that the stream has been paused.
// This is different from the SetState(streamPaused) method as
// this will tell the stream controller to pause the stream
// (the stream may take some time to pause), but Paused()
// will indicate the actual time when the stream is paused.
func (s *StreamController) Paused() {
	s.paused <- struct{}{}
}

// WaitUntilPaused waits till the stream is paused
func (s *StreamController) WaitUntilPaused() {
	<-s.paused
}

// WaitUntilResumed waits till the stream is resumed
func (s *StreamController) WaitUntilResumed() {
	<-s.resume
}

// HasPartialFailures reports whether the hub streamed a DeleteMirrorsStatus
// message indicating that some data directories could not be deleted.
func (s *StreamController) HasPartialFailures() bool {
	return s.hasPartialFailures
}

// PartialFailureDetails returns the per-directory error strings received from
// the hub for directories that could not be deleted.
func (s *StreamController) PartialFailureDetails() []string {
	return s.partialFailureDetails
}

// setPartialFailures records partial-failure details received from the hub.
func (s *StreamController) setPartialFailures(errs []string) {
	s.hasPartialFailures = true
	s.partialFailureDetails = append(s.partialFailureDetails, errs...)
}

type StreamReceiver interface {
	Recv() (*idl.HubReply, error)
}

func ParseStreamResponseFn(stream StreamReceiver, ctrl *StreamController) error {
	isPostHookSuccess := false
	isPreHookSuccess := false
	isGpCmdSuccess := false

	progressContainer := NewProgressContainer(os.Stdout)
	respCh := make(chan *idl.HubReply)
	errCh := make(chan error)

	ctrl.SetState(StreamRunning)

	go func() {
		for {
			resp, err := stream.Recv()
			if err != nil {
				errCh <- err
				return
			}

			respCh <- resp
		}
	}()

loop:
	for {

		switch state := ctrl.State(); state {
		case StreamPaused:
			progressContainer.Abort()
			ctrl.Paused()
			ctrl.WaitUntilResumed()

		default:
			select {
			case resp := <-respCh:
				if state == StreamDiscard {
					continue
				}

				msg := resp.Message
				switch msg.(type) {
				case *idl.HubReply_LogMsg:
					logMsg := resp.GetLogMsg()
					switch logMsg.Level {
					case idl.LogLevel_DEBUG:
						gplog.Verbose("%s", logMsg.Message)
					case idl.LogLevel_WARNING:
						gplog.Warn("%s", logMsg.Message)
					case idl.LogLevel_ERROR:
						gplog.Error("%s", logMsg.Message)
					case idl.LogLevel_FATAL:
						gplog.Fatal(nil, "%s", logMsg.Message)
					default:
						gplog.Info("%s", logMsg.Message)
					}

				case *idl.HubReply_StdoutMsg:
					fmt.Print(resp.GetStdoutMsg())

				case *idl.HubReply_ProgressMsg:
					progressMsg := resp.GetProgressMsg()
					progressContainer.Update(progressMsg.Label, int(progressMsg.Current), int(progressMsg.Total))

				case *idl.HubReply_RunTaskResponseMsg:
					err := DisplayExecuteStatus(resp.GetRunTaskResponseMsg(), &isPreHookSuccess, &isGpCmdSuccess, &isPostHookSuccess)
					if err != nil {
						gplog.Error("%s", err)
					}

				case *idl.HubReply_DeleteMirrorsStatus:
					if status := resp.GetDeleteMirrorsStatus(); status != nil {
						if errs := status.GetErrors(); len(errs) > 0 {
							ctrl.setPartialFailures(errs)
						}
					}
				}
			case err := <-errCh:
				if err == io.EOF {
					break loop
				} else if err != nil {
					progressContainer.Abort()

					return utils.FormatGrpcError(err)
				}

			default:
				continue
			}
		}
	}

	return nil
}

func DisplayExecuteStatus(streamMsg *idl.DispatchInstantTasksReply, isPreHookSuccess, isGpCmdSuccess, isPostHookSuccess *bool) error {
	status := streamMsg.GetTaskStatus()
	taskExecutionStatus := streamMsg.GetTaskRetStatus()

	if status.Status == task_utils.FAILED.String() {
		return errors.New(status.ErrorMsg)
	}

	gplog.Debug("Execute task overall status: %+v /n Detailed status: %+v", status, taskExecutionStatus)
	if taskExecutionStatus.CurrentExecutionStatus == task_utils.RUNNING.String() {
		tasks := []struct {
			name       string
			status     *idl.TaskCommandStatus
			doneOutput *bool
		}{
			{"pre hook", taskExecutionStatus.PreHookStatus, isPreHookSuccess},
			{"greenplum command", taskExecutionStatus.GpCmdStatus, isGpCmdSuccess},
			{"post hook", taskExecutionStatus.PostHookStatus, isPostHookSuccess},
		}

		for _, task := range tasks {
			if !*task.doneOutput && (task.status.Status == task_utils.RUNNING.String() || task.status.Status == task_utils.SUCCEEDED.String() || task.status.Status == task_utils.FAILED.String()) {
				if task.status.Status == task_utils.SUCCEEDED.String() || task.status.Status == task_utils.FAILED.String() {
					*task.doneOutput = true
				}
				gplog.Info("%s %s with Pid %d", task.status.Status, task.name, task.status.Pid)
			}
		}
	}

	return nil
}
