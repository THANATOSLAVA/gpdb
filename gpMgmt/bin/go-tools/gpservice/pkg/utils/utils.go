package utils

import (
	"reflect"
	"sort"
)

// GetListDifference returns all the elements present in listA but not listB
func GetListDifference(listA, listB []string) []string {
	var result []string
	m := make(map[string]bool)

	for _, item := range listB {
		m[item] = true
	}

	for _, item := range listA {
		if _, ok := m[item]; !ok {
			result = append(result, item)
		}
	}

	return result
}

// CompareStringSliceUnordered compares two slices of strings to determine if
// they contain the same elements, regardless of the order of the elements.
func CompareStringSliceUnordered(sliceA, sliceB []string) bool {
	sort.Strings(sliceA)
	sort.Strings(sliceB)

	return reflect.DeepEqual(sliceA, sliceB)
}
