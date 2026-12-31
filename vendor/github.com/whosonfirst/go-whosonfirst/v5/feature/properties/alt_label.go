package properties

import (
	"github.com/tidwall/gjson"
)

// AltLabel returns the "properties.src:alt_label" value in 'body', or an empty string if it is missing. The error is always nil.
func AltLabel(body []byte) (string, error) {
	rsp := gjson.GetBytes(body, "properties.src:alt_label")
	return rsp.String(), nil
}
