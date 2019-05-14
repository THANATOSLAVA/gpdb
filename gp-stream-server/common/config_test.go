package common_test

import (
	"path"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	. "github.com/onsi/gomega"
	"github.com/pivotal/gp-stream-server/common"
)

func TestCommon(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Common Suite")
}

var _ = BeforeSuite(func() {
	gplog.InitializeLogging("gpss_config_test", "")
})

const configPath = "test_config_files"

var _ = Describe("Gpss config test", func() {
	It("Gpfdist host and bind address are both configured in config file", func() {
		file := path.Join(configPath, "config_with_host_bind_address.json")
		config := common.GetConfig(file)
		Expect(config.Gpfdist.BindAddress).To(Equal("127.0.0.1"))
		Expect(config.Gpfdist.Host).To(Equal("gpss"))
		Expect(config.Gpfdist.ReuseTables).To(Equal(true))
	})

	It("Both gpfdist host and bind address are not configured in config file", func() {
		file := path.Join(configPath, "config_no_host_bind_address.json")
		config := common.GetConfig(file)
		Expect(config.Gpfdist.BindAddress).To(Equal("0.0.0.0"))
		Expect(config.Gpfdist.Host).To(Equal(common.GetFQDN()))
	})

	It("Both gpfdist host and bind address are empty", func() {
		file := path.Join(configPath, "config_empty_host_bind_address.json")
		config := common.GetConfig(file)
		Expect(config.Gpfdist.BindAddress).To(Equal("0.0.0.0"))
		Expect(config.Gpfdist.Host).To(Equal(common.GetFQDN()))
	})

	It("Default gpss config", func() {
		config := common.GetConfig("")
		Expect(config.Gpfdist.BindAddress).To(Equal("0.0.0.0"))
		Expect(config.Gpfdist.Host).To(Equal(common.GetFQDN()))
	})

	It("Gpss config file only contains resuesTable", func() {
		file := path.Join(configPath, "only_reuse_table.json")
		config := common.GetConfig(file)
		Expect(config.ListenAddress.Port).To(Equal(int32(5000)))
		Expect(config.Gpfdist.Port).To(Equal(int32(8080)))
		Expect(config.Gpfdist.BindAddress).To(Equal("0.0.0.0"))
		Expect(config.Gpfdist.Host).To(Equal(common.GetFQDN()))
	})
})
