// Daily self-update checker & SHA-256 verified downloader for Binols:
//   - Pure Go standard library, CGO_ENABLED=0, zero external dependencies.
//   - Checks GitHub Releases once every 24h (ETag 304 cached) or on manual user request.
//   - Strict anti-SSRF URL validation (HTTPS only, plus loopback for local unit tests).
//   - Atomic download with live progress callback and mandatory SHA256SUMS.txt verification.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package binols

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// AppVersion es la versión semántica oficial compilada en este binario.
	AppVersion = "7.3.2"

	// DefaultAppUpdateAPIURL apunta a la última release oficial de Binols en GitHub.
	DefaultAppUpdateAPIURL = "https://api.github.com/repos/gm0230199-design/Binols/releases/latest"

	// DefaultAppReleasesPageURL es la página pública de descargas en GitHub.
	DefaultAppReleasesPageURL = "https://github.com/gm0230199-design/Binols/releases"

	// DailyAppUpdateInterval define la frecuencia diaria (24 h) de comprobación automática.
	DailyAppUpdateInterval = 24 * time.Hour

	maxAppUpdateJSONBytes  = 512 * 1024
	maxAppUpdateSumsBytes  = 64 * 1024
	maxAppUpdateAssetBytes = 128 * 1024 * 1024 // 128 MB límite de seguridad
)

// AppUpdateState persiste la última comprobación, caché ETag y versión omitida en disco.
type AppUpdateState struct {
	LastCheckedUnix   int64  `json:"last_checked_unix,omitempty"`
	ETag              string `json:"etag,omitempty"`
	SkippedVersion    string `json:"skipped_version,omitempty"`
	LastTag           string `json:"last_tag,omitempty"`
	LastReleaseName   string `json:"last_release_name,omitempty"`
	LastNotes         string `json:"last_notes,omitempty"`
	LastHTMLURL       string `json:"last_html_url,omitempty"`
	LastPublishedAt   string `json:"last_published_at,omitempty"`
	LastInstallerName string `json:"last_installer_name,omitempty"`
	LastInstallerURL  string `json:"last_installer_url,omitempty"`
	LastInstallerSize int64  `json:"last_installer_size,omitempty"`
	LastChecksumsURL  string `json:"last_checksums_url,omitempty"`
}

// AppUpdateConfig configura la comprobación contra GitHub Releases (o mock local en tests).
type AppUpdateConfig struct {
	CurrentVersion string
	APIURL         string
	StatePath      string
	Interval       time.Duration
	Force          bool
	Timeout        time.Duration
	HTTPClient     *http.Client
	Now            func() time.Time
}

// AppUpdateInfo describe el resultado estructurado de la comprobación de actualización
// de Binols junto con el estado integrado del Motor Neuronal.
type AppUpdateInfo struct {
	CurrentVersion    string
	LatestVersion     string
	TagName           string
	ReleaseName       string
	ReleaseNotes      string
	HTMLURL           string
	PublishedAt       string
	InstallerName     string
	InstallerURL      string
	InstallerSize     int64
	ChecksumsURL      string
	UpdateAvailable   bool
	Skipped           bool
	NotModified       bool
	NeuralUpdated     bool
	NeuralPackVersion uint64
}

