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
	DefaultClusterStartTimeout    = 600
	EtcHostsFilepath              = "/etc/hosts"
	GpctlInitCleanupFile          = "gpctl_init_cleanup.txt"
	GpctlInitMirrorsCleanupFile   = "gpctl_init_mirrors_cleanup.txt"
	ReplicationSlotName           = "internal_wal_replication_slot"
	DefaultPostgresLogDir         = "pg_log" // GPDB6 uses pg_log; GPDB7 uses log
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
	RecoveryRewindAppname         = "__gprecoverseg_pg_rewind__"
	PostmasterPidFile             = "postmaster.pid"
)

// greenplum specific constants
const (
	GPDBMajorVersion      = 6
	GPDBBaseHomeEnv       = "GREENPLUM_BASE_HOME"
	GPDBUtilsDirName      = "utilities"
	GPDBConfigDirName     = "config"
	GPDBDefaultLogDirPath = "gpAdminLogs"
)

// gp_segment_configuration specific constants
const (
	RolePrimary = "p"
	RoleMirror  = "m"
	StatusUp    = "u"
	StatusDown  = "d"
)

// Catalog tables
const (
	GpSegmentConfiguration = "gp_segment_configuration"
)

// Error Messages
const (
	CleanOutputMsg = "cluster cleanup file not found, nothing to clean"
)

// pg_ctl stop specific constant
const StopModeFast = "fast"

// state file names
const (
	GpserviceTaskStateFile      = "gpservice_task"
	GpctlDeleteMirrorsStateFile = "gpctl_delete_mirrors"
)

// MirrorDeleteCleanOutputMsg is returned by CleanDeleteMirrors when there is nothing to clean.
const MirrorDeleteCleanOutputMsg = "no previous delete mirrors operation found, nothing to clean"

// DefaultDeleteMirrorsSegmentBatchSize is the default number of mirror segments deleted
// concurrently per agent host during gpctl delete mirrors.
const DefaultDeleteMirrorsSegmentBatchSize = 16

// DefaultDeleteMirrorsDirectoryTimeoutSeconds is the default per-directory deletion timeout (2 hours).
const DefaultDeleteMirrorsDirectoryTimeoutSeconds = 7200

// DefaultStopTimeout is the per-segment pg_ctl stop timeout in seconds.
// Matches the legacy SEGMENT_STOP_TIMEOUT_DEFAULT (120s).
const DefaultStopTimeout = 120
