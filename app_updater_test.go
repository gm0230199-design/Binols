package binols

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"7.2.3", "7.2.2", 1},
		{"v7.2.3", "7.2.2", 1},
		{"7.2.2", "v7.2.2", 0},
		{"7.2.2", "7.2.3", -1},
		{"7.10.0", "7.2.9", 1},
		{"8.0.0", "7.99.99", 1},
		{"7.2.3", "7.2.3-beta1", 1},
		{"7.2.3-beta1", "7.2.3", -1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestValidateAppUpdateURL_AntiSSRF(t *testing.T) {
	okURLs := []string{
		"https://api.github.com/repos/gm0230199-design/Binols/releases/latest",
		"http://127.0.0.1:8080/releases/latest",
		"http://localhost:9000/test",
	}
	for _, u := range okURLs {
		if err := ValidateAppUpdateURL(u); err != nil {
			t.Errorf("expected valid URL %q, got err=%v", u, err)
		}
	}
	badURLs := []string{
		"http://example.com/release.exe",
		"https://169.254.169.254/latest/meta-data",
		"https://10.0.0.5/evil.exe",
		"file:///C:/Windows/System32/cmd.exe",
		"",
	}
	for _, u := range badURLs {
		if err := ValidateAppUpdateURL(u); err == nil {
			t.Errorf("expected error for blocked URL %q, got nil", u)
		}
	}
}

func TestCheckAppUpdate_DailyIntervalETagSkipAndDownloadSHA256(t *testing.T) {
	payload := []byte("BINOLS-FAKE-SETUP-EXE-PAYLOAD-7.2.3-VERIFIED")
	sumArr := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sumArr[:])

	var srvURL string
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			hits++
			if r.Header.Get("If-None-Match") == `"etag-723"` {
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.Header().Set("ETag", `"etag-723"`)
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name":     "v7.2.3",
				"name":         "Binols 7.2.3",
				"body":         "### What's New\n- **HiDPI & Text Size**: Adjustable UI scale (90%-200%) for 13.3\" displays.\n- Daily auto-updater with scrollable changelog.",
				"html_url":     "https://github.com/gm0230199-design/Binols/releases/tag/v7.2.3",
				"published_at": "2026-12-28T10:00:00Z",
				"assets": []map[string]any{
					{
						"name":                 "Binols-7.2.3-Windows-Setup.exe",
						"size":                 len(payload),
						"browser_download_url": srvURL + "/dl/Binols-7.2.3-Windows-Setup.exe",
					},
					{
						"name":                 "SHA256SUMS.txt",
						"size":                 96,
						"browser_download_url": srvURL + "/dl/SHA256SUMS.txt",
					},
				},
			})
		case "/dl/Binols-7.2.3-Windows-Setup.exe":
			w.Header().Set("Content-Length", fmt.Sprintf("%d", len(payload)))
			_, _ = w.Write(payload)
		case "/dl/SHA256SUMS.txt":
			_, _ = fmt.Fprintf(w, "%s  Binols-7.2.3-Windows-Setup.exe\n", sumHex)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	tmp := t.TempDir()
	statePath := filepath.Join(tmp, "app_update_state.json")
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	// 1. Primera consulta diaria -> detecta v7.2.3
	info, attempted, err := CheckAppUpdate(context.Background(), AppUpdateConfig{
		CurrentVersion: "7.2.2",
		APIURL:         srv.URL + "/releases/latest",
		StatePath:      statePath,
		Interval:       DailyAppUpdateInterval,
		Now:            func() time.Time { return now },
	})
	if err != nil || !attempted {
		t.Fatalf("first check failed: attempted=%v err=%v", attempted, err)
	}
	if !info.UpdateAvailable || info.LatestVersion != "7.2.3" || info.Skipped {
		t.Fatalf("unexpected info: %+v", info)
	}
	if !strings.Contains(info.ReleaseNotes, "WHAT'S NEW") || !strings.Contains(info.ReleaseNotes, "• HiDPI") {
		t.Fatalf("unexpected formatted notes: %q", info.ReleaseNotes)
	}

	// 2. Segunda consulta 1 hora después -> NO debe hacer petición HTTP (respeto 24h)
	_, attempted2, err := CheckAppUpdate(context.Background(), AppUpdateConfig{
		CurrentVersion: "7.2.2",
		APIURL:         srv.URL + "/releases/latest",
		StatePath:      statePath,
		Interval:       DailyAppUpdateInterval,
		Now:            func() time.Time { return now.Add(time.Hour) },
	})
	if err != nil || attempted2 || hits != 1 {
		t.Fatalf("expected cached skip within 24h: attempted=%v hits=%d err=%v", attempted2, hits, err)
	}

	// 3. 25 horas después -> consulta con ETag -> 304 Not Modified
	info3, attempted3, err := CheckAppUpdate(context.Background(), AppUpdateConfig{
		CurrentVersion: "7.2.2",
		APIURL:         srv.URL + "/releases/latest",
		StatePath:      statePath,
		Interval:       DailyAppUpdateInterval,
		Now:            func() time.Time { return now.Add(25 * time.Hour) },
	})
	if err != nil || !attempted3 || !info3.NotModified || hits != 2 {
		t.Fatalf("expected 304 check after 25h: attempted=%v notMod=%v hits=%d err=%v", attempted3, info3.NotModified, hits, err)
	}

	// 4. Omitir versión -> auto-check marca Skipped=true; manual Force=true la sigue mostrando
	if err := SkipAppUpdateVersion(statePath, "7.2.3"); err != nil {
		t.Fatalf("SkipAppUpdateVersion failed: %v", err)
	}
	infoSkip, _, _ := CheckAppUpdate(context.Background(), AppUpdateConfig{
		CurrentVersion: "7.2.2",
		APIURL:         srv.URL + "/releases/latest",
		StatePath:      statePath,
		Interval:       DailyAppUpdateInterval,
		Now:            func() time.Time { return now.Add(50 * time.Hour) },
	})
	if !infoSkip.Skipped {
		t.Fatalf("expected Skipped=true after SkipAppUpdateVersion")
	}
	infoForce, _, err := CheckAppUpdate(context.Background(), AppUpdateConfig{
		CurrentVersion: "7.2.2",
		APIURL:         srv.URL + "/releases/latest",
		StatePath:      statePath,
		Force:          true,
		Now:            func() time.Time { return now.Add(50 * time.Hour) },
	})
	if err != nil || infoForce.Skipped || !infoForce.UpdateAvailable {
		t.Fatalf("expected Force check to surface update: %+v err=%v", infoForce, err)
	}

	// 5. Descarga con verificación SHA-256 OK
	var lastDL int64
	dlPath, err := DownloadAndVerifyAppUpdate(context.Background(), infoForce, filepath.Join(tmp, "dl"), nil, func(dl, tot int64) {
		lastDL = dl
	})
	if err != nil {
		t.Fatalf("DownloadAndVerifyAppUpdate failed: %v", err)
	}
	if lastDL != int64(len(payload)) {
		t.Fatalf("expected progress=%d, got %d", len(payload), lastDL)
	}
	gotB, err := os.ReadFile(dlPath)
	if err != nil || string(gotB) != string(payload) {
		t.Fatalf("downloaded file content mismatch: err=%v len=%d", err, len(gotB))
	}

	// 6. Descarga con SHA-256 corrupto -> DEBE rechazar y borrar temporal
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "SHA256SUMS.txt") {
			_, _ = fmt.Fprintln(w, "0000000000000000000000000000000000000000000000000000000000000000  Binols-7.2.3-Windows-Setup.exe")
			return
		}
		_, _ = w.Write(payload)
	}))
	defer badSrv.Close()
	badInfo := infoForce
	badInfo.InstallerURL = badSrv.URL + "/Binols-7.2.3-Windows-Setup.exe"
	badInfo.ChecksumsURL = badSrv.URL + "/SHA256SUMS.txt"
	if _, err := DownloadAndVerifyAppUpdate(context.Background(), badInfo, filepath.Join(tmp, "dl_bad"), nil, nil); err == nil {
		t.Fatalf("expected SHA-256 mismatch error, got nil")
	}
}
