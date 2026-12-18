package api

import (
	"crypto/rand"
	"encoding/hex"
)

// newID returns a random 128-bit identifier with a readable prefix.
func newID(prefix string) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// crypto/rand failing is fatal for correctness; fall back to a
		// timestamp-free constant is not acceptable, so panic loudly.
		panic("无法生成随机 ID: " + err.Error())
	}
	return prefix + "_" + hex.EncodeToString(b[:])
}
