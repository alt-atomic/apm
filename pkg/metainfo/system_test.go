package metainfo

import (
	"bytes"
	"compress/gzip"
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

func readFixture(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	require.NoError(t, err)
	return string(data)
}

func writeOSSource(t *testing.T, root, filename, doc string) {
	t.Helper()
	path := filepath.Join(root, filename)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0700))
	var buffer bytes.Buffer
	switch filepath.Ext(filename) {
	case ".gz":
		w := gzip.NewWriter(&buffer)
		_, err := io.WriteString(w, doc)
		require.NoError(t, err)
		require.NoError(t, w.Close())
	case ".zst":
		w, err := zstd.NewWriter(&buffer)
		require.NoError(t, err)
		_, err = io.WriteString(w, doc)
		require.NoError(t, err)
		require.NoError(t, w.Close())
	default:
		buffer.WriteString(doc)
	}
	require.NoError(t, os.WriteFile(path, buffer.Bytes(), 0600))
}

func TestLookupOSSourcePriority(t *testing.T) {
	root := t.TempDir()
	writeOSSource(t, root, "usr/share/metainfo/arbitrary.xml", readFixture(t, "lookup/os.xml"))
	writeOSSource(t, root, "var/lib/swcatalog/xml/a.xml.gz", readFixture(t, "lookup/priority.xml"))
	writeOSSource(t, root, "var/cache/swcatalog/xml/b.xml.zst", readFixture(t, "lookup/override.xml"))
	writeOSSource(t, root, "usr/share/swcatalog/xml/broken.xml", readFixture(t, "invalid/unclosed-start.xml"))
	ids := []string{"org.example.Other", "missing", "org.example.OS", "org.example.OS"}
	got, err := lookupOSComponents(root, ids)
	require.NoError(t, err)
	require.Len(t, got, 2)
	require.Contains(t, got[ids[2]], "Selected source")
	require.Contains(t, got[ids[0]], "<id>org.example.Other</id>")
	require.NotContains(t, got[ids[2]], ids[0])
}

func TestLookupOSAmbiguous(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"a.xml", "b.xml"} {
		writeOSSource(t, root, "usr/share/metainfo/"+file, readFixture(t, "lookup/os.xml"))
	}
	_, err := lookupOSComponents(root, []string{"org.example.OS"})
	require.ErrorContains(t, err, "ambiguous")
	writeOSSource(t, root, "usr/share/swcatalog/xml/installed.xml", readFixture(t, "lookup/catalog.xml"))
	result, err := lookupOSComponents(root, []string{"org.example.OS"})
	require.NoError(t, err)
	require.Contains(t, result["org.example.OS"], "<x-variants>")
}

func TestLookupOSXMLNamespaces(t *testing.T) {
	doc := readFixture(t, "lookup/namespaces.xml")
	pcs, err := scanOSComponents(strings.NewReader(doc), map[string]bool{"org.example.OS": true})
	require.NoError(t, err)
	require.Len(t, pcs, 1)
	out := pcs[0].xml
	require.Contains(t, out, `xmlns:q="urn:q"`)
	require.Contains(t, out, `xml:lang="ru"`)
	require.Contains(t, out, `xml:space="preserve"`)
	require.Contains(t, out, "<!-- Test -->")
	var decoded struct {
		XMLName xml.Name `xml:"https://specifications.freedesktop.org/metainfo/1.0 component"`
		Extra   struct {
			Attr  string `xml:"urn:extra attr,attr"`
			Value string `xml:"urn:extra custom"`
		} `xml:"extra"`
	}
	require.NoError(t, xml.Unmarshal([]byte(out), &decoded))
	require.Equal(t, "q:val", decoded.Extra.Attr)
	require.Equal(t, "значение", decoded.Extra.Value)
}

func TestCompactXML(t *testing.T) {
	doc := readFixture(t, "lookup/compact.xml")
	got, err := CompactXML(doc)
	require.NoError(t, err)
	require.NotContains(t, got, "\n")
	require.NotContains(t, got, "instruction")
	require.NotContains(t, got, "<!--")
	var c struct {
		Name string `xml:"name"`
	}
	require.NoError(t, xml.Unmarshal([]byte(got), &c))
	require.Equal(t, "one\ntwo <", c.Name)
}

func TestLookupXMLInternalEntitiesOnly(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "external")
	require.NoError(t, os.WriteFile(secret, []byte("EXTERNAL-CONTENT"), 0600))
	doc := strings.Replace(readFixture(t, "lookup/entities.xml"), "external-file-uri", "file://"+secret, 1)
	pcs, err := scanOSComponents(strings.NewReader(doc), map[string]bool{"org.example.OS": true})
	require.NoError(t, err)
	require.Len(t, pcs, 1)
	require.Contains(t, pcs[0].xml, "<name>Community OS</name>")
	require.NotContains(t, pcs[0].xml, "EXTERNAL-CONTENT")
	require.NotContains(t, pcs[0].xml, "&external;")
}

func TestStandalonePrefixedComponent(t *testing.T) {
	doc := readFixture(t, "lookup/prefixed.xml")
	sources, err := scanOSComponents(strings.NewReader(doc), map[string]bool{"example.OS": true})
	require.NoError(t, err)
	require.Len(t, sources, 1)
	out, err := CompactXML(sources[0].xml)
	require.NoError(t, err)
	require.Contains(t, out, "<a:component ")
	require.Contains(t, out, `xmlns:a="https://specifications.freedesktop.org/metainfo/1.0"`)
	require.Contains(t, out, `xml:base="https://example.org/os/images/"`)
	require.Contains(t, out, `xml:lang="en"`)
	require.NotContains(t, out, `xml:lang="ru"`)
}

func TestRejectMalformedComponent(t *testing.T) {
	for _, name := range []string{"closing-tag", "mismatched", "two-roots", "trailing-text"} {
		doc := readFixture(t, "invalid/"+name+".xml")
		_, err := scanOSComponents(strings.NewReader(doc), map[string]bool{"org.example.OS": true})
		require.Error(t, err)
		out, err := CompactXML(doc)
		require.Error(t, err)
		require.Empty(t, out)
	}
}
