package metainfo

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/thediveo/osrelease"
)

// The filtered IANA list used by AppStream 1.2.3 for as_utils_is_tld.
//
//go:embed iana-filtered-tld-list.txt
var recognizedTLDs string

// CurrentOSComponentID follows AppStream's as_system_info_get_os_cid using os-release.
func CurrentOSComponentID() (string, error) {
	vars, err := osrelease.NewFromNameErr("/etc/os-release")
	if errors.Is(err, os.ErrNotExist) {
		vars, err = osrelease.NewFromNameErr("/usr/lib/os-release")
	}
	if err != nil {
		return "", err
	}
	return distroComponentID(vars["ID"], vars["HOME_URL"])
}

func distroComponentID(id, homepage string) (string, error) {
	parts := strings.SplitN(id, ".", 3)
	if len(parts) == 3 && parts[0] != "" && strings.Contains(recognizedTLDs, "\n"+parts[0]+"\n") {
		return id, nil
	}
	if homepage != "" {
		id = ReverseDNS(homepage, id)
	}
	if id == "" {
		return "", fmt.Errorf("cannot determine OS component ID from os-release")
	}
	return id, nil
}

func OSComponentExists(id string) (bool, error) {
	doc, err := LookupOSComponent(id)
	return doc != "", err
}
