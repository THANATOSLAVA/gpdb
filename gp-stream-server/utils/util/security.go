package util

import "regexp"

var (
	// keyword is "password" (case insensitive)
	// delimiter is ":"
	passwordPattern     = `(?i)"?(password)"? *: *(")*[^\n]*`
	passwordReplacement = `${1}: ******`
	passwordRegexp      = regexp.MustCompile(passwordPattern)
)

func MaskSensitiveFields(content string) string {
	return passwordRegexp.ReplaceAllString(content, passwordReplacement)
}
