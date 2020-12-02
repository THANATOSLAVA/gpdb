package version

import (
	"fmt"
	"strings"
)

var (
	//full Version string is: "tag branchName commitId", e.g "1.3.1 dev 1a9a8f0"
	Version = "None"
)

// GetBuildTag returns tag field of GPSS version
func GetBuildTag() string {
	arr := strings.Split(Version, "-")
	if len(arr) <= 3 {
		return arr[0]
	}
	if len(arr) == 4 && strings.HasPrefix(arr[1], "rc") {
		return arr[0]
	}

	panic(fmt.Sprintf("gpss version [%v] format is invalid", Version))
}
