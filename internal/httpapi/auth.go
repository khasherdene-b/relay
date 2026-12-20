package httpapi

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// keySet holds SHA-256 digests of the accepted API keys. Only digests are
// configured, so a leaked config or env dump does not leak usable keys.
type keySet [][32]byte

func newKeySet(hexDigests []string) keySet {
	keys := make(keySet, 0, len(hexDigests))
	for _, h := range hexDigests {
		var d [32]byte
		if raw, err := hex.DecodeString(h); err == nil && len(raw) == 32 {
			copy(d[:], raw)
			keys = append(keys, d)
		}
	}
	return keys
}

// match compares in constant time against every key, so timing does not
// reveal which key (or how much of one) matched.
func (k keySet) match(key string) bool {
	digest := sha256.Sum256([]byte(key))
	found := 0
	for _, want := range k {
		found |= subtle.ConstantTimeCompare(digest[:], want[:])
	}
	return found == 1
}

// clientKey is the context key under which the caller's identity is stored.
const clientKey = "relay.client"

// authenticate requires "Authorization: Bearer <key>" when keys are set.
// The client identity (a digest prefix, never the key) feeds rate limiting.
func authenticate(keys keySet) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(keys) == 0 {
			c.Set(clientKey, "ip:"+c.ClientIP())
			return
		}
		key, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
		if !ok || !keys.match(key) {
			c.Header("WWW-Authenticate", `Bearer realm="relay"`)
			problem(c, http.StatusUnauthorized, "send a valid API key as: Authorization: Bearer <key>")
			return
		}
		sum := sha256.Sum256([]byte(key))
		c.Set(clientKey, "key:"+hex.EncodeToString(sum[:4]))
	}
}
