package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"
	"testing/fstest"
)

func TestReadEmbeddedGeoDataHashedAndLegacyNames(t *testing.T) {
	data := []byte("synthetic geodata")
	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])
	for _, root := range []string{"assets/assets/data/", "assets/data/"} {
		t.Run(root, func(t *testing.T) {
			assetPath := root + "GEOIP." + hash[:8] + ".metadb"
			manifest := fmt.Sprintf(`{"version":1,"assets":{%q:{"sha256":%q}}}`, assetPath, hash)
			files := fstest.MapFS{
				assetPath:             {Data: data},
				"flclash-assets.json": {Data: []byte(manifest)},
			}
			if got := readEmbeddedGeoData(files, "GEOIP.metadb"); string(got) != string(data) {
				t.Fatalf("hashed geodata = %q", got)
			}
			files[assetPath] = &fstest.MapFile{Data: []byte("tampered geodata")}
			if got := readEmbeddedGeoData(files, "GEOIP.metadb"); got != nil {
				t.Fatalf("accepted geodata with mismatched SHA: %q", got)
			}
			files[root+"GEOIP.metadb"] = &fstest.MapFile{Data: data}
			delete(files, "flclash-assets.json")
			if got := readEmbeddedGeoData(files, "GEOIP.metadb"); string(got) != string(data) {
				t.Fatalf("legacy geodata = %q", got)
			}
		})
	}
}

func TestReadEmbeddedGeoDataRejectsMissingAndUnrelatedAssets(t *testing.T) {
	if got := readEmbeddedGeoData(nil, "GEOIP.dat"); got != nil {
		t.Fatalf("nil FS returned %q", got)
	}
	files := fstest.MapFS{
		"flclash-assets.json":           {Data: []byte(`{"version":1,"assets":{"other/data/GEOIP.abcdef12.dat":{"sha256":"abcdef12"}}}`)},
		"other/data/GEOIP.abcdef12.dat": {Data: []byte("unrelated")},
	}
	if got := readEmbeddedGeoData(files, "GEOIP.dat"); got != nil {
		t.Fatalf("unrelated asset returned %q", got)
	}
}
