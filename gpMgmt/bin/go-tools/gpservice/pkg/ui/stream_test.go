package ui_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

// TestMain initializes gplog before any test runs. ParseStreamResponseFn calls
// gplog.Verbose internally; without a logger the first call panics with a nil
// pointer dereference.
func TestMain(m *testing.M) {
	testhelper.SetupTestLogger()
	os.Exit(m.Run())
}

const (
	streamNotStarted = iota
	streamRunning
	streamPaused
	streamDiscard
)

type msgStream struct {
	mu    sync.Mutex
	msg   []*idl.HubReply
	err   error
	sent  int
	delay int
}

func (m *msgStream) Recv() (*idl.HubReply, error) {
	if len(m.msg) == 0 {
		if m.err == nil {
			return nil, io.EOF
		}

		return nil, m.err
	}

	nextMsg := (m.msg)[0]
	m.msg = (m.msg)[1:]

	m.mu.Lock()
	m.sent++
	m.mu.Unlock()

	if m.delay != 0 {
		time.Sleep(time.Duration(m.delay) * time.Millisecond)
	}

	return nextMsg, nil
}

func (m *msgStream) Sent() int {
	m.mu.Lock()
	defer m.mu.Unlock()

	return m.sent
}

func TestParseStreamResponse(t *testing.T) {
	t.Run("displays the correct stream responses to the user", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		infoLogMsg := "info log message"
		warnLogMsg := "warning log message"
		errLogMsg := "error log message"
		dbgLogMsg := "debug log message"
		msg := []*idl.HubReply{
			{
				Message: &idl.HubReply_StdoutMsg{
					StdoutMsg: "stdout message",
				},
			},
			{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: infoLogMsg, Level: idl.LogLevel_INFO},
				},
			},
			{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: warnLogMsg, Level: idl.LogLevel_WARNING},
				},
			},
			{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: errLogMsg, Level: idl.LogLevel_ERROR},
				},
			},
			{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: dbgLogMsg, Level: idl.LogLevel_DEBUG},
				},
			},
			{
				Message: &idl.HubReply_ProgressMsg{
					ProgressMsg: &idl.ProgressMessage{
						Label:   "progress message",
						Current: 0,
						Total:   1,
					},
				},
			},
			{
				Message: &idl.HubReply_ProgressMsg{
					ProgressMsg: &idl.ProgressMessage{
						Label:   "progress message",
						Current: 1,
						Total:   1,
					},
				},
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		err := ui.ParseStreamResponseFn(&msgStream{msg: msg}, ui.NewStreamController())
		if err != nil {
			t.Fatalf("unexpected error: %#v", err)
		}
		_ = writer.Close()

		testutils.AssertLogMessage(t, logfile, infoLogMsg)
		testutils.AssertLogMessage(t, logfile, warnLogMsg)
		testutils.AssertLogMessage(t, logfile, errLogMsg)
		testutils.AssertLogMessage(t, logfile, dbgLogMsg)

		stdout := <-buffer
		expectedStdoutMsg := "stdout message"
		if !strings.Contains(stdout, expectedStdoutMsg) {
			t.Fatalf("got %v, want %v", stdout, expectedStdoutMsg)
		}

		expectedProgressContents := []string{"progress message", "done", "1/1"}
		for _, expected := range expectedProgressContents {
			if !strings.Contains(stdout, expected) {
				t.Fatalf("got %v, want %v", stdout, expected)
			}
		}
	})

	t.Run("returns non EOF errors and aborts any running progress bars", func(t *testing.T) {
		msg := []*idl.HubReply{
			{
				Message: &idl.HubReply_ProgressMsg{
					ProgressMsg: &idl.ProgressMessage{
						Label:   "progress message",
						Current: 0,
						Total:   5,
					},
				},
			},
			{
				Message: &idl.HubReply_ProgressMsg{
					ProgressMsg: &idl.ProgressMessage{
						Label:   "progress message",
						Current: 1,
						Total:   5,
					},
				},
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		expectedErr := errors.New("error")
		err := ui.ParseStreamResponseFn(&msgStream{
			msg: msg,
			err: expectedErr,
		}, ui.NewStreamController())
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedProgressContents := []string{"progress message", "error", "1/5"}
		for _, expected := range expectedProgressContents {
			if !strings.Contains(stdout, expected) {
				t.Fatalf("got %v, want %v", stdout, expected)
			}
		}
	})

	t.Run("controller should be able to pause and resume the stream", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		msg := []*idl.HubReply{}
		for i := 0; i < 5; i++ {
			msg = append(msg, &idl.HubReply{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: "log message", Level: idl.LogLevel_INFO},
				},
			})
		}

		var wg sync.WaitGroup
		errCh := make(chan error, 1)
		ctrl := ui.NewStreamController()
		streamer := &msgStream{
			msg:   msg,
			delay: 100,
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			err := ui.ParseStreamResponseFn(streamer, ctrl)

			if err != nil {
				errCh <- err
			}
		}()

		for {
			if streamer.Sent() == 3 {
				ctrl.SetState(streamPaused)
				ctrl.WaitUntilPaused()
				break
			}
		}

		// we assert one less than the time the stream was paused because
		// the response will be recieved but not processed
		testutils.AssertLogMessageCount(t, logfile, "log message", 2)

		ctrl.SetState(streamRunning)

		wg.Wait()
		close(errCh)

		err := <-errCh
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// check if we have processed all the responses
		testutils.AssertLogMessageCount(t, logfile, "log message", 5)
	})

	t.Run("controller should be able to discard the stream", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		msg := []*idl.HubReply{}
		for i := 0; i < 5; i++ {
			msg = append(msg, &idl.HubReply{
				Message: &idl.HubReply_LogMsg{
					LogMsg: &idl.LogMessage{Message: "log message", Level: idl.LogLevel_INFO},
				},
			})
		}

		var wg sync.WaitGroup
		errCh := make(chan error, 1)
		ctrl := ui.NewStreamController()
		streamer := &msgStream{
			msg:   msg,
			delay: 100,
		}

		wg.Add(1)
		go func() {
			defer wg.Done()
			err := ui.ParseStreamResponseFn(streamer, ctrl)

			if err != nil {
				errCh <- err
			}
		}()

		for {
			if streamer.Sent() == 3 {
				ctrl.SetState(streamPaused)
				ctrl.WaitUntilPaused()
				break
			}
		}

		// we assert one less than the time the stream was paused because
		// the response will be recieved but not processed
		testutils.AssertLogMessageCount(t, logfile, "log message", 2)

		ctrl.SetState(streamDiscard)

		wg.Wait()
		close(errCh)

		err := <-errCh
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// check that we do not have any additional responses
		testutils.AssertLogMessageCount(t, logfile, "log message", 2)
	})
}

