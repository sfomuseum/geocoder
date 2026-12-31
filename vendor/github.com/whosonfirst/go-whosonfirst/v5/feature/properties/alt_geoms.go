package properties

import (
	"github.com/tidwall/gjson"
)

// AltGeometries returns the values of the "properties.src:geom_alt" array in 'body'. The error is always nil.
func AltGeometries(body []byte) ([]string, error) {

	rsp := gjson.GetBytes(body, "properties.src:geom_alt")
	possible := rsp.Array()

	count := len(possible)
	geoms := make([]string, count)

	for idx, r := range possible {
		geoms[idx] = r.String()
	}

	return geoms, nil
}
