package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/fileconfig"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniFileSource is corresponding to FileSource in proto
type OmniFileSource struct {
	URI     []string                     `yaml:"uri,omitempty" mapstructure:"uri"`
	EXEC    *OmniExecSource              `yaml:"exec,omitempty" mapstructure:"exec"`
	Content *OmniForeignSourceDataFormat `yaml:"content,omitempty" mapstructure:"content"`
	Meta    *OmniForeignSourceDataFormat `yaml:"meta,omitempty" mapstructure:"meta"`
	Task    *OmniTask                    `yaml:"task,omitempty" mapstructure:"task"`
}

type OmniExecSource struct {
	Command      string `yaml:"command,omitempty" mapstructure:"command"`
	Workdir      string `yaml:"workdir,omitempty" mapstructure:"workdir"`
	StderrAsFail bool   `yaml:"stderr_as_fail,omitempty" mapstructure:"stderr_as_fail"`
}

func (f *OmniFileSource) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileSource check failed") }()
	if nil == f.Content {
		return errContentIsEmpty
	}
	err = f.Content.check()
	if nil != err {
		return err
	}
	if nil != f.Meta {
		err = f.Meta.check()
	}
	return
}

func (f *OmniFileSource) content2Format() shared.SourceDataFormatter {
	if nil == f.Content {
		return nil
	}
	return f.Content.getReal()
}

func (f *OmniFileSource) meta2Format() shared.SourceDataFormatter {
	if nil == f.Meta {
		return nil
	}
	return f.Meta.getReal()
}

func (f *OmniFileSource) toConfigFileSource() (fileconfig.ConfigFileSource, error) {
	var fileconf fileconfig.ConfigFileSource

	if len(f.URI) != 0 {
		fileconf.URL = f.URI[0]
	}
	if f.EXEC != nil && len(f.EXEC.Command) != 0 {
		exec := fileconfig.ConfigExec{
			Command:      f.EXEC.Command,
			Workdir:      f.EXEC.Workdir,
			StderrAsFail: f.EXEC.StderrAsFail,
		}
		fileconf.EXEC = exec
	}
	return fileconf, nil

}

func (f *OmniFileSource) toConfigTask() (fileconfig.ConfigTask, error) {
	var pre, teardown string
	if nil != f.Task {
		pre = f.Task.PrepareStatement
		teardown = f.Task.TeardownStatement
	}

	return fileconfig.ConfigTask{
		PrepareSQL:  pre,
		TeardownSQL: teardown,
	}, nil
}

func (f *OmniFileSource) getFirstURI() string {
	uris := f.URI
	if len(uris) > 0 {
		return uris[0]
	}
	if f.EXEC != nil {
		return f.EXEC.Command
	}
	return ""
}
