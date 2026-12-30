package metainfo

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestDescriptionsRejectMalformedFragments(t *testing.T) {
	var fragments map[string]string
	if err := json.Unmarshal([]byte(readFixture(t, "descriptions/invalid-fragments.json")), &fragments); err != nil {
		t.Fatal(err)
	}
	if len(fragments) == 0 {
		t.Fatal("empty malformed-description fixture")
	}
	for name, fragment := range fragments {
		t.Run(name, func(t *testing.T) {
			got, err := descriptions(map[string]string{"C": readFixture(t, "descriptions/valid.xml"), "ru": fragment})
			if err == nil || got != nil {
				t.Fatalf("expected rejection without partial output, got %v, %v", got, err)
			}
		})
	}
}

func TestDescriptionsMultipleTranslations(t *testing.T) {
	got, err := descriptions(map[string]string{
		"ru": readFixture(t, "descriptions/ru.xml"),
		"C":  readFixture(t, "descriptions/default.xml"),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := readFixture(t, "descriptions/translated.xml")
	if got == nil || got.Markup != want {
		t.Fatalf("unexpected descriptions: %+v", got)
	}
}

func TestDescriptionsEmpty(t *testing.T) {
	got, err := descriptions(nil)
	if err != nil || got != nil {
		t.Fatalf("expected absent description, got %v, %v", got, err)
	}
	got, err = descriptions(map[string]string{"C": ""})
	if err != nil || got == nil || got.Markup != "" {
		t.Fatalf("expected empty description, got %v, %v", got, err)
	}
}

func TestOperatingSystemRoundTrip(t *testing.T) {
	condition := VariantCondition{Type: "archs", Op: "in", Value: "x86_64,aarch64"}
	os := OperatingSystem{
		ID:   "org.example.OS",
		Name: map[string]string{"C": "Example", "ru": "Пример"},
		Variants: []Variant{{
			Image:       "example.org/os:latest",
			Summary:     map[string]string{"C": "Default", "ru": "Обычный"},
			Description: map[string]string{"C": readFixture(t, "descriptions/image.xml"), "ru": readFixture(t, "descriptions/image-ru.xml")},
			Conditions:  []VariantCondition{condition},
		}},
	}
	data, err := RenderOperatingSystem(os)
	if err != nil {
		t.Fatal(err)
	}
	variants, err := ParseVariants(data)
	if err != nil || !reflect.DeepEqual(variants, os.Variants) {
		t.Fatalf("roundtrip variants: %+v, err=%v", variants, err)
	}
}

func TestVariantTextWhitespace(t *testing.T) {
	variants, err := ParseVariants([]byte(readFixture(t, "compat/translations.metainfo.xml")))
	if err != nil {
		t.Fatal(err)
	}
	if len(variants) != 1 {
		t.Fatalf("got %d variants, want 1", len(variants))
	}
	v := variants[0]
	if v.Name["C"] != "Example" || v.Summary["C"] != "Example & co" || v.Summary["ru"] != "Пример  ОС\u00a0" {
		t.Fatalf("unexpected variant translations: %+v", v)
	}
}
