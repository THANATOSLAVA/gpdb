/*
Package util provides common functions that any sub packages can use. Functions in util should not depend on any functions, variables or consts of your own code.
*/
package util

import (
	"strings"

	"github.com/pkg/errors"
)

const (
	errMessageCheckTypeEqual = iota
	errMessageCheckTypeContains
)

var (
	errWithinRange = errors.New("within range error, begin > end")
)

// ErrWrap wraps an err with description, and return a new err with "description :" as prefix.
// If the input err is nil, then return nil
// It's just a sample here to show how does an expample test work
func ErrWrap(err error, description string) error {
	err = errors.Wrap(err, description)
	return err
}

// ErrWrapf wraps an err with the format specifier
func ErrWrapf(err error, format string, args ...interface{}) error {
	err = errors.Wrapf(err, format, args...)
	return err
}

// IsWithinRangeInt64 checks val if is within range [begin, end]
// if begin > end, an error is return
func IsWithinRangeInt64(val, begin, end int64) (within bool, err error) {
	if begin > end {
		err = errWithinRange
		return
	}
	within = val >= begin && val <= end
	return
}

// ErrMessageEqual tests if two error's messages are equal
func ErrMessageEqual(a, b error) (equal bool) {
	equal = errMessageCheck(a, b, errMessageCheckTypeEqual)
	return
}

// ErrMessageContains tests if error a's message contains error b's message
// if a == nil and b == nil, return true
func ErrMessageContains(a, b error) (contains bool) {
	contains = errMessageCheck(a, b, errMessageCheckTypeContains)
	return
}

func errMessageCheck(a, b error, typ int) (ok bool) {
	switch {
	case nil == a && nil != b:
		ok = false
	case nil != a && nil == b:
		ok = false
	case nil == a && nil == b:
		ok = true
	// belows are under confdiction: a != nil && b != nil
	case typ == errMessageCheckTypeEqual:
		ok = a.Error() == b.Error()
	case typ == errMessageCheckTypeContains:
		ok = strings.Contains(a.Error(), b.Error())
	default:
	}
	return
}
