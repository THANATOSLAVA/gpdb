package util

import "regexp"

var (
	// keyword is "password" (case insensitive)
	// delimiter is ":"
	passwordPattern               = `(?i)"?(password)"? *: *(")*[^\n]*`
	passwordReplacement           = `${1}: ******`
	passwordRegexp                = regexp.MustCompile(passwordPattern)
	schemaRegistryAddrPattern     = `(?i)"?(SCHEMA_REGISTRY_ADDR)"? *: *(")*[^\n]*`
	schemaRegistryAddrReplacement = `${1}: ******`
	schemaRegistryAddrRegexp      = regexp.MustCompile(schemaRegistryAddrPattern)
	schemaUrlPattern              = `(?i)"?(schema_url)"? *: *(")*[^\n]*`
	schemaUrlReplacement          = `${1}: ******`
	schemaUrlAddrRegexp           = regexp.MustCompile(schemaUrlPattern)
)

func MaskSensitiveFields(content string) string {
	var res string
	res = passwordRegexp.ReplaceAllString(content, passwordReplacement)
	res = schemaRegistryAddrRegexp.ReplaceAllString(res, schemaRegistryAddrReplacement)
	res = schemaUrlAddrRegexp.ReplaceAllString(res, schemaUrlReplacement)
	return res
}
