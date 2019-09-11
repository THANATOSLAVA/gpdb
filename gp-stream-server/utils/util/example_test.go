package util_test

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pkg/errors"
)

func ExampleErrWrap() {
	err := errors.New("error message")
	description := "Prefix"
	got := util.ErrWrap(err, description)
	fmt.Println(got)
	// Output:
	// Prefix: error message
}

func ExampleErrWrap_nil() {
	got := util.ErrWrap(nil, "")
	fmt.Println(got)
	// Output:
	// <nil>
}

func ExampleErrWrap_recursion() {
	err := errors.New("error message")
	description1 := "Prefix1"
	err2 := util.ErrWrap(err, description1)
	description2 := "Prefix2"
	got := util.ErrWrap(err2, description2)
	fmt.Println(got)
	// Output:
	// Prefix2: Prefix1: error message
}

func ExampleErrWrapf() {
	err := errors.New("other error message")
	format := "every function should have no less than %d test"
	var i int = 1
	got := util.ErrWrapf(err, format, i)
	fmt.Println(got)
	// Output:
	// every function should have no less than 1 test: other error message
}

func ExampleErrMessageEqual() {
	err1 := errors.New("err")
	err2 := errors.New("err")
	got := util.ErrMessageEqual(err1, err2)
	fmt.Println(got)
	// Output:
	// true
}

func ExampleErrMessageEqual_doubleNil() {
	got := util.ErrMessageEqual(nil, nil)
	fmt.Println(got)
	// Output:
	// true
}

func ExampleErrMessageEqual_singleNil() {
	err1 := errors.New("err1")
	got := util.ErrMessageEqual(err1, nil)
	fmt.Println(got)
	// Output:
	// false
}

func ExampleErrMessageContains() {
	err1 := errors.New("err1")
	err2 := errors.New("err")
	got := util.ErrMessageContains(err1, err2)
	fmt.Println(got)
	// Output:
	// true
}

func ExampleErrMessageContains_doubleNil() {
	got := util.ErrMessageContains(nil, nil)
	fmt.Println(got)
	// Output:
	// true
}
