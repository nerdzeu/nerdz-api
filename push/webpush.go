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
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/nerdzeu/nerdz-api/nerdz"
)

// WebPush sends the notifications to the UnifiedPush distributors (ntfy, NextPush, ...), that
// receive them on behalf of the app. A distributor is a Web Push server: the message is
// encrypted for the app (RFC 8291) and signed by the API (VAPID, RFC 8292), so the distributor
// reads neither the text nor can it be used by others to send to the app.
type WebPush struct {
	key     *ecdsa.PrivateKey
	public  string // uncompressed point of key, base64url
	subject string
	client  *http.Client
}

// maxRecord is the size of the single record of a message: 4096 is what every push service
// accepts (RFC 8291, section 4)
const maxRecord = 4096

// NewWebPush creates a WebPush sender from the PEM file of a P-256 private key, as
//
//	openssl ecparam -name prime256v1 -genkey -noout -out vapid.pem
//
// subject is the contact of the sender that push services see: a mailto: or https: URL.
func NewWebPush(keyFile, subject string) (*WebPush, error) {
	data, err := os.ReadFile(keyFile)
	if err != nil {
		return nil, err
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%s: no PEM block", keyFile)
	}
	var key *ecdsa.PrivateKey
	switch block.Type {
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	case "PRIVATE KEY":
		var k any
		if k, err = x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
			var ok bool
			if key, ok = k.(*ecdsa.PrivateKey); !ok {
				err = errors.New("not an ECDSA key")
			}
		}
	default:
		err = errors.New("unexpected PEM block " + block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", keyFile, err)
	}
	if key.Curve != elliptic.P256() {
		return nil, fmt.Errorf("%s: the key must be on the curve P-256 (prime256v1)", keyFile)
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, err
	}
	return &WebPush{
		key:     key,
		public:  base64.RawURLEncoding.EncodeToString(public),
		subject: subject,
		client:  publicClient(),
	}, nil
}

// PublicKey returns the VAPID public key, that the app gives to the distributor when it registers
func (w *WebPush) PublicKey() string {
	return w.public
}

// send delivers data to the device d: the app shows title and body
func (w *WebPush) send(d nerdz.PushDevice, title, body string, data map[string]string) error {
	message := map[string]string{}
	for k, v := range data {
		message[k] = v
	}
	message["title"], message["body"] = title, body
	// the text of the message is cut at 300 characters: it fits in a record, unless most
	// characters take 4 bytes. Then the app gets the title and the body, cut to fit.
	plain, err := json.Marshal(message)
	for err == nil && len(plain) > maxRecord-recordOverhead {
		if _, ok := message["message"]; ok {
			delete(message, "message")
		} else {
			runes := []rune(message["body"])
			if len(runes) <= 1 {
				// the body can't get shorter: the other fields alone don't fit
				return fmt.Errorf("push message of %d bytes doesn't fit in a record", len(plain))
			}
			// at least one rune shorter each time, "…" included: a short body would stay as it is
			message["body"] = string(runes[:min(len(runes)*3/4, len(runes)-2)]) + "…"
		}
		plain, err = json.Marshal(message)
	}
	if err != nil {
		return err
	}
	encrypted, err := encrypt(d.P256dh, d.Auth, plain)
	if err != nil {
		// the keys were checked when the device was registered
		return fmt.Errorf("webpush: %s: %w", host(d.Token), err)
	}
	req, err := http.NewRequest(http.MethodPost, d.Token, bytes.NewReader(encrypted))
	if err != nil {
		return err
	}
	auth, err := w.authorization(d.Token, time.Now())
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	// a notification older than a day is no longer interesting
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "high")
	// notifications of the same kind on the same post replace each other, while not delivered
	topic := sha256.Sum256([]byte(tag(data)))
	req.Header.Set("Topic", base64.RawURLEncoding.EncodeToString(topic[:24]))

	resp, err := w.client.Do(req)
	if err != nil {
		return fmt.Errorf("webpush: %s: %w", host(d.Token), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	// the subscription expired or the app was unregistered from the distributor
	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return nerdz.DeletePushDevice(d.Token)
	}
	return fmt.Errorf("webpush: %s answered %d: %s", host(d.Token), resp.StatusCode, answer)
}

