package parse

import "github.com/pivotal/gp-stream-server/utils/util"

// OmniFileTarget is corresponding to file Target
type OmniFileTarget struct {
	Url      string                       `yaml:"url,omitempty" mapstructure:"url"`
	Truncate bool                         `yaml:"truncate,omitempty" mapstructure:"truncate"`
	Content  *OmniForeignTargetDataFormat `yaml:"content,omitempty" mapstructure:"content"`
}

func (target *OmniFileTarget) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniFileTarget check failed") }()
	if target.Content == nil {
		return errContentIsEmpty
	}
	err = target.Content.check()
	if err != nil {
		return err
	}
	return
}
