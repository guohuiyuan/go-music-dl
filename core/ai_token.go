package core

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"strings"
)

// AI token 供外部 AI 客户端访问 Web 服务，与管理员账号密码完全隔离。
// token 本身是随机串，加密后落在 WebAuthSettings（root 属主 600，且不通过
// 公开 /settings 接口返回），派生密钥来自 setup 时随机生成的 SessionSecret。

const aiTokenPrefix = "mdl_"

func deriveAITokenKey(secret string) []byte {
	sum := sha256.Sum256([]byte("go-music-dl-ai-token|" + secret))
	return sum[:]
}

// GenerateAIToken 生成一个新的随机 API token（明文，仅在创建时返回一次）。
func GenerateAIToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return aiTokenPrefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

// EncryptAIToken 用 SessionSecret 派生密钥加密 token 明文，返回 base64url 密文。
func EncryptAIToken(secret, plaintext string) (string, error) {
	block, err := aes.NewCipher(deriveAITokenKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.RawURLEncoding.EncodeToString(sealed), nil
}

// DecryptAIToken 解密 AITokenEncrypted，返回 token 明文。
func DecryptAIToken(secret, encoded string) (string, error) {
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(deriveAITokenKey(secret))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(data) < gcm.NonceSize() {
		return "", errors.New("invalid encrypted token")
	}
	nonce, ciphertext := data[:gcm.NonceSize()], data[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}

// CurrentAIToken 从配置库读取并解密当前 token；未配置时返回空串。
func CurrentAIToken() (string, error) {
	settings, err := GetWebAuthSettings()
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(settings.AITokenEncrypted) == "" || strings.TrimSpace(settings.SessionSecret) == "" {
		return "", nil
	}
	return DecryptAIToken(settings.SessionSecret, settings.AITokenEncrypted)
}
