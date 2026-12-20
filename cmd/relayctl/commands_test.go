package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"testing"
)

func TestNewAPIKeyPrintsKeyAndMatchingDigest(t *testing.T) {
	var out bytes.Buffer
	if err := newAPIKey(&out); err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(rk_[0-9a-f]{64})\n.*: ([0-9a-f]{64})`).FindStringSubmatch(out.String())
	if m == nil {
		t.Fatalf("unexpected output: %s", out.String())
	}
	sum := sha256.Sum256([]byte(m[1]))
	if hex.EncodeToString(sum[:]) != m[2] {
		t.Fatal("digest does not match the key")
	}
}

func TestDispatchRejectsUnknownCommands(t *testing.T) {
	for _, args := range [][]string{{}, {"migrate"}, {"launch", "rockets"}} {
		if err := dispatch(t.Context(), args); err == nil {
			t.Errorf("%v: want an error", args)
		}
	}
}