// host returns the host of the endpoint, for the logs: the path identifies the device
func host(endpoint string) string {
	if u, err := url.Parse(endpoint); err == nil {
		return u.Host
	}
	return "invalid endpoint"
}

// authorization returns the VAPID Authorization header for endpoint (RFC 8292): a JWT, signed
// with ES256, for the origin of the endpoint
func (w *WebPush) authorization(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	header := enc.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{
		"aud": u.Scheme + "://" + u.Host,
		"exp": now.Add(12 * time.Hour).Unix(),
		"sub": w.subject,
	})
	if err != nil {
		return "", err
	}
	unsigned := header + "." + enc.EncodeToString(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, w.key, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return "vapid t=" + unsigned + "." + enc.EncodeToString(signature) + ", k=" + w.public, nil
}

// recordOverhead is what encryption adds to the message: the header (salt, record size, key
// id length, key id), the padding delimiter and the tag of AES-GCM
const recordOverhead = 16 + 4 + 1 + 65 + 1 + 16

// encrypt returns plain encrypted for the user agent with public key p256dh and authentication
// secret auth, as Content-Encoding aes128gcm (RFC 8291, RFC 8188)
func encrypt(p256dh, auth string, plain []byte) ([]byte, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return encryptWith(p256dh, auth, plain, salt, key)
}

func encryptWith(p256dh, auth string, plain, salt []byte, asKey *ecdh.PrivateKey) ([]byte, error) {
	uaPublic, secret, err := DecodeKeys(p256dh, auth)
	if err != nil {
		return nil, err
	}
	if len(plain) > maxRecord-recordOverhead {
		return nil, errors.New("message too long")
	}
	ua, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, err
	}
	shared, err := asKey.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic := asKey.PublicKey().Bytes()

	// IKM = HKDF(auth, ecdh_secret, "WebPush: info" || 0x00 || ua_public || as_public, 32)
	info := append([]byte("WebPush: info\x00"), uaPublic...)
	info = append(info, asPublic...)
	ikm, err := hkdf.Key(sha256.New, shared, secret, string(info), 32)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// header: salt (16) || record size (4) || key id length (1) || key id (as_public)
	out := make([]byte, 0, recordOverhead+len(plain))
	out = append(out, salt...)
	out = binary.BigEndian.AppendUint32(out, maxRecord)
	out = append(out, byte(len(asPublic)))
	out = append(out, asPublic...)
	// a single record, the last one: its padding delimiter is 0x02
	return gcm.Seal(out, nonce, append(plain, 0x02), nil), nil
}

// DecodeKeys returns the keys of a Web Push subscription: the public key of the user agent,
// an uncompressed point of P-256, and its 16 bytes authentication secret (RFC 8291). Both are
// base64url, with or without padding.
func DecodeKeys(p256dh, auth string) (public, secret []byte, err error) {
	if public, err = decode(p256dh); err != nil || len(public) != 65 {
		return nil, nil, errors.New("p256dh must be an uncompressed P-256 public key")
	}
	if _, err = ecdh.P256().NewPublicKey(public); err != nil {
		return nil, nil, errors.New("p256dh is not a point of P-256")
	}
	if secret, err = decode(auth); err != nil || len(secret) != 16 {
		return nil, nil, errors.New("auth must be 16 bytes")
	}
	return public, secret, nil
}

func decode(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}

// CheckEndpoint returns an error if endpoint can not be the address of a push service:
// https only, no credentials, a host that is a name or a public address
func CheckEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" {
		return errors.New("the endpoint must be an https URL")
	}
	if ip, err := netip.ParseAddr(strings.Trim(u.Hostname(), "[]")); err == nil && !public(ip) {
		return errors.New("the endpoint must be a public address")
	}
	return nil
}

// public reports whether ip is an address on the internet, not one of the server's networks
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() &&
		!netip.MustParsePrefix("100.64.0.0/10").Contains(ip) && // carrier-grade NAT
		!netip.MustParsePrefix("fc00::/7").Contains(ip)
}

// publicClient returns the client of the push services: the endpoints come from the users,
// so it connects only to public addresses (checked after the name is resolved, at every
// connection) and follows no redirect
func publicClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !public(ap.Addr()) {
				return fmt.Errorf("%s is not a public address", ap.Addr())
			}
			return nil
		},
	}
	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
