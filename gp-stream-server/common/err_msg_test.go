package common

import (
	"fmt"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("test GetConflictingJobID", func() {
	It("errMsg doesn't contain prefix", func() {
		errMsg := "no conflicting jobId"
		_, ok := GetConflictingJobID(errMsg)
		Expect(ok).To(BeFalse())
	})

	It("errMsg doesn't contain jobId", func() {
		errMsg := fmt.Sprintf("msg1 %s", ConflictingJobErrMsg)
		_, ok := GetConflictingJobID(errMsg)
		Expect(ok).To(BeFalse())

		errMsg = fmt.Sprintf("msg2 %s:", ConflictingJobErrMsg)
		_, ok = GetConflictingJobID(errMsg)
		Expect(ok).To(BeFalse())

		//end with 2 blank spaces
		errMsg = fmt.Sprintf("msg3 %s:  ", ConflictingJobErrMsg)
		_, ok = GetConflictingJobID(errMsg)
		Expect(ok).To(BeFalse())
	})

	It("errMsg contains jobId", func() {
		jobID := "01ba08c0f7fc8e3a49e2ad1ee48ef899"
		errMsg := FormatConflictingJobErr(jobID)
		conflictJobID, ok := GetConflictingJobID(errMsg)
		Expect(ok).To(BeTrue())
		Expect(conflictJobID).To(Equal(jobID))
	})
})
