package netease

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
)

// NetEase's web player key and IV are fixed by the WEAPI wire format.
const (
	weapiKey     = "0CoJUm6Qyw8W8jud"
	weapiIV      = "0102030405060708"
	weapiModulus = "e0b509f6259df8642dbc35662901477df22677ec152b5ff68ace615bb7b725152b" +
		"3ab17a876aea8a5aa76d2e417629ec4ee341f56135fccf695280104e0312ecbda9" +
		"2557c93870114af6c9d05c4f7f0c3685b7a46bee255932575cce10b424d813cfe" +
		"4875d3e82047b97ddef52741d546b8e289dc6935b3ece0462db0a22b8e7"
)

func weapiSongURL(ctx context.Context, id int64, level string) (*Stream, error) {
	const path = "/weapi/song/enhance/player/url/v1"
	body, err := weapiPostContext(ctx, path, songURLData(id, level))
	if err != nil {
		return nil, err
	}
	var result songURL
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("netease: %s: %w", path, err)
	}
	return result.stream(level)
}

// weapiPostContext sends data through the Web API and returns its body. The
// caller decodes the body into its own response type; the Web API uses this
// for the song URL fallback and for play reports.
func weapiPostContext(ctx context.Context, path string, data map[string]any) ([]byte, error) {
	data["csrf_token"] = ""
	for _, cookie := range httpClient.Jar.Cookies(siteURL) {
		if cookie.Name == "__csrf" {
			data["csrf_token"] = cookie.Value
			break
		}
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	// A fresh printable AES-128 key for each request.
	key := [aes.BlockSize]byte([]byte(rand.Text()))
	form := weapiForm(payload, key)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiBase+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Referer", apiBase+"/")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, &HTTPStatusError{Status: res.StatusCode, path: path}
	}
	return io.ReadAll(res.Body)
}

func weapiForm(payload []byte, key [aes.BlockSize]byte) url.Values {
	params := weapiEncryptCBC([]byte(weapiEncryptCBC(payload, []byte(weapiKey))), key[:])
	// The web protocol uses raw RSA over the reversed key, padded in hex to 128 bytes.
	for i := range len(key) / 2 {
		key[i], key[len(key)-1-i] = key[len(key)-1-i], key[i]
	}
	modulus, _ := new(big.Int).SetString(weapiModulus, 16)
	secret := new(big.Int).SetBytes(key[:])
	secret.Exp(secret, big.NewInt(65537), modulus)
	return url.Values{"params": {params}, "encSecKey": {fmt.Sprintf("%0256x", secret)}}
}

func weapiEncryptCBC(payload, key []byte) string {
	block, _ := aes.NewCipher(key) // both keys are exactly 16 bytes
	pad := aes.BlockSize - len(payload)%aes.BlockSize
	padded := append(bytes.Clone(payload), bytes.Repeat([]byte{byte(pad)}, pad)...)
	cipher.NewCBCEncrypter(block, []byte(weapiIV)).CryptBlocks(padded, padded)
	return base64.StdEncoding.EncodeToString(padded)
}
