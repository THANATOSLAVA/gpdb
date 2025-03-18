/*
Package util provides common functions that any sub packages can use. Functions in util should not depend on any functions, variables or consts of your own code.
*/
package util

import (
	"math/rand"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pkg/errors"
)

const (
	errMessageCheckTypeEqual = iota
	errMessageCheckTypeContains
)

var (
	errWithinRange = errors.New("within range error, begin > end")
	letters        = []rune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ")
)

func init() {
	rand.NewSource(time.Now().UnixNano())
}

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

type Duration struct {
	Duration     string
	durationTime time.Duration
}

var (
	ErrInvalidDuration = errors.Errorf("Invalid value for duration, valid units d/h/m/s/ms")
	// IntervalUnits contains time interval units for RetryInterval
	IntervalUnits = []time.Duration{
		time.Hour * 24,
		time.Hour,
		time.Minute,
		time.Second,
		time.Millisecond,
	}
)

func NewDuration(duration string) *Duration {
	return &Duration{
		Duration: duration,
	}
}

func (d *Duration) ValidateAndParse() error {
	r := regexp.MustCompile(`^[[:blank:]]*((\d+)d|(\d+)h|(\d+)m|(\d+)s|(\d+)ms)[[:blank:]]*$`)
	submatch := r.FindStringSubmatch(d.Duration)
	if submatch == nil {
		return ErrInvalidDuration
	}

	intervals := make([]int, len(IntervalUnits))
	for i := 2; i < len(submatch); i++ {
		if submatch[i] == "" {
			continue
		}
		n, err := strconv.ParseInt(submatch[i], 10, 32)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrInvalidDuration
		}
		intervals[i-2] = int(n)
		break
	}
	for i, n := range intervals {
		if n != 0 {
			d.durationTime = IntervalUnits[i] * time.Duration(n)
			return nil
		}
	}
	return nil
}

func (d *Duration) GetDurationTime() time.Duration {
	return d.durationTime
}

func RandomString(n int) string {
	b := make([]rune, n)
	for i := range b {
		b[i] = letters[rand.Intn(len(letters))]
	}
	return string(b)
}

// InsideKubernetesCluster detects if current gpss is running inside a kubernetes cluster
// @see https://stackoverflow.com/questions/36639062/how-do-i-tell-if-my-container-is-running-inside-a-kubernetes-cluster
func InsideKubernetesCluster() bool {
	host := os.Getenv("KUBERNETES_SERVICE_HOST")
	port := os.Getenv("KUBERNETES_SERVICE_PORT")
	return len(host) != 0 && len(port) != 0
}

// GetPodIP returns the ip of current pod
func GetPodIP() string {
	return os.Getenv("POD_IP")
}
