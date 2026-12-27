package icon

import (
	"bytes"
	_ "embed"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"go.alt-gnome.ru/x/appstream"
)

//go:embed testdata/editor.xml
var editorCatalog []byte

//go:embed testdata/editor-hidpi.xml
var editorHiDPICatalog []byte

func TestLoadSWCatalogsPreservesIconScale(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "editor.xml"), editorCatalog, 0600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "editor-hidpi.xml"), editorHiDPICatalog, 0600))

	packages, err := NewSwCatIconService(dir, "", nil).LoadSWCatalogs(t.Context())
	require.NoError(t, err)
	require.Len(t, packages, 1)
	require.Equal(t, "editor", packages[0].PkgName)
	require.Equal(t, []appstream.Icon{
		{Type: "cached", Width: 64, Height: 64, Value: "editor.png"},
		{Type: "cached", Width: 64, Height: 64, Scale: 2, Value: "editor.png"},
	}, packages[0].Icons)
}

func TestCompressDecompressRoundtrip(t *testing.T) {
	testData := [][]byte{
		[]byte("simple icon data"),
		{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A},
		bytes.Repeat([]byte{0xFF}, 10000),
		{},
	}

	for i, original := range testData {
		compressed, err := compressIcon(original)
		if err != nil {
			t.Fatalf("case %d: compressIcon failed: %v", i, err)
		}

		decompressed, err := decompressIcon(compressed)
		if err != nil {
			t.Fatalf("case %d: decompressIcon failed: %v", i, err)
		}

		if !bytes.Equal(decompressed, original) {
			t.Errorf("case %d: roundtrip mismatch: got %d bytes, want %d bytes", i, len(decompressed), len(original))
		}
	}
}
