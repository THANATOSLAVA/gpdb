package common

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/util"
	"google.golang.org/grpc/keepalive"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// error messages
const (
	GpssConfigErr              = "Parse gpss config file failed"
	DefaultGpssPort            = int32(5000)
	DefaultClusterInternalPort = int32(5001)
	DefaultGpfdistBindAddress  = "0.0.0.0"
	DefaultGpssHostOnK8s       = "0.0.0.0"
	DefaultGpfdistPort         = int32(8080)
	DefaultReuseTable          = true
	SplitLogOptionStartTime    = "StartTime"
)

var (
	// for shadow password in json
	manyStars = strings.Repeat("*", 10)

	errUnknownTLSVersion = errors.New("Unknown TLS version")
)

// errors
var (
	ErrMonitorConfigInvalid = errors.New("monitor config is invalid, monitor.prometheus.listening can't be empty")
	ErrAuthConfigInvalid    = errors.New("authentication config is invalid, username or password should not be empty")
)

// SSLConfig includes certificate and key for gpss or gpfdist
type SSLConfig struct {
	CertFile       string
	KeyFile        string
	CAFile         string
	MinTLSVersion  string
	DBClientShared bool
}

// NewSSLConfig creates a SSLConfig
func NewSSLConfig(cert, key, ca string, mintls string) *SSLConfig {
	return &SSLConfig{
		CertFile:      cert,
		KeyFile:       key,
		CAFile:        ca,
		MinTLSVersion: mintls,
	}
}

// Verify checks MinTLSVersion is valid
func (sc *SSLConfig) Verify() error {
	if sc == nil {
		return nil
	}
	if sc.MinTLSVersion != "" {
		switch sc.MinTLSVersion {
		case "1.3":
		case "1.2":
		case "1.1":
		case "1.0":
		default:
			return errUnknownTLSVersion
		}
	}
	return nil
}

// GetTLSConfig generates tls.Config for use with golang packages
func (sc *SSLConfig) GetTLSConfig() *tls.Config {
	certificate, err := tls.LoadX509KeyPair(sc.CertFile, sc.KeyFile)
	if err != nil {
		gpss.Glogger.Fatalf("could not load TLS keys: %v", err.Error())
	}
	certPool := x509.NewCertPool()
	ca, err := os.ReadFile(sc.CAFile)
	if err != nil {
		gpss.Glogger.Fatalf("could not read ca file: %v", err.Error())
	}
	if ok := certPool.AppendCertsFromPEM(ca); !ok {
		gpss.Glogger.Fatalf("could not append ca")
	}

	var minVersion uint16
	if sc.MinTLSVersion != "" {
		switch sc.MinTLSVersion {
		case "1.3":
			minVersion = tls.VersionTLS13
		case "1.2":
			minVersion = tls.VersionTLS12
		case "1.1":
			minVersion = tls.VersionTLS11
		case "1.0":
			minVersion = tls.VersionTLS10
		default:
			gpss.Glogger.Fatal(errUnknownTLSVersion)
		}
	}

	return &tls.Config{
		ClientAuth:   tls.NoClientCert,
		Certificates: []tls.Certificate{certificate},
		ClientCAs:    certPool, // For use in server side
		RootCAs:      certPool, // For use in client side
		MinVersion:   minVersion,
	}
}

// ListenConfig includes gpss server listening address and encryption config
type ListenConfig struct {
	Host        string
	Port        int32
	DebugPort   int32
	Certificate *SSLConfig
}

// GpfdistConfig includes gpfdist server listening address and encryption config
type GpfdistConfig struct {
	Host         string
	Port         int32
	externalPort int32 // For gpss on Kubernetes.
	ReuseTables  bool
	Certificate  *SSLConfig
	BindAddress  string
}

// JobFileStoreConfig represents the job file store config.
type JobFileStoreConfig struct {
	Directory string `json:"directory,omitempty"`
}

// JobStoreConfig represents the job store config.
type JobStoreConfig struct {
	File *JobFileStoreConfig `json:"file,omitempty"`
}

