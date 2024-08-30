package common

import (
	"crypto/tls"
	"errors"
	"os"
	"path"
	"testing"
	"time"

	. "github.com/onsi/ginkgo"
	"github.com/onsi/ginkgo/extensions/table"
	. "github.com/onsi/gomega"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
)

var T *testing.T

func TestCommon(t *testing.T) {
	T = t
	RegisterFailHandler(Fail)
	RunSpecs(t, "Common Suite")
}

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

		It("Config with TLS version", func() {
			file := path.Join(configPath, "config_tls_version.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.ListenAddress.Certificate.CertFile).To(Equal("../cert/server.crt"))
			Expect(config.ListenAddress.Certificate.KeyFile).To(Equal("../cert/server.key"))
			Expect(config.ListenAddress.Certificate.CAFile).To(Equal("../cert/rootCA.pem"))
			Expect(config.ListenAddress.Certificate.MinTLSVersion).To(Equal("1.2"))
			tlscfg := config.ListenAddress.Certificate.GetTLSConfig()
			Expect(tlscfg.MinVersion).To(Equal(uint16(tls.VersionTLS12)))
		})

		It("Default gpss config", func() {
			config, err := GetConfig("")
			Expect(err).To(BeNil())
			Expect(config.Gpfdist.BindAddress).To(Equal(DefaultGpfdistBindAddress))
			Expect(config.Gpfdist.Host).To(Equal(host))
			Expect(config.KeepAlive).To(BeNil())
		})

		It("Gpss config file only contains reusesTable", func() {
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
			It("getFQDN returns a non empty hostname", func() {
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

		table.DescribeTable("gpss config with monitor", func(configFile string, want string, wantErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if wantErr != nil {
				Expect(err.Error()).To(ContainSubstring(wantErr.Error()))
				return
			}
			got := config.GetPromAddress()
			Expect(want).To(Equal(got))
		},
			table.Entry("valid_config", "with_monitor_port_5001.json", "0.0.0.0:5001", nil),
			table.Entry("valid_config_empty_prometheus", "with_monitor_empty_prometheus.json", "", nil),
			table.Entry("invalid_config", "with_monitor_invalid_listening.json", "", ErrMonitorConfigInvalid),
		)

		table.DescribeTable("gpss config with serverID", func(configFile string, want string, wantErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if wantErr != nil {
				Expect(err).NotTo(BeNil())
				Expect(err.Error()).To(ContainSubstring(wantErr.Error()))
				return
			}
			Expect(err).To(BeNil())
			Expect(config.GetServerID()).To(Equal(want))
		},
			table.Entry("server ID is empty", "gpss_simple_correct.json", "", nil),
			table.Entry("server ID is configured", "with_server_id.json", "12345", nil),
			table.Entry("server ID is invalid", "with_invalid_server_id.json", "", errors.New(GpssConfigErr)),
		)

		table.DescribeTable("gpss config with authentication", func(configFile string, want string, wantErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if wantErr != nil {
				Expect(err.Error()).To(ContainSubstring(wantErr.Error()))
				return
			}
			got := config.GetPromAddress()
			Expect(want).To(Equal(got))
		},
			table.Entry("username is empty", "gpss_with_auth_username_empty.json", "", ErrAuthConfigInvalid),
			table.Entry("password is empty", "gpss_with_auth_pwd_empty.json", "", ErrAuthConfigInvalid),
		)

		It("GetJobFileStoreConfig returns nil if the config is omitted", func() {
			file := path.Join(configPath, "gpss_simple_correct.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			jsConfig := config.GetJobFileStoreConfig()
			Expect(jsConfig).To(BeNil())
		})

		It("GetJobFileStoreConfig returns the right config", func() {
			file := path.Join(configPath, "job_file_store.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			jsConfig := config.GetJobFileStoreConfig()
			Expect(jsConfig).ToNot(BeNil())
			Expect(jsConfig.Directory).To(Equal("/test/path"))
		})

		It("Test external Port", func() {
			config := Config{}
			config.Gpfdist.SetExternlPort(4321)
			port := config.Gpfdist.GetExternlPort()
			Expect(int(port)).To(Equal(4321))

			config.Gpfdist.Host = "localhost"
			config.Gpfdist.Port = 1234

			os.Setenv("KUBERNETES_SERVICE_HOST", "localhost")
			os.Setenv("KUBERNETES_SERVICE_PORT", "1234")

			addr := config.GpfdistAddress()
			Expect(addr).To(Equal("localhost:4321"))
			os.Unsetenv("KUBERNETES_SERVICE_HOST")
			os.Unsetenv("KUBERNETES_SERVICE_PORT")
			addr = config.GpfdistAddress()
			Expect(addr).To(Equal("localhost:1234"))
		})

		It("GetJobFileStoreConfig returns nil if the configs are omitted", func() {
			file := path.Join(configPath, "empty_job_store.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			jsConfig := config.GetJobFileStoreConfig()
			Expect(jsConfig).To(BeNil())
		})

		It("check shadowed password", func() {
			Expect(shared.IsPasswordShadowed("SHADOW:KPXWD6U7VHWGCR7CJF3UZMM3PE")).To(BeTrue())
			Expect(shared.IsPasswordShadowed("123456")).To(BeFalse())
		})

		table.DescribeTable("gpss config with logging", func(configFile string, want string, wantErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if wantErr != nil {
				Expect(err.Error()).To(ContainSubstring(wantErr.Error()))
				return
			}
			blevel, flevel := config.GetBackendLogLevel(), config.GetFrontendLogLevel()
			Expect(blevel).To(Equal(want))
			Expect(flevel).To(Equal(want))
		},
			table.Entry("invalid_config", "with_logging_invalid_level.json", "", gpss.ErrInvalidLogLevel),
			table.Entry("debug_level", "with_logging_debug_level.json", gpss.LogLevelDebug, nil),
			table.Entry("info level", "with_logging_info_level.json", gpss.LogLevelInfo, nil),
			table.Entry("warning level", "with_logging_warning_level.json", gpss.LogLevelWarning, nil),
			table.Entry("warn level", "with_logging_warn_level.json", gpss.LogLevelWarn, nil),
			table.Entry("error level", "with_logging_error_level.json", gpss.LogLevelError, nil),
		)

		It("check keepalive default value", func() {
			file := path.Join(configPath, "gpss_simple_correct.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			kasp, kaep := config.PrepareKeepaliveArgs()
			Expect(kasp.MaxConnectionIdle).To(Equal((time.Duration)(0)))
			Expect(kasp.Time).To(Equal((time.Duration)(0)))
			Expect(kasp.Timeout).To(Equal((time.Duration)(0)))
			Expect(kaep.MinTime).To(Equal((time.Duration)(0)))
			Expect(kaep.PermitWithoutStream).To(BeFalse())
		})
		It("get keepalive parameters from config", func() {
			file := path.Join(configPath, "gpss_keepalive.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			kasp, kaep := config.PrepareKeepaliveArgs()
			Expect(kasp.MaxConnectionIdle).To(Equal(time.Minute))
			Expect(kasp.Time).To(Equal(20 * time.Second))
			Expect(kasp.Timeout).To(Equal(5 * time.Second))
			Expect(kaep.MinTime).To(Equal(5 * time.Second))
			Expect(kaep.PermitWithoutStream).To(BeTrue())
		})
		It("get log splitByJob parameters from config", func() {
			file := path.Join(configPath, "with_logging_split_by_job.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.Logging.SplitByJob).To(Equal(SplitLogOptionStartTime))
			Expect(config.GetSplitLogByJob()).To(Equal(SplitLogOptionStartTime))
		})
		It("get log splitByJob parameters from config, but illegal", func() {
			file := path.Join(configPath, "with_logging_illegal_split_by_job.json")
			_, err := GetConfig(file)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(Equal("only StartTime is supported for Logging.SplitByJob"))
		})
		It("get log rotate parameters from config", func() {
			file := path.Join(configPath, "with_logging_rotate.json")
			config, err := GetConfig(file)
			Expect(err).To(BeNil())
			Expect(config.Logging.Rotate).To(Equal("Daily"))
			Expect(config.GetRotatePolicy()).To(Equal("Daily"))
		})
		It("get log rotate parameters from config, but illegal", func() {
			file := path.Join(configPath, "with_logging_illegal_rotate.json")
			_, err := GetConfig(file)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(Equal("Logging.Rotate illegal, only [Daily] or [Hourly] are supported now"))
		})
		It("get log splitByJob and rotate parameters, but illegal", func() {
			file := path.Join(configPath, "with_logging_both_split_and_rotate.json")
			_, err := GetConfig(file)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(Equal("Logging.SplitByJob and Logging.Rotate cannot be configured at the same time"))
		})
		table.DescribeTable("gpss config with loopaddress", func(ip string, want bool) {
			r := IsLoopbackAddress(ip)
			Expect(r).To(Equal(want))
		},
			table.Entry("127.0.0.1", "127.0.0.1", true),
			table.Entry("127.0.2.1", "127.0.2.1", true),
			table.Entry("255.255.255.0", "255.255.255.0", false),
			table.Entry("::1", "::1", true),
			table.Entry("localhost", "localhost", true),
			table.Entry("192.168.0.1", "192.168.0.1", false),
			table.Entry("realservername.com", "realservername.com", false),
		)

		table.DescribeTable("gpss config with certs shared", func(configFile string, wantCert string, wantKey string, wantCA string, wantErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if wantErr != nil {
				Expect(err.Error()).To(ContainSubstring(wantErr.Error()))
				return
			}
			sslConfig := config.GetDatabaseClientSSLConfig()
			gotCert, gotKey, gotCA := "", "", ""
			if sslConfig != nil {
				gotCert = sslConfig.CertFile
				gotKey = sslConfig.KeyFile
				gotCA = sslConfig.CAFile
			}
			Expect(wantCert).To(Equal(gotCert))
			Expect(wantKey).To(Equal(gotKey))
			Expect(wantCA).To(Equal(gotCA))
		},
			table.Entry("shared is true", "config_shared_certs_true.json", "../cert/server.crt", "../cert/server.key", "../cert/rootCA.pem", nil),
			table.Entry("shared is false", "config_shared_certs_false.json", "", "", "", nil),
			table.Entry("no shared", "config_shared_certs_no_shared.json", "", "", "", nil),
			table.Entry("no certs", "config_shared_certs_no_certs.json", "", "", "", nil),
		)

		table.DescribeTable("gpss config with cluster", func(configFile string, expectCluster *ClusterConfig, expectErr error) {
			file := path.Join(configPath, configFile)
			config, err := GetConfig(file)
			if expectErr != nil {
				Expect(err.Error()).To(ContainSubstring(expectErr.Error()))
				return
			}
			Expect(config.Cluster).To(Equal(expectCluster))
		},
			table.Entry("cluster with all options", "config_cluster_enabled.json",
				&ClusterConfig{
					Id: "dev",
					Etcd: &EtcdConfig{
						Endpoints:   []string{"localhost:2379", "localhost:2380"},
						DialTimeout: 10,
						UserName:    "u",
						Password:    "p",
						Certificate: &SSLConfig{
							CertFile: "/tmp/cert.crt",
							KeyFile:  "/tmp/key.key",
							CAFile:   "/tmp/ca.pem",
						},
					},
				}, nil),
		)
	})
})
