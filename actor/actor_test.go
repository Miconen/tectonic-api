package actor

import (
	"net/http"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	h := http.Header{}
	h.Set(IDHeader, "123456789012345678")
	h.Set(NameHeader, "Teemu%20%F0%9F%90%B8")
	h.Set(ClientHeader, "Website")
	h.Set(ReasonHeader, "event%20payout%3A%20Summer+Bingo")

	got := Parse(h)
	want := Actor{ID: "123456789012345678", Name: "Teemu 🐸", Client: "website", Reason: "event payout: Summer+Bingo"}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if !got.Known() {
		t.Fatal("want Known")
	}
}

func TestParseMissingAndInvalid(t *testing.T) {
	h := http.Header{}
	h.Set(IDHeader, "not-an-id")
	h.Set(ClientHeader, "has spaces")
	h.Set(NameHeader, "%zz") // bad escape: kept as sent

	got := Parse(h)
	if got.ID != Unknown || got.Client != Unknown {
		t.Fatalf("want unknown id and client, got %+v", got)
	}
	if got.Name != "%zz" {
		t.Fatalf("name: got %q", got.Name)
	}
	if got.Known() {
		t.Fatal("want not Known")
	}
}

func TestParseSystemAndLimits(t *testing.T) {
	h := http.Header{}
	h.Set(IDHeader, "system")
	h.Set(ReasonHeader, strings.Repeat("a", maxReason+10))

	got := Parse(h)
	if got.ID != "system" {
		t.Fatalf("id: got %q", got.ID)
	}
	if len(got.Reason) != maxReason {
		t.Fatalf("reason length: got %d", len(got.Reason))
	}
}
