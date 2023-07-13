package parse

import (
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniTarget is corresponding to Target in yaml
type OmniTarget struct {
	Gpdb *OmniGPDBTarget `yaml:"gpdb,omitempty" mapstructure:"gpdb"`
	File *OmniFileTarget `yaml:"file,omitempty" mapstructure:"file"`
}

func (ot *OmniTarget) check() (err error) {
	if ot.Gpdb == nil && ot.File == nil {
		err = util.ErrWrap(errNoMemberExists, "target check failed")
		return
	}
	if ot.Gpdb != nil {
		if err = ot.Gpdb.check(); err != nil {
			return err
		}
	}
	if ot.File != nil {
		if err = ot.File.check(); err != nil {
			return err
		}
	}
	return
}

// GetGPDB returns a single gpdb target
func (ot *OmniTarget) GetGPDB() *OmniGPDBTarget {
	return ot.Gpdb
}

// GetTable returns a single gpdb table
func (ot *OmniTarget) GetTable() string {
	return ot.GetGPDB().Tables[0].Table
}

// IsFileTarget returns a single gpdb target
func (ot *OmniTarget) IsFileTarget() bool {
	return ot.File != nil
}
