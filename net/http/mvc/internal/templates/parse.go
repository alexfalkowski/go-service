package templates

import (
	"html/template"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/io"
)

// Parse loads the layout, shared files, and view in that order.
// Later files can override named definitions from earlier files.
func Parse(fsys io.FS, funcs template.FuncMap, layout, view string, shared []string) (*template.Template, error) {
	tmpl := template.New(layout).Funcs(funcs)
	if err := parseFile(fsys, tmpl, layout); err != nil {
		return nil, err
	}

	for _, name := range shared {
		if err := parseFile(fsys, tmpl, name); err != nil {
			return nil, err
		}
	}

	if err := parseFile(fsys, tmpl, view); err != nil {
		return nil, err
	}

	return tmpl, nil
}

func parseFile(fsys io.FS, tmpl *template.Template, name string) error {
	data, err := io.ReadFile(fsys, name)
	if err != nil {
		return err
	}

	// Recreating the layout's own template would detach the root used for rendering.
	if name != tmpl.Name() {
		tmpl = tmpl.New(name)
	}
	_, err = tmpl.Parse(bytes.String(data))
	return err
}
