/*
Copyright (C) 2016-2026 Paolo Galeone <nessuno@nerdz.eu>

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.
*/

package push

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

const subject = "https://www.nerdz.eu"

func b64(t *testing.T, s string) []byte {
	t.Helper()
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestEncryptRFC8291 encrypts the example of RFC 8291, Appendix A
func TestEncryptRFC8291(t *testing.T) {
	asKey, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encryptWith(
		"BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
		"BTBZMqHH6r4Tts7J_aSIgg",
		[]byte("When I grow up, I want to be a watermelon"),
		b64(t, "DGv6ra1nlYgDCS1FRnbzlw"), asKey)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if g := base64.RawURLEncoding.EncodeToString(got); g != want {
		t.Fatalf("encrypted message:\n got %s\nwant %s", g, want)
	}
}

// userAgent is the app: it decrypts what the API sends to it
type userAgent struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newUserAgent(t *testing.T) *userAgent {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	_, _ = rand.Read(auth)
	return &userAgent{key, auth}
}

func (ua *userAgent) device(endpoint string) nerdz.PushDevice {
	return nerdz.PushDevice{
		Token:    endpoint,
		Platform: nerdz.PushUnifiedPush,
		P256dh:   base64.RawURLEncoding.EncodeToString(ua.key.PublicKey().Bytes()),
		Auth:     base64.RawURLEncoding.EncodeToString(ua.auth),
	}
}

func (ua *userAgent) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	salt, rs, idLen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != maxRecord || idLen != 65 {
		t.Fatalf("record size %d, key id length %d", rs, idLen)
	}
	asPublic := body[21 : 21+idLen]
	as, err := ecdh.P256().NewPublicKey(asPublic)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := ua.key.ECDH(as)
	if err != nil {
		t.Fatal(err)
	}
	info := append([]byte("WebPush: info\x00"), ua.key.PublicKey().Bytes()...)
	info = append(info, asPublic...)
	ikm, _ := hkdf.Key(sha256.New, shared, ua.auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idLen:], nil)
	if err != nil {
		t.Fatal(err)
	}
	if plain[len(plain)-1] != 0x02 {
		t.Fatalf("last record without delimiter 0x02")
	}
	return plain[:len(plain)-1]
}

func vapidKeyFile(t *testing.T) string {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "vapid.pem")
	if err = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// checkVAPID verifies the Authorization header as a push service does (RFC 8292)
func checkVAPID(t *testing.T, header, audience string) {
	t.Helper()
	rest, ok := strings.CutPrefix(header, "vapid t=")
	if !ok {
		t.Fatalf("Authorization %q", header)
	}
	jwt, k, ok := strings.Cut(rest, ", k=")
	if !ok {
		t.Fatalf("Authorization %q", header)
	}
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), b64(t, k))
	if err != nil {
		t.Fatalf("k is not a P-256 point: %s", err)
	}
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT %q", jwt)
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	sig := b64(t, parts[2])
	r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
	if !ecdsa.Verify(public, digest[:], r, s) {
		t.Fatal("invalid VAPID signature")
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	if err = json.Unmarshal(b64(t, parts[1]), &claims); err != nil {
		t.Fatal(err)
	}
	if claims.Aud != audience || claims.Sub != subject {
		t.Fatalf("claims %+v", claims)
	}
	if left := time.Until(time.Unix(claims.Exp, 0)); left <= 0 || left > 24*time.Hour {
		t.Fatalf("exp in %s: at most 24 hours", left)
	}
}

// distributor is a push service that records the last message
func distributor(t *testing.T) (*httptest.Server, *http.Request, *[]byte) {
	t.Helper()
	got, body := new(http.Request), new([]byte)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*got = *r
		*body, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusCreated)
	}))
	t.Cleanup(srv.Close)
	return srv, got, body
}

func newTestWebPush(t *testing.T, srv *httptest.Server) *WebPush {
	t.Helper()
	w, err := NewWebPush(vapidKeyFile(t), subject)
	if err != nil {
		t.Fatal(err)
	}
	w.client = srv.Client() // the test server is on localhost
	return w
}

func TestSend(t *testing.T) {
	ua := newUserAgent(t)
	srv, got, body := distributor(t)
	w := newTestWebPush(t, srv)
	data := map[string]string{"type": "pm", "username": "admin", "message": "ciao ☕"}
	if err := w.send(ua.device(srv.URL+"/up/abc"), "admin", "ciao ☕", data); err != nil {
		t.Fatal(err)
	}
	for header, want := range map[string]string{
		"Content-Encoding": "aes128gcm",
		"Content-Type":     "application/octet-stream",
		"TTL":              "86400",
		"Urgency":          "high",
	} {
		if g := got.Header.Get(header); g != want {
			t.Errorf("%s: %q, want %q", header, g, want)
		}
	}
	if topic := got.Header.Get("Topic"); len(topic) != 32 || strings.ContainsAny(topic, "+/=") {
		t.Errorf("Topic %q: 32 base64url characters", topic)
	}
	checkVAPID(t, got.Header.Get("Authorization"), srv.URL)
	if !strings.HasSuffix(got.Header.Get("Authorization"), ", k="+w.PublicKey()) {
		t.Error("Authorization without the public key")
	}

	var message map[string]string
	if err := json.Unmarshal(ua.decrypt(t, *body), &message); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"type": "pm", "username": "admin", "message": "ciao ☕", "title": "admin", "body": "ciao ☕"}
	if len(message) != len(want) {
		t.Fatalf("message %v, want %v", message, want)
	}
	for k, v := range want {
		if message[k] != v {
			t.Fatalf("message %v, want %v", message, want)
		}
	}
}

