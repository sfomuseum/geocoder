package distribution

import (
	_ "embed"
	"encoding/json/v2"
	"html/template"
	"io"
	"net/url"
	"time"

	"github.com/dustin/go-humanize"
)

//go:embed index.html
var index_html string

// index_template renders an InfoList, and its "info" template renders a single Info.
var index_template = template.Must(template.New("index.html").Funcs(template.FuncMap{
	"bytes": func(size int64) string {
		return humanize.Bytes(uint64(max(size, 0)))
	},
	"comma": humanize.Comma,
	"date": func(ts int64) string {
		return time.Unix(ts, 0).UTC().Format("January 2, 2006 15:04:05 MST")
	},
	// Otherwise characters like "#" or ":" in a name would change the meaning of the link
	"href": func(name string) string {
		return (&url.URL{Path: name}).String()
	},
}).Parse(index_html))

// Info describes one of the files, or other outputs, created by a Distribution.
type Info struct {
	// Name is the name of the output, relative to where the Distribution is written.
	Name string `json:"name"`
	// Size is the size of the output in bytes.
	Size int64 `json:"size"`
	// Created is the Unix timestamp, in seconds, of when the output was completed.
	Created int64 `json:"created"`
	// Records is the number of records in the output.
	Records int64 `json:"records"`
}

// AsJSON writes 'i' to 'w' as a JSON object, with Size in bytes and Created as a Unix timestamp.
func (i *Info) AsJSON(w io.Writer) error {
	return json.MarshalWrite(w, i)
}

// AsHTML writes 'i' to 'w' as an unstyled HTML list meant to be read by people: the name links to a file of
// that name relative to the page, the size uses decimal units (for example "1.5 MB"), the creation date is in
// UTC and the number of records has thousands separators.
func (i *Info) AsHTML(w io.Writer) error {
	return index_template.ExecuteTemplate(w, "info", i)
}

// InfoList is a list of Info, for example as returned by the Commit method of a Distribution.
type InfoList []*Info

// AsJSON writes 'l' to 'w' as a JSON array of the objects written by Info.AsJSON. An empty list is written
// as an empty array.
func (l InfoList) AsJSON(w io.Writer) error {

	if l == nil {
		l = InfoList{}
	}

	return json.MarshalWrite(w, l)
}

// AsHTML writes 'l' to 'w' as an unstyled HTML document containing a list, formatted like Info.AsHTML, for
// each item. The document links to "index.json", which is expected to be in the same folder
// as the document and to contain the output of AsJSON. This method does not create that file.
//
// 'record' is a struct, or a pointer to one, representing the records in the files, for example parquet.Record.
// Its fields are described in a table, using their `parquet` and `description` tags. If nil there is no table.
func (l InfoList) AsHTML(w io.Writer, record any) error {

	columns, err := recordColumns(record)

	if err != nil {
		return err
	}

	data := struct {
		Columns []column
		Files   InfoList
	}{
		Columns: columns,
		Files:   l,
	}

	return index_template.Execute(w, data)
}
