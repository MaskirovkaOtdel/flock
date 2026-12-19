package binaries

import (
	"encoding/json"
	"testing"
)

func TestManifestLines(t *testing.T) {
	var m Manifest
	data := []byte(`{
	  "schema": 1, "channel": "stable", "serial": 1,
	  "packages": {},
	  "lines": {
	    "node": {"22": {"lts": true, "codename": "Jod", "support": "2025-10-21", "eol": "2027-04-30"}},
	    "postgres": {"18": {"eol": "2030-11-14"}}
	  }
	}`)
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	info, ok := m.Line("node", "22")
	if !ok || info != (LineInfo{LTS: true, Codename: "Jod", Support: "2025-10-21", EOL: "2027-04-30"}) {
		t.Errorf("node 22: got %+v, %v", info, ok)
	}
	if info, ok := m.Line("postgres", "18"); !ok || info.EOL != "2030-11-14" || info.LTS {
		t.Errorf("postgres 18: got %+v, %v", info, ok)
	}
	if _, ok := m.Line("node", "20"); ok {
		t.Error("node 20 has no lines entry")
	}
	if _, ok := m.Line("mysql", "8.4"); ok {
		t.Error("mysql has no lines at all")
	}

	// A manifest without lines (every one published before they existed) parses as before.
	var old Manifest
	if err := json.Unmarshal([]byte(`{"schema": 1, "channel": "stable", "packages": {}}`), &old); err != nil {
		t.Fatal(err)
	}
	if _, ok := old.Line("node", "22"); ok {
		t.Error("a manifest without lines must report none")
	}
	var none *Manifest
	if _, ok := none.Line("node", "22"); ok {
		t.Error("no manifest, no lines")
	}
}
