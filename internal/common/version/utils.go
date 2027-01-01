// Atomic Package Manager
// Copyright (C) 2025 Vladimir Romanov <rirusha@altlinux.org>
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

package version

import (
	"fmt"
	"strconv"
	"strings"

	pkgbuild "altlinux.space/alt-atomic/apm/pkg/build"
)

type Version struct {
	Major   int
	Minor   int
	Patch   int
	Commits int
	Value   string
}

// ToBuildVersion конвертирует версию в тип версии движка сборки.
func (v *Version) ToBuildVersion() pkgbuild.Version {
	if v == nil {
		return pkgbuild.Version{}
	}
	return pkgbuild.Version{
		Major:   v.Major,
		Minor:   v.Minor,
		Patch:   v.Patch,
		Commits: v.Commits,
		Value:   v.Value,
	}
}

func ParseVersion(version string) (*Version, error) {
	var ver Version
	var err error

	parts := strings.Split(version, "+")
	if len(parts) == 2 {
		ver.Commits, err = strconv.Atoi(parts[1])
		if err != nil {
			return nil, fmt.Errorf("wrong version format: invalid commits %q", parts[1])
		}
	}
	version, rc := strings.CutSuffix(strings.TrimPrefix(parts[0], "v"), ".rc")

	parts = strings.Split(version, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("wrong version format: expected 3 parts, got %d", len(parts))
	}

	ver.Major, err = strconv.Atoi(parts[0])
	if err != nil {
		return nil, fmt.Errorf("wrong version format: invalid major %q", parts[0])
	}

	ver.Minor, err = strconv.Atoi(parts[1])
	if err != nil {
		return nil, fmt.Errorf("wrong version format: invalid minor %q", parts[1])
	}

	ver.Patch, err = strconv.Atoi(parts[2])
	if err != nil {
		return nil, fmt.Errorf("wrong version format: invalid patch %q", parts[2])
	}

	ver.Value = fmt.Sprintf("%d.%d.%d", ver.Major, ver.Minor, ver.Patch)
	if rc {
		ver.Value += ".rc"
	}
	if ver.Commits != 0 {
		ver.Value += fmt.Sprintf("+%d", ver.Commits)
	}

	return &ver, nil
}
