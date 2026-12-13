package auth

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
)

// Identity is supplied only by a successful server-side provider verification.
type Identity struct {
	Provider string
	Issuer   string
	Subject  string
	Email    string
}

func (i Identity) Hash() string {
	// Keep case-sensitive subjects distinct even on case-insensitive databases.
	key, _ := json.Marshal([2]string{i.Issuer, i.Subject})
	return fmt.Sprintf("%x", sha256.Sum256(key))
}
