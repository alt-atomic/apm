package metainfo

import (
	"bytes"
	"cmp"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

func (t *xmlText) UnmarshalXML(dec *xml.Decoder, start xml.StartElement) error {
	type rawText xmlText
	if err := dec.DecodeElement((*rawText)(t), &start); err != nil {
		return err
	}
	// Match libappstream's as_strstripnl, preserving non-breaking spaces.
	t.Text = strings.Trim(t.Text, " \t\r\n")
	return nil
}

func translations(values []xmlText) map[string]string {
	if len(values) == 0 {
		return nil
	}
	result := make(map[string]string, len(values))
	for _, v := range values {
		result[cmp.Or(v.Lang, "C")] = v.Text
	}
	return result
}

type descriptionPart struct {
	XMLName xml.Name
	Lang    string            `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
	Markup  string            `xml:",innerxml"`
	Items   []descriptionPart `xml:"li"`
}

type translatedDescription struct {
	Lang  string            `xml:"http://www.w3.org/XML/1998/namespace lang,attr"`
	Parts []descriptionPart `xml:",any"`
}

// MetaInfo translates individual paragraphs and list items. Catalogs can
// also put the language on the enclosing description.
func descriptionTranslations(descriptions []translatedDescription) map[string]string {
	if len(descriptions) == 0 {
		return nil
	}
	result := make(map[string]string)
	for _, d := range descriptions {
		for _, part := range d.Parts {
			lang := cmp.Or(part.Lang, d.Lang, "C")
			switch tag := part.XMLName.Local; tag {
			case "p":
				result[lang] += "<p>" + part.Markup + "</p>"
			case "ol", "ul":
				items := make(map[string]string)
				for _, li := range part.Items {
					items[cmp.Or(li.Lang, lang)] += "<li>" + li.Markup + "</li>"
				}
				for lang, body := range items {
					result[lang] += "<" + tag + ">" + body + "</" + tag + ">"
				}
			}
		}
	}
	return result
}

// ParseVariants extracts the image references, conditions and all translations
// from an operating-system component. The default language is keyed by "C".
func ParseVariants(data []byte) ([]Variant, error) {
	var doc struct {
		XMLName  xml.Name `xml:"component"`
		Type     string   `xml:"type,attr"`
		ID       string   `xml:"id"`
		Variants []struct {
			Image       string                  `xml:"image"`
			Conditions  []VariantCondition      `xml:"conditions>condition"`
			Name        []xmlText               `xml:"name"`
			Summary     []xmlText               `xml:"summary"`
			Description []translatedDescription `xml:"description"`
		} `xml:"x-variants>variant"`
	}
	reader := xml.NewDecoder(bytes.NewReader(data))
	if err := reader.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse OS metainfo: %w", err)
	}
	if doc.Type != "operating-system" || strings.TrimSpace(doc.ID) == "" {
		return nil, fmt.Errorf("expected an operating-system component with an ID")
	}
	for {
		token, err := reader.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := token.(type) {
		case xml.Comment, xml.ProcInst:
			continue
		case xml.CharData:
			if len(bytes.TrimSpace(t)) == 0 {
				continue
			}
		}
		return nil, fmt.Errorf("unexpected XML after operating-system component")
	}

	result := make([]Variant, 0, len(doc.Variants))
	for _, v := range doc.Variants {
		result = append(result, Variant{
			Image: strings.TrimSpace(v.Image), Conditions: v.Conditions,
			Name: translations(v.Name), Summary: translations(v.Summary),
			Description: descriptionTranslations(v.Description),
		})
	}
	return result, nil
}
