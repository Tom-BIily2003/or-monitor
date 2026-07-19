package detaildb

import (
	"path/filepath"
	"testing"
)

func TestTopMethod(t *testing.T) {
	d, err := Open(filepath.Join(t.TempDir(), "m.db"), DictLimits{URI: 100, UA: 100, Referer: 100, IP: 100})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	// 直接插 access_log:3 条 GET(1)、1 条 POST(2)、1 条未知(9→OTHER)
	ins := func(ts int64, method int) {
		if _, e := d.conn().Exec(`INSERT INTO access_log(ts,method,status) VALUES(?,?,200)`, ts, method); e != nil {
			t.Fatal(e)
		}
	}
	ins(100, 1)
	ins(101, 1)
	ins(102, 1)
	ins(103, 2)
	ins(104, 9)
	items, err := d.TopMethod(0, 1000, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Value != "GET" || items[0].Count != 3 {
		t.Fatalf("bad top: %+v", items)
	}
	// 校验 OTHER 存在
	var hasOther bool
	for _, it := range items {
		if it.Value == "OTHER" && it.Count == 1 {
			hasOther = true
		}
	}
	if !hasOther {
		t.Fatalf("缺少 OTHER: %+v", items)
	}
}
