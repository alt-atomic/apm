package metainfo

import "testing"

func TestCurrentDistroComponentID(t *testing.T) {
	id, err := CurrentOSComponentID()
	if err != nil {
		t.Fatal(err)
	}
	if id == "" {
		t.Fatal("empty OS component ID")
	}
}

func TestOSComponentMissing(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	found, err := OSComponentExists("org.example.apm-test-nonexistent-system-component")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Fatal("unexpected operating-system component")
	}
}

func TestDistroComponentID(t *testing.T) {
	for _, tc := range []struct{ id, home, want string }{
		{"alt", "https://www.alt-linux.org/os", "org.alt_linux.alt"},
		{"org.example.OS", "https://example.net/", "org.example.OS"},
		{"local.example.OS", "https://example.net/", "net.example.local.example.OS"},
		{"minimal", "", "minimal"},
	} {
		got, err := distroComponentID(tc.id, tc.home)
		if err != nil || got != tc.want {
			t.Errorf("distroComponentID(%q, %q) = %q, %v; want %q", tc.id, tc.home, got, err, tc.want)
		}
	}
}
