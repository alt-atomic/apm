package system

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"altlinux.space/alt-atomic/apm/internal/common/dbusv2"
	"altlinux.space/alt-atomic/apm/internal/common/dbusv2/wire"
	"altlinux.space/alt-atomic/apm/internal/domain/system/appstream"
	"altlinux.space/alt-atomic/apm/pkg/metainfo"
)

func TestPackagesIntrospectionV2MatchesAPI(t *testing.T) {
	if err := dbusv2.VerifyIntrospection(packagesIntrospectionV2, &PackagesV2{}); err != nil {
		t.Fatal(err)
	}
}

func TestPackageOperationOptionsDecodeAptConfig(t *testing.T) {
	var options struct {
		aptOperationOptions
		NoUpdate bool `json:"noUpdate"`
	}
	err := wire.DecodeOptions(`{"aptConfig":{"Acquire::Retries":"3"},"noUpdate":true}`, &options)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"Acquire::Retries": "3"}
	if !reflect.DeepEqual(options.AptConfig, want) || !options.NoUpdate {
		t.Fatalf("decoded options = %+v, want aptConfig=%v noUpdate=true", options, want)
	}
}

func TestImageIntrospectionV2MatchesAPI(t *testing.T) {
	if err := dbusv2.VerifyIntrospection(imageIntrospectionV2, &ImageV2{}); err != nil {
		t.Fatal(err)
	}
}

func TestApplicationsIntrospectionV2MatchesAPI(t *testing.T) {
	if err := dbusv2.VerifyIntrospection(applicationsIntrospectionV2, &ApplicationsV2{}); err != nil {
		t.Fatal(err)
	}
}

func TestParseOSVariantsV2(t *testing.T) {
	api := &ApplicationsV2{ctx: t.Context(), actions: &appstream.Actions{}}
	readXML := func(name string) string {
		t.Helper()
		data, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	raw, dbusErr := api.ParseOSVariants(readXML("with-variant.metainfo.xml"))
	if dbusErr != nil {
		t.Fatal(dbusErr)
	}
	var variants []metainfo.Variant
	if err := json.Unmarshal([]byte(raw), &variants); err != nil {
		t.Fatal(err)
	}
	if len(variants) != 1 || variants[0].Image != "example.org/os:stable" || variants[0].Name["ru"] != "ОС" {
		t.Fatalf("unexpected variants: %s", raw)
	}
	raw, dbusErr = api.ParseOSVariants(readXML("no-variants.metainfo.xml"))
	if raw != "[]" || dbusErr != nil {
		t.Fatalf("empty variants: %q, %v", raw, dbusErr)
	}
	if _, err := api.ParseOSVariants(readXML("incomplete.xml")); err == nil || err.Name != "org.altlinux.APM.Error.Validation" {
		t.Fatalf("expected a validation error for malformed MetaInfo, got %v", err)
	}
}

func TestGetOSMetainfoV2Missing(t *testing.T) {
	api := &ApplicationsV2{ctx: t.Context(), actions: &appstream.Actions{}}
	data, err := api.GetOSMetainfo("org.example.apm-test-nonexistent-system-component")
	if err != nil || data != "" {
		t.Fatalf("missing component: got %q, %v", data, err)
	}
}
