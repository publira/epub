// SPDX-License-Identifier: Apache-2.0

package epub_test

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/publira/epub"
)

func TestBibliographicMetadataRoundTrip(t *testing.T) {
	want := bibliographicMetadata()
	in := want
	in.Subjects = append(slices.Clone(want.Subjects), "", " \t\n")
	data := encodeImagePublication(t, in)

	opf := publicationOPF(t, data)
	if !strings.Contains(opf, "<dc:description>図鑑 &amp; &lt;notes&gt;") {
		t.Errorf("OPF description is missing or escaped incorrectly: %s", opf)
	}
	if !strings.Contains(opf, "<dc:date>2026-12</dc:date>") ||
		!strings.Contains(opf, "<meta property=\"dcterms:modified\">") {
		t.Errorf("OPF must contain publication and modification dates: %s", opf)
	}

	got := decodePublication(t, data).Metadata
	// Encode supplies these defaults separately from the bibliographic metadata.
	want.CoverAssetID = got.CoverAssetID
	want.RenditionSpread = got.RenditionSpread
	want.RenditionOrientation = got.RenditionOrientation
	want.EBPAJGuideVersion = got.EBPAJGuideVersion
	want.KADOKAWAVersion = got.KADOKAWAVersion
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round-trip metadata = %#v, want %#v", got, want)
	}
}

func TestBibliographicMetadataOmission(t *testing.T) {
	for _, tt := range []struct {
		name     string
		metadata epub.Metadata
	}{
		{"Absent", epub.Metadata{}},
		{"Blank", epub.Metadata{
			Publishers:      []string{"", " "},
			Descriptions:    []string{"\t"},
			Subjects:        []string{""},
			Rights:          []string{"\n"},
			Contributors:    []string{" "},
			PublicationDate: " \r\n",
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tt.metadata.Title = "Image publication"
			data := encodeImagePublication(t, tt.metadata)
			opf := publicationOPF(t, data)
			for _, name := range []string{"publisher", "description", "subject", "rights", "contributor", "date"} {
				if strings.Contains(opf, "<dc:"+name) {
					t.Errorf("OPF contains an unset dc:%s element", name)
				}
			}
			got := decodePublication(t, data).Metadata
			if got.Publishers != nil || got.Descriptions != nil || got.Subjects != nil ||
				got.Rights != nil || got.Contributors != nil || got.PublicationDate != "" {
				t.Errorf("unset bibliographic fields were populated: %#v", got)
			}
		})
	}
}

func TestDecodeBibliographicMetadataNamespace(t *testing.T) {
	data := encodeImagePublication(t, epub.Metadata{Title: "Image publication"})
	opf := strings.Replace(publicationOPF(t, data), "</metadata>", `
    <publisher>OPF namespace</publisher>
    <example:publisher xmlns:example="urn:example">Foreign namespace</example:publisher>
    <example:publisher xmlns:example="http://purl.org/dc/elements/1.1/">別の出版社</example:publisher>
    <dc:publisher> </dc:publisher>
    <dc:date></dc:date>
    <dc:date>2026</dc:date>
    <dc:date>2026-12-13</dc:date>
  </metadata>`, 1)

	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, file := range zr.File {
		if file.Name == "item/standard.opf" {
			w, err := zw.Create(file.Name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(opf)); err != nil {
				t.Fatal(err)
			}
		} else if err := zw.Copy(file); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}

	got := decodePublication(t, out.Bytes()).Metadata
	if !slices.Equal(got.Publishers, []string{"別の出版社"}) || got.PublicationDate != "2026" {
		t.Errorf("publishers = %q, publication date = %q", got.Publishers, got.PublicationDate)
	}
}

func TestEncodeBibliographicMetadataEPUBCheck(t *testing.T) {
	if os.Getenv("EPUB_RUN_EPUBCHECK") != "1" {
		t.Skip("set EPUB_RUN_EPUBCHECK=1 to validate with EPUBCheck")
	}
	name := filepath.Join(t.TempDir(), "bibliographic-metadata.epub")
	if err := os.WriteFile(name, encodeImagePublication(t, bibliographicMetadata()), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), "./scripts/run-epubcheck.sh", name)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("EPUBCheck: %v\n%s", err, out)
	}
	t.Logf("%s", out)
}

func bibliographicMetadata() epub.Metadata {
	return epub.Metadata{
		Title:           "図鑑",
		TitleFileAs:     "ずかん",
		Identifier:      "urn:isbn:9781234567897",
		IdentifierID:    "publication-id",
		Language:        "ja",
		Creators:        []epub.Creator{{Name: "山田 花子", FileAs: "やまだ はなこ"}},
		Publishers:      []string{"風 & 海", "Independent Press"},
		Descriptions:    []string{"図鑑 & <notes>\n「海」", "A second description."},
		Subjects:        []string{"海洋", "Science", "海洋"},
		Rights:          []string{"© 山田 花子", "CC BY 4.0"},
		Contributors:    []string{"鈴木 明", "Élodie & Co."},
		PublicationDate: "2026-12",
	}
}

func encodeImagePublication(t *testing.T, metadata epub.Metadata) []byte {
	t.Helper()
	const page = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII="
	image, err := base64.StdEncoding.DecodeString(page)
	if err != nil {
		t.Fatal(err)
	}
	doc := &epub.Document{Metadata: metadata, Layout: epub.LayoutPrePaginated, Direction: "ltr"}
	if _, _, err := doc.AddPageWithAsset(bytes.NewReader(image), int64(len(image)), ""); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := epub.Encode(&out, doc); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func decodePublication(t *testing.T, data []byte) *epub.Document {
	t.Helper()
	doc, err := epub.Decode(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func publicationOPF(t *testing.T, data []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	opf, err := fs.ReadFile(zr, "item/standard.opf")
	if err != nil {
		t.Fatal(err)
	}
	return string(opf)
}
