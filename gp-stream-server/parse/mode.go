package parse

import (
	"github.com/pivotal/gp-stream-server/common/jobconfig/shared"
	"github.com/pivotal/gp-stream-server/utils/util"
)

// OmniMode is corresponding to Mode in proto
type OmniMode struct {
	Insert *OmniInsertMode `yaml:"insert,omitempty" mapstructure:"insert"`
	Update *OmniUpdateMode `yaml:"update,omitempty" mapstructure:"update"`
	Merge  *OmniMergeMode  `yaml:"merge,omitempty" mapstructure:"merge"`
	real   moder           // the real mode, internal use
}

func newDeafultOmniMode() *OmniMode {
	return &OmniMode{Insert: &OmniInsertMode{}}
}

// this function must be called after parsing
func (m *OmniMode) check() (err error) {
	defer func() { err = util.ErrWrap(err, "OmniMode check failed") }()
	count, err := m.checkAtMostOne()
	if nil != err {
		return
	}
	if 0 == count {
		m.Insert = &OmniInsertMode{}
	}
	var real moder
	switch {
	case nil != m.Insert:
		real = m.Insert
	case nil != m.Update:
		real = m.Update
	case nil != m.Merge:
		real = m.Merge
	}
	m.real = real
	return
}

func (m *OmniMode) checkAtMostOne() (count int, err error) {
	if nil != m.Insert {
		count++
	}
	if nil != m.Update {
		count++
	}
	if nil != m.Merge {
		count++
	}
	if count > 1 {
		err = errMoreThanOneMemberExists
	}
	return
}

func (m *OmniMode) getReal() moder {
	return m.real
}

type moder interface {
	getName() string
	getMatchColumns() []string
	getUpdateColumns() []string
	getOrderColumns() []string
	getUpdateCondition() string
	getDeleteCondition() string
}

// OmniInsertMode is corresponding to InsertMode in proto
type OmniInsertMode struct{}

func (i *OmniInsertMode) getName() string {
	return shared.ModeInsert
}

func (i *OmniInsertMode) getMatchColumns() []string {
	return nil
}

func (i *OmniInsertMode) getUpdateColumns() []string {
	return nil
}

func (i *OmniInsertMode) getOrderColumns() []string {
	return nil
}

func (i *OmniInsertMode) getUpdateCondition() string {
	return ""
}

func (i *OmniInsertMode) getDeleteCondition() string {
	return ""
}

// OmniUpdateMode is corresponding to UpdateMode in proto
type OmniUpdateMode struct {
	MatchColumns    []string `yaml:"match_columns,flow,omitempty" mapstructure:"match_columns"`
	UpdateColumns   []string `yaml:"update_columns,flow,omitempty" mapstructure:"update_columns"`
	OrderColumns    []string `yaml:"order_columns,flow,omitempty" mapstructure:"order_columns"`
	UpdateCondition string   `yaml:"update_condition,omitempty" mapstructure:"update_condition"`
}

func (i *OmniUpdateMode) getName() string {
	return shared.ModeUpdate
}

func (u *OmniUpdateMode) getMatchColumns() []string {
	return u.MatchColumns
}

func (u *OmniUpdateMode) getUpdateColumns() []string {
	return u.UpdateColumns
}

func (u *OmniUpdateMode) getOrderColumns() []string {
	return u.OrderColumns
}

func (u *OmniUpdateMode) getUpdateCondition() string {
	return u.UpdateCondition
}

func (u *OmniUpdateMode) getDeleteCondition() string {
	return ""
}

// OmniMergeMode is corresponding to MergeMode in proto
type OmniMergeMode struct {
	MatchColumns    []string `yaml:"match_columns,flow,omitempty" mapstructure:"match_columns"`
	UpdateColumns   []string `yaml:"update_columns,flow,omitempty" mapstructure:"update_columns"`
	OrderColumns    []string `yaml:"order_columns,flow,omitempty" mapstructure:"order_columns"`
	UpdateCondition string   `yaml:"update_condition,omitempty" mapstructure:"update_condition"`
	DeleteCondition string   `yaml:"delete_condition,omitempty" mapstructure:"delete_condition"`
}

func (i *OmniMergeMode) getName() string {
	return shared.ModeMerge
}

func (m *OmniMergeMode) getMatchColumns() []string {
	return m.MatchColumns
}

func (m *OmniMergeMode) getUpdateColumns() []string {
	return m.UpdateColumns
}

func (m *OmniMergeMode) getOrderColumns() []string {
	return m.OrderColumns
}

func (m *OmniMergeMode) getUpdateCondition() string {
	return m.UpdateCondition
}

func (m *OmniMergeMode) getDeleteCondition() string {
	return m.DeleteCondition
}
