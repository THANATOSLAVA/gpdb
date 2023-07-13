package gpfdist_test

import (
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/gpfdist"
	"time"

	"github.com/golang/mock/gomock"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
)

var _ = Describe("Session", func() {
	var (
		ctrl *gomock.Controller
	)
	BeforeEach(func() {
		ctrl = gomock.NewController(T)
	})

	AfterEach(func() {
		ctrl.Finish()
	})
	Describe("Session", func() {
		It("read session operations", func() {
			session := gpfdist.NewReadSession("key")
			v := flow.NewValve()
			session.SetInput(v)
			v1 := session.GetInput()
			Expect(v).To(Equal(v1))
		})
		It("read session invalid operations 1", func() {
			session := gpfdist.NewReadSession("key")
			v := flow.NewValve()
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(Equal("unsupported operation"))
				}
			}()
			session.SetOutput(v)
		})
		It("read session invalid operations 2", func() {
			session := gpfdist.NewReadSession("key")
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(Equal("unsupported operation"))
				}
			}()
			session.GetOutput()
		})
		It("read session invalid operations 3", func() {
			session := gpfdist.NewReadSession("key")
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(ContainSubstring("unsupported input for read session"))
				}
			}()
			session.SetInput(1)
		})
		It("write session operations", func() {
			session := gpfdist.NewWriteSession("key")
			v := flow.NewValve()
			session.SetOutput(v)
			v1 := session.GetOutput()
			Expect(v).To(Equal(v1))
		})
		It("write session invalid operations 1", func() {
			session := gpfdist.NewWriteSession("key")
			v := flow.NewValve()
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(Equal("unsupported operation"))
				}
			}()
			session.SetInput(v)
		})
		It("write session invalid operations 2", func() {
			session := gpfdist.NewWriteSession("key")
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(Equal("unsupported operation"))
				}
			}()
			session.GetInput()
		})
		It("write session invalid operations 3", func() {
			session := gpfdist.NewWriteSession("key")
			defer func() {
				if r := recover(); r != nil {
					Expect(r.(string)).To(ContainSubstring("unsupported output for write session"))
				}
			}()
			session.SetOutput(1)
		})

		It("Start two gpfdist server on same port, one will fail", func() {
			server1 := gpfdist.NewServer("127.0.0.1:8080")
			server2 := gpfdist.NewServer("127.0.0.1:8080")
			Expect(server1.Start(nil)).To(BeNil())
			time.Sleep(time.Second)
			Expect(server2.Start(nil)).NotTo(BeNil())
			Expect(server1.Stop()).To(BeNil())
			Expect(server2.Stop()).To(BeNil())
		})
	})
})
