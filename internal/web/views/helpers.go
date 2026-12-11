package views

import "github.com/a-h/templ"

// navAttrs marks the current section in the primary navigation.
func navAttrs(active string, key string) templ.Attributes {
	if active == key {
		return templ.Attributes{
			"class":        "nav-link",
			"aria-current": "page",
		}
	}
	return templ.Attributes{"class": "nav-link"}
}
