package vault

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBWServe(t *testing.T) {
	var deleted string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body string
		switch r.Method + " " + r.URL.Path {
		case "GET /status":
			body = `{"success":true,"data":{"object":"template","template":{"status":"unlocked"}}}`
		case "POST /sync":
			body = `{"success":true,"data":{"object":"message","title":"Syncing complete."}}`
		case "GET /list/object/items":
			body = `{"success":true,"data":{"object":"list","data":[{"object":"item","id":"i1","organizationId":null,"folderId":null,"type":1,"name":"example.com","notes":null,"favorite":false,"login":{"uris":[{"match":null,"uri":"https://example.com/"}],"username":"u","password":"p","totp":null,"passwordRevisionDate":null,"fido2Credentials":[{"credentialId":"x","creationDate":"2026-12-01T00:00:00.000Z"}]},"collectionIds":[],"passwordHistory":null,"revisionDate":"2026-12-01T00:00:00.123Z","creationDate":"2026-12-01T00:00:00.120Z","deletedDate":null}]}}`
		case "DELETE /object/item/i1":
			deleted = "i1"
			body = `{"success":true}`
		default:
			w.WriteHeader(404)
			body = `{"success":false,"message":"Not found."}`
		}
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()

	c := &BWServe{BaseURL: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()
	if err := c.CheckUnlocked(ctx); err != nil {
		t.Fatal(err)
	}
	items, err := c.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || len(items[0].Login.Fido2Credentials) != 1 || items[0].RevisionDate.Sub(items[0].CreationDate).Milliseconds() != 3 {
		t.Fatalf("%+v", items)
	}
	if err := c.Trash(ctx, "i1"); err != nil || deleted != "i1" {
		t.Fatalf("trash: %v %q", err, deleted)
	}
	if err := c.Trash(ctx, "missing"); err == nil {
		t.Fatal("expected error for failed delete")
	}
}
