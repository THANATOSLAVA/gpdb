package controller

import (
	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
)

var _ = Describe("Server Helper test suite", func() {
	var (
		ctrl *gomock.Controller
	)
	BeforeEach(func() {
		ctrl = gomock.NewController(T)

	})

	AfterEach(func() {
		ctrl.Finish()
	})

	Describe("CheckOpenRequest tests", func() {
		var (
			h *CheckRequestHelperImpl
		)
		BeforeEach(func() {
			h = &CheckRequestHelperImpl{}
		})
		It("Missing Session", func() {
			err := h.CheckOpenRequest(&api.OpenRequest{})
			Expect(err).Should(MatchError("Missing Session"))
		})

		It("No option", func() {
			err := h.CheckOpenRequest(&api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
			})
			Expect(err.Error()).Should(Equal("Option not provided"))
		})

		It("Insert, no InsertColumns", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_InsertOption{
					InsertOption: &api.InsertOption{},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("InsertColumns not provided"))
		})

		It("Update, no match column", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("MatchColumns not provided"))
		})

		It("Update, no update column", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_UpdateOption{
					UpdateOption: &api.UpdateOption{
						MatchColumns: []string{"a"},
					},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("UpdateColumns not provided"))
		})

		It("Merge, no InsertColumns", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						UpdateColumns: []string{"a"},
						MatchColumns:  []string{"b"},
					},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("merge InsertColumns not provided"))
		})

		It("Merge, no match column", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"a"},
						UpdateColumns: []string{"b"},
					},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("merge MatchColumns not provided"))
		})

		It("Merge, no update column", func() {
			request := &api.OpenRequest{
				Session: &api.Session{ID: "sessionid"},
				Option: &api.OpenRequest_MergeOption{
					MergeOption: &api.MergeOption{
						InsertColumns: []string{"a"},
						MatchColumns:  []string{"b"},
					},
				},
			}
			err := h.CheckOpenRequest(request)
			Expect(err.Error()).Should(Equal("merge UpdateColumns not provided"))
		})
	})

})