// TestDeleteMirrorsStatusPartialFailures verifies that ParseStreamResponseFn
// populates StreamController partial-failure state from HubReply_DeleteMirrorsStatus
// messages and leaves the state unset when no failures are reported.
func TestDeleteMirrorsStatusPartialFailures(t *testing.T) {
	t.Run("no DeleteMirrorsStatus message leaves HasPartialFailures false", func(t *testing.T) {
		stream := &msgStream{
			msg: []*idl.HubReply{
				{Message: &idl.HubReply_LogMsg{LogMsg: &idl.LogMessage{Message: "ok", Level: idl.LogLevel_INFO}}},
			},
		}
		ctrl := ui.NewStreamController()
		if err := ui.ParseStreamResponseFn(stream, ctrl); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ctrl.HasPartialFailures() {
			t.Error("expected HasPartialFailures to be false when no DeleteMirrorsStatus is sent")
		}
	})

	t.Run("DeleteMirrorsStatus with empty Errors leaves HasPartialFailures false", func(t *testing.T) {
		stream := &msgStream{
			msg: []*idl.HubReply{
				{Message: &idl.HubReply_DeleteMirrorsStatus{
					DeleteMirrorsStatus: &idl.DeleteMirrorsStatus{Errors: nil},
				}},
			},
		}
		ctrl := ui.NewStreamController()
		if err := ui.ParseStreamResponseFn(stream, ctrl); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if ctrl.HasPartialFailures() {
			t.Error("expected HasPartialFailures to be false when Errors is empty")
		}
	})

	t.Run("DeleteMirrorsStatus with one error sets HasPartialFailures and records detail", func(t *testing.T) {
		wantDetail := "sdw1:/data/mirror/gpseg0: permission denied"
		stream := &msgStream{
			msg: []*idl.HubReply{
				{Message: &idl.HubReply_DeleteMirrorsStatus{
					DeleteMirrorsStatus: &idl.DeleteMirrorsStatus{Errors: []string{wantDetail}},
				}},
			},
		}
		ctrl := ui.NewStreamController()
		if err := ui.ParseStreamResponseFn(stream, ctrl); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ctrl.HasPartialFailures() {
			t.Fatal("expected HasPartialFailures to be true")
		}
		details := ctrl.PartialFailureDetails()
		if len(details) != 1 || details[0] != wantDetail {
			t.Errorf("got details %v, want [%q]", details, wantDetail)
		}
	})

	t.Run("multiple DeleteMirrorsStatus messages accumulate all details", func(t *testing.T) {
		errA := "sdw1:/data/mirror/gpseg0: permission denied"
		errB := "sdw2:/data/mirror/gpseg1: no such file or directory"
		stream := &msgStream{
			msg: []*idl.HubReply{
				{Message: &idl.HubReply_DeleteMirrorsStatus{
					DeleteMirrorsStatus: &idl.DeleteMirrorsStatus{Errors: []string{errA}},
				}},
				{Message: &idl.HubReply_DeleteMirrorsStatus{
					DeleteMirrorsStatus: &idl.DeleteMirrorsStatus{Errors: []string{errB}},
				}},
			},
		}
		ctrl := ui.NewStreamController()
		if err := ui.ParseStreamResponseFn(stream, ctrl); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ctrl.HasPartialFailures() {
			t.Fatal("expected HasPartialFailures to be true")
		}
		details := ctrl.PartialFailureDetails()
		if len(details) != 2 {
			t.Fatalf("expected 2 details, got %d: %v", len(details), details)
		}
		if details[0] != errA || details[1] != errB {
			t.Errorf("got details %v, want [%q, %q]", details, errA, errB)
		}
	})
}

