package metainfo

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// Token resolves namespaces for matching. Keep the original prefixes as well,
// since extension elements can use them even in attribute values.
type sourceTokens struct {
	reader  *xml.Decoder
	literal xml.Token
}

func qualified(n xml.Name) xml.Name {
	if n.Space != "" {
		return xml.Name{Local: n.Space + ":" + n.Local}
	}
	return n
}

func (s *sourceTokens) Token() (xml.Token, error) {
	t, err := s.reader.RawToken()
	s.literal = t
	switch v := t.(type) {
	case xml.StartElement:
		start := v.Copy()
		start.Name = qualified(start.Name)
		for i := range start.Attr {
			start.Attr[i].Name = qualified(start.Attr[i].Name)
		}
		s.literal = start
	case xml.EndElement:
		s.literal = xml.EndElement{Name: qualified(v.Name)}
	case xml.Directive:
		if strings.HasPrefix(string(v), "DOCTYPE") {
			err = readEntities(s.reader, string(v))
		}
	}
	return t, err
}

// encoding/xml handles predefined and numeric entities. Also accept simple
// text declarations in an internal subset, without loading external resources.
var textEntity = regexp.MustCompile(`^<!ENTITY\s+([^%\s]+)\s+(?:"([^"<%]*)"|'([^'<%]*)'|(?:SYSTEM|PUBLIC)\s+(?:"[^"]*"|'[^']*')(?:\s+(?:"[^"]*"|'[^']*'))?)\s*>`)

func readEntities(d *xml.Decoder, directive string) error {
	_, subset, ok := strings.Cut(directive, "[")
	if !ok {
		return nil
	}
	subset, ok = strings.CutSuffix(strings.TrimSpace(subset), "]")
	if !ok {
		return errors.New("invalid XML internal subset")
	}
	d.Entity = make(map[string]string)
	for subset = strings.TrimSpace(subset); subset != ""; subset = strings.TrimSpace(subset) {
		m := textEntity.FindStringSubmatch(subset)
		if m == nil {
			return errors.New("unsupported XML declaration in internal subset")
		}
		// Decode character references in the literal with the standard decoder.
		// Nested custom entities and parameter entities are unsupported.
		var value string
		if err := xml.Unmarshal([]byte("<v>"+m[2]+m[3]+"</v>"), &value); err != nil {
			return err
		}
		if _, exists := d.Entity[m[1]]; !exists {
			d.Entity[m[1]] = value
		}
		subset = subset[len(m[0]):]
	}
	return nil
}

func appstreamElement(n xml.Name, local string) bool {
	return n.Local == local && (n.Space == "" || n.Space == "https://specifications.freedesktop.org/metainfo/1.0")
}

func attribute(attrs []xml.Attr, key string) string {
	for _, a := range attrs {
		if a.Name == (xml.Name{Local: key}) {
			return a.Value
		}
	}
	return ""
}

// Make a catalog child standalone, including namespace declarations used only
// by vendor extensions, and inherited XML attributes.
func inheritCatalog(start xml.StartElement, catalog []xml.Attr) xml.StartElement {
	for _, parent := range catalog {
		key := parent.Name.Local
		if key != "xmlns" && !strings.HasPrefix(key, "xmlns:") && key != "xml:lang" && key != "xml:space" && key != "xml:base" {
			continue
		}
		found := false
		for i, a := range start.Attr {
			if a.Name != parent.Name {
				continue
			}
			if key == "xml:base" {
				base, err := url.Parse(parent.Value)
				if err == nil {
					if resolved, err := base.Parse(a.Value); err == nil {
						start.Attr[i].Value = resolved.String()
					}
				}
			}
			found = true
			break
		}
		if !found {
			start.Attr = append(start.Attr, parent)
		}
	}
	return start
}

type componentReader struct {
	*xml.Decoder
	source *sourceTokens
}

