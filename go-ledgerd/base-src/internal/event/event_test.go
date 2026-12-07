package event

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestDecodeValid(t *testing.T) {
	e, err := Decode([]byte(`{"account":"acc-1","seq":1,"kind":"open","currency":"EUR","at":"2027-01-02T10:00:00Z"}`))
	if err != nil {
		t.Fatal(err)
	}
	if e.Account != "acc-1" || e.Seq != 1 || e.Kind != Open || e.Currency != "EUR" {
		t.Fatalf("decoded %+v", e)
	}
	if got := e.String(); got != "acc-1#1 open" {
		t.Fatalf("String() = %q", got)
	}
}

func TestDecodeRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field": `{"account":"a","seq":1,"kind":"open","currency":"EUR","x":1}`,
		"no account":    `{"seq":2,"kind":"deposit","amount":5}`,
		"seq zero":      `{"account":"a","seq":0,"kind":"deposit","amount":5}`,
		"bad kind":      `{"account":"a","seq":2,"kind":"refund","amount":5}`,
		"open seq":      `{"account":"a","seq":2,"kind":"open","currency":"EUR"}`,
		"currency":      `{"account":"a","seq":1,"kind":"open","currency":"eur"}`,
		"amount":        `{"account":"a","seq":3,"kind":"withdraw","amount":0}`,
		"hold ref":      `{"account":"a","seq":3,"kind":"hold","amount":10}`,
		"trailing":      `{"account":"a","seq":3,"kind":"deposit","amount":1} {}`,
	}
	for name, in := range cases {
		if _, err := Decode([]byte(in)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	_, err := Decode([]byte(`{"account":"a","seq":3,"kind":"capture","amount":1}`))
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Field != "ref" {
		t.Fatalf("want ValidationError on ref, got %v", err)
	}
}

func TestEncodeRoundTrip(t *testing.T) {
	in := Event{Account: "b", Seq: 4, Kind: Hold, Amount: 250, Ref: "h1"}
	out, err := Decode(Encode(in))
	if err != nil {
		t.Fatal(err)
	}
	if out != in {
		t.Fatalf("round trip: %+v != %+v", out, in)
	}
}

func TestReaderSkipsAndNumbersLines(t *testing.T) {
	src := strings.Join([]string{
		`# header comment`,
		`{"account":"a","seq":1,"kind":"open","currency":"USD"}`,
		``,
		`{"account":"a","seq":2,"kind":"deposit","amount":100}`,
		`not json`,
		`{"account":"a","seq":3,"kind":"withdraw","amount":40}`,
	}, "\n")
	r := NewReader(strings.NewReader(src))
	var got []string
	var lineErrs []int
	for {
		e, _, err := r.Next()
		if err == io.EOF {
			break
		}
		var le *LineError
		if errors.As(err, &le) {
			lineErrs = append(lineErrs, le.Line)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, e.String())
	}
	want := []string{"a#1 open", "a#2 deposit 100", "a#3 withdraw 40"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %v want %v", got, want)
	}
	if len(lineErrs) != 1 || lineErrs[0] != 5 {
		t.Fatalf("line errors %v, want [5]", lineErrs)
	}
}