func TestDisplayExecuteStatus(t *testing.T) {
	_, _, logfile := testhelper.SetupTestLogger()
	TestCase := []struct {
		name                string
		streamMsg           *idl.DispatchInstantTasksReply
		isPostHookSuccess   bool
		isPreHookSuccess    bool
		isGpCmdSuccess      bool
		expectedLogMessages []string
	}{
		{
			name: "displays the correct pre hook stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.RUNNING.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.RUNNING.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
				},
			},
			isPreHookSuccess:  false,
			isGpCmdSuccess:    false,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Running pre hook with Pid 1234",
			},
		},
		{
			name: "displays the correct pre hook stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.RUNNING.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
				},
			},
			isPreHookSuccess:  false,
			isGpCmdSuccess:    false,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Succeeded pre hook with Pid 1234",
			},
		},
		{
			name: "displays the correct gp command stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.RUNNING.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: task_utils.RUNNING.String(),
						Pid:    1234,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
				},
			},
			isPreHookSuccess:  true,
			isGpCmdSuccess:    false,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Running greenplum command with Pid 1234",
			},
		},
		{
			name: "displays the correct stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.RUNNING.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: "NA",
						Pid:    -1,
					},
				},
			},
			isPreHookSuccess:  true,
			isGpCmdSuccess:    false,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Succeeded greenplum command with Pid 1234",
			},
		},
		{
			name: "displays the correct stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.RUNNING.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.RUNNING.String(),
						Pid:    1234,
					},
				},
			},
			isPreHookSuccess:  true,
			isGpCmdSuccess:    true,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Running post hook with Pid 1234",
			},
		},
		{
			name: "displays the correct stream responses to the user",
			streamMsg: &idl.DispatchInstantTasksReply{
				TaskStatus: &idl.TaskStatusResult{
					Name:   "task1",
					Status: task_utils.SUCCEEDED.String(),
				},
				TaskRetStatus: &idl.TaskExecutionStatus{
					Name:                   "task1",
					CurrentExecutionStatus: task_utils.RUNNING.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: task_utils.SUCCEEDED.String(),
						Pid:    1234,
					},
				},
			},
			isPreHookSuccess:  true,
			isGpCmdSuccess:    true,
			isPostHookSuccess: false,
			expectedLogMessages: []string{
				"Succeeded post hook with Pid 1234",
			},
		},
	}

	for _, tc := range TestCase {
		t.Run(tc.name, func(t *testing.T) {
			err := ui.DisplayExecuteStatus(tc.streamMsg, &tc.isPreHookSuccess, &tc.isGpCmdSuccess, &tc.isPostHookSuccess)
			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}

			for _, msg := range tc.expectedLogMessages {
				testutils.AssertLogMessage(t, logfile, msg)
			}
		})
	}
}
