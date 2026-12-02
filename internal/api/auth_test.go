package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestAuthHeaders(t *testing.T) {
	const token, secret = "my-token", "my-secret"

	before := time.Now().UnixMilli()
	h := AuthHeaders(token, secret)
	after := time.Now().UnixMilli()

	if got := h["Authorization"]; got != token {
		t.Errorf("Authorization = %q, want %q", got, token)
	}
	if got := h["Content-Type"]; got != "application/json; charset=utf8" {
		t.Errorf("Content-Type = %q", got)
	}

	ts, err := strconv.ParseInt(h["t"], 10, 64)
	if err != nil {
		t.Fatalf("t is not an integer: %v", err)
	}
	if ts < before || ts > after {
		t.Errorf("t = %d, want between %d and %d", ts, before, after)
	}

	if _, err := uuid.Parse(h["nonce"]); err != nil {
		t.Errorf("nonce %q is not a UUID: %v", h["nonce"], err)
	}

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(token + h["t"] + h["nonce"]))
	want := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	if got := h["sign"]; got != want {
		t.Errorf("sign = %q, want %q", got, want)
	}
}

func TestAuthHeadersNonceIsUnique(t *testing.T) {
	a := AuthHeaders("tok", "sec")
	b := AuthHeaders("tok", "sec")
	if a["nonce"] == b["nonce"] {
		t.Errorf("nonce should differ between calls, got %q twice", a["nonce"])
	}
}

func TestErrAPIError(t *testing.T) {
	err := &ErrAPI{StatusCode: 190, Message: "device internal error"}
	if got, want := err.Error(), "API error 190: device internal error"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}
