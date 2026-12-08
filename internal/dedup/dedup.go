package dedup

import (
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/KasumiMercury/warden-cleaner/internal/vault"
)

type Signal int

const (
	AsImported Signal = iota
	Modified
	Passkey
)

func (s Signal) String() string {
	return [...]string{"as-imported", "modified", "passkey"}[s]
}

type Entry struct {
	Item    vault.Item
	Signal  Signal
	PwGroup int
}

type Group struct {
	Host      string
	Username  string
	Entries   []Entry
	Suggested int
	Auto      bool
	Reason    string
}

type Result struct {
	Groups   []Group
	Excluded int
	NoURI    int
}

func NormalizeHost(raw string) string {
	s := strings.TrimSpace(strings.ToLower(raw))
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "androidapp://") || strings.HasPrefix(s, "iosapp://") {
		return s
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Hostname() == "" {
		return strings.TrimSpace(strings.ToLower(raw))
	}
	h := strings.TrimPrefix(u.Hostname(), "www.")
	if p := u.Port(); p != "" && !(p == "443" && u.Scheme == "https") && !(p == "80" && u.Scheme == "http") {
		h += ":" + p
	}
	return h
}

func classify(it vault.Item, threshold time.Duration) Signal {
	if it.Login != nil && len(it.Login.Fido2Credentials) > 0 {
		return Passkey
	}
	if len(it.PasswordHistory) > 0 || it.RevisionDate.Sub(it.CreationDate) > threshold {
		return Modified
	}
	return AsImported
}

func eligible(it vault.Item) bool {
	return it.Type == vault.TypeLogin && it.Login != nil && it.OrganizationID == nil &&
		len(it.Attachments) == 0 && it.DeletedDate == nil
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func hosts(it vault.Item) []string {
	var hs []string
	for _, u := range it.Login.URIs {
		if h := NormalizeHost(str(u.URI)); h != "" && !slices.Contains(hs, h) {
			hs = append(hs, h)
		}
	}
	sort.Strings(hs)
	return hs
}

func Find(items []vault.Item, threshold time.Duration) Result {
	var res Result
	var cand []vault.Item
	for _, it := range items {
		switch {
		case !eligible(it):
			res.Excluded++
		case len(hosts(it)) == 0:
			res.NoURI++
		default:
			cand = append(cand, it)
		}
	}

	parent := make([]int, len(cand))
	for i := range parent {
		parent[i] = i
	}
	var root func(int) int
	root = func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	first := map[string]int{}
	for i, it := range cand {
		user := strings.ToLower(strings.TrimSpace(str(it.Login.Username)))
		for _, h := range hosts(it) {
			k := h + "\x00" + user
			if j, ok := first[k]; ok {
				parent[root(i)] = root(j)
			} else {
				first[k] = i
			}
		}
	}

	members := map[int][]int{}
	var order []int
	for i := range cand {
		r := root(i)
		if _, ok := members[r]; !ok {
			order = append(order, r)
		}
		members[r] = append(members[r], i)
	}
	for _, r := range order {
		if len(members[r]) < 2 {
			continue
		}
		var g []vault.Item
		for _, i := range members[r] {
			g = append(g, cand[i])
		}
		res.Groups = append(res.Groups, decide(g, threshold))
	}
	sort.SliceStable(res.Groups, func(a, b int) bool {
		if res.Groups[a].Auto != res.Groups[b].Auto {
			return !res.Groups[a].Auto
		}
		return res.Groups[a].Host < res.Groups[b].Host
	})
	return res
}

func contentKey(it vault.Item) string {
	return strings.Join([]string{
		str(it.Login.Username), str(it.Login.Password), str(it.Login.TOTP), str(it.Notes),
		strings.Join(hosts(it), ","),
	}, "\x00")
}

func decide(items []vault.Item, threshold time.Duration) Group {
	sort.SliceStable(items, func(a, b int) bool { return items[a].CreationDate.Before(items[b].CreationDate) })
	g := Group{Host: hosts(items[0])[0], Username: str(items[0].Login.Username), Suggested: -1}

	pwLabel := map[string]int{}
	var passkeys, modified []int
	for i, it := range items {
		pw := str(it.Login.Password)
		if _, ok := pwLabel[pw]; !ok {
			pwLabel[pw] = len(pwLabel)
		}
		e := Entry{Item: it, Signal: classify(it, threshold), PwGroup: pwLabel[pw]}
		g.Entries = append(g.Entries, e)
		switch e.Signal {
		case Passkey:
			passkeys = append(passkeys, i)
		case Modified:
			modified = append(modified, i)
		}
	}

	switch {
	case len(passkeys) > 1:
		g.Reason = "multiple items have passkeys"
		return g
	case len(passkeys) == 1 && len(modified) > 0:
		g.Reason = "passkey and post-import edits are on different items"
		return g
	case len(passkeys) == 1:
		g.Suggested = passkeys[0]
	case len(modified) > 1:
		g.Reason = "multiple items were edited after import"
		return g
	case len(modified) == 1:
		g.Suggested = modified[0]
	default:
		g.Suggested = 0
	}

	key := contentKey(items[0])
	for _, it := range items[1:] {
		if contentKey(it) != key {
			g.Reason = "contents differ"
			return g
		}
	}
	g.Auto = true
	g.Reason = "identical contents"
	return g
}
