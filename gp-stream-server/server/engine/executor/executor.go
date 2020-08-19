package executor

import (
	"database/sql"
)

// Mapping is map for column name to expression
type Mapping map[string]string

// Append add simple column names to the map
func (m Mapping) Append(names []string) {
	for _, name := range names {
		if _, ok := m[name]; !ok {
			m[name] = name
		}
	}
}

// Pairs returns the name and expression pairs
func (m Mapping) Pairs() (names []string, exprs []string) {
	names = make([]string, 0, len(m))
	exprs = make([]string, 0, len(m))
	for name, expr := range m {
		names = append(names, name)
		exprs = append(exprs, expr)
	}
	return
}

// Names returns names
func (m Mapping) Names() []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	return names
}

// Exprs returns expressions
func (m Mapping) Exprs() []string {
	exprs := make([]string, 0, len(m))
	for _, expr := range m {
		exprs = append(exprs, expr)
	}
	return exprs
}

// Executor execute SQL queries
type Executor interface {
	Exec() (sql.Result, error)
	Check() error
}
