// Package gpss is the root package of greenplum stream server.
//
// This package provides specifications, interfaces, and the global consts or variables.
// Any subpackages could import this package, but not vice versa.
// Any business logics should not be implemented in this package.
// The functions should be global or something related to the type defined in the package.
// Most interfaces should use context.Context as the first argument in its functions.
package gpss

import (
	"context"
	"os"
)

// Program names
const (
	ProgramNameGpss                  = "gpss"
	ProgramNameGpsscli               = "gpsscli"
	ProgramNameGpkafka               = "gpkafka"
	ProgramNameGpssTest              = "gpss_test"
	ProgramNameGpssE2e               = "gpss_e2e"
	ProgramNameGpkafkaE2e            = "gpkafka_e2e"
	ProgramNameGpkafkaLoad           = "kafkaload_e2e"
	ProgramNameGpssConfigTest        = "gpss_config_test"
	ProgramNameKafkaloadTest         = "kafkaload_test"
	ProgramNameThrottleFlowTest      = "throttle_flow_test"
	ProgramNameEngineTest            = "engine_test"
	ProgramNameExttableTest          = "exttable_test"
	ProgramNameGpfdistTest           = "gpfdist_test"
	ProgramNameLogServiceTest        = "log_service_test"
	ProgramNameJobCollectServiceTest = "job_collect_service_test"
	ProgramNameJobStoreTest          = "jobstore_test"
	ProgramNameJob                   = "job_test"
	ProgramNameFlow                  = "flow_test"
	ProgramNameKafkaJob              = "kafka_job_test"
	ProgramNameDBOperationTest       = "db_operation_test"
	ProgramNameListener              = "listener_test"
	ProgramNamePluginTest            = "plugin_test"
	ProgramNameExecutorTest          = "executor_test"
	ProgramNameClusterTest           = "cluster_test"
	ProgramNameFormatTest            = "format_test"
)

// date format
const (
	DateFormat             = "20060102"
	DateTimeFormat         = "20060102 15:04:05"
	DateTimeStampFormat    = "20060102 15:04:05.00000"
	DateTimeStampForLogger = "06-01-02_150405.000"
	DBTimeFormat           = "2006-01-02 15:04:05.999-07"
)

const (
	EnvDaemon = "GPSS_DAEMON"
)

// IntelligenceService encrypts and decrypts using key
type IntelligenceService interface {
	Encrypt(ctx context.Context, keyAndText *KeyText) (ciphertext string, err error)
	Decrypt(ctx context.Context, keyAndCiphertext *KeyText) (text string, err error)
}

// NewKeyText return an KeyText instance.
func NewKeyText(key, text string) *KeyText {
	return &KeyText{
		key:  key,
		text: text,
	}
}

// KeyText is the key and text/ciphertext for encryption or decryption.
type KeyText struct {
	key  string
	text string
}

// GetKey returns the key
func (kt *KeyText) GetKey() string {
	return kt.key
}

// GetText returns the text
func (kt *KeyText) GetText() string {
	return kt.text
}

func RunAsDaemon() bool {
	v, ok := os.LookupEnv(EnvDaemon)
	return ok && v == "true"
}
