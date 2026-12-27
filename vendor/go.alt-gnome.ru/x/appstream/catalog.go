// Copyright 2026 ALT Gnome
// SPDX-License-Identifier: MIT

package appstream

import (
	"encoding/xml"
)

type Bundle struct {
	Type  string `xml:"type,attr" json:"type"`
	Value string `xml:",chardata" json:"value"`
}

type CatalogRelease struct {
	Version     string            `xml:"version,attr,omitempty"   json:"version,omitempty"`
	Date        string            `xml:"date,attr,omitempty"      json:"date,omitempty"`
	DateEOL     string            `xml:"date_eol,attr,omitempty"  json:"date_eol,omitempty"`
	Timestamp   int64             `xml:"timestamp,attr,omitempty" json:"timestamp,omitempty"`
	Type        string            `xml:"type,attr,omitempty"      json:"type,omitempty"`
	Urgency     string            `xml:"urgency,attr,omitempty"   json:"urgency,omitempty"`
	Description LocalizedMap      `xml:"description"              json:"description,omitempty"`
	URL         *ReleaseURL       `xml:"url,omitempty"            json:"url,omitempty"`
	Issues      []ReleaseIssue    `xml:"issues>issue"             json:"issues,omitempty"`
	Artifacts   []ReleaseArtifact `xml:"artifacts>artifact"       json:"artifacts,omitempty"`
}

type CatalogComponent struct {
	XMLName xml.Name `xml:"component" json:"-"`

	Type     string `xml:"type,attr"               json:"type"`
	Priority int    `xml:"priority,attr,omitempty" json:"priority,omitempty"`
	Merge    string `xml:"merge,attr,omitempty"    json:"merge,omitempty"`

	ID              string `xml:"id"                        json:"id,omitempty"`
	MetadataLicense string `xml:"metadata_license"          json:"metadata_license,omitempty"`
	ProjectLicense  string `xml:"project_license,omitempty" json:"project_license,omitempty"`

	Name        LocalizedMap `xml:"name"        json:"name,omitempty"`
	Summary     LocalizedMap `xml:"summary"     json:"summary,omitempty"`
	Description LocalizedMap `xml:"description" json:"description,omitempty"`

	DeveloperName LocalizedMap `xml:"developer_name" json:"developer_name,omitempty"`
	Developer     *Developer   `xml:"developer"      json:"developer,omitempty"`
	ProjectGroup  string       `xml:"project_group"  json:"project_group,omitempty"`

	Keywords    KeywordList      `xml:"keywords>keyword"       json:"keywords,omitempty"`
	Categories  []string         `xml:"categories>category"    json:"categories,omitempty"`
	Urls        URLMap           `xml:"url"                    json:"urls,omitempty"`
	Screenshots []Screenshot     `xml:"screenshots>screenshot" json:"screenshots,omitempty"`
	Releases    []CatalogRelease `xml:"releases>release"       json:"releases,omitempty"`
	Icons       []Icon           `xml:"icon"                   json:"icons,omitempty"`

	Launchable    *Launchable    `xml:"launchable,omitempty"     json:"launchable,omitempty"`
	ContentRating *ContentRating `xml:"content_rating,omitempty" json:"content_rating,omitempty"`
	Provides      *Provides      `xml:"provides,omitempty"       json:"provides,omitempty"`

	Extends              []string        `xml:"extends"                json:"extends,omitempty"`
	Branding             []BrandingColor `xml:"branding>color"         json:"branding,omitempty"`
	Translations         []Translation   `xml:"translation"            json:"translations,omitempty"`
	Languages            []Language      `xml:"languages>lang"         json:"languages,omitempty"`
	Custom               CustomMap       `xml:"custom>value"           json:"custom,omitempty"`
	Kudos                []string        `xml:"kudos>kudo"             json:"kudos,omitempty"`
	Mimetypes            []string        `xml:"mimetypes>mimetype"     json:"mimetypes,omitempty"`
	Requires             *Relation       `xml:"requires,omitempty"     json:"requires,omitempty"`
	Recommends           *Relation       `xml:"recommends,omitempty"   json:"recommends,omitempty"`
	Supports             *Relation       `xml:"supports,omitempty"     json:"supports,omitempty"`
	Suggests             []string        `xml:"suggests>id"            json:"suggests,omitempty"`
	Replaces             []string        `xml:"replaces>id"            json:"replaces,omitempty"`
	CompulsoryForDesktop []string        `xml:"compulsory_for_desktop" json:"compulsory_for_desktop,omitempty"`
	UpdateContact        string          `xml:"update_contact"         json:"update_contact,omitempty"`

	PkgName       string   `xml:"pkgname"        json:"pkgname,omitempty"`
	SourcePkgName string   `xml:"source_pkgname" json:"source_pkgname,omitempty"`
	Bundles       []Bundle `xml:"bundle"         json:"bundles,omitempty"`

	// altlinux.xml ships these inside catalog components.
	LegacyUpdateContact  string      `xml:"updatecontact"    json:"-"`
	LegacyXUpdateContact string      `xml:"x-updatecontact"  json:"-"`
	LegacyLicence        string      `xml:"licence"          json:"-"`
	LegacyLicense        string      `xml:"license"          json:"-"`
	LegacyMetaLicence    string      `xml:"metadata_licence" json:"-"`
	LegacyName           string      `xml:"_name"            json:"-"`
	LegacySummary        string      `xml:"_summary"         json:"-"`
	LegacyLaunch         *Launchable `xml:"launch"           json:"-"`
}

type Catalog struct {
	XMLName      xml.Name `xml:"components" json:"-"`
	Version      string   `xml:"version,attr,omitempty"       json:"version,omitempty"`
	Origin       string   `xml:"origin,attr,omitempty"        json:"origin,omitempty"`
	MediaBaseURL string   `xml:"media_baseurl,attr,omitempty" json:"media_baseurl,omitempty"`
	Architecture string   `xml:"architecture,attr,omitempty"  json:"architecture,omitempty"`

	Components []CatalogComponent `xml:"component" json:"components"`
}
