package shared

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestVersions(t *testing.T) {
	s := "version: "
	v, err := DetectVersion(s)
	assert.NoError(t, err)
	assert.Equal(t, v, Version1)
	assert.Equal(t, v.String(), "1")

	s = "version: 2"
	v, err = DetectVersion(s)
	assert.NoError(t, err)
	assert.Equal(t, v, Version2)
	assert.Equal(t, v.String(), "2")

	s = "version: v3"
	v, err = DetectVersion(s)
	assert.NoError(t, err)
	assert.Equal(t, v, Version3)
	assert.Equal(t, v.String(), "3")
}
