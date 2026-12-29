package documents

import "testing"

func TestProjectJSON(t *testing.T) {
	projected, err := Project("x.json", []byte(`{"n":9007199254740993,"nested":{"a/b":true}}`))
	if err != nil {
		t.Fatal(err)
	}
	object := projected.Value.(map[string]any)
	if object["n"].(jsonNumberStringer).String() != "9007199254740993" {
		t.Fatalf("number lost precision: %#v", object["n"])
	}
	if projected.Locations == nil {
		t.Fatal("JSON projection should return a locations map")
	}

	for _, data := range [][]byte{
		[]byte(`{"a":1,"a":2}`),
		[]byte(`{} {}`),
		[]byte(`{"broken":`),
		{0xff},
	} {
		if _, err := Project("x.json", data); err == nil {
			t.Fatalf("expected JSON parse error for %q", data)
		}
	}
	if _, err := Project("x.txt", []byte("text")); err == nil {
		t.Fatal("expected unsupported extension error")
	}
	if _, err := Project("x.json", make([]byte, 1<<20+1)); err == nil {
		t.Fatal("expected document size limit error")
	}
}

type jsonNumberStringer interface{ String() string }

func TestProjectYAML(t *testing.T) {
	projected, err := Project("x.yaml", []byte("title: Example\ncount: 12\nitems: [true, null, 1.5]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if projected.Locations["/title"].Line != 1 || projected.Locations["/items/2"].Column == 0 {
		t.Fatalf("expected YAML source locations, got %#v", projected.Locations)
	}
	for name, data := range map[string]string{
		"duplicate":  "a: 1\na: 2\n",
		"non-string": "1: value\n",
		"alias":      "a: &x value\nb: *x\n",
		"merge":      "base: &x {a: 1}\ncopy: {<<: *x}\n",
		"tag":        "value: !custom text\n",
		"multi-doc":  "a: 1\n---\nb: 2\n",
		"bad-yaml":   "a: [\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Project("x.yml", []byte(data)); err == nil {
				t.Fatal("expected YAML projection error")
			}
		})
	}
	quotedMergeKey, err := Project("x.yaml", []byte("'<<': ordinary\n"))
	if err != nil {
		t.Fatalf("quoted merge spelling should remain an ordinary string key: %v", err)
	}
	if quotedMergeKey.Value.(map[string]any)["<<"] != "ordinary" {
		t.Fatalf("unexpected quoted key projection: %#v", quotedMergeKey.Value)
	}
	if _, err := Project("x.yaml", []byte{0xff}); err == nil {
		t.Fatal("expected invalid UTF-8 error")
	}
}

func TestProjectCSV(t *testing.T) {
	projected, err := Project("x.csv", []byte("id,title\n001,\"Quoted, title\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	root := projected.Value.(map[string]any)
	if root["columns"].([]any)[0] != "id" || root["rows"].([]any)[0].(map[string]any)["id"] != "001" {
		t.Fatalf("unexpected CSV projection: %#v", root)
	}
	if projected.Locations["/rows/0/id"].Line != 2 {
		t.Fatalf("missing CSV cell location: %#v", projected.Locations)
	}
	if got := len(root["rows"].([]any)); got != 1 {
		t.Fatalf("unexpected CSV row count %d", got)
	}
	headerOnly, err := Project("x.csv", []byte("a,b\n"))
	if err != nil || len(headerOnly.Value.(map[string]any)["rows"].([]any)) != 0 {
		t.Fatalf("header-only CSV should produce empty rows: %#v, %v", headerOnly, err)
	}
	for name, data := range map[string]string{
		"empty":        "",
		"empty-header": ",b\n1,2\n",
		"duplicate":    "a,a\n1,2\n",
		"wrong-width":  "a,b\n1\n",
		"bad-quote":    "a\n\"broken\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := Project("x.csv", []byte(data)); err == nil {
				t.Fatal("expected CSV projection error")
			}
		})
	}
}