// EtcdConfig represents the etcd config
type EtcdConfig struct {
	Endpoints   []string   `json:"endpoints,omitempty"`
	DialTimeout int        `json:"dialTimeout,omitempty"`
	UserName    string     `json:"userName,omitempty"`
	Password    string     `json:"password,omitempty"`
	Certificate *SSLConfig `json:"certificate,omitempty"`
}

func DefaultEtcdConfig() *EtcdConfig {
	return &EtcdConfig{Endpoints: []string{"localhost:2379"}, DialTimeout: 5}
}

// ClusterConfig represents the config about gpss cluster
type ClusterConfig struct {
	Id   string      `json:"id,omitempty"`
	Host string      `json:"host,omitempty"`
	Port int32       `json:"port,omitempty"`
	Etcd *EtcdConfig `json:"etcd,omitempty"`
}

func (c *ClusterConfig) GetPort() int32 {
	if c.Port == 0 {
		return DefaultClusterInternalPort
	}
	return c.Port
}

// GetConfig get config from file content and fill it with default values
func GetConfig(file string) (*Config, error) {
	var (
		content []byte
		c       = NewDefaultConfig()
		err     error
	)
	if file != "" {
		if content, err = os.ReadFile(file); err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}
		if err = json.Unmarshal(content, c); err != nil {
			return nil, util.ErrWrap(err, GpssConfigErr)
		}
	}
	if err = c.Standardize(); err != nil {
		return nil, err
	}
	if err = c.verify(); err != nil {
		return nil, err
	}
	return c, nil
}

// NewConfig returns a config.
func NewConfig() *Config {
	return &Config{}
}

// Config is the structure of gpss config
type Config struct {
	ListenAddress      ListenConfig
	Gpfdist            GpfdistConfig
	Shadow             *Shadow          `json:"shadow,omitempty"`
	Logging            *LoggingConfig   `json:"logging,omitempty"`
	Monitor            *Monitor         `json:"monitor,omitempty"`
	JobStore           *JobStoreConfig  `json:"jobstore,omitempty"`
	ServerID           string           `json:"serverid,omitempty"`
	KeepAlive          *KeepAliveConfig `json:"keepalive,omitempty"`
	Auth               *Authentication  `json:"authentication,omitempty"`
	GRPCMaxRecvMsgSize int              `json:"grpcmaxrecvmsgsize,omitempty"`
	Cluster            *ClusterConfig   `json:"cluster,omitempty"`
}

type Authentication struct {
	Username string
	Password string
}

func (c *Config) verify() (err error) {
	if IsLoopbackAddress(c.ListenAddress.Host) {
		fmt.Printf("warning: gpss is listening on %s\n", c.GrpcAddress())
	}
	if IsLoopbackAddress(c.Gpfdist.BindAddress) {
		fmt.Printf("warning: gpfdist is listening on %s\n", c.GpfdistBindAddress())
	}
	if err = c.ListenAddress.Certificate.Verify(); err != nil {
		return
	}
	if err = c.Gpfdist.Certificate.Verify(); err != nil {
		return
	}
	if err = verifyMonitor(c.Monitor); err != nil {
		return
	}
	if err = verifyLogging(c.Logging); err != nil {
		return
	}
	if err = verifyKeepAlive(c.KeepAlive); err != nil {
		return
	}
	if err = verifyAuth(c.Auth); err != nil {
		return
	}
	return
}

// GrpcAddress returns the GPSS's listen host and port
func (c *Config) GrpcAddress() string {
	return fmt.Sprintf("%s:%v", c.ListenAddress.Host, c.ListenAddress.Port)
}

// GpfdistAddress returns gpfdist's listen address
func (c *Config) GpfdistAddress() string {
	if util.InsideKubernetesCluster() {
		return fmt.Sprintf("%s:%v", c.Gpfdist.Host, c.Gpfdist.GetExternlPort())
	}
	return fmt.Sprintf("%s:%v", c.Gpfdist.Host, c.Gpfdist.Port)
}

