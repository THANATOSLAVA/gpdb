package controller

import (
	"database/sql"
	"fmt"
	"reflect"

	"github.com/bouk/monkey"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("Session", func() {
	Context("Test generateID func", func() {
		It("Test session ids are different when do generate every time ", func() {
			monkey.UnpatchAll()
			sess1 := generateID(&manager, "opt")
			sess2 := generateID(&manager, "opt")
			Expect(sess1).ShouldNot(Equal(sess2))
		})
	})

	Context("Test NewSession func", func() {
		BeforeEach(func() {
			manager.sessions = make(map[string]*Session)
			monkey.Patch(generateID, func(_ *defaultManager, _ string) string {
				return "sessionid"
			})

		})
		AfterEach(func() {
			monkey.UnpatchAll()
		})
		//succeed
		It("NewSession Succeed", func() {
			monkey.Patch(sql.Open, func(_, _ string) (*sql.DB, error) {
				return &sql.DB{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Ping", func(_ *sql.DB) error {
				return nil
			})
			id, err := GetSessionManager().NewSession("opt")
			Expect(id).Should(Equal("sessionid"))
			Expect(err).Should(BeNil())
		})
		It("NewSession Failed due to id existence", func() {
			manager.sessions["sessionid"] = &Session{}
			id, err := GetSessionManager().NewSession("opt")
			Expect(id).Should(BeEmpty())
			Expect(err).ShouldNot(BeNil())

		})
		It("NewSession Failed due to sql.Open err", func() {
			monkey.Patch(sql.Open, func(_, _ string) (*sql.DB, error) {
				return nil, fmt.Errorf("open err")
			})
			id, err := GetSessionManager().NewSession("opt")
			Expect(id).Should(BeEmpty())
			Expect(err).Should(Equal(fmt.Errorf("open err")))

		})
		It("NewSession Failed due to DB.Ping err", func() {
			monkey.Patch(sql.Open, func(_, _ string) (*sql.DB, error) {
				return &sql.DB{}, nil
			})
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Ping", func(_ *sql.DB) error {
				return fmt.Errorf("ping err")
			})
			id, err := GetSessionManager().NewSession("opt")
			Expect(id).Should(BeEmpty())
			Expect(err).Should(Equal(fmt.Errorf("ping err")))
		})
	})
	Context("Test DelSession func", func() {
		BeforeEach(func() {
			manager.sessions = make(map[string]*Session)
		})
		It("DelSession Succeed", func() {
			monkey.PatchInstanceMethod(reflect.TypeOf(&sql.DB{}), "Close", func(_ *sql.DB) error {
				return nil
			})
			defer monkey.UnpatchAll()
			statusChannel := make(chan error)
			manager.sessions["sessionid"] = &Session{ID: "sessionid", DB: &sql.DB{}, StatusChannel: statusChannel}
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
