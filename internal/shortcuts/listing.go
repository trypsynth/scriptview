package shortcuts

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// flowLabels names the parts of a block, by its action and its
// WFControlFlowMode: 0 starts the block, 1 starts a part in its middle,
// and 2 ends it.
var flowLabels = map[string][3]string{
	"conditional":    {"If", "Otherwise", "End If"},
	"choosefrommenu": {"Choose from Menu", "Menu Item", "End Menu"},
	"repeat.count":   {"Repeat", "", "End Repeat"},
	"repeat.each":    {"Repeat with Each", "", "End Repeat"},
}

// hidden are the settings that the listing shows in another way, or that
// only tie the parts of a block together.
var hidden = map[string]bool{"UUID": true, "GroupingIdentifier": true, "WFControlFlowMode": true}

// scriptKeys are the settings that hold a script action's script, which
// prints after its other settings, as it is.
var scriptKeys = []string{"Script", "WFScriptActionScript", "WFShellScriptActionScript", "WFAppleScriptActionScript", "WFJavaScriptActionScript", "WFSSHScript"}

// Listing prints the shortcut: its import questions, then a comment line
// for each action, in order, indented in the blocks of If, Repeat, and
// Choose from Menu, with the action's settings under it. A script action's
// script prints under its settings, as it is.
func (s *Shortcut) Listing() string {
	var b strings.Builder
	b.WriteString("-- Shortcut\n\n")
	for _, q := range s.Questions {
		fmt.Fprintf(&b, "-- Asks when added, for %s of action %d: %s\n", cmp.Or(q.Key, "a setting"), q.Action+1, oneLine(q.Text))
		if q.Default != nil {
			var d strings.Builder
			value(&d, "--    ", "default", q.Default)
			b.WriteString(d.String())
		}
	}
	if len(s.Questions) > 0 {
		b.WriteString("\n")
	}
	depth := 0
	prevBody := false
	for i, a := range s.Actions {
		short := strings.TrimPrefix(a.ID, "is.workflow.actions.")
		name := cmp.Or(actionNames[short], a.ID, "(unnamed action)")
		params := maps.Clone(a.Params)
		level := depth
		if labels, ok := flowLabels[short]; ok {
			mode, _ := a.Params["WFControlFlowMode"].(int64)
			switch mode {
			case 0:
				name = labels[0]
				depth++
			case 1:
				level--
				name = cmp.Or(labels[1], name)
				if short == "choosefrommenu" {
					if item := menuItem(params); item != "" {
						name += ": " + item
					}
					delete(params, "WFMenuItemTitle")
					delete(params, "WFMenuItem")
				}
			case 2:
				level--
				depth = max(depth-1, 0)
				name = labels[2]
			}
			level = max(level, 0)
		}
		indent := strings.Repeat("  ", level)

		var script string
		if strings.HasPrefix(short, "run") && strings.HasSuffix(short, "script") || short == "runjavascriptforautomation" {
			for _, k := range scriptKeys {
				if v, ok := params[k]; ok {
					if text, ok := asText(v); ok {
						script = strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
						delete(params, k)
						break
					}
				}
			}
		}
		var body strings.Builder
		for _, k := range slices.Sorted(maps.Keys(params)) {
			if !hidden[k] {
				value(&body, "-- "+indent+"   ", k, params[k])
			}
		}
		hasBody := body.Len() > 0 || script != ""
		if i > 0 && (prevBody || hasBody) {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "-- %s%d. %s\n", indent, i+1, name)
		b.WriteString(body.String())
		if script != "" {
			b.WriteString(script + "\n")
		}
		prevBody = hasBody
	}
	return b.String()
}

