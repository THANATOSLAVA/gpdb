package constants

import "time"

// gpservice configuration specific constants
const (
	DefaultHubPort     = 4242
	DefaultAgentPort   = 8000
	DefaultServiceName = "gpservice6"
	ConfigFileName     = "gpservice.conf"
	PlatformDarwin     = "darwin"
	PlatformLinux      = "linux"
	DefaultGpCtlName   = "gpctl"
	DefaultUtilityName = "gpservice"
)

const (
	ShellPath                     = "/bin/bash"
	GpSSH                         = "gpssh"
	MaxRetries                    = 10
	DefaultQdMaxConnect           = 150
	QeConnectFactor               = 3
	DefaultBuffer                 = "128000kB"
	OsOpenFiles                   = 65535
	DefaultDatabase               = "template1"
	DefaultEncoding               = "UTF-8"
	EtcHostsFilepath              = "/etc/hosts"
	GpctlInitCleanupFile          = "gpctl_init_cleanup.txt"
	ReplicationSlotName           = "internal_wal_replication_slot"
	DefaultStartTimeout           = 600
	DefaultPostgresLogDir         = "log"
	GroupMirroring                = "group"
	SpreadMirroring               = "spread"
	DefaultSegName                = "gpseg"
	DefaultSuperuserPasswd        = "gparray"
	UserInputWaitDurtion          = 30
	CheckInterruptFrequency       = 500 * time.Millisecond
	LockDirPidFileName            = "pid"
	HostTimeSyncThreshold         = 600
	TaskConfigFileName            = "gpservice_task_configuration.yaml"
	TaskEnvironmentConfigFileName = "gpservice_task_environment.env"
)

// greenplum specific constants
const (
	GPDBMajorVersion      = 6
	GPDBBaseHomeEnv       = "GREENPLUM_BASE_HOME"
	GPDBUtilsDirName      = "utilities"
	GPDBDefaultLogDirPath = "gpAdminlogs"
	GPDBConfigDirName     = "config"
)

// gp_segment_configuration specific constants
const (
	RolePrimary = "p"
	RoleMirror  = "m"
)

// Catalog tables
const (
	GpSegmentConfiguration = "gp_segment_configuration"
)

// Error Messages
const (
	CleanOutputMsg = "Cluster cleanup file not found, nothing to clean"
)

// state file names
const GpserviceTaskStateFile = "gpservice_task"
