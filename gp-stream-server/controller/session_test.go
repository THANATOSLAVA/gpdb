package controller

import (
	"fmt"

	"github.com/bouk/monkey"
	gomock "github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpss/controller/db"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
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
			sess1 := generateID(&manager, "opt")
			sess2 := generateID(&manager, "opt")
			Expect(sess1).ShouldNot(Equal(sess2))
		})
	})

	Context("Test DelSession func", func() {
		BeforeEach(func() {
			manager.sessions = make(map[string]*Session)
		})
		It("DelSession Succeed", func() {

			statusChannel := make(chan error)
			s := Session{
				ID:            "sessionid",
				conn:          mockDBConn,
				StatusChannel: statusChannel,
			}
			mockDBConn.EXPECT().Close()
			manager.sessions["sessionid"] = &s
			Expect(GetSessionManager().DelSession("sessionid")).Should(BeNil())
		})
		It("DelSession Failed", func() {
			Expect(GetSessionManager().DelSession("sessionid")).Should(Equal(fmt.Errorf("sessionID not exists")))
		})
	})
	Context("Test GetSession func", func() {
		BeforeEach(func() {
			manager.sessions = make(map[string]*Session)
		})
		It("GetSession Succeed", func() {
			manager.sessions["sessionid"] = &Session{ID: "sessionid"}
			sess, ok := GetSessionManager().GetSession("sessionid")
			Expect(sess).Should(Equal(&Session{ID: "sessionid"}))
			Expect(ok).Should(BeTrue())
		})

		It("GetSession Failed", func() {
			sess, ok := GetSessionManager().GetSession("sessionid")
			Expect(sess).Should(BeNil())
			Expect(ok).Should(BeFalse())
		})

	})
})
