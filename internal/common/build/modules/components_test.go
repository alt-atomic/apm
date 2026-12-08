package modules

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"altlinux.space/alt-atomic/apm/internal/common/app"
	pkgbuild "altlinux.space/alt-atomic/apm/pkg/build"
)

const testAlteratorCatalog = "testdata/alterator"

func TestAltComponentsSelection(t *testing.T) {
	for _, tc := range []struct {
		name string
		body AltComponentsBody
		want []string
	}{
		{"edition defaults", AltComponentsBody{Edition: "work"}, []string{"common", "gnome", "kernel-doc", "russian"}},
		{"one section", AltComponentsBody{Edition: "work", Sections: []string{"main"}}, []string{"common", "gnome", "russian"}},
		{"recipe overrides", AltComponentsBody{Edition: "work", Sections: []string{"main"}, Language: "en", Desktop: "KDE"}, []string{"common", "english", "plasma"}},
		{"direct selection", AltComponentsBody{Components: []string{"editor", "base", "editor"}}, []string{"common", "empty-desktop", "gnome", "kernel-doc", "plasma"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := tc.body
			body.CatalogDir = testAlteratorCatalog
			original := slices.Clone(body.Components)
			got, err := body.resolvePackages()
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("resolvePackages() = %v, %v; want %v", got, err, tc.want)
			}
			if !slices.Equal(body.Components, original) {
				t.Fatalf("recipe components changed from %v to %v", original, body.Components)
			}
		})
	}
}

func TestAltComponentsPackageArchitecture(t *testing.T) {
	for _, tc := range []struct {
		name string
		pkg  componentPackage
		want bool
	}{
		{"allowed", componentPackage{Arch: []string{"x86_64"}}, true},
		{"other architecture", componentPackage{Arch: []string{"aarch64"}}, false},
		{"excluded", componentPackage{ExcludeArch: []string{"x86_64"}}, false},
		{"other exclusion", componentPackage{ExcludeArch: []string{"aarch64"}}, true},
		{"empty allowlist", componentPackage{Arch: []string{}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.pkg.matches("x86_64", "", ""); got != tc.want {
				t.Errorf("matches() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAltComponentsInvalidSelection(t *testing.T) {
	for _, tc := range []struct {
		body AltComponentsBody
		want string
	}{
		{AltComponentsBody{}, "specify components or edition"},
		{AltComponentsBody{Edition: "work", Components: []string{"editor"}}, "mutually exclusive"},
		{AltComponentsBody{Components: []string{"editor"}, Sections: []string{"main"}}, "sections require an edition"},
		{AltComponentsBody{Edition: "work", Sections: []string{"missing"}}, "no section \"missing\""},
		{AltComponentsBody{Components: []string{"empty"}}, "packages table"},
		{AltComponentsBody{Components: []string{"../editor"}}, "invalid component name"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			body := tc.body
			body.CatalogDir = testAlteratorCatalog
			if _, err := body.resolvePackages(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("resolvePackages() error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestAltComponentsEditionWithoutSections(t *testing.T) {
	_, err := (alteratorEdition{}).componentsForSections("empty", nil)
	if err == nil || !strings.Contains(err.Error(), "has no sections") {
		t.Fatalf("componentsForSections() error = %v, want missing sections", err)
	}
}

type componentTestLog struct {
	app.LoggerImpl
	warnings []string
}

func (l *componentTestLog) Warn(args ...any) {
	l.warnings = append(l.warnings, fmt.Sprint(args...))
}

func TestAltComponentsSkipKernelPackages(t *testing.T) {
	log := &componentTestLog{LoggerImpl: app.Log}
	app.Log = log
	t.Cleanup(func() { app.Log = log.LoggerImpl })
	got, err := (AltComponentsBody{CatalogDir: testAlteratorCatalog, Components: []string{"base", "base"}}).resolvePackages()
	if err != nil || !slices.Equal(got, []string{"common", "kernel-doc"}) {
		t.Fatalf("resolvePackages() = %v, %v; want [common kernel-doc]", got, err)
	}
	var skipped []string
	for _, name := range []string{"driver", "kernel-headers-common", "kernel-image", "kernel-modules-drm"} {
		skipped = append(skipped, fmt.Sprintf("Skipping package %s from component base: managed by the kernel module", name))
	}
	if !slices.Equal(log.warnings, skipped) {
		t.Errorf("warnings = %v, want %v", log.warnings, skipped)
	}
}

func TestAltComponentsExecute(t *testing.T) {
	cfg, err := pkgbuild.ReadAndParseConfig("testdata/alt-components.yaml")
	if err != nil {
		t.Fatal(err)
	}
	d := &fakeDomain{}
	if _, err := cfg.Modules[0].Body.Execute(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if len(d.installCalls) != 1 || !slices.Equal(d.installCalls[0], []string{"common", "kernel-doc"}) {
		t.Fatalf("installCalls = %v, want [[common kernel-doc]]", d.installCalls)
	}
}

func TestAltComponentsEmptySkipsAPT(t *testing.T) {
	body := AltComponentsBody{CatalogDir: testAlteratorCatalog, Edition: "work", Sections: []string{"optional"}}
	d := &fakeDomain{}
	if _, err := body.Execute(t.Context(), d); err != nil {
		t.Fatal(err)
	}
	if len(d.installCalls) != 0 {
		t.Fatalf("empty selection called InstallPackages with %v", d.installCalls)
	}
}
