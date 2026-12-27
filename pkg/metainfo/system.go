package metainfo

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/klauspost/compress/zstd"
)

// LookupOSComponent returns a standalone XML document, including vendor extensions.
// An empty ID selects the running OS. A missing component yields an empty string.
func LookupOSComponent(id string) (string, error) {
	if id == "" {
		var err error
		id, err = CurrentOSComponentID()
		if err != nil {
			return "", err
		}
	}
	components, err := LookupOSComponents([]string{id})
	return components[id], err
}

// LookupOSComponents searches the system AppStream XML sources once for all IDs.
func LookupOSComponents(ids []string) (map[string]string, error) {
	return lookupOSComponents("/", ids)
}

type osSource struct {
	id       string
	priority int
	xml      string
}

type osMatch struct {
	osSource
	path      string
	duplicate string
	catalog   bool
}

func lookupOSComponents(root string, ids []string) (map[string]string, error) {
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			wanted[id] = true
		}
	}
	result := make(map[string]string)
	if len(wanted) == 0 {
		return result, nil
	}
	matches := make(map[string]osMatch)
	// Same OS XML locations as AsPool. Catalogs take precedence over local
	// MetaInfo at equal priority. Never source system metadata from user paths.
	for _, location := range []string{"usr/share/swcatalog/xml", "var/lib/swcatalog/xml", "var/cache/swcatalog/xml", "usr/share/metainfo"} {
		dir := filepath.Join(root, location)
		entries, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		catalog := location != "usr/share/metainfo"
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !(strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".xml.gz") || strings.HasSuffix(name, ".xml.zst")) {
				continue
			}
			path := filepath.Join(dir, name)
			sources, err := readOSFile(path, wanted)
			if err != nil {
				// An unrelated broken catalog must not hide valid components in other files.
				slog.Warn("read AppStream XML", "path", path, "error", err)
				continue
			}
			for _, src := range sources {
				old, ok := matches[src.id]
				switch {
				case !ok || src.priority > old.priority:
					matches[src.id] = osMatch{osSource: src, catalog: catalog, path: path}
				case src.priority == old.priority && catalog == old.catalog:
					old.duplicate = path
					matches[src.id] = old
				}
			}
		}
	}
	for _, id := range ids {
		if m, ok := matches[id]; ok {
			if m.duplicate != "" {
				return nil, fmt.Errorf("ambiguous operating-system component %s at priority %d in %s and %s", id, m.priority, m.path, m.duplicate)
			}
			result[id] = m.xml
		}
	}
	return result, nil
}

func readOSFile(path string, wanted map[string]bool) ([]osSource, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var r io.Reader = f
	switch filepath.Ext(path) {
	case ".gz":
		gz, err := gzip.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		r = gz
	case ".zst":
		z, err := zstd.NewReader(f)
		if err != nil {
			return nil, err
		}
		defer z.Close()
		r = z
	}
	return scanOSComponents(r, wanted)
}
