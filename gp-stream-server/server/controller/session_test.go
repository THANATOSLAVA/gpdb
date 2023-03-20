package controller

import (
	gomock "github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	mock "github.com/pivotal/gp-stream-server/mocks"
)

var _ = Describe("Session", func() {
	var (
		ctrl                 *gomock.Controller
		mockDBConn           *mock.MockGPDBConnection
		globalSessionManager = NewSessionManager().(*defaultManager)
	)

	BeforeEach(func() {
		ctrl = gomock.NewController(T)
		mockDBConn = mock.NewMockGPDBConnection(ctrl)
	})

	Context("Test generateID func", func() {
		It("Test session ids are different when do generate every time ", func() {
			sess1 := generateID(globalSessionManager, "opt")
			sess2 := generateID(globalSessionManager, "opt")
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
			globalSessionManager.lock.Lock()
			globalSessionManager.sessions = make(map[string]*Session)
			globalSessionManager.lock.Unlock()
		})
		It("DelSession Succeed", func() {
			mockDBConn.EXPECT().Close().Return(nil)
			s.conn = mockDBConn
			globalSessionManager.sessions[sessionID] = s
			Expect(globalSessionManager.DelSession(sessionID)).Should(BeNil())
		})
		It("DelSession Succeed when conn close fail", func() {
			someErr := errSessionIDNotExists
			mockDBConn.EXPECT().Close().Return(someErr)
			s.conn = mockDBConn
			globalSessionManager.sessions[sessionID] = s
			Expect(globalSessionManager.DelSession(sessionID)).Should(BeNil())
		})
		It("DelSession Failed", func() {
			Expect(globalSessionManager.DelSession(sessionID)).Should(Equal(errSessionIDNotExists))
		})
	})

	Context("Test GetSession func", func() {
		BeforeEach(func() {
			globalSessionManager.sessions = make(map[string]*Session)
		})
		It("GetSession Succeed", func() {
			session := &Session{ID: "sessionid"}
			globalSessionManager.sessions["sessionid"] = session
			returnedSession, ok := globalSessionManager.GetSession("sessionid")
			Expect(returnedSession).Should(Equal(session))
			Expect(ok).Should(BeTrue())
		})

		It("GetSession Failed", func() {
			sess, ok := globalSessionManager.GetSession("sessionid")
			Expect(sess).Should(BeNil())
			Expect(ok).Should(BeFalse())
		})

	})
})