func newComponentReader(r io.Reader) componentReader {
	s := &sourceTokens{reader: xml.NewDecoder(r)}
	return componentReader{xml.NewTokenDecoder(s), s}
}

// Read one subtree, retaining extension markup and the first AppStream ID.
func (r componentReader) component(start xml.StartElement, compact bool) (osSource, error) {
	var out, id strings.Builder
	e := xml.NewEncoder(&out)
	if err := e.EncodeToken(start); err != nil {
		return osSource{}, err
	}
	depth := 1
	foundID, inID := false, false
	for depth > 0 {
		t, err := r.Token()
		if err != nil {
			return osSource{}, err
		}
		switch v := t.(type) {
		case xml.StartElement:
			if !foundID && depth == 1 && appstreamElement(v.Name, "id") {
				foundID, inID = true, true
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 1 {
				inID = false
			}
		case xml.CharData:
			if inID {
				id.Write(v)
			}
		case xml.Comment, xml.ProcInst:
			if compact {
				continue
			}
		case xml.Directive:
			return osSource{}, errors.New("unexpected XML directive in component")
		}
		if err := e.EncodeToken(r.source.literal); err != nil {
			return osSource{}, err
		}
	}
	if err := e.Close(); err != nil {
		return osSource{}, err
	}
	return osSource{id: strings.TrimSpace(id.String()), xml: out.String()}, nil
}

// nextElement skips the XML prolog and whitespace between catalog entries.
func (r componentReader) nextElement() (xml.Token, error) {
	for {
		t, err := r.Token()
		if err != nil {
			return nil, err
		}
		switch v := t.(type) {
		case xml.StartElement, xml.EndElement:
			return t, nil
		case xml.CharData:
			if len(bytes.TrimSpace(v)) > 0 {
				return nil, errors.New("unexpected XML text outside component")
			}
		}
	}
}

func scanOSComponents(input io.Reader, wanted map[string]bool) ([]osSource, error) {
	r := newComponentReader(input)
	t, err := r.nextElement()
	if err != nil {
		return nil, err
	}
	root := t.(xml.StartElement)
	catalog := appstreamElement(root.Name, "components")
	var inherited []xml.Attr
	if catalog {
		inherited = r.source.literal.(xml.StartElement).Attr
	}
	priority, _ := strconv.Atoi(attribute(inherited, "priority"))
	var result []osSource
	for {
		if catalog {
			t, err = r.nextElement()
			if err != nil {
				return nil, err
			}
			if _, end := t.(xml.EndElement); end {
				break
			}
		}
		start := t.(xml.StartElement)
		if appstreamElement(start.Name, "component") && attribute(start.Attr, "type") == "operating-system" {
			src, err := r.component(inheritCatalog(r.source.literal.(xml.StartElement), inherited), false)
			if err != nil {
				return nil, err
			}
			if wanted[src.id] {
				src.priority = priority
				if p := attribute(start.Attr, "priority"); p != "" {
					src.priority, _ = strconv.Atoi(p)
				}
				result = append(result, src)
			}
		} else if err := r.Skip(); err != nil {
			return nil, err
		}
		if !catalog {
			break
		}
	}
	return result, r.endDocument()
}

func (r componentReader) endDocument() error {
	_, err := r.nextElement()
	if err == io.EOF {
		return nil
	}
	if err == nil {
		return errors.New("unexpected second XML root")
	}
	return err
}

// CompactXML serializes the root on one line for an OCI label, preserving
// line breaks in text and attributes as character references.
func CompactXML(data string) (string, error) {
	if data == "" {
		return "", nil
	}
	r := newComponentReader(strings.NewReader(data))
	if _, err := r.nextElement(); err != nil {
		return "", err
	}
	src, err := r.component(r.source.literal.(xml.StartElement), true)
	if err != nil {
		return "", err
	}
	if err := r.endDocument(); err != nil {
		return "", err
	}
	return strings.NewReplacer("\r", "&#13;", "\n", "&#10;").Replace(src.xml), nil
}
