package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/s3config"
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
	"strings"
)

// OmniS3Source is corresponding to S3Source in proto
type OmniS3Source struct {
	URI     []string                     `yaml:"uri,omitempty" mapstructure:"uri"`
	Content *OmniForeignSourceDataFormat `yaml:"content,omitempty" mapstructure:"content"`
	S3Param *s3config.S3Param            `yaml:"s3param,omitempty" mapstructure:"s3param"`
	Task    *OmniTask                    `yaml:"task,omitempty" mapstructure:"task"`
}

// GetSection Get section from URI :("s3://xxxx/xxx section=ddddd/ddd ") then return "ddddd/ddd"
func (f *OmniS3Source) GetSection() string {
	section := "default"
	URI := f.getFirstURI()
	if start := strings.Index(URI, "section="); start != -1 {
		start += len("section=")
		URI = URI[start:]
		end := strings.Index(URI, " ")
		if end != -1 {
			section = URI[:end]
		} else {
			section = URI
		}
	}
	if section == "" {
		return "default"
	}
	return section
}

func (f *OmniS3Source) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniS3Source check failed") }()
	if nil == f.Content {
		return errContentIsEmpty
	}
	err = f.Content.check()
	if nil != err {
		return err
	}

	section := f.GetSection()
	err = f.S3Param.Check(section)
	if nil != err {
		return err
	}
	return
}

func (f *OmniS3Source) content2Format() shared.SourceDataFormatter {
	if nil == f.Content {
		return nil
	}
	return f.Content.getReal()
}

func (f *OmniS3Source) toConfigS3Task() (s3config.ConfigS3Task, error) {
	var pre, teardown string
	if nil != f.Task {
		pre = f.Task.PrepareStatement
		teardown = f.Task.TeardownStatement
	}

	return s3config.ConfigS3Task{
		PrepareStatement:  pre,
		TeardownStatement: teardown,
	}, nil
}

func (f *OmniS3Source) toConfigS3Source() (s3config.ConfigS3Source, error) {
	return s3config.ConfigS3Source{
		URL:     f.getFirstURI(),
		S3Param: f.S3Param,
	}, nil
}

func (f *OmniS3Source) getFirstURI() string {
	uris := f.URI
	if 0 == len(uris) {
		return ""
	}
	return uris[0]
}
