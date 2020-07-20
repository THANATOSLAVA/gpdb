package testhelper

import (
	"database/sql"
	"fmt"
	"strings"

	"sync"
	"time"

	"github.com/onsi/ginkgo"
	"github.com/onsi/gomega"
)

type DBConnection interface {
	Exec(query string, args ...interface{}) (sql.Result, error)
}

func AssertQueryRuns(connection DBConnection, query string) {
	_, err := connection.Exec(query)
	gomega.Expect(err).To(gomega.BeNil(), "%s", query)
}

func ShouldPanicWithMessage(message string) {
	if r := recover(); r != nil {
		errorMessage := strings.TrimSpace(fmt.Sprintf("%v", r))
		if !strings.Contains(errorMessage, message) {
			ginkgo.Fail(fmt.Sprintf("Expected panic message '%s', got '%s'", message, errorMessage))
		}
	} else {
		ginkgo.Fail("Function did not panic as expected")
	}
}

func WaitTimeout(waitgroup *sync.WaitGroup, timeout time.Duration) bool {
	done := make(chan struct{})
	go func() {
		waitgroup.Wait()
		close(done)
	}()
	select {
	case <-time.After(timeout):
		// timed out
		return false
	case <-done:
		// Wait returned
		return true
	}
}

func WaitDefaultTimeout(waitgroup *sync.WaitGroup) bool {
	return WaitTimeout(waitgroup, time.Duration(30)*time.Second)
}
