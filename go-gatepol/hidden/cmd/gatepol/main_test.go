package main

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"example.com/gatepol/internal/gateway"
)

func TestParseLine(t *testing.T) {
	r, err := parseLine("2027-03-01T10:00:00Z acme GET /export 10.0.0.1")
	if err != nil || r.Tenant != "acme" || r.Path != "/export" || !r.Addr.IsValid() {
		t.Fatalf("%+v %v", r, err)
	}
	if _, err := parseLine("2027-03-01T10:00:00Z acme GET"); err == nil {
		t.Fatal("short line")
	}
	if _, err := parseLine("yesterday acme GET /x"); err == nil {
		t.Fatal("bad time")
	}
}

func TestReplaySample(t *testing.T) {
	src, _ := os.ReadFile("../../testdata/gw.conf")
	e, err := gateway.Load(string(src), gateway.Options{})
	if err != nil {
		t.Fatal(err)
	}
	log := strings.Join([]string{
		"# partner hammering login",
		"2027-03-01T10:00:00Z partner-x POST /login",
		"2027-03-01T10:00:01Z partner-x POST /login",
		"2027-03-01T10:00:02Z partner-x POST /login",
		"2027-03-01T10:00:03Z partner-x POST /login",
		"2027-03-01T10:00:04Z partner-x POST /login",
		"2027-03-01T10:00:05Z partner-x POST /login",
		"2027-03-01T10:00:06Z internal GET /api/status 10.9.9.9",
		"2027-03-01T10:00:07Z partner-x GET /admin/x",
	}, "\n")
	var out bytes.Buffer
	if err := replayLog(e, strings.NewReader(log), &out, false); err != nil {
		t.Fatal(err)
	}
	want := "2027-03-01T10:00:05Z partner-x POST /login -> 429 rate limit 5/min burst 0 exceeded on /login (retry in 7s)\n" +
		"2027-03-01T10:00:07Z partner-x GET /admin/x -> 403 route denied by /admin/**\n" +
		"internal total=1 200=1\n" +
		"partner-x total=7 200=5 403=1 429=1\n"
	if out.String() != want {
		t.Fatalf("got\n%s\nwant\n%s", out.String(), want)
	}
}
