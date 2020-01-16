package version

import (
	"fmt"
	"strings"
)

var (
	//full Version string is: "tag branchName commitId", e.g "1.3.1 dev 1a9a8f0"
	Version = "None"
	tag     string
)

// GetBuildTag returns tag field of GPSS version
func GetBuildTag() string {
	arr := strings.Fields(Version)
	if len(arr) > 3 {
		panic(fmt.Sprintf("gpss version [%v] format is invalid", Version))
	}
	return arr[0]
}
