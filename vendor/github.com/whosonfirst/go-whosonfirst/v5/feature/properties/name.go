package properties

import (
	"fmt"
	"github.com/tidwall/gjson"
)

// Name returns the "properties.wof:name" value in 'body', or an error if the property is missing.
func Name(body []byte) (string, error) {

	rsp := gjson.GetBytes(body, "properties.wof:name")

	if !rsp.Exists() {
		return "", fmt.Errorf("Missing wof:name property")
	}

	name := rsp.String()
	return name, nil
}
