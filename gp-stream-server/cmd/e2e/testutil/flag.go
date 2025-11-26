package testutil

import (
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
)

const (
	flagIdentifier       = "--"
	flagTestCoverprofile = "test.coverprofile"
	defaultCoverFile     = "/tmp/cover.profile"
)

// Flager is an interface represents command flags or arguments
type Flager interface {
	// Strings return all the agruments and flags for a command
	Strings() []string
}

// emptyFlag is a start to assemble flags
type emptyFlag string

// EmptyFlag return an empty flag implementation
func EmptyFlag() Flager {
	v := emptyFlag("")
	return &v
}

// Strings is empty
func (e *emptyFlag) Strings() []string {
	return nil
}

// Flag implements the flager
type Flag struct {
	// pre is the pre flag
	pre Flager
	// name is the flag anme
	name string
	// value is the value for the flag if exists
	value string
}

// Strings combines the pre Flager, predix Flager and current flager
func (f *Flag) Strings() []string {
	var result []string
	if "" != f.name {
		result = append(result, flagIdentifier+f.name)
	}
	if "" != f.value {
		result = append(result, f.value)
	}
	return append(f.pre.Strings(), result...)
}

func newFlag(pre Flager, name fmt.Stringer, value string) *Flag {
	return &Flag{
		pre:   pre,
		name:  name.String(),
		value: value,
	}
}

// WithArgument  return flag with specified argument
func WithArgument(pre Flager, argument string) *Flag {
	return &Flag{
		pre:   pre,
		name:  "",
		value: argument,
	}
}

// WithVerbose return flag with verbose
func WithVerbose(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameVerbose, "")
}

// WithLogDir return flag with log dir
func WithLogDir(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameLogDir, value)
}

// WithDebugPort return debug flag with value
func WithDebugPort(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameDebugPort, value)
}

// WithGpssHost return flag gpss host
func WithGpssHost(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameGpssHost, value)
}

// WithGpssPort return flag gpss port
func WithGpssPort(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameGpssPort, value)
}

// WithJobName return flag job name
func WithJobName(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameJobName, value)
}

// WithJobIDOnly return flag job id only
func WithJobIDOnly(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameJobIDOnly, "")
}

// WithSkipExplain return flag skit explain
func WithSkipExplain(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameSkipExplain, "")
}

// WithQeof return flag quit at eof
func WithQeof(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameQeof, "")
}

// WithForceResetEarliest return flag force reset earliest
func WithForceResetEarliest(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameForceResetEarliest, "")
}

// WithForceResetLatest return flag force reset latest
func WithForceResetLatest(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameForceResetLatest, "")
}

// WithForceResetTimestamp return flag force reset timestamp
func WithForceResetTimestamp(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameForceResetTimestamp, value)
}

// WithPartition return flag partition
func WithPartition(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNamePartition, "")
}

// WithGpfdistHost return flag gpfdist host
func WithGpfdistHost(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameGpfdistHost, value)
}

// WithGpfdistPort return flag gpfdist port
func WithGpfdistPort(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameGpfdistPort, value)
}

// WithForce return flag force load
func WithForce(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameForce, "")
}

// WithConfig return flag config
func WithConfig(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameConfig, value)
}

// WithAll return flag all
func WithAll(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameAll, "")
}

// WithShow return flag show
func WithShow(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameShow, "")
}

// WithCsvLog return flag csv-log
func WithCsvLog(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameCSVLog, "")
}

// WithIncludeErrorProcess return flag include-error-process
func WithIncludeErrorProcess(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameIncludeErrorProcess, "")
}

// WithShow return flag color
func WithColor(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameColor, "")
}

// WithNoCheckCA return flag no-check-ca
func WithNoCheckCA(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameNoCheckCA, "")
}

// WithProperty return flag no-check-ca
func WithProperty(pre Flager, pair string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameProperty, pair)
}

// WithGpssArgsPrefix return a flager implementation with gpss args prefix of every flag or argument.
func WithGpssArgsPrefix(base Flager) *gpssArgsPrefix {
	return newGpssArgsPrefix(base)
}

// WithClearJobStore returns a flag implementation with '--clear-job-store' argument.
func WithClearJobStore(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameClearJobStore, "")
}

// WithEditInPlace returns flag edit-in-place.
func WithEditInPlace(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameEditInPlace, "")
}

// WithVersion returns flag version.
func WithVersion(pre Flager) *Flag {
	return newFlag(pre, cmdcommon.FlagNameVersion, "")
}

// WithUseName return user name for gpss client authentication
func WithUserName(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNameUserName, value)
}

// WithPassword return password for gpss client authentication
func WithPassword(pre Flager, value string) *Flag {
	return newFlag(pre, cmdcommon.FlagNamePassword, value)
}

func newGpssArgsPrefix(flag Flager) *gpssArgsPrefix {
	return &gpssArgsPrefix{
		flag:   flag,
		prefix: flagIdentifier + cmdcommon.TestFlagGpss,
	}
}

type gpssArgsPrefix struct {
	flag   Flager
	prefix string
}

// Strings add a gpss args prefix to every element of flag.Strings()
func (g *gpssArgsPrefix) Strings() []string {
	flags := g.flag.Strings()
	var buf = make([]string, 2*len(flags))
	for i, flag := range flags {
		buf[2*i] = g.prefix
		buf[2*i+1] = flag
	}
	return buf
}

// WithTestCoverprofile return flag with test coverprofile for test
// this function should be used after the WithGpssArgsPrefix() because this flag is for the test binary
// and not part of gpss binary.
func WithTestCoverprofile(pre Flager, absoluteCoverFilePath string) *Flag {
	if "" == absoluteCoverFilePath {
		absoluteCoverFilePath = defaultCoverFile
	}
	return &Flag{
		pre:   pre,
		name:  flagTestCoverprofile,
		value: absoluteCoverFilePath,
	}
}

// CombineFlagers combine flagers to one
func CombineFlagers(fs ...Flager) *combinedFlag {
	return &combinedFlag{
		fs: fs,
	}
}

type combinedFlag struct {
	fs []Flager
}

func (cf *combinedFlag) Strings() (result []string) {
	for _, f := range cf.fs {
		result = append(result, f.Strings()...)
	}
	return
}