// GpfdistBindAddress returns gpfist's bindAddress
func (c *Config) GpfdistBindAddress() string {
	return fmt.Sprintf("%s:%v", c.Gpfdist.BindAddress, c.Gpfdist.Port)
}

// GpfdistUseSSL returns whether gpfidst uses SSL
func (c *Config) GpfdistUseSSL() bool {
	if c.Gpfdist.Certificate == nil {
		return false
	}
	return c.Gpfdist.Certificate.KeyFile != "" && c.Gpfdist.Certificate.CertFile != ""
}

// GpssUseSSL returns whether gpss uses SSL
func (c *Config) GpssUseSSL() bool {
	if c.ListenAddress.Certificate == nil {
		return false
	}
	return c.ListenAddress.Certificate.KeyFile != "" && c.ListenAddress.Certificate.CertFile != ""
}

// ReuseTables returns all tables which are reused
func (c *Config) ReuseTables() bool {
	return c.Gpfdist.ReuseTables
}

// GetShadowKey returns the key in shadow field
func (c *Config) GetShadowKey() string {
	shadow := c.Shadow
	if nil == shadow {
		return ""
	}
	return shadow.GetKey()
}

// GetBackendLogLevel returns log level of backend
func (c *Config) GetBackendLogLevel() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.BackendLevel
}

// GetFrontendLogLevel returns log level of frontend
func (c *Config) GetFrontendLogLevel() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.FrontendLevel
}

// SetLoggingDir set log dir
func (c *Config) SetLoggingDir(dir string) {
	if c.Logging == nil {
		c.Logging = &LoggingConfig{dir: dir}
		return
	}
	c.Logging.dir = dir
}

// GetLoggingDir returns log dir
func (c *Config) GetLoggingDir() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.dir
}

// GetSplitLogByJob returns the level if we should split the log file for each job, and "" if we don't need to split the log
func (c *Config) GetSplitLogByJob() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.SplitByJob
}

// GetRotatePolicy returns rotate policy
func (c *Config) GetRotatePolicy() string {
	if c.Logging == nil {
		return ""
	}
	return c.Logging.Rotate
}

// GetJobFileStoreConfig returns the job store config.
func (c *Config) GetJobFileStoreConfig() *JobFileStoreConfig {
	if c.JobStore != nil {
		return c.JobStore.File
	}
	return nil
}

// GetServerID returns serverID in config
func (c *Config) GetServerID() string {
	return c.ServerID
}

// GetDebugPort returns debug port
func (c *Config) GetDebugPort() int32 {
	return c.ListenAddress.DebugPort
}

// GetListenHost returns listen host
func (c *Config) GetListenHost() string {
	return c.ListenAddress.Host
}

// NewDefaultConfig return a default Config
// this func initializes the options such as ReuseTables(bool) that
// can't be recognized if it is set by user or not(maybe empty),
// so it can't be combined with func Standardize
// the config flow is:
// 1. conf := NewDefaultConfig()
// 2. set conf fields by yourself
// 3. call conf.Standardize() to ensure valid option
func NewDefaultConfig() *Config {
	c := &Config{
		ListenAddress: ListenConfig{
			Port: DefaultGpssPort,
		},
		Gpfdist: GpfdistConfig{
			Port:        DefaultGpfdistPort,
			ReuseTables: DefaultReuseTable,
		},
		Logging: &LoggingConfig{},
	}
	return c
}

