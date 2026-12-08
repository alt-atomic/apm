// Atomic Package Manager
// Copyright (C) 2026 Vladimir Romanov rirusha@altlinux.org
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

package build

import "runtime"

var archMap = map[string]string{
	"amd64":   "x86_64",
	"386":     "i586",
	"arm":     "armh",
	"arm64":   "aarch64",
	"loong64": "loongarch64",
}

// RPMArch returns the RPM architecture name for runtime.GOARCH.
func RPMArch() string {
	if v, ok := archMap[runtime.GOARCH]; ok {
		return v
	}

	return runtime.GOARCH
}
