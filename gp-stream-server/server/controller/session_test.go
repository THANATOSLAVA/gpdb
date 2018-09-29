package controller

import (
	"fmt"

	"github.com/bouk/monkey"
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
			monkey.UnpatchAll()
			sess1 := generateID(GlobalSessionManager, "opt")
			sess2 := generateID(GlobalSessionManager, "opt")
			Expect(sess1).ShouldNot(Equal(sess2))
		})
	})

	Context("Test DelSession func", func() {
		BeforeEach(func() {
			GlobalSessionManager.sessions = make(map[string]*Session)
		})
		It("DelSession Succeed", func() {
			s := Session{
				ID:   "sessionid",
				conn: mockDBConn,
				task: NewTask(),
			}
			mockDBConn.EXPECT().Close()
			GlobalSessionManager.sessions["sessionid"] = &s
			Expect(GlobalSessionManager.DelSession("sessionid")).Should(BeNil())
		})
		It("DelSession Failed", func() {
			Expect(GlobalSessionManager.DelSession("sessionid")).Should(Equal(fmt.Errorf("sessionID not exists")))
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
