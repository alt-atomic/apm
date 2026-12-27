// Copyright 2026 ALT Gnome
// SPDX-License-Identifier: MIT

package appstream

import (
	"encoding/xml"
	"strings"
)

// UpstreamDescription is a <description> from upstream metainfo, where
// xml:lang lives on each <p>/<li>, not on the root.
type UpstreamDescription LocalizedMap

func (d *UpstreamDescription) UnmarshalXML(dec *xml.Decoder, start xml.StartElement) error {
	type rawChild struct {
		LocalizedText
		XMLName xml.Name
		Items   []LocalizedText `xml:"li"`
	}
	var block struct {
		Children []rawChild `xml:",any"`
	}
	if err := dec.DecodeElement(&block, &start); err != nil {
		return err
	}

	index := make(map[string]int, len(block.Children))
	builders := make([]strings.Builder, 0, len(block.Children))

	appendHTML := func(lang string, parts ...string) {
		i, ok := index[lang]
		if !ok {
			i = len(builders)
			index[lang] = i
			builders = append(builders, strings.Builder{})
			*d = append(*d, LocalizedText{Lang: lang})
		}
		b := &builders[i]
		n := 0
		for _, p := range parts {
			n += len(p)
		}
		b.Grow(n)
		for _, p := range parts {
			b.WriteString(p)
		}
	}

	for i := range block.Children {
		child := &block.Children[i]
		switch child.XMLName.Local {
		case "p":
			appendHTML(child.Lang, "<p>", child.Value, "</p>")

		case "ul", "ol":
			tag := child.XMLName.Local
			openTag := "<" + tag + ">"
			closeTag := "</" + tag + ">"

			// list has no <li> children (or decoder didn't populate them).
			if len(child.Items) == 0 {
				appendHTML(child.Lang, openTag, child.Value, closeTag)
				continue
			}

			// all <li> share the same lang -- emit one list.
			sameLang := true
			firstLang := child.Items[0].Lang
			for j := 1; j < len(child.Items); j++ {
				if child.Items[j].Lang != firstLang {
					sameLang = false
					break
				}
			}

			if sameLang {
				size := len(openTag) + len(closeTag)
				for _, li := range child.Items {
					size += len("<li></li>") + len(li.Value)
				}
				var sb strings.Builder
				sb.Grow(size)
				sb.WriteString(openTag)
				for _, li := range child.Items {
					sb.WriteString("<li>")
					sb.WriteString(li.Value)
					sb.WriteString("</li>")
				}
				sb.WriteString(closeTag)
				appendHTML(firstLang, sb.String())
				continue
			}

			var order []string
			groups := map[string][]string{}
			for _, li := range child.Items {
				if _, ok := groups[li.Lang]; !ok {
					order = append(order, li.Lang)
				}
				groups[li.Lang] = append(groups[li.Lang], li.Value)
			}

			for _, lang := range order {
				items := groups[lang]
				size := len(openTag) + len(closeTag)
				for _, v := range items {
					size += len("<li></li>") + len(v)
				}
				var sb strings.Builder
				sb.Grow(size)
				sb.WriteString(openTag)
				for _, v := range items {
					sb.WriteString("<li>")
					sb.WriteString(v)
					sb.WriteString("</li>")
				}
				sb.WriteString(closeTag)
				appendHTML(lang, sb.String())
			}
		}
	}

	for i := range *d {
		(*d)[i].Value = builders[i].String()
	}
	return nil
}

func (d UpstreamDescription) MarshalJSON() ([]byte, error) {
	return LocalizedMap(d).MarshalJSON()
}

func (d *UpstreamDescription) UnmarshalJSON(data []byte) error {
	return (*LocalizedMap)(d).UnmarshalJSON(data)
}

func (d UpstreamDescription) Get(lang string) string {
	return LocalizedMap(d).Get(lang)
}

type UpstreamRelease struct {
	Version     string              `xml:"version,attr,omitempty"   json:"version,omitempty"`
	Date        string              `xml:"date,attr,omitempty"      json:"date,omitempty"`
	DateEOL     string              `xml:"date_eol,attr,omitempty"  json:"date_eol,omitempty"`
	Timestamp   int64               `xml:"timestamp,attr,omitempty" json:"timestamp,omitempty"`
	Type        string              `xml:"type,attr,omitempty"      json:"type,omitempty"`
	Urgency     string              `xml:"urgency,attr,omitempty"   json:"urgency,omitempty"`
	Description UpstreamDescription `xml:"description"              json:"description,omitempty"`
	URL         *ReleaseURL         `xml:"url,omitempty"            json:"url,omitempty"`
	Issues      []ReleaseIssue      `xml:"issues>issue"             json:"issues,omitempty"`
	Artifacts   []ReleaseArtifact   `xml:"artifacts>artifact"       json:"artifacts,omitempty"`
}

type UpstreamComponent struct {
	XMLName         xml.Name `xml:"component"                 json:"-"`
	Type            string   `xml:"type,attr"                 json:"type"`
	ID              string   `xml:"id"                        json:"id,omitempty"`
	MetadataLicense string   `xml:"metadata_license"          json:"metadata_license,omitempty"`
	ProjectLicense  string   `xml:"project_license,omitempty" json:"project_license,omitempty"`

	Name        LocalizedMap        `xml:"name"        json:"name,omitempty"`
	Summary     LocalizedMap        `xml:"summary"     json:"summary,omitempty"`
	Description UpstreamDescription `xml:"description" json:"description,omitempty"`

	DeveloperName LocalizedMap `xml:"developer_name" json:"developer_name,omitempty"`
	Developer     *Developer   `xml:"developer"      json:"developer,omitempty"`
	ProjectGroup  string       `xml:"project_group"  json:"project_group,omitempty"`

	Keywords    KeywordList       `xml:"keywords>keyword"       json:"keywords,omitempty"`
	Categories  []string          `xml:"categories>category"    json:"categories,omitempty"`
	Urls        URLMap            `xml:"url"                    json:"urls,omitempty"`
	Screenshots []Screenshot      `xml:"screenshots>screenshot" json:"screenshots,omitempty"`
	Releases    []UpstreamRelease `xml:"releases>release"       json:"releases,omitempty"`
	Icons       []Icon            `xml:"icon"                   json:"icons,omitempty"`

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

	LegacyUpdateContact  string      `xml:"updatecontact"    json:"-"`
	LegacyXUpdateContact string      `xml:"x-updatecontact"  json:"-"`
	LegacyLicence        string      `xml:"licence"          json:"-"`
	LegacyLicense        string      `xml:"license"          json:"-"`
	LegacyMetaLicence    string      `xml:"metadata_licence" json:"-"`
	LegacyName           string      `xml:"_name"            json:"-"`
	LegacySummary        string      `xml:"_summary"         json:"-"`
	LegacyLaunch         *Launchable `xml:"launch"           json:"-"`
}
