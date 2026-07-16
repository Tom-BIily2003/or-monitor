package logentry

import "testing"

func fullPayload() []byte {
	return []byte(`{"ts":"1721131200.500","host":"a.com","raddr":"1.2.3.4",` +
		`"status":200,"take":"0.123","sent":1024,"recv":512,` +
		`"method":"GET","https":"on","xff":"","cfip":"","realip":"",` +
		`"sid":"","uri":"/p","referer":"http://r","ua":"curl"}`)
}

func TestParseFull(t *testing.T) {
	e, ok := Parse(fullPayload())
	if !ok || e.Degraded {
		t.Fatalf("ok=%v degraded=%v", ok, e.Degraded)
	}
	if e.TSms != 1721131200500 {
		t.Fatalf("ts=%d", e.TSms)
	}
	if e.TakeMs != 123 {
		t.Fatalf("take_ms=%d", e.TakeMs)
	}
	if e.Status != 200 || e.SentBytes != 1024 || !e.HTTPS || e.URI != "/p" {
		t.Fatalf("bad entry: %+v", e)
	}
}

func TestParseNumericDash(t *testing.T) {
	// recv 出现 "-"（nginx 空值），应容错为 0
	p := []byte(`{"ts":"1721131200.000","host":"a.com","raddr":"1.2.3.4",` +
		`"status":200,"take":"0","sent":10,"recv":"-","method":"GET","https":"",` +
		`"xff":"","cfip":"","realip":"","sid":"","uri":"/","referer":"","ua":""}`)
	e, ok := Parse(p)
	if !ok {
		t.Fatal("expected ok")
	}
	if e.RecvBytes != 0 {
		t.Fatalf("recv=%d", e.RecvBytes)
	}
}

func TestParseDegradedTruncated(t *testing.T) {
	// 尾部被截断（ua 未闭合），前置字段完整
	p := []byte(`{"ts":"1721131200.000","host":"a.com","raddr":"1.2.3.4",` +
		`"status":404,"take":"0.5","sent":1,"recv":2,"method":"GET","https":"",` +
		`"xff":"","cfip":"","realip":"","sid":"","uri":"/x","referer":"","ua":"Mozi`)
	e, ok := Parse(p)
	if !ok {
		t.Fatal("expected degraded ok")
	}
	if !e.Degraded {
		t.Fatal("expected Degraded=true")
	}
	if e.Host != "a.com" || e.Status != 404 || e.TakeMs != 500 {
		t.Fatalf("degraded lost key fields: %+v", e)
	}
}

func TestParseGarbage(t *testing.T) {
	if _, ok := Parse([]byte(`not json at all`)); ok {
		t.Fatal("expected not ok")
	}
}
