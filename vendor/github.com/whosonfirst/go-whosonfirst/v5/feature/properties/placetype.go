package properties

import (
	"fmt"
	"github.com/tidwall/gjson"
)

// Placetype returns the "properties.wof:placetype" value in 'body', or an error if the property is missing.
func Placetype(body []byte) (string, error) {

	rsp := gjson.GetBytes(body, "properties.wof:placetype")

	if !rsp.Exists() {
		return "", fmt.Errorf("Missing wof:placetype property")
	}

	placetype := rsp.String()

	return placetype, nil
}
