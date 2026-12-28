package proxypool

import (
	"strings"
	"testing"
)

func TestStatusAndRemoveID(t *testing.T) {
	p, _ := New(Config{Proxies: []string{"http://user:secret@a:80", "http://b:80"}, FailureThreshold: 1})
	statuses := p.List()
	if len(statuses) != 2 || strings.Contains(statuses[0].URL, "@") {
		t.Fatal("credentials exposed")
	}
	firstID := statuses[0].ID
	p.ReportFailure("http://user:secret@a:80")
	if p.List()[0].Available || p.List()[0].CooldownUntil.IsZero() {
		t.Fatal("missing cooldown status")
	}
	if !p.RemoveID(firstID) || p.RemoveID(firstID) {
		t.Fatal("remove by ID failed")
	}
	p.Add("http://user:secret@a:80")
	if p.List()[1].ID == firstID {
		t.Fatal("removed ID was reused")
	}
	statuses[1].URL = "changed"
	if p.List()[0].URL != "http://b:80" {
		t.Fatal("snapshot mutated pool")
	}
}
