package distribution

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// column describes one of the columns of the records in a distribution.
type column struct {
	Name        string
	Type        string
	Description string
}

// recordColumns describes the exported fields of 'record', which is a struct or a pointer to one. The name and type
// of each column are derived from the field and its `parquet` tag, and the description is its `description` tag.
// If 'record' is nil there are no columns.
func recordColumns(record any) ([]column, error) {

	if record == nil {
		return nil, nil
	}

	t := reflect.TypeOf(record)

	if t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t.Kind() != reflect.Struct {
		return nil, fmt.Errorf("Record must be a struct, not %s", t)
	}

	columns := make([]column, 0, t.NumField())

	for _, f := range reflect.VisibleFields(t) {

		if !f.IsExported() || f.Anonymous {
			continue
		}

		tag := strings.Split(f.Tag.Get("parquet"), ",")
		name, options := tag[0], tag[1:]

		switch name {
		case "-":
			continue
		case "":
			name = f.Name
		}

		col_type := f.Type.String()

		switch {
		case slices.Contains(options, "geometry"):
			col_type = "geometry"
		case slices.Contains(options, "json"):
			col_type = "JSON"
		case col_type == "[]uint8":
			col_type = "binary"
		}

		columns = append(columns, column{
			Name:        name,
			Type:        col_type,
			Description: f.Tag.Get("description"),
		})
	}

	return columns, nil
}
