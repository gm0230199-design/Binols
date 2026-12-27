//go:build windows

// Secure Windows DPAPI credential storage for Binols AI Agent (pure Go, zero deps).
// Uses crypt32.dll CryptProtectData / CryptUnprotectData scoped to the current Windows user
// so personal BYOK API keys are NEVER stored in plaintext on disk.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	modCrypt32           = syscall.NewLazyDLL("crypt32.dll")
	modKernel32DPAPI     = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData = modCrypt32.NewProc("CryptProtectData")
	procCryptUnprotect   = modCrypt32.NewProc("CryptUnprotectData")
	procLocalFreeDPAPI   = modKernel32DPAPI.NewProc("LocalFree")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

type aiConfigDisk struct {
	AIConfig
	EncryptedAPIKeyB64       string                  `json:"encrypted_api_key_dpapi,omitempty"`
	EncryptedProviderKeysB64 map[AIProviderID]string `json:"encrypted_provider_keys_dpapi,omitempty"`
}

// ProtectSecretDPAPI cifra un secreto en Windows usando DPAPI vinculado al usuario actual.
func ProtectSecretDPAPI(plaintext []byte) ([]byte, error) {
	if len(plaintext) == 0 {
		return nil, nil
	}
	inBlob := dataBlob{
		cbData: uint32(len(plaintext)),
		pbData: &plaintext[0],
	}
	var outBlob dataBlob
	const cryptProtectUIForbidden = 0x1
	r1, _, err := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("dpapi: CryptProtectData falló: %w", err)
	}
	defer procLocalFreeDPAPI.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	out := make([]byte, outBlob.cbData)
	copy(out, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return out, nil
}

// UnprotectSecretDPAPI descifra un secreto previamente cifrado con ProtectSecretDPAPI.
func UnprotectSecretDPAPI(ciphertext []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, nil
	}
	inBlob := dataBlob{
		cbData: uint32(len(ciphertext)),
		pbData: &ciphertext[0],
	}
	var outBlob dataBlob
	const cryptProtectUIForbidden = 0x1
	r1, _, err := procCryptUnprotect.Call(
		uintptr(unsafe.Pointer(&inBlob)),
		0, 0, 0, 0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&outBlob)),
	)
	if r1 == 0 {
		return nil, fmt.Errorf("dpapi: CryptUnprotectData falló: %w", err)
	}
	defer procLocalFreeDPAPI.Call(uintptr(unsafe.Pointer(outBlob.pbData)))

	out := make([]byte, outBlob.cbData)
	copy(out, unsafe.Slice(outBlob.pbData, outBlob.cbData))
	return out, nil
}

// SaveAIConfig guarda la configuración del agente IA en path cifrando la APIKey con Windows DPAPI.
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
	disk := aiConfigDisk{AIConfig: cfg}
	// Sincronizar la clave activa en ProviderKeys para mantener aislamiento por proveedor.
	keysToSave := make(map[AIProviderID]string, len(cfg.ProviderKeys)+1)
	for pid, k := range cfg.ProviderKeys {
		if tk := strings.TrimSpace(k); tk != "" {
			keysToSave[pid] = tk
		}
	}
	if ak := strings.TrimSpace(cfg.APIKey); ak != "" && cfg.Provider != "" {
		keysToSave[cfg.Provider] = ak
	}
	if len(keysToSave) > 0 {
		disk.EncryptedProviderKeysB64 = make(map[AIProviderID]string, len(keysToSave))
		for pid, k := range keysToSave {
			enc, err := ProtectSecretDPAPI([]byte(k))
			if err != nil {
				return err
			}
			disk.EncryptedProviderKeysB64[pid] = base64.StdEncoding.EncodeToString(enc)
		}
	}
	if activeKey := strings.TrimSpace(keysToSave[cfg.Provider]); activeKey != "" {
		enc, err := ProtectSecretDPAPI([]byte(activeKey))
		if err != nil {
			return err
		}
		disk.EncryptedAPIKeyB64 = base64.StdEncoding.EncodeToString(enc)
	}
	b, err := json.MarshalIndent(disk, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return replaceFileAtomic(tmp, path)
}

// LoadAIConfig carga la configuración del agente IA desde path descifrando la APIKey vía DPAPI.
func LoadAIConfig(path string) (AIConfig, error) {
	if strings.TrimSpace(path) == "" {
		dir, err := os.UserConfigDir()
		if err != nil {
			return DefaultAIConfig(), err
		}
		path = filepath.Join(dir, "Binols", "ai_config.json")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultAIConfig(), nil
		}
		return DefaultAIConfig(), err
	}
	var disk aiConfigDisk
	if err := json.Unmarshal(b, &disk); err != nil {
		return DefaultAIConfig(), err
	}
	cfg := disk.AIConfig
	if len(disk.EncryptedProviderKeysB64) > 0 {
		cfg.ProviderKeys = make(map[AIProviderID]string, len(disk.EncryptedProviderKeysB64))
		for pid, encB64 := range disk.EncryptedProviderKeysB64 {
			if strings.TrimSpace(encB64) == "" {
				continue
			}
			rawEnc, err := base64.StdEncoding.DecodeString(encB64)
			if err != nil {
				return cfg, errors.New("ai: clave DPAPI corrupta")
			}
			plain, err := UnprotectSecretDPAPI(rawEnc)
			if err != nil {
				return cfg, err
			}
			if k := strings.TrimSpace(string(plain)); k != "" {
				cfg.ProviderKeys[pid] = k
			}
		}
	}
	if disk.EncryptedAPIKeyB64 != "" {
		rawEnc, err := base64.StdEncoding.DecodeString(disk.EncryptedAPIKeyB64)
		if err != nil {
			return cfg, errors.New("ai: clave DPAPI corrupta")
		}
		plain, err := UnprotectSecretDPAPI(rawEnc)
		if err != nil {
			return cfg, err
		}
		legacyKey := strings.TrimSpace(string(plain))
		if legacyKey != "" {
			if cfg.ProviderKeys == nil {
				cfg.ProviderKeys = make(map[AIProviderID]string)
			}
			if cfg.Provider != "" && cfg.ProviderKeys[cfg.Provider] == "" {
				cfg.ProviderKeys[cfg.Provider] = legacyKey
			}
		}
	}
	cfg.APIKey = cfg.EffectiveAPIKey(cfg.Provider)
	return cfg, nil
}
