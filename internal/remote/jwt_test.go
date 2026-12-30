package remote

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func testKey(t *testing.T) (*rsa.PrivateKey, []byte) {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
}

func TestParseKey(t *testing.T) {
	k, pkcs1 := testKey(t)
	der, _ := x509.MarshalPKCS8PrivateKey(k)
	pkcs8 := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	for name, in := range map[string][]byte{"PKCS #1": pkcs1, "PKCS #8": pkcs8} {
		got, err := ParseKey(in)
		if err != nil || !got.Equal(k) {
			t.Errorf("%s: ParseKey = %v, %v", name, got != nil, err)
		}
	}
	for name, in := range map[string]string{"empty": "", "not PEM": "key", "bad DER": "-----BEGIN RSA PRIVATE KEY-----\nAAAA\n-----END RSA PRIVATE KEY-----\n"} {
		if _, err := ParseKey([]byte(in)); err == nil {
			t.Errorf("%s: ParseKey succeeded", name)
		}
	}
}

func TestAppJWT(t *testing.T) {
	k, _ := testKey(t)
	now := time.Unix(1_800_000_000, 0)
	tok, err := App{ClientID: "Iv23liClient", Key: k}.JWT(now)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT %q hasn't three parts", tok)
	}
	dec := func(s string) []byte {
		b, err := base64.RawURLEncoding.DecodeString(s)
		if err != nil {
			t.Fatalf("part %q isn't base64url without padding: %v", s, err)
		}
		return b
	}
	var header map[string]string
	if err := json.Unmarshal(dec(parts[0]), &header); err != nil || header["alg"] != "RS256" || header["typ"] != "JWT" {
		t.Errorf("header %s, %v", dec(parts[0]), err)
	}
	var claims map[string]any
	if err := json.Unmarshal(dec(parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	// GitHub allows at most ten minutes, and the clock may drift, so iat is
	// back-dated a minute.
	if claims["iss"] != "Iv23liClient" || claims["iat"] != float64(now.Unix()-60) || claims["exp"] != float64(now.Unix()+540) {
		t.Errorf("claims %v", claims)
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err := rsa.VerifyPKCS1v15(&k.PublicKey, crypto.SHA256, sum[:], dec(parts[2])); err != nil {
		t.Errorf("signature doesn't verify: %v", err)
	}
}

func TestAppJWTUnconfigured(t *testing.T) {
	if _, err := (App{ClientID: "Iv23liClient"}).JWT(time.Now()); err == nil {
		t.Error("JWT without a key succeeded")
	}
}
