package properties

import (
	"github.com/sfomuseum/go-edtf"
	"github.com/tidwall/gjson"
)

// Inception returns the "properties.edtf:inception" value in 'body', or edtf.UNKNOWN if the property is missing.
func Inception(body []byte) string {

	rsp := gjson.GetBytes(body, "properties.edtf:inception")

	if !rsp.Exists() {
		return edtf.UNKNOWN
	}

	return rsp.String()
}

// Cessation returns the "properties.edtf:cessation" value in 'body', or edtf.UNKNOWN if the property is missing.
func Cessation(body []byte) string {

	rsp := gjson.GetBytes(body, "properties.edtf:cessation")

	if !rsp.Exists() {
		return edtf.UNKNOWN
	}

	return rsp.String()
}

// Deprecated returns the "properties.edtf:deprecated" value in 'body', or an empty string if the property is missing.
func Deprecated(body []byte) string {

	rsp := gjson.GetBytes(body, "properties.edtf:deprecated")
	return rsp.String()
}
