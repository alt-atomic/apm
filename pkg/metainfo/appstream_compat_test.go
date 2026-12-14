//go:build appstreamcompat

package metainfo

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func appStreamReference(t *testing.T, result any, input string, args ...string) {
	t.Helper()
	cmd := exec.Command("python3", append([]string{"testdata/appstream-reference.py"}, args...)...)
	cmd.Stdin = strings.NewReader(input)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	require.NoError(t, err, "%s", stderr.String())
	require.NoError(t, json.Unmarshal(output, result))
}

func TestAppStreamCurrentOSComponentID(t *testing.T) {
	var reference string
	appStreamReference(t, &reference, "", "os-id")
	id, err := CurrentOSComponentID()
	require.NoError(t, err)
	require.NotEmpty(t, reference)
	require.Equal(t, reference, id)
}

func TestAppStreamCatalogLookup(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", filepath.Join(root, "cache"))
	const catalog = "usr/share/swcatalog/xml"
	const shared = "org.example.Shared"
	const other = "org.example.Other"
	const generic = "org.example.Generic"
	const missing = "org.example.Missing"

	// Generate a real XML catalog using the reference CLI.
	dir := filepath.Join(root, catalog)
	require.NoError(t, os.MkdirAll(dir, 0700))
	out, err := exec.Command("appstreamcli", "convert", "--format=xml", "testdata/compat/base.yml", filepath.Join(dir, "base.xml")).CombinedOutput()
	require.NoError(t, err, "%s", out)

	writeOSSource(t, root, catalog+"/override.xml.gz", readFixture(t, "compat/override.xml"))

	ids := []string{shared, other, generic, missing}
	var reference map[string][]string
	appStreamReference(t, &reference, "", append([]string{"lookup", dir}, ids...)...)
	require.Equal(t, map[string][]string{
		shared: {"Preferred OS"}, other: {"Other OS"}, generic: {}, missing: {},
	}, reference)

	got, err := lookupOSComponents(root, ids)
	require.NoError(t, err)
	for _, id := range ids {
		if len(reference[id]) == 0 {
			require.NotContains(t, got, id)
			continue
		}
		var c struct {
			ID   string `xml:"id"`
			Name string `xml:"name"`
		}
		require.NoError(t, xml.Unmarshal([]byte(got[id]), &c))
		require.Equal(t, id, c.ID)
		require.Equal(t, reference[id][0], c.Name)
	}
	variants, err := ParseVariants([]byte(got[shared]))
	require.NoError(t, err)
	require.Len(t, variants, 1)
	require.Equal(t, "example.org/preferred:latest", variants[0].Image)
}

func TestAppStreamVariantTranslations(t *testing.T) {
	const id = "org.example.OS"
	for _, style := range []string{"metainfo", "catalog"} {
		t.Run(style, func(t *testing.T) {
			input := readFixture(t, "compat/translations."+style+".xml")
			sources, err := scanOSComponents(strings.NewReader(input), map[string]bool{id: true})
			require.NoError(t, err)
			require.Len(t, sources, 1)
			doc, err := CompactXML(sources[0].xml)
			require.NoError(t, err)
			vs, err := ParseVariants([]byte(doc))
			require.NoError(t, err)
			require.Len(t, vs, 1)
			// libappstream indents list items when serializing descriptions.
			spacing := regexp.MustCompile(`>\s+<`)
			for _, lang := range []string{"C", "ru"} {
				var ref [3]string
				appStreamReference(t, &ref, input, "fields", style, lang)
				require.Equal(t, ref[0], vs[0].Name[lang], lang)
				require.Equal(t, ref[1], vs[0].Summary[lang], lang)
				require.Equal(t, spacing.ReplaceAllString(ref[2], "><"), vs[0].Description[lang], lang)
			}
		})
	}
}