// menuItem is the title of a Choose from Menu item.
func menuItem(params map[string]any) string {
	for _, k := range []string{"WFMenuItemTitle", "WFMenuItem"} {
		if text, ok := asText(params[k]); ok {
			return oneLine(text)
		}
	}
	return ""
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// value writes one setting as comment lines: "key: value" for a single
// value, and for a list or dictionary the key, then its items, indented.
// Text with variables in it prints with each variable as {name}. Empty
// values are left out.
func value(b *strings.Builder, indent, key string, v any) {
	prefix := indent
	if key != "" {
		prefix += key + ": "
	}
	if text, ok := asText(v); ok {
		if text == "" && key != "" {
			return
		}
		lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
		for i, line := range lines {
			if i == 0 {
				b.WriteString(strings.TrimRight(prefix+line, " ") + "\n")
			} else {
				b.WriteString(strings.TrimRight(indent+"  "+line, " ") + "\n")
			}
		}
		return
	}
	switch v := v.(type) {
	case nil:
	case bool, int64:
		fmt.Fprintf(b, "%s%v\n", prefix, v)
	case float64:
		b.WriteString(prefix + strconv.FormatFloat(v, 'g', -1, 64) + "\n")
	case []byte:
		fmt.Fprintf(b, "%s(%d bytes of data)\n", prefix, len(v))
	case []any:
		if len(v) == 0 {
			return
		}
		b.WriteString(strings.TrimRight(prefix, " ") + "\n")
		for _, item := range v {
			value(b, indent+"  ", "", item)
		}
	case map[string]any:
		inner, _ := v["Value"].(map[string]any)
		switch v["WFSerializationType"] {
		case "WFDictionaryFieldValue":
			if _, ok := inner["WFSerializationType"]; ok {
				// A dictionary in a dictionary is wrapped twice.
				value(b, indent, key, inner)
				return
			}
			items, _ := inner["WFDictionaryFieldValueItems"].([]any)
			if len(items) == 0 {
				return
			}
			b.WriteString(strings.TrimRight(prefix, " ") + "\n")
			for _, item := range items {
				it, _ := item.(map[string]any)
				k, _ := asText(it["WFKey"])
				value(b, indent+"  ", cmp.Or(k, `""`), it["WFValue"])
			}
			return
		case nil:
		default: // a value in a wrapper: a number, a list, a quantity
			if x, ok := v["Value"]; ok {
				value(b, indent, key, x)
				return
			}
		}
		if len(v) == 0 {
			return
		}
		b.WriteString(strings.TrimRight(prefix, " ") + "\n")
		for _, k := range slices.Sorted(maps.Keys(v)) {
			value(b, indent+"  ", k, v[k])
		}
	default:
		fmt.Fprintf(b, "%s%v\n", prefix, v)
	}
}

// asText returns v as text, if it is text: a string, text with variables
// in it (WFTextTokenString), or a variable (WFTextTokenAttachment, which
// If's input wraps once more), with each variable as {name}.
func asText(v any) (string, bool) {
	switch v := v.(type) {
	case string:
		return v, true
	case map[string]any:
		inner, _ := v["Value"].(map[string]any)
		switch v["WFSerializationType"] {
		case "WFTextTokenString":
			return tokenString(inner), true
		case "WFTextTokenAttachment":
			return attachment(inner), true
		case nil:
			if isAttachment(inner) && len(v) == 1 {
				return attachment(inner), true
			}
			// If's input: {Type: Variable, Variable: a WFTextTokenAttachment}.
			if v["Type"] == "Variable" && len(v) == 2 {
				return asText(v["Variable"])
			}
		}
	}
	return "", false
}

// tokenString is the text of a WFTextTokenString: a string in which each
// variable is U+FFFC, and attachmentsByRange, the variable at each place,
// by its range in UTF-16 code units, such as "{12, 1}".
func tokenString(v map[string]any) string {
	s, _ := v["string"].(string)
	atts, _ := v["attachmentsByRange"].(map[string]any)
	if len(atts) == 0 {
		return s
	}
	type place struct {
		loc, n int
		text   string
	}
	var places []place
	for k, a := range atts {
		m := rangeKey.FindStringSubmatch(k)
		att, _ := a.(map[string]any)
		if m == nil {
			continue
		}
		loc, _ := strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		places = append(places, place{loc, n, attachment(att)})
	}
	slices.SortFunc(places, func(a, b place) int { return b.loc - a.loc })
	u := utf16.Encode([]rune(s))
	end := len(u)
	for _, p := range places {
		if p.loc < 0 || p.n < 0 || p.loc+p.n > end {
			continue
		}
		u = slices.Concat(u[:p.loc], utf16.Encode([]rune(p.text)), u[p.loc+p.n:])
		end = p.loc
	}
	return string(utf16.Decode(u))
}

var rangeKey = regexp.MustCompile(`^\{(\d+), *(\d+)\}$`)

// attachmentNames names the variables that Shortcuts gives, by their Type.
var attachmentNames = map[string]string{
	"ExtensionInput": "Shortcut Input",
	"Clipboard":      "Clipboard",
	"CurrentDate":    "Current Date",
	"Ask":            "Ask Each Time",
	"DeviceDetails":  "Device Details",
	"Input":          "Input",
}

func isAttachment(v map[string]any) bool {
	t, _ := v["Type"].(string)
	_, known := attachmentNames[t]
	return known || t == "Variable" || t == "ActionOutput"
}

// attachment prints a variable as {name}: the output of an action, by its
// name, a variable, by its name, or a variable that Shortcuts gives, such
// as {Shortcut Input}. After the name come its aggrandizements: a property,
// as {name.Property}, a value of a dictionary, as {name[key]}, a type, as
// {name as Text}, and a date format.
func attachment(v map[string]any) string {
	t, _ := v["Type"].(string)
	var name string
	switch t {
	case "ActionOutput":
		name, _ = v["OutputName"].(string)
		name = cmp.Or(name, "Output")
	case "Variable":
		name, _ = v["VariableName"].(string)
	default:
		name = cmp.Or(attachmentNames[t], t, "?")
	}
	aggs, _ := v["Aggrandizements"].([]any)
	for _, a := range aggs {
		agg, _ := a.(map[string]any)
		kind, _ := agg["Type"].(string)
		switch kind {
		case "WFPropertyVariableAggrandizement":
			p, _ := agg["PropertyName"].(string)
			name += "." + p
		case "WFDictionaryValueVariableAggrandizement":
			k, _ := agg["DictionaryKey"].(string)
			name += "[" + k + "]"
		case "WFCoercionVariableAggrandizement":
			c, _ := agg["CoercionItemClass"].(string)
			name += " as " + contentClass(c)
		case "WFDateFormatVariableAggrandizement":
			f, _ := agg["WFDateFormat"].(string)
			if f == "" {
				f, _ = agg["WFDateFormatStyle"].(string)
			}
			name += " (date format: " + f + ")"
		default:
			name += " (" + kind + ")"
		}
	}
	return "{" + name + "}"
}

// contentClasses names the types that a variable can be taken as, by
// their class, the way Shortcuts' menu of types does.
var contentClasses = map[string]string{
	"WFStringContentItem":       "Text",
	"WFNumberContentItem":       "Number",
	"WFDictionaryContentItem":   "Dictionary",
	"WFBooleanContentItem":      "Boolean",
	"WFDateContentItem":         "Date",
	"WFURLContentItem":          "URL",
	"WFImageContentItem":        "Image",
	"WFGenericFileContentItem":  "File",
	"WFRichTextContentItem":     "Rich Text",
	"WFPDFContentItem":          "PDF",
	"WFLocationContentItem":     "Location",
	"WFContactContentItem":      "Contact",
	"WFEmailAddressContentItem": "Email Address",
	"WFPhoneNumberContentItem":  "Phone Number",
	"WFArticleContentItem":      "Article",
}

// contentClass names a type: by the table, or else its class without WF
// and ContentItem.
func contentClass(c string) string {
	if name, ok := contentClasses[c]; ok {
		return name
	}
	return cmp.Or(strings.TrimSuffix(strings.TrimPrefix(c, "WF"), "ContentItem"), c)
}
