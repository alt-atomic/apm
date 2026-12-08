package modules

import (
	"cmp"
	"context"
	"fmt"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"altlinux.space/alt-atomic/apm/internal/common/app"
	pkgbuild "altlinux.space/alt-atomic/apm/pkg/build"
)

type AltComponentsBody struct {
	// Корень каталога Alterator с подкаталогами components и editions. По умолчанию /usr/share/alterator.
	CatalogDir string `yaml:"catalog-dir,omitempty" json:"catalog-dir,omitempty"`

	// Имена компонентов при прямом выборе, например postgresql17.
	Components []string `yaml:"components,omitempty" json:"components,omitempty" conflicts:"Edition"`

	// Имя редакции для выбора компонентов по секциям, например edition_good_server.
	Edition string `yaml:"edition,omitempty" json:"edition,omitempty"`

	// Секции редакции, из которых брать компоненты. По умолчанию выбираются все секции.
	Sections []string `yaml:"sections,omitempty" json:"sections,omitempty" needs:"Edition"`

	// Рабочее окружение. По умолчанию берётся из редакции. Если оно нигде не задано, подходят все окружения.
	Desktop string `yaml:"desktop,omitempty" json:"desktop,omitempty"`

	// Язык образа. По умолчанию берётся из редакции. Без языка выбираются только пакеты без языкового ограничения.
	Language string `yaml:"language,omitempty" json:"language,omitempty"`
}

const (
	alteratorDataDir   = "/usr/share/alterator"
	editionEntryType   = "Edition"
	componentEntryType = "Component"

	kernelImagePackage   = "kernel-image"
	kernelModulesPackage = "kernel-modules"
	kernelHeadersPackage = "kernel-headers"
)

type componentPackage struct {
	Arch         []string `toml:"arch"`
	ExcludeArch  []string `toml:"exclude_arch"`
	Desktop      []string `toml:"desktop"`
	Language     string   `toml:"language"`
	ImageIgnore  bool     `toml:"image_ignore"`
	KernelModule bool     `toml:"kernel_module"`
}

func (b AltComponentsBody) Execute(ctx context.Context, bc pkgbuild.RuntimeContext) (any, error) {
	return withDomain(ctx, bc, b.run)
}

func (b AltComponentsBody) run(ctx context.Context, svc DomainContext) (any, error) {
	packages, err := b.resolvePackages()
	if err != nil {
		return nil, err
	}
	if len(packages) == 0 {
		return nil, nil
	}
	app.Log.Info(fmt.Sprintf("Installing packages from ALT components: %s", strings.Join(packages, ", ")))
	return nil, svc.InstallPackages(ctx, packages)
}

func isComponentKernelPackage(name string) bool {
	for _, prefix := range []string{kernelImagePackage, kernelModulesPackage, kernelHeadersPackage} {
		if name == prefix || strings.HasPrefix(name, prefix+"-") {
			return true
		}
	}
	return false
}

func readAlteratorEntry(catalogDir, entryType, name string, dest any) error {
	kind := strings.ToLower(entryType)
	if !fs.ValidPath(name) || name == "." || strings.Contains(name, "/") {
		return fmt.Errorf("invalid %s name %q", kind, name)
	}
	file := filepath.Join(catalogDir, kind+"s", name, name+"."+kind)
	if _, err := toml.DecodeFile(file, dest); err != nil {
		return fmt.Errorf("read %s: %w", file, err)
	}
	return nil
}

func (b AltComponentsBody) resolvePackages() ([]string, error) {
	b.CatalogDir = cmp.Or(b.CatalogDir, alteratorDataDir)
	if b.Edition != "" {
		if len(b.Components) != 0 {
			return nil, fmt.Errorf("%s: components and edition are mutually exclusive", TypeAltComponents)
		}
		return b.resolveEditionPackages()
	}
	if len(b.Sections) != 0 {
		return nil, fmt.Errorf("%s: sections require an edition", TypeAltComponents)
	}
	if len(b.Components) == 0 {
		return nil, fmt.Errorf("%s: specify components or edition", TypeAltComponents)
	}
	return b.collectPackages(slices.Clone(b.Components))
}

type alteratorEdition struct {
	Type      string
	Desktop   string `toml:"desktop_environment"`
	Languages struct{ Default string }
	Sections  map[string]struct{ Components []string }
}

func (b AltComponentsBody) resolveEditionPackages() ([]string, error) {
	var edition alteratorEdition
	if err := readAlteratorEntry(b.CatalogDir, editionEntryType, b.Edition, &edition); err != nil {
		return nil, err
	}
	if edition.Type != editionEntryType {
		return nil, fmt.Errorf("%q is not an Alterator edition", b.Edition)
	}
	names, err := edition.componentsForSections(b.Edition, b.Sections)
	if err != nil {
		return nil, err
	}
	b.Desktop = cmp.Or(b.Desktop, edition.Desktop)
	b.Language = cmp.Or(b.Language, edition.Languages.Default)
	return b.collectPackages(names)
}

func (e alteratorEdition) componentsForSections(editionName string, sections []string) ([]string, error) {
	if len(e.Sections) == 0 {
		return nil, fmt.Errorf("edition %q has no sections", editionName)
	}

	if len(sections) == 0 {
		sections = slices.Sorted(maps.Keys(e.Sections))
	}
	var names []string
	for _, name := range sections {
		section, ok := e.Sections[name]
		if !ok {
			return nil, fmt.Errorf("edition %q has no section %q", editionName, name)
		}
		names = append(names, section.Components...)
	}
	return names, nil
}

func (b AltComponentsBody) collectPackages(names []string) ([]string, error) {
	arch := pkgbuild.RPMArch()
	slices.Sort(names)
	var packages []string
	for _, name := range slices.Compact(names) {
		selected, err := b.readComponentPackages(name, arch)
		if err != nil {
			return nil, err
		}
		packages = append(packages, selected...)
	}
	slices.Sort(packages)
	return slices.Compact(packages), nil
}

func (b AltComponentsBody) readComponentPackages(name, arch string) ([]string, error) {
	var component struct {
		Type     string
		Packages map[string]componentPackage
	}
	if err := readAlteratorEntry(b.CatalogDir, componentEntryType, name, &component); err != nil {
		return nil, err
	}
	if component.Type != componentEntryType || component.Packages == nil {
		return nil, fmt.Errorf("%q must be an Alterator component with a packages table", name)
	}
	var packages []string
	for _, rpm := range slices.Sorted(maps.Keys(component.Packages)) {
		p := component.Packages[rpm]
		if p.KernelModule || isComponentKernelPackage(rpm) {
			app.Log.Warn(fmt.Sprintf("Skipping package %s from component %s: managed by the kernel module", rpm, name))
			continue
		}
		if p.matches(arch, b.Desktop, b.Language) {
			packages = append(packages, rpm)
		}
	}
	return packages, nil
}

func (p componentPackage) matches(arch, desktop, language string) bool {
	if p.ImageIgnore || slices.Contains(p.ExcludeArch, arch) {
		return false
	}
	if p.Arch != nil && !slices.Contains(p.Arch, arch) {
		return false
	}
	if desktop != "" && p.Desktop != nil && !slices.Contains(p.Desktop, desktop) {
		return false
	}
	return p.Language == "" || p.Language == language
}

func init() {
	pkgbuild.Register(TypeAltComponents, func() pkgbuild.Body { return &AltComponentsBody{} })
}
