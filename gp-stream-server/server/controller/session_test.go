package controller

import (
	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/utils/db"
)

var _ = Describe("Session", func() {
	var (
		ctrl       *gomock.Controller
		mockDBConn *db.MockGPDBConnection
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockDBConn = db.NewMockGPDBConnection(ctrl)
	})

	Context("Test generateID func", func() {
		It("Test session ids are different when do generate every time ", func() {
			sess1 := generateID(GlobalSessionManager, "opt")
			sess2 := generateID(GlobalSessionManager, "opt")
			Expect(sess1).ShouldNot(Equal(sess2))
		})
	})

	Context("Test DelSession func", func() {
		var sessionID = "sessionid"
		var s = &Session{
			ID:   sessionID,
			task: NewTask(),
		}
		BeforeEach(func() {
			GlobalSessionManager.sessions = make(map[string]*Session)
		})
		It("DelSession Succeed", func() {
			mockDBConn.EXPECT().Close().Return(nil)
			s.conn = mockDBConn
			GlobalSessionManager.sessions[sessionID] = s
			Expect(GlobalSessionManager.DelSession(sessionID)).Should(BeNil())
		})
		It("DelSession Succeed when conn close fail", func() {
			someErr := errSessionIDNotExists
			mockDBConn.EXPECT().Close().Return(someErr)
			s.conn = mockDBConn
			GlobalSessionManager.sessions[sessionID] = s
			Expect(GlobalSessionManager.DelSession(sessionID)).Should(BeNil())
		})
		It("DelSession Failed", func() {
			Expect(GlobalSessionManager.DelSession(sessionID)).Should(Equal(errSessionIDNotExists))
		})
	})

	Context("Test GetSession func", func() {
		BeforeEach(func() {
			GlobalSessionManager.sessions = make(map[string]*Session)
		})
		It("GetSession Succeed", func() {
			GlobalSessionManager.sessions["sessionid"] = &Session{ID: "sessionid"}
			sess, ok := GlobalSessionManager.GetSession("sessionid")
			Expect(sess).Should(Equal(&Session{ID: "sessionid"}))
			Expect(ok).Should(BeTrue())
		})

		It("GetSession Failed", func() {
			sess, ok := GlobalSessionManager.GetSession("sessionid")
			Expect(sess).Should(BeNil())
			Expect(ok).Should(BeFalse())
		})

	})
})