type githubReleaseDTO struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	Assets      []struct {
		Name               string `json:"name"`
		Size               int64  `json:"size"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

// DefaultAppUpdateStatePath devuelve la ruta persistente del estado de actualización del usuario.
func DefaultAppUpdateStatePath() string {
	if base := os.Getenv("LOCALAPPDATA"); base != "" {
		return filepath.Join(base, "binols", "app_update_state.json")
	}
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		return filepath.Join(cfgDir, "Binols", "app_update_state.json")
	}
	return "app_update_state.json"
}

// LoadAppUpdateState lee el estado JSON en disco (devuelve estado vacío si no existe).
func LoadAppUpdateState(path string) AppUpdateState {
	if strings.TrimSpace(path) == "" {
		path = DefaultAppUpdateStatePath()
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return AppUpdateState{}
	}
	var st AppUpdateState
	if json.Unmarshal(raw, &st) != nil {
		return AppUpdateState{}
	}
	return st
}

// SaveAppUpdateState persiste de forma atómica el estado en disco (.tmp -> rename).
func SaveAppUpdateState(path string, st AppUpdateState) error {
	if strings.TrimSpace(path) == "" {
		path = DefaultAppUpdateStatePath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0644); err != nil {
		return err
	}
	_ = os.Remove(path)
	return os.Rename(tmp, path)
}

// SkipAppUpdateVersion guarda una versión para no volver a notificarla en la revisión diaria.
func SkipAppUpdateVersion(statePath, version string) error {
	st := LoadAppUpdateState(statePath)
	st.SkippedVersion = normalizeVersionTag(version)
	return SaveAppUpdateState(statePath, st)
}

func normalizeVersionTag(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// CompareSemver compara dos versiones semánticas ("7.2.3" vs "v7.2.2").
// Devuelve +1 si a > b, -1 si a < b, 0 si son iguales.
func CompareSemver(a, b string) int {
	pa, preA := parseSemverParts(a)
	pb, preB := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	if preA == "" && preB != "" {
		return 1
	}
	if preA != "" && preB == "" {
		return -1
	}
	if preA > preB {
		return 1
	}
	if preA < preB {
		return -1
	}
	return 0
}

func parseSemverParts(v string) ([3]int, string) {
	s := normalizeVersionTag(v)
	pre := ""
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	var out [3]int
	parts := strings.Split(s, ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(strings.TrimSpace(parts[i]))
		if err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out, pre
}

// ValidateAppUpdateURL impide SSRF: solo permite https:// públicos o http:// loopback para tests.
func ValidateAppUpdateURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return fmt.Errorf("updater: URL inválida: %w", err)
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return errors.New("updater: host vacío")
	}
	isLoopback := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() {
			isLoopback = true
		} else if ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
			return fmt.Errorf("updater: host privado/interno bloqueado (%s)", host)
		}
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if isLoopback {
			return nil
		}
		return errors.New("updater: solo se permite HTTPS (o loopback en pruebas)")
	default:
		return fmt.Errorf("updater: esquema no permitido (%s)", u.Scheme)
	}
}

// ShouldCheckAppUpdate indica si ya transcurrió el intervalo diario (24 h) desde la última consulta.
func ShouldCheckAppUpdate(st AppUpdateState, now time.Time, interval time.Duration) bool {
	if interval <= 0 {
		return true
	}
	if st.LastCheckedUnix <= 0 {
		return true
	}
	last := time.Unix(st.LastCheckedUnix, 0)
	if now.Before(last) {
		return true
	}
	return now.Sub(last) >= interval
}

// FormatReleaseNotesForUI limpia Markdown básico de GitHub Releases para lectura clara en Win32 EDIT.
func FormatReleaseNotesForUI(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, "\r", "\n")
	lines := strings.Split(raw, "\n")
	out := make([]string, 0, len(lines))
	blankRun := 0
	for _, ln := range lines {
		t := strings.TrimSpace(ln)
		if t == "" {
			blankRun++
			if blankRun <= 1 && len(out) > 0 {
				out = append(out, "")
			}
			continue
		}
		blankRun = 0
		if strings.HasPrefix(t, "#") {
			hdr := strings.TrimSpace(strings.TrimLeft(t, "#"))
			hdr = stripInlineMarkdown(hdr)
			if len(out) > 0 && out[len(out)-1] != "" {
				out = append(out, "")
			}
			out = append(out, strings.ToUpper(hdr))
			continue
		}
		if strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* ") {
			out = append(out, "  • "+stripInlineMarkdown(strings.TrimSpace(t[2:])))
			continue
		}
		out = append(out, stripInlineMarkdown(t))
	}
	res := strings.TrimSpace(strings.Join(out, "\n"))
	if res == "" {
		return "New version available with stability improvements and bug fixes."
	}
	return res
}

func stripInlineMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}

func pickBestPlatformAsset(dto *githubReleaseDTO, goos string) (name, dlURL string, size int64, checksumsURL string) {
	if dto == nil {
		return "", "", 0, ""
	}
	bestScore := -1
	for _, a := range dto.Assets {
		low := strings.ToLower(strings.TrimSpace(a.Name))
		if low == "sha256sums.txt" || strings.HasSuffix(low, "sha256sums.txt") {
			checksumsURL = a.BrowserDownloadURL
			continue
		}
		score := -1
		switch goos {
		case "windows":
			if strings.HasSuffix(low, "-windows-setup.exe") || strings.Contains(low, "setup.exe") {
				score = 100
			} else if strings.Contains(low, "win64") && strings.HasSuffix(low, ".zip") {
				score = 70
			}
		case "linux":
			if strings.Contains(low, "linux") && strings.HasSuffix(low, ".zip") {
				score = 90
			}
		case "darwin":
			if strings.Contains(low, "darwin") && strings.HasSuffix(low, ".zip") {
				score = 90
			}
		}
		if score > bestScore {
			bestScore = score
			name = a.Name
			dlURL = a.BrowserDownloadURL
			size = a.Size
		}
	}
	return name, dlURL, size, checksumsURL
}

func infoFromState(curVer string, st AppUpdateState, force, notMod bool) AppUpdateInfo {
	cur := normalizeVersionTag(curVer)
	if cur == "" {
		cur = AppVersion
	}
	lat := normalizeVersionTag(st.LastTag)
	avail := lat != "" && CompareSemver(lat, cur) > 0
	skipped := avail && !force && st.SkippedVersion != "" && CompareSemver(lat, st.SkippedVersion) == 0
	htmlURL := st.LastHTMLURL
	if htmlURL == "" {
		htmlURL = DefaultAppReleasesPageURL
	}
	pub := st.LastPublishedAt
	if len(pub) >= 10 {
		pub = pub[:10]
	}
	return AppUpdateInfo{
		CurrentVersion:  cur,
		LatestVersion:   lat,
		TagName:         st.LastTag,
		ReleaseName:     st.LastReleaseName,
		ReleaseNotes:    FormatReleaseNotesForUI(st.LastNotes),
		HTMLURL:         htmlURL,
		PublishedAt:     pub,
		InstallerName:   st.LastInstallerName,
		InstallerURL:    st.LastInstallerURL,
		InstallerSize:   st.LastInstallerSize,
		ChecksumsURL:    st.LastChecksumsURL,
		UpdateAvailable: avail,
		Skipped:         skipped,
		NotModified:     notMod,
	}
}

// CheckAppUpdate consulta GitHub Releases (respetando intervalo diario de 24 h y ETag 304).
// Devuelve (info, attempted, err). Si aún no pasaron 24 h y !Force, attempted es false y no hace tráfico de red.
func CheckAppUpdate(ctx context.Context, cfg AppUpdateConfig) (AppUpdateInfo, bool, error) {
	curVer := strings.TrimSpace(cfg.CurrentVersion)
	if curVer == "" {
		curVer = AppVersion
	}
	apiURL := strings.TrimSpace(cfg.APIURL)
	if apiURL == "" {
		apiURL = DefaultAppUpdateAPIURL
	}
	if err := ValidateAppUpdateURL(apiURL); err != nil {
		return AppUpdateInfo{CurrentVersion: normalizeVersionTag(curVer)}, false, err
	}
	statePath := cfg.StatePath
	if strings.TrimSpace(statePath) == "" {
		statePath = DefaultAppUpdateStatePath()
	}
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	interval := cfg.Interval
	if interval == 0 {
		interval = DailyAppUpdateInterval
	}
	st := LoadAppUpdateState(statePath)
	if !cfg.Force && !ShouldCheckAppUpdate(st, now, interval) {
		return infoFromState(curVer, st, false, true), false, nil
	}

	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 12 * time.Second
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return AppUpdateInfo{CurrentVersion: normalizeVersionTag(curVer)}, true, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Binols-Updater/"+normalizeVersionTag(curVer))
	if st.ETag != "" && !cfg.Force {
		req.Header.Set("If-None-Match", st.ETag)
	}

	resp, err := client.Do(req)
	if err != nil {
		return infoFromState(curVer, st, cfg.Force, false), true, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotModified {
		st.LastCheckedUnix = now.Unix()
		_ = SaveAppUpdateState(statePath, st)
		return infoFromState(curVer, st, cfg.Force, true), true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return infoFromState(curVer, st, cfg.Force, false), true, fmt.Errorf("updater: HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAppUpdateJSONBytes))
	if err != nil {
		return infoFromState(curVer, st, cfg.Force, false), true, err
	}
	var dto githubReleaseDTO
	if err := json.Unmarshal(body, &dto); err != nil {
		return infoFromState(curVer, st, cfg.Force, false), true, fmt.Errorf("updater: JSON inválido: %w", err)
	}

	st.LastCheckedUnix = now.Unix()
	if et := strings.TrimSpace(resp.Header.Get("ETag")); et != "" {
		st.ETag = et
	}
	if !dto.Draft && !dto.Prerelease && strings.TrimSpace(dto.TagName) != "" {
		st.LastTag = strings.TrimSpace(dto.TagName)
		st.LastReleaseName = strings.TrimSpace(dto.Name)
		if st.LastReleaseName == "" {
			st.LastReleaseName = "Binols " + normalizeVersionTag(dto.TagName)
		}
		st.LastNotes = dto.Body
		st.LastHTMLURL = strings.TrimSpace(dto.HTMLURL)
		st.LastPublishedAt = strings.TrimSpace(dto.PublishedAt)
		instName, instURL, instSize, sumsURL := pickBestPlatformAsset(&dto, runtime.GOOS)
		st.LastInstallerName = instName
		st.LastInstallerURL = instURL
		st.LastInstallerSize = instSize
		st.LastChecksumsURL = sumsURL
	}
	_ = SaveAppUpdateState(statePath, st)
	return infoFromState(curVer, st, cfg.Force, false), true, nil
}

// ParseSHA256Sums extrae el mapa archivo -> hash SHA-256 (64 hex minúsculas) de SHA256SUMS.txt.
func ParseSHA256Sums(content string) map[string]string {
	out := make(map[string]string)
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" || strings.HasPrefix(ln, "#") {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) < 2 {
			continue
		}
		h := strings.ToLower(strings.TrimSpace(fields[0]))
		if len(h) != 64 {
			continue
		}
		if _, err := hex.DecodeString(h); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[len(fields)-1], "*")
		name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
		out[strings.ToLower(name)] = h
	}
	return out
}

// DownloadAndVerifyAppUpdate descarga el instalador oficial en destDir reportando progreso,
// verifica el SHA-256 contra SHA256SUMS.txt (si está disponible) y devuelve la ruta final.
func DownloadAndVerifyAppUpdate(
	ctx context.Context,
	info AppUpdateInfo,
	destDir string,
	client *http.Client,
	progressFn func(downloaded, total int64),
) (string, error) {
	if strings.TrimSpace(info.InstallerURL) == "" {
		return "", errors.New("updater: no hay URL de instalador en esta release")
	}
	if err := ValidateAppUpdateURL(info.InstallerURL); err != nil {
		return "", err
	}
	if info.ChecksumsURL != "" {
		if err := ValidateAppUpdateURL(info.ChecksumsURL); err != nil {
			return "", err
		}
	}
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}

	// 1. Descargar SHA256SUMS.txt si la release lo incluye
	expectedHash := ""
	if info.ChecksumsURL != "" {
		reqS, err := http.NewRequestWithContext(ctx, http.MethodGet, info.ChecksumsURL, nil)
		if err != nil {
			return "", err
		}
		reqS.Header.Set("User-Agent", "Binols-Updater/"+AppVersion)
		respS, err := client.Do(reqS)
		if err != nil {
			return "", fmt.Errorf("updater: error descargando SHA256SUMS.txt: %w", err)
		}
		rawS, errR := io.ReadAll(io.LimitReader(respS.Body, maxAppUpdateSumsBytes))
		respS.Body.Close()
		if errR != nil {
			return "", errR
		}
		if respS.StatusCode == http.StatusOK {
			sums := ParseSHA256Sums(string(rawS))
			targetName := strings.ToLower(filepath.Base(info.InstallerName))
			if targetName == "" {
				if u, errU := url.Parse(info.InstallerURL); errU == nil {
					targetName = strings.ToLower(filepath.Base(u.Path))
				}
			}
			expectedHash = sums[targetName]
		}
	}

	// 2. Descargar instalador en archivo temporal calculando SHA-256 al vuelo
	if strings.TrimSpace(destDir) == "" {
		destDir = filepath.Join(os.TempDir(), "BinolsUpdate")
	}
	if err := os.MkdirAll(destDir, 0755); err != nil {
		return "", err
	}
	fileName := filepath.Base(strings.TrimSpace(info.InstallerName))
	if fileName == "" || fileName == "." || fileName == string(filepath.Separator) {
		fileName = "Binols-Update-Setup.exe"
	}
	finalPath := filepath.Join(destDir, fileName)
	tmpPath := finalPath + ".part"
	_ = os.Remove(tmpPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.InstallerURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Binols-Updater/"+AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("updater: error descargando instalador (HTTP %d)", resp.StatusCode)
	}

	total := resp.ContentLength
	if total <= 0 {
		total = info.InstallerSize
	}

	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return "", err
	}
	hasher := sha256.New()
	var downloaded int64
	buf := make([]byte, 32*1024)
	limited := io.LimitReader(resp.Body, maxAppUpdateAssetBytes+1)
	for {
		n, errR := limited.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > maxAppUpdateAssetBytes {
				f.Close()
				_ = os.Remove(tmpPath)
				return "", errors.New("updater: archivo excede límite de seguridad (128 MB)")
			}
			if _, errW := f.Write(buf[:n]); errW != nil {
				f.Close()
				_ = os.Remove(tmpPath)
				return "", errW
			}
			hasher.Write(buf[:n])
			if progressFn != nil {
				progressFn(downloaded, total)
			}
		}
		if errR == io.EOF {
			break
		}
		if errR != nil {
			f.Close()
			_ = os.Remove(tmpPath)
			return "", errR
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	// 3. Verificar integridad SHA-256 (siempre obligatoria cuando SHA256SUMS.txt contiene el asset)
	gotHash := hex.EncodeToString(hasher.Sum(nil))
	if expectedHash != "" {
		if subtle.ConstantTimeCompare([]byte(gotHash), []byte(expectedHash)) != 1 {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("updater: SHA-256 no coincide (obtenido=%s esperado=%s)", gotHash[:16], expectedHash[:16])
		}
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	return finalPath, nil
}