// Standardize fill config with default values
// since the config options may be replaced with empty string from file content
// this function is here to ensure options(gpfdist host, bind address) are valid
func (c *Config) Standardize() error {
	var (
		host string
		err  error
	)
	if util.InsideKubernetesCluster() {
		if err = setNetworkOnK8s(c); err != nil {
			return err
		}
	} else if c.Gpfdist.Host == "" {
		if host, err = getFQDN(); err != nil {
			return err
		}
		c.Gpfdist.Host = host
	}
	if c.Gpfdist.BindAddress == "" {
		c.Gpfdist.BindAddress = DefaultGpfdistBindAddress
	}
	if c.Cluster != nil && c.Gpfdist.ReuseTables {
		// if cluster mode is enabled, we can't reuse external tables,
		// because jobs may be scheduled on instance1 now, but be scheduled on instance2 later,
		// when job is rescheduled, the (gpfdist protocol) url of external table is changed too.
		// if user wants to reuse external tables in cluster mode, we should print a warn log
		// to tell user the config is ignored
		fmt.Printf("[WARN] can't reuse tables when cluster mode is enabled, the config will be ignored\n")
		c.Gpfdist.ReuseTables = false
	}
	return nil
}

func setNetworkOnK8s(c *Config) error {
	var (
		k8sClient client.Client
		err       error
		host      string
		port      int32
	)
	if k8sClient, err = BuildK8sClient(); err != nil {
		return err
	}
	if host, port, err = GetExternalEndpoint(k8sClient, 300); err != nil {
		return err
	}
	c.Gpfdist.Host = host
	c.Gpfdist.SetExternlPort(port)
	c.ListenAddress.Host = DefaultGpssHostOnK8s

	return nil
}

// golang os.Hostname() can not get long host name
func getFQDN() (string, error) {
	cmd := exec.Command("/bin/hostname", "-f")
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	if err != nil {
		return "", util.ErrWrap(err, "/bin/hostname -f to get long hostname failed.")
	}
	outPutString := out.String()
	if outPutString == "" {
		return "", errors.New("/bin/hostname -f got an empty hostname")
	}
	fqdn := outPutString[:len(outPutString)-1] //remove EOL
	return fqdn, nil
}

// Shadow has the key for encryption.
type Shadow struct {
	Key *ShadowKey
}

// ShadowKey is the key in Shadow.
type ShadowKey string

// GetKey returns the key value
func (s *Shadow) GetKey() string {
	if nil != s.Key {
		return string(*s.Key)
	}
	return ""
}

// MarshalJSON hides the key field
func (sk *ShadowKey) MarshalJSON() ([]byte, error) {
	type shadowKey ShadowKey
	var star = shadowKey(manyStars)
	return json.Marshal(&star)
}

// LoggingConfig is the config for log.
type LoggingConfig struct {
	BackendLevel  string `json:"backendlevel,omitempty"`
	FrontendLevel string `json:"frontendlevel,omitempty"`
	SplitByJob    string `json:"splitbyjob,omitempty"`
	Rotate        string `json:"rotate,omitempty"`
	dir           string // internal use
}

// verify log level
func verifyLogging(lc *LoggingConfig) error {
	var ok bool
	if "" != lc.BackendLevel {
		lc.BackendLevel, ok = gpss.CheckLogLevel(lc.BackendLevel)
		if !ok {
			return gpss.ErrInvalidLogLevel
		}
	}
	if "" != lc.FrontendLevel {
		lc.FrontendLevel, ok = gpss.CheckLogLevel(lc.FrontendLevel)
		if !ok {
			return gpss.ErrInvalidLogLevel
		}
	}
	if lc.SplitByJob != "" && lc.SplitByJob != SplitLogOptionStartTime {
		return errors.New("only StartTime is supported for Logging.SplitByJob")
	}
	if lc.Rotate != "" && lc.Rotate != "Daily" && lc.Rotate != "Hourly" {
		return errors.New("Logging.Rotate illegal, only [Daily] or [Hourly] are supported now")
	}
	if lc.SplitByJob != "" && lc.Rotate != "" {
		return errors.New("Logging.SplitByJob and Logging.Rotate cannot be configured at the same time")
	}
	return nil
}

func verifyMonitor(m *Monitor) error {
	switch {
	case nil == m:
	case nil == m.Prom:
	case "" == m.Prom.Listening:
		return ErrMonitorConfigInvalid
	}
	return nil
}

func verifyAuth(auth *Authentication) error {
	if auth != nil {
		if auth.Username == "" || auth.Password == "" {
			return ErrAuthConfigInvalid
		}
	}
	return nil
}

