//go:build !windows

// Non-Windows fallback for AI config persistence (keeps Linux cross-compilation of binols-hub clean).
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func deriveLocalMachineKey() []byte {
	host, _ := os.Hostname()
	user := os.Getenv("USER")
	home, _ := os.UserHomeDir()
	h := sha256.Sum256([]byte("binols-local-vault-v1|" + host + "|" + user + "|" + home))
	return h[:]
}

// ProtectSecretDPAPI cifra secretos locales usando AES-256-GCM en Linux/macOS (CGO_ENABLED=0).
func ProtectSecretDPAPI(plain []byte) ([]byte, error) {
	blk, err := aes.NewCipher(deriveLocalMachineKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return append(nonce, gcm.Seal(nil, nonce, plain, nil)...), nil
}

// UnprotectSecretDPAPI descifra secretos protegidos con ProtectSecretDPAPI en Linux/macOS.
func UnprotectSecretDPAPI(blob []byte) ([]byte, error) {
	blk, err := aes.NewCipher(deriveLocalMachineKey())
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	ns := gcm.NonceSize()
	if len(blob) < ns {
		return nil, fmt.Errorf("vault blob too short")
	}
	return gcm.Open(nil, blob[:ns], blob[ns:], nil)
}

// SaveAIConfig guarda la configuración sin secretos en plataformas no Windows (API keys vía env).
func SaveAIConfig(path string, cfg AIConfig) error {
	if strings.TrimSpace(path) == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		path = filepath.Join(dir, "Binols", "ai_config.json")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

// LoadAIConfig carga la configuración no secreta y toma APIKey desde BINOLS_AI_API_KEY si existe.
func LoadAIConfig(path string) (AIConfig, error) {
	cfg := DefaultAIConfig()
	if strings.TrimSpace(path) != "" {
		if b, err := os.ReadFile(path); err == nil {
			_ = json.Unmarshal(b, &cfg)
		}
	}
	if k := strings.TrimSpace(os.Getenv("BINOLS_AI_API_KEY")); k != "" {
		cfg.SetProviderAPIKey(cfg.Provider, k)
	}
	return cfg, nil
}
