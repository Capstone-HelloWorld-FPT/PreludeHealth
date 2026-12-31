package downtime

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
)

const rounds = 600_000

// sealed is a web page that holds the text encrypted and opens it in the browser with the password, without a
// connection.
func sealed(text, password string) ([]byte, error) {
	salt, nonce := make([]byte, 16), make([]byte, 12)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	key, err := pbkdf2.Key(sha256.New, password, salt, rounds, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	encode := base64.StdEncoding.EncodeToString
	page := strings.NewReplacer(
		"{salt}", encode(salt), "{nonce}", encode(nonce), "{data}", encode(gcm.Seal(nil, nonce, []byte(text), nil)),
	).Replace(pageTemplate)
	return []byte(page), nil
}

const pageTemplate = `<!doctype html>
<html lang="vi"><head><meta charset="utf-8"><title>Gói dự phòng</title></head>
<body>
<form id="f"><label>Mật khẩu <input id="p" type="password" autofocus></label> <button>Mở</button></form>
<p id="e"></p><pre id="t" style="white-space:pre-wrap"></pre>
<script>
const bytes = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0))
document.getElementById("f").addEventListener("submit", async (event) => {
  event.preventDefault()
  const error = document.getElementById("e")
  error.textContent = "Đang mở..."
  try {
    const material = await crypto.subtle.importKey("raw", new TextEncoder().encode(document.getElementById("p").value), "PBKDF2", false, ["deriveKey"])
    const key = await crypto.subtle.deriveKey({ name: "PBKDF2", hash: "SHA-256", salt: bytes("{salt}"), iterations: 600000 }, material, { name: "AES-GCM", length: 256 }, false, ["decrypt"])
    const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: bytes("{nonce}") }, key, bytes("{data}"))
    document.getElementById("t").textContent = new TextDecoder().decode(plain)
    document.getElementById("f").remove()
    error.textContent = "Nhớ ghi lại giờ mở gói khi có mạng."
  } catch {
    error.textContent = "Mật khẩu không đúng."
  }
})
</script></body></html>
`
