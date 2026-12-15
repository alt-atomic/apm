// Atomic Package Manager
// Copyright (C) 2025 Дмитрий Удалов dmitry@udalov.online
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package swcat

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"altlinux.space/alt-atomic/apm/internal/common/app"
	"altlinux.space/alt-atomic/apm/internal/common/reply"

	"go.alt-gnome.ru/x/appstream"
)

type Service struct {
	path     string
	reporter *reply.Reporter
}

func NewSwCatService(path string, reporter *reply.Reporter) *Service {
	return &Service{path: path, reporter: reporter}
}

func (s *Service) Load(ctx context.Context) (map[string][]appstream.CatalogComponent, error) {
	s.reporter.CreateEventNotification(ctx, reply.StateBefore, reply.WithEventName(reply.EventSystemUpdateApplications))
	defer s.reporter.CreateEventNotification(ctx, reply.StateAfter, reply.WithEventName(reply.EventSystemUpdateApplications))
	files, err := os.ReadDir(s.path)
	if err != nil {
		return nil, fmt.Errorf(app.T_("Cannot read dir %s: %w"), s.path, err)
	}

	pkgMap := make(map[string][]appstream.CatalogComponent)

	for _, f := range files {
		if f.IsDir() || (!strings.HasSuffix(f.Name(), ".xml") && !strings.HasSuffix(f.Name(), ".xml.gz")) {
			continue
		}

		full := filepath.Join(s.path, f.Name())
		data, err := os.ReadFile(full)
		if err != nil {
			return nil, fmt.Errorf(app.T_("Read file %s failed: %w"), full, err)
		}
		if strings.HasSuffix(f.Name(), ".gz") {
			if data, err = decompressGzip(data); err != nil {
				return nil, fmt.Errorf(app.T_("Unpack %s failed: %w"), full, err)
			}
		}

		var cat appstream.Catalog
		if err = xml.Unmarshal(data, &cat); err != nil {
			return nil, fmt.Errorf(app.T_("Parse %s failed: %w"), full, err)
		}

		for _, c := range cat.Components {
			if c.PkgName == "" {
				continue
			}
			sanitizeComponent(&c)
			pkgMap[c.PkgName] = append(pkgMap[c.PkgName], c)
		}
	}

	return pkgMap, nil
}

func sanitizeComponent(c *appstream.CatalogComponent) {
	c.Name = dedupTexts(c.Name)
	c.Summary = dedupTexts(c.Summary)
	c.Description = dedupTexts(c.Description)
	c.DeveloperName = dedupTexts(c.DeveloperName)

	c.Bundles = slices.DeleteFunc(c.Bundles, func(b appstream.Bundle) bool {
		return strings.TrimSpace(b.Value) == ""
	})

	applyLegacyFields(c)
}

func applyLegacyFields(c *appstream.CatalogComponent) {
	if c.UpdateContact == "" {
		if c.LegacyUpdateContact != "" {
			c.UpdateContact = c.LegacyUpdateContact
		} else if c.LegacyXUpdateContact != "" {
			c.UpdateContact = c.LegacyXUpdateContact
		}
	}
	if c.MetadataLicense == "" && c.LegacyMetaLicence != "" {
		c.MetadataLicense = c.LegacyMetaLicence
	}
	legacyLic := c.LegacyLicence
	if legacyLic == "" {
		legacyLic = c.LegacyLicense
	}
	if legacyLic != "" {
		if c.MetadataLicense != "" && c.ProjectLicense == "" {
			c.ProjectLicense = legacyLic
		} else if c.MetadataLicense == "" {
			c.MetadataLicense = legacyLic
		}
	}
	if len(c.Name) == 0 && c.LegacyName != "" {
		c.Name = appstream.LocalizedMap{{Value: c.LegacyName}}
	}
	if len(c.Summary) == 0 && c.LegacySummary != "" {
		c.Summary = appstream.LocalizedMap{{Value: c.LegacySummary}}
	}
	if c.Launchable == nil && c.LegacyLaunch != nil {
		c.Launchable = c.LegacyLaunch
	}
}

func dedupTexts(src appstream.LocalizedMap) appstream.LocalizedMap {
	seen := make(map[string]struct{}, len(src))
	out := make(appstream.LocalizedMap, 0, len(src))
	for _, t := range src {
		key := t.Lang + "\x00" + t.Value
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func decompressGzip(data []byte) ([]byte, error) {
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	defer func(r *gzip.Reader) {
		err = r.Close()
		if err != nil {
			app.Log.Error("decompressGzip", err)
		}
	}(r)
	return io.ReadAll(r)
}
