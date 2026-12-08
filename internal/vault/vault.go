package vault

import (
	"context"
	"encoding/json"
	"time"
)

const TypeLogin = 1

type Source interface {
	List(ctx context.Context) ([]Item, error)
	Trash(ctx context.Context, id string) error
}

type Item struct {
	ID              string            `json:"id"`
	OrganizationID  *string           `json:"organizationId"`
	Type            int               `json:"type"`
	Name            string            `json:"name"`
	Notes           *string           `json:"notes"`
	Login           *Login            `json:"login"`
	Attachments     []json.RawMessage `json:"attachments"`
	PasswordHistory []json.RawMessage `json:"passwordHistory"`
	CreationDate    time.Time         `json:"creationDate"`
	RevisionDate    time.Time         `json:"revisionDate"`
	DeletedDate     *time.Time        `json:"deletedDate"`
}

type Login struct {
	URIs             []URI             `json:"uris"`
	Username         *string           `json:"username"`
	Password         *string           `json:"password"`
	TOTP             *string           `json:"totp"`
	Fido2Credentials []json.RawMessage `json:"fido2Credentials"`
}

type URI struct {
	URI *string `json:"uri"`
}
