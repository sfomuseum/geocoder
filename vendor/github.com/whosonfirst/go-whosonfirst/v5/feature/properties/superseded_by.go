package properties

import (
	"github.com/tidwall/gjson"
)

// SupersededBy returns the IDs in the "properties.wof:superseded_by" array in 'body'. The result is empty (never nil) if the property is missing.
func SupersededBy(body []byte) []int64 {

	by := make([]int64, 0)

	rsp := gjson.GetBytes(body, "properties.wof:superseded_by")

	for _, r := range rsp.Array() {
		by = append(by, r.Int())
	}

	return by
}
