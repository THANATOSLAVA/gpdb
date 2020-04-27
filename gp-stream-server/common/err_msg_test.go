package common

import (
	"fmt"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("test GetConflictingJobName", func() {
	It("errMsg doesn't contain prefix", func() {
		errMsg := "no conflicting job name"
		_, ok := GetConflictingJobName(errMsg)
		Expect(ok).To(BeFalse())
	})

	It("errMsg doesn't contain jobName", func() {
		errMsg := fmt.Sprintf("msg1 %s", ConflictingJobErrMsg)
		_, ok := GetConflictingJobName(errMsg)
		Expect(ok).To(BeFalse())

		errMsg = fmt.Sprintf("msg2 %s:", ConflictingJobErrMsg)
		_, ok = GetConflictingJobName(errMsg)
		Expect(ok).To(BeFalse())

		//end with 2 blank spaces
		errMsg = fmt.Sprintf("msg3 %s:  ", ConflictingJobErrMsg)
		_, ok = GetConflictingJobName(errMsg)
		Expect(ok).To(BeFalse())
	})

	It("errMsg contains job name", func() {
		jobName := "test_conflict_job_submit"
		errMsg := FormatConflictingJobErr(jobName)
		conflictJobName, ok := GetConflictingJobName(errMsg)
		Expect(ok).To(BeTrue())
		Expect(conflictJobName).To(Equal(jobName))
	})
})