func IsLoopbackAddress(ip string) bool {
	if ipAddress := net.ParseIP(ip); ipAddress != nil {
		return ipAddress.IsLoopback()
	}

	if strings.ToLower(ip) == "localhost" {
		return true
	}

	return false
}

// Monitor contains prometheus param
type Monitor struct {
	Prom *Prom `json:"prometheus,omitempty"`
}

// Prom represents prometheus config
type Prom struct {
	Listening string `json:"listening,omitempty"`
}

// GetPromAddress return the prom address.
func (c *Config) GetPromAddress() string {
	if nil == c.Monitor {
		return ""
	}
	if nil == c.Monitor.Prom {
		return ""
	}
	return c.Monitor.Prom.Listening
}

// KeepAliveConfig is the config for gRPC keepalive.
type KeepAliveConfig struct {
	MaxConnectionIdle   string `json:"maxconnectionidle,omitempty"`
	Time                string `json:"time,omitempty"`
	Timeout             string `json:"timeout,omitempty"`
	MinTime             string `json:"mintime,omitempty"`
	PermitWithoutStream bool   `json:"permitwithoutstream,omitempty"`
	maxIdleTime         time.Duration
	minTime             time.Duration
	kpTime              time.Duration
	kpTimeout           time.Duration
}

func parseDuration(duration string) (td time.Duration, err error) {
	if duration == "" {
		return
	}
	d := util.NewDuration(duration)
	if err = d.ValidateAndParse(); err != nil {
		return
	}
	return d.GetDurationTime(), nil
}

func verifyKeepAlive(kac *KeepAliveConfig) (err error) {
	if kac == nil {
		return
	}

	kac.maxIdleTime, err = parseDuration(kac.MaxConnectionIdle)
	if err != nil {
		return
	}
	kac.minTime, err = parseDuration(kac.MinTime)
	if err != nil {
		return
	}
	kac.kpTime, err = parseDuration(kac.Time)
	if err != nil {
		return
	}
	kac.kpTimeout, err = parseDuration(kac.Timeout)
	return
}

func (c *Config) GetMaxIdleTime() time.Duration {
	if c.KeepAlive == nil {
		return 0
	}
	return c.KeepAlive.maxIdleTime
}

func (c *Config) GetMinTime() time.Duration {
	if c.KeepAlive == nil {
		return 0
	}
	return c.KeepAlive.minTime
}

func (c *Config) GetKeepaliveTime() time.Duration {
	if c.KeepAlive == nil {
		return 0
	}
	return c.KeepAlive.kpTime
}

func (c *Config) GetKeepaliveTimeout() time.Duration {
	if c.KeepAlive == nil {
		return 0
	}
	return c.KeepAlive.kpTimeout
}

func (c *Config) GetPermitWithoutStream() bool {
	if c.KeepAlive == nil {
		return false
	}
	return c.KeepAlive.PermitWithoutStream
}

func (c *Config) PrepareKeepaliveArgs() (keepalive.ServerParameters, keepalive.EnforcementPolicy) {
	kasp := keepalive.ServerParameters{
		MaxConnectionIdle: c.GetMaxIdleTime(),
		Time:              c.GetKeepaliveTime(),
		Timeout:           c.GetKeepaliveTimeout(),
	}
	kaep := keepalive.EnforcementPolicy{
		MinTime:             c.GetMinTime(),
		PermitWithoutStream: c.GetPermitWithoutStream(),
	}
	return kasp, kaep
}

func (c *Config) GetDatabaseClientSSLConfig() *SSLConfig {
	if c == nil {
		return nil
	}
	certificate := c.Gpfdist.Certificate
	if certificate == nil || !certificate.DBClientShared {
		return nil
	}
	return certificate
}

func (c *GpfdistConfig) SetExternlPort(port int32) {
	c.externalPort = port
}

func (c *GpfdistConfig) GetExternlPort() int32 {
	return c.externalPort
}
