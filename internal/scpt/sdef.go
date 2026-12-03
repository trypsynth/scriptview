package scpt

import (
	"encoding/xml"
	"os"
	"regexp"
)

// SdefTerm is one term of a scripting definition (sdef), in the form that
// terms.tsv stores: see tools/genterms.
type SdefTerm struct {
	Kind, Code, Name, Plural string
	// Hidden marks a term that the dictionary hides, such as a legacy name.
	Hidden bool
}

type sdefNode struct {
	XMLName  xml.Name
	Name     string     `xml:"name,attr"`
	Code     string     `xml:"code,attr"`
	Plural   string     `xml:"plural,attr"`
	Hidden   string     `xml:"hidden,attr"`
	Children []sdefNode `xml:",any"`
}

// SdefTerms returns the terms of a scripting definition, as the sdef tool
// prints it. app is false for Standard Additions, whose commands with no
// direct parameter are listed with kind d; true for an application, whose
// classes and properties then take the name of the code's last visible
// definition.
func SdefTerms(data []byte, app bool) ([]SdefTerm, error) {
	var root sdefNode
	if err := xml.Unmarshal(ExpandIncludes(data), &root); err != nil {
		return nil, err
	}
	var all []SdefTerm
	walkSdef(root, "", func(kind, event string, n sdefNode) {
		if kind == "d" && app {
			return // only Standard Additions commands are sent to me: my (current date)
		}
		code := n.Code
		if kind == "a" || kind == "E" {
			code = event + "/" + n.Code
		}
		all = append(all, SdefTerm{kind, code, n.Name, n.Plural, n.Hidden == "yes"})
	})
	// Within one dictionary a code has a single name: its last visible
	// definition, whatever its kind (Mail's dact is "smtp server" even
	// where a property is meant).
	lastName := map[string]string{}
	for _, t := range all {
		if (t.Kind == "c" || t.Kind == "p") && !t.Hidden {
			lastName[t.Code] = t.Name
		}
	}
	out := all[:0]
	for _, t := range all {
		name, visible := lastName[t.Code]
		if t.Kind == "c" || t.Kind == "p" {
			if t.Hidden && visible {
				continue // a deprecated alias of a visible term
			}
			if visible && app {
				t.Name = name
			}
		}
		out = append(out, t)
	}
	return out, nil
}

var (
	includeRE  = regexp.MustCompile(`<xi:include\s+href="file://(?:localhost)?([^"]+)"[^>]*/>`)
	dictBodyRE = regexp.MustCompile(`(?s)<dictionary[^>]*>(.*)</dictionary>`)
)

// ExpandIncludes inlines <xi:include href="file:///…sdef"/> elements with the
// body of the dictionary they name.
func ExpandIncludes(data []byte) []byte { return expandIncludes(data, 0) }

func expandIncludes(data []byte, depth int) []byte {
	if depth > 4 {
		return data
	}
	return includeRE.ReplaceAllFunc(data, func(m []byte) []byte {
		inc, err := os.ReadFile(string(includeRE.FindSubmatch(m)[1]))
		if err != nil {
			return nil
		}
		body := dictBodyRE.FindSubmatch(expandIncludes(inc, depth+1))
		if body == nil {
			return nil
		}
		return body[1]
	})
}

func sdefHasChild(n sdefNode, name string) bool {
	for _, c := range n.Children {
		if c.XMLName.Local == name {
			return true
		}
	}
	return false
}

// walkSdef visits the elements that carry terms. event is the enclosing
// command's code, for parameters.
func walkSdef(n sdefNode, event string, visit func(kind, event string, n sdefNode)) {
	kind := ""
	switch n.XMLName.Local {
	case "class", "class-extension", "record-type", "value-type":
		kind = "c"
	case "property", "contents":
		kind = "p"
	case "command", "event":
		kind = "v"
	}
	if kind != "" {
		// <synonym code="…"/> gives a legacy code for the same term.
		for _, c := range n.Children {
			if c.XMLName.Local == "synonym" && c.Code != "" {
				syn := n
				syn.Code = c.Code
				syn.Plural = ""
				visit("s"+kind, "", syn) // legacy synonym: a last-resort name
			}
		}
	}
	if n.Hidden == "yes" {
		// Everything inside a hidden class is hidden too.
		for i := range n.Children {
			n.Children[i].Hidden = "yes"
		}
	}
	switch n.XMLName.Local {
	case "class", "class-extension", "record-type", "value-type":
		visit("c", "", n)
	case "property", "contents":
		visit("p", "", n)
	case "enumeration":
		event = n.Code // reused to carry the enumeration code to enumerators
	case "enumerator":
		visit("e", "", n)
		if event != "" {
			visit("E", event, n)
		}
	case "command", "event":
		visit("v", "", n)
		if !sdefHasChild(n, "direct-parameter") {
			visit("d", "", n)
		}
		event = n.Code
	case "parameter":
		if event != "" {
			visit("a", event, n)
		}
	}
	for _, c := range n.Children {
		walkSdef(c, event, visit)
	}
}

// dictFromSdef builds a dictionary from an application's terms.
func dictFromSdef(ts []SdefTerm) *dict {
	set := termSet{
		dicts: map[string]*dict{}, bundleScopes: map[string]string{},
		unpiped: map[string]bool{}, typeNames: map[string]bool{},
		synonymTerms: map[string]string{}, synonymEvents: map[string]string{},
		systemApps: map[string]bool{},
	}
	for _, t := range ts {
		if t.Hidden && set.dicts["app"] != nil {
			// A hidden term never replaces a visible one, as in genterms.
			d := set.dicts["app"]
			code := normalizeCode(t.Code)
			if (t.Kind == "c" && d.classes[code] != "") || (t.Kind == "p" && d.props[code] != "") ||
				(t.Kind == "e" && d.enums[code] != "") || (t.Kind == "v" && d.events[code] != "") {
				continue
			}
		}
		set.addTerm([]string{"app", t.Kind, t.Code, t.Name, t.Plural})
	}
	if d := set.dicts["app"]; d != nil {
		return d
	}
	return newDict()
}