func TestSendLongMessage(t *testing.T) {
	ua := newUserAgent(t)
	srv, _, body := distributor(t)
	w := newTestWebPush(t, srv)
	long := strings.Repeat("😀", 1200) // 4800 bytes: too long, even without the message
	data := map[string]string{"type": "pm", "username": "admin", "message": long}
	if err := w.send(ua.device(srv.URL), "admin", long, data); err != nil {
		t.Fatal(err)
	}
	if len(*body) > maxRecord {
		t.Fatalf("%d bytes, more than a record", len(*body))
	}
	var message map[string]string
	if err := json.Unmarshal(ua.decrypt(t, *body), &message); err != nil {
		t.Fatal(err)
	}
	if _, ok := message["message"]; ok {
		t.Fatal("message too long, not dropped")
	}
	if b := message["body"]; !strings.HasSuffix(b, "…") || !strings.HasPrefix(long, strings.TrimSuffix(b, "…")) {
		t.Fatalf("body %q: the start of the message", b)
	}
	if message["title"] != "admin" || message["type"] != "pm" {
		t.Fatalf("message %v", message)
	}
}

// TestSendTooLongData: when the other fields alone don't fit, send gives up (it looped forever)
func TestSendTooLongData(t *testing.T) {
	ua := newUserAgent(t)
	srv, _, _ := distributor(t)
	w := newTestWebPush(t, srv)
	data := map[string]string{"type": "pm", "url": strings.Repeat("x", maxRecord)}
	done := make(chan error, 1)
	go func() { done <- w.send(ua.device(srv.URL), "admin", "ciao", data) }()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("a message larger than a record was sent")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("send doesn't return")
	}
}

func TestCheckEndpoint(t *testing.T) {
	for endpoint, valid := range map[string]bool{
		"https://ntfy.sh/upAbCdEf?up=1":          true,
		"https://push.example.org:8443/x":        true,
		"https://93.184.216.34/up":               true,
		"https://[2001:4860:4860::8888]/upAbCdE": true,
		"http://ntfy.sh/upAbCdEf":                false,
		"https://user:pass@ntfy.sh/up":           false,
		"https:///up":                            false,
		"ftp://ntfy.sh/up":                       false,
		"https://127.0.0.1/up":                   false,
		"https://10.0.0.1/up":                    false,
		"https://192.168.1.10:8080/up":           false,
		"https://169.254.169.254/latest":         false,
		"https://100.64.0.1/up":                  false,
		"https://[::1]/up":                       false,
		"https://[fd00::1]/up":                   false,
		"https://[::ffff:127.0.0.1]/up":          false,
		"https://0.0.0.0/up":                     false,
		"not a url":                              false,
		"https://ntfy.sh/up#fragment":            false,
	} {
		if err := CheckEndpoint(endpoint); (err == nil) != valid {
			t.Errorf("CheckEndpoint(%q) = %v, want valid %v", endpoint, err, valid)
		}
	}
}

// TestPublicClient: an endpoint whose name resolves to a local address is refused when the
// API connects, not only when it is registered
func TestPublicClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the client connected to localhost")
	}))
	defer srv.Close()
	resp, err := publicClient().Post(strings.Replace(srv.URL, "127.0.0.1", "localhost", 1), "text/plain", bytes.NewReader(nil))
	if err == nil {
		_ = resp.Body.Close()
		t.Fatal("connected to localhost")
	}
	if !strings.Contains(err.Error(), "not a public address") {
		t.Fatalf("unexpected error: %s", err)
	}
}

func TestDecodeKeys(t *testing.T) {
	ua := newUserAgent(t)
	d := ua.device("")
	if _, _, err := DecodeKeys(d.P256dh, base64.URLEncoding.EncodeToString(ua.auth)); err != nil {
		t.Errorf("padded auth: %s", err)
	}
	for _, keys := range [][2]string{
		{d.P256dh, ""},
		{d.P256dh, base64.RawURLEncoding.EncodeToString(make([]byte, 15))},
		{"", d.Auth},
		{base64.RawURLEncoding.EncodeToString(make([]byte, 65)), d.Auth}, // not on the curve
		{d.P256dh[:20], d.Auth},
		{"!!!", d.Auth},
	} {
		if _, _, err := DecodeKeys(keys[0], keys[1]); err == nil {
			t.Errorf("DecodeKeys(%q, %q) accepted", keys[0], keys[1])
		}
	}
}

func TestNewWebPushKeyFormats(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	file := filepath.Join(t.TempDir(), "pkcs8.pem")
	_ = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600)
	w, err := NewWebPush(file, subject)
	if err != nil {
		t.Fatal(err)
	}
	if public := b64(t, w.PublicKey()); len(public) != 65 || public[0] != 4 {
		t.Fatalf("public key %q: an uncompressed point", w.PublicKey())
	}

	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	der, _ = x509.MarshalECPrivateKey(p384)
	_ = os.WriteFile(file, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600)
	if _, err = NewWebPush(file, subject); err == nil {
		t.Fatal("P-384 key accepted")
	}
}
