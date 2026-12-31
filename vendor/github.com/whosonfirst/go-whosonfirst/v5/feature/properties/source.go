package properties

import (
	"fmt"
	"github.com/tidwall/gjson"
)

// Source returns the first non-missing of "properties.src:alt_label" or "properties.src:geom" in 'body'.
// It returns an error if neither is present or the value is empty.
func Source(body []byte) (string, error) {

	var source string

	possible := []string{
		"properties.src:alt_label",
		"properties.src:geom",
	}

	for _, path := range possible {

		rsp := gjson.GetBytes(body, path)

		if rsp.Exists() {
			source = rsp.String()
			break
		}
	}

	if source == "" {
		return "", fmt.Errorf("Missing src:geom or src:alt_label property")
	}

	return source, nil
}
