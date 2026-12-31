package properties

import (
	"github.com/tidwall/gjson"
)

// Supersedes returns the IDs in the "properties.wof:supersedes" array in 'body'. The result is empty (never nil) if the property is missing.
func Supersedes(body []byte) []int64 {

	by := make([]int64, 0)

	rsp := gjson.GetBytes(body, "properties.wof:supersedes")

	for _, r := range rsp.Array() {
		by = append(by, r.Int())
	}

	return by
}
