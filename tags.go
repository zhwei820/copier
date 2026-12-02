package copier

import (
	"strings"
	"unicode"
)

// These flags define options for tag handling
const (
	// Denotes that a destination field must be copied to. If copying fails then a panic will ensue.
	tagMust uint8 = 1 << iota

	// Denotes that the program should not panic when the must flag is on and
	// value is not copied. The program will return an error instead.
	tagNoPanic

	// Ignore a destination field from being copied to.
	tagIgnore

	// Denotes the fact that the field should be overridden, no matter if the IgnoreEmpty is set
	tagOverride

	// Denotes that the value as been copied
	hasCopied
)

// parseTags parses a `copier` struct tag into bit flags and an optional field name.
func parseTags(tag string) (flg uint8, name string, err error) {
	for t := range strings.SplitSeq(tag, ",") {
		if t == "" {
			continue
		}
		switch t {
		case "-":
			flg = tagIgnore
			return
		case "must":
			flg = flg | tagMust
		case "nopanic":
			flg = flg | tagNoPanic
		case "override":
			flg = flg | tagOverride
		default:
			if unicode.IsUpper([]rune(t)[0]) {
				name = strings.TrimSpace(t)
			} else {
				err = ErrFieldNameTagStartNotUpperCase
			}
		}
	}
	return
}

// tagNames maps field names to the names given in their tags, and back.
type tagNames struct {
	fieldToTag map[string]string
	tagToField map[string]string
}

func (n *tagNames) add(field, tag string) {
	if n.fieldToTag == nil {
		n.fieldToTag = map[string]string{}
		n.tagToField = map[string]string{}
	}
	n.fieldToTag[field] = tag
	n.tagToField[tag] = field
}

// resolveNames maps a field name to the source and dest field names to copy between,
// applying the explicit FieldNameMapping first, then the tag names on either side.
func resolveNames(fieldName string, src, dest tagNames, mapping map[string]string) (srcFieldName, destFieldName string) {
	if name, ok := mapping[fieldName]; ok {
		return fieldName, name
	}

	if srcTagName, ok := src.fieldToTag[fieldName]; ok {
		destFieldName = srcTagName
		if destTagName, ok := dest.tagToField[srcTagName]; ok {
			destFieldName = destTagName
		}
	} else if destTagName, ok := dest.tagToField[fieldName]; ok {
		destFieldName = destTagName
	}
	if destFieldName == "" {
		destFieldName = fieldName
	}

	if destTagName, ok := dest.fieldToTag[fieldName]; ok {
		srcFieldName = destTagName
		if srcField, ok := src.tagToField[destTagName]; ok {
			srcFieldName = srcField
		}
	} else if srcField, ok := src.tagToField[fieldName]; ok {
		srcFieldName = srcField
	}
	if srcFieldName == "" {
		srcFieldName = fieldName
	}
	return
}
