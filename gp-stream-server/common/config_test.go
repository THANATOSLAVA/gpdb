package common

import (
	"path"
	"testing"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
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
	Describe("getFQDN test", func() {
		It("getFQDN successfully", func() {
			hostname, err := getFQDN()
			Expect(err).To(BeNil())
			Expect(len(hostname) > 0).To(BeTrue())
		})
	})
	Describe("GetConfig test", func() {
		host, _ := getFQDN()
		It("Gpfdist host and bind address are both configured in config file", func() {
			file := path.Join(configPath, "config_with_host_bind_address.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.Gpfdist.BindAddress).To(Equal("127.0.0.1"))
			Expect(config.Gpfdist.Host).To(Equal("gpss"))
			Expect(config.Gpfdist.ReuseTables).To(Equal(true))
		})

		It("Both gpfdist host and bind address are not configured in config file", func() {
			file := path.Join(configPath, "config_no_host_bind_address.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.Gpfdist.BindAddress).To(Equal(DefaultGpfdistBindAddress))
			Expect(config.Gpfdist.Host).To(Equal(host))
		})

		It("Both gpfdist host and bind address are empty", func() {
			file := path.Join(configPath, "config_empty_host_bind_address.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.Gpfdist.BindAddress).To(Equal(DefaultGpfdistBindAddress))
			Expect(config.Gpfdist.Host).To(Equal(host))
		})

		It("Default gpss config", func() {
			config, err := GetConfig("")
			Expect(err).To(BeNil())
			Expect(config.Gpfdist.BindAddress).To(Equal(DefaultGpfdistBindAddress))
			Expect(config.Gpfdist.Host).To(Equal(host))
		})

		It("Gpss config file only contains resuesTable", func() {
			file := path.Join(configPath, "only_reuse_table.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.ListenAddress.Port).To(Equal(DefaultGpssPort))
			Expect(config.Gpfdist.Port).To(Equal(DefaultGpfdistPort))
			Expect(config.Gpfdist.BindAddress).To(Equal(DefaultGpfdistBindAddress))
			Expect(config.Gpfdist.Host).To(Equal(host))
		})

		It("Config file name is invalid", func() {
			file := path.Join(configPath, "xx.json")
			_, err := GetConfig(file)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(GpssConfigErr))
		})

		It("Config file's content is invalid", func() {
			file := path.Join(configPath, "invalid_config.json")
			_, err := GetConfig(file)
			Expect(err).NotTo(BeNil())
			Expect(err.Error()).To(ContainSubstring(GpssConfigErr))
		})

		Describe("func getFQDN test", func() {
			It("getFQDN returns a non empty hostaname", func() {
				hostname, err := getFQDN()
				Expect(err).To(BeNil())
				Expect(len(hostname)).NotTo(BeZero())
			})
			//TODO: test getFQDN failed
		})

		table.DescribeTable("gpss config with shadow", func(configFile string, want string) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			if "" == want {
				exits := (config.Shadow == nil || config.Shadow.GetKey() == "")
				Expect(exits).To(BeTrue())
			} else {
				Expect(config.Shadow.GetKey()).To(Equal(want))
			}
		},
			table.Entry("simple correct", "with_shadow.json", "long live friendship"),
			table.Entry("without key inside shadow", "with_shadow_without_key.json", ""),
			table.Entry("without key inside shadow", "with_shadow_key_is_empty.json", ""),
		)
	})

})
