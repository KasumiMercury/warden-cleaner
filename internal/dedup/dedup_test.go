package dedup

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/KasumiMercury/warden-cleaner/internal/vault"
)

var t0 = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

func sp(s string) *string { return &s }

func login(id, uri, user, pw string, created time.Time) vault.Item {
	return vault.Item{
		ID: id, Type: vault.TypeLogin, CreationDate: created, RevisionDate: created.Add(5 * time.Millisecond),
		Login: &vault.Login{URIs: []vault.URI{{URI: sp(uri)}}, Username: sp(user), Password: sp(pw)},
	}
}

func TestNormalizeHost(t *testing.T) {
	cases := map[string]string{
		"https://www.Example.com/login/": "example.com",
		"http://example.com:8080":        "example.com:8080",
		"https://example.com:443/":       "example.com",
		"example.com":                    "example.com",
		"androidapp://com.example":       "androidapp://com.example",
		"":                               "",
	}
	for in, want := range cases {
		if got := NormalizeHost(in); got != want {
			t.Errorf("NormalizeHost(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFind(t *testing.T) {
	const th = 5 * time.Second
	day2 := t0.Add(24 * time.Hour)

	t.Run("identical across browsers is auto, later import not preferred", func(t *testing.T) {
		a := login("a", "https://www.example.com/", "u", "p", t0)
		b := login("b", "example.com", "u", "p", day2)
		r := Find([]vault.Item{b, a}, th)
		if len(r.Groups) != 1 {
			t.Fatalf("groups = %d", len(r.Groups))
		}
		g := r.Groups[0]
		if !g.Auto || g.Entries[g.Suggested].Item.ID != "a" {
			t.Fatalf("auto=%v suggested=%s", g.Auto, g.Entries[g.Suggested].Item.ID)
		}
	})

	t.Run("passkey wins", func(t *testing.T) {
		a := login("a", "example.com", "u", "p", t0)
		b := login("b", "example.com", "u", "p", t0)
		b.Login.Fido2Credentials = []json.RawMessage{json.RawMessage(`{}`)}
		g := Find([]vault.Item{a, b}, th).Groups[0]
		if g.Entries[g.Suggested].Item.ID != "b" || !g.Auto {
			t.Fatalf("suggested=%d auto=%v", g.Suggested, g.Auto)
		}
	})

	t.Run("edited after import wins but differing password needs manual", func(t *testing.T) {
		a := login("a", "example.com", "u", "old", t0)
		b := login("b", "example.com", "u", "new", t0)
		b.RevisionDate = day2
		g := Find([]vault.Item{a, b}, th).Groups[0]
		if g.Entries[g.Suggested].Item.ID != "b" || g.Auto {
			t.Fatalf("suggested=%d auto=%v", g.Suggested, g.Auto)
		}
	})

	t.Run("conflicting signals have no suggestion", func(t *testing.T) {
		a := login("a", "example.com", "u", "p", t0)
		a.Login.Fido2Credentials = []json.RawMessage{json.RawMessage(`{}`)}
		b := login("b", "example.com", "u", "p", t0)
		b.PasswordHistory = []json.RawMessage{json.RawMessage(`{}`)}
		g := Find([]vault.Item{a, b}, th).Groups[0]
		if g.Suggested != -1 || g.Auto {
			t.Fatalf("suggested=%d auto=%v", g.Suggested, g.Auto)
		}
	})

	t.Run("multiple passkeys or multiple edited items need manual choice", func(t *testing.T) {
		a := login("a", "example.com", "u", "p", t0)
		b := login("b", "example.com", "u", "p", t0)
		a.Login.Fido2Credentials = []json.RawMessage{json.RawMessage(`{}`)}
		b.Login.Fido2Credentials = []json.RawMessage{json.RawMessage(`{}`)}
		c := login("c", "example.org", "u", "p", t0)
		d := login("d", "example.org", "u", "p", t0)
		c.RevisionDate, d.RevisionDate = day2, day2
		for _, g := range Find([]vault.Item{a, b, c, d}, th).Groups {
			if g.Suggested != -1 || g.Auto {
				t.Fatalf("%s: suggested=%d auto=%v", g.Host, g.Suggested, g.Auto)
			}
		}
	})

	t.Run("different usernames and ineligible items are not grouped", func(t *testing.T) {
		a := login("a", "example.com", "u1", "p", t0)
		b := login("b", "example.com", "u2", "p", t0)
		c := login("c", "example.com", "u1", "p", t0)
		c.OrganizationID = sp("org")
		d := login("d", "", "u1", "p", t0)
		r := Find([]vault.Item{a, b, c, d}, th)
		if len(r.Groups) != 0 || r.Excluded != 1 || r.NoURI != 1 {
			t.Fatalf("%+v", r)
		}
	})
}
