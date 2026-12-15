package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"
)

func randomHex(nBytes int) string {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", uuid.New().ID())
	}
	return hex.EncodeToString(b)
}

func newUUID() string { return uuid.NewString() }
