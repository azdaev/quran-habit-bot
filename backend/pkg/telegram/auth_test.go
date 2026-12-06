package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

func sign(t *testing.T, v url.Values, token string) string {
	t.Helper()
	pairs := make([]string, 0, len(v))
	for k := range v {
		pairs = append(pairs, k+"="+v.Get(k))
	}
	sort.Strings(pairs)
	secret := hmac.New(sha256.New, []byte("WebAppData"))
	secret.Write([]byte(token))
	h := hmac.New(sha256.New, secret.Sum(nil))
	h.Write([]byte(strings.Join(pairs, "\n")))
	v.Set("hash", hex.EncodeToString(h.Sum(nil)))
	return v.Encode()
}

func TestValidateInitData(t *testing.T) {
	const token = "123:test"
	v := url.Values{}
	v.Set("auth_date", strconv.FormatInt(time.Now().Unix(), 10))
	// "id" appears in another field first: the parser must read the user's own id.
	v.Set("user", `{"photo":{"id":1},"id":42,"first_name":"A"}`)
	data := sign(t, v, token)

	got, err := ValidateInitData(data, token)
	if err != nil {
		t.Fatalf("valid data rejected: %v", err)
	}
	if got.User.ID != 42 {
		t.Fatalf("user ID = %d, want 42", got.User.ID)
	}

	if _, err := ValidateInitData(data, "other:token"); err == nil {
		t.Fatal("data signed with another token was accepted")
	}
}
