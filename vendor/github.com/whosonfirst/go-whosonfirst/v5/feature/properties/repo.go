package properties

import (
	"fmt"
	"github.com/tidwall/gjson"
)

// Repo returns the "properties.wof:repo" value in 'body', or an error if the property is missing.
func Repo(body []byte) (string, error) {

	rsp := gjson.GetBytes(body, "properties.wof:repo")

	if !rsp.Exists() {
		return "", fmt.Errorf("Missing wof:repo property")
	}

	repo := rsp.String()
	return repo, nil
}
