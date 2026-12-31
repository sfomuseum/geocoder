package properties

import (
	"github.com/tidwall/gjson"
)

// LastModified returns the "properties.wof:lastmodified" timestamp in 'body', or -1 if the property is missing.
func LastModified(body []byte) int64 {

	rsp := gjson.GetBytes(body, "properties.wof:lastmodified")

	if !rsp.Exists() {
		return -1
	}

	return rsp.Int()
}
