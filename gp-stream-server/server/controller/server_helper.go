package controller

import gpss "github.com/pivotal/gp-stream-server"

// ServerHelper is a wrapper for various gpss server function.
// Created for easier mock. Could be removed after refactoring engine interface.
type ServerHelper interface {
	AsyncExec(task *LoadTask)
}

// NewServerHelper creates a ServerHelper instance
func NewServerHelper() *ServerHelperImpl {
	return &ServerHelperImpl{}
}

// ServerHelperImpl implements ServerHelper, a wrapper for various gpss server function
type ServerHelperImpl struct {
}

// AsyncExec starts load engine execute in go routine
func (helper *ServerHelperImpl) AsyncExec(task *LoadTask) {

	go func() {
		var err error
		engine := task.loadEngine
		if err := task.StartQuery(); err != nil {
			gpss.Glogger.Errorf("execInsert start err: %v", err)
			return
		}

		defer func() {
			task.EndQuery(err)
		}()

		err = engine.Begin()
		if err != nil {
			gpss.Glogger.Errorf("execInsert Begin() err: %v", err)
			return
		}
		result, err := engine.Execute()
		if task.QueryAborted() || err != nil {
			_ = engine.Rollback()
		} else {
			err = engine.Commit()
			if err != nil {
				gpss.Glogger.Errorf("execInsert Commit() err: %v", err)
				return
			}
			task.affectedRows = result
			err = execPrePostSQL(task.postSQL, engine.GetConnection())
		}
		if err != nil {
			gpss.Glogger.Errorf("execInsert end err: %v", err)
		}
	}()
}
