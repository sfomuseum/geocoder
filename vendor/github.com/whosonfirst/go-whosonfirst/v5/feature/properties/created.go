package properties

import (
	"github.com/tidwall/gjson"
)

// Created returns the "properties.wof:created" timestamp in 'body', or -1 if the property is missing.
func Created(body []byte) int64 {

	rsp := gjson.GetBytes(body, "properties.wof:created")

	if !rsp.Exists() {
		return -1
	}

	return rsp.Int()
}
