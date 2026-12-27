// binols-hub — Pure-Go Compatibility Pack Builder, Offline Signer & Federated Hub Server.
// Supports both:
//   - Option 2 (0 EUR/month static hosting: GitHub Releases / Cloudflare R2):
//       binols-hub keygen     -> generates Ed25519 signing + backup keypairs
//       binols-hub build-pack -> builds & signs latest.bpack offline from JSON rules + neural model
//       binols-hub sign       -> signs a candidate-vN.json offline with Ed25519
//   - Option 3 (Linux VPS + Caddy + Cloudflare):
//       binols-hub serve      -> runs HTTPS-ready hub with adaptive auto-quorum, Trimmed Mean & Gatekeeper
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"binols"
	"binols/hub"
	"binols/neural"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}
	cmd := strings.ToLower(strings.TrimSpace(os.Args[1]))
	var err error
	switch cmd {
	case "keygen":
		err = runKeygen(os.Args[2:])
	case "build-pack":
		err = runBuildPack(os.Args[2:])
	case "sign":
		err = runSignCandidate(os.Args[2:])
	case "serve":
		err = runServe(os.Args[2:])
	case "consolidate-inbox":
		err = runConsolidateInbox(os.Args[2:])
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "binols-hub error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Print(`Binols Hub 7.2.2 — Neural Mesh & Signed Compatibility Pack Tool

Usage:
  binols-hub keygen     --out-dir <dir>
  binols-hub build-pack --key <priv.hex> --out <latest.bpack> [--version 1] [--ecu ecu.json] [--checksums cs.json] [--templates tpl.json]
  binols-hub sign       --key <priv.hex> --candidate <candidate-vN.json> --out <pack-vN.bpack>
  binols-hub serve             --data-dir <dir> [--listen 127.0.0.1:8787] [--key <priv.hex>] [--quorum-mode auto|fixed] [--quorum-min 2] [--quorum-max 10] [--consolidate-interval 6h]
  binols-hub consolidate-inbox --base-pack <latest.bpack> --inbox-dir <dir> --out <new-latest.bpack> [--key <priv.hex> | BINOLS_SIGNING_PRIVATE_HEX] [--quorum-min 2] [--valid-days 180] [--report <report.json>]
`)
}

func runKeygen(args []string) error {
	fs := flag.NewFlagSet("keygen", flag.ExitOnError)
	outDir := fs.String("out-dir", "keys", "directorio de salida para el par de claves Ed25519")
	_ = fs.Parse(args)

	if err := os.MkdirAll(*outDir, 0o700); err != nil {
		return err
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	privPath := filepath.Join(*outDir, "signing_private.hex")
	pubPath := filepath.Join(*outDir, "signing_public.hex")
	if err := os.WriteFile(privPath, []byte(hex.EncodeToString(priv)+"\n"), 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(pubPath, []byte(hex.EncodeToString(pub)+"\n"), 0o644); err != nil {
		return err
	}
	fmt.Printf("Claves Ed25519 generadas:\n  Privada (MANTENER SECRETA): %s\n  Pública (embeber en Binols): %s\n  PublicHex: %s\n",
		privPath, pubPath, hex.EncodeToString(pub))
	return nil
}

func runBuildPack(args []string) error {
	fs := flag.NewFlagSet("build-pack", flag.ExitOnError)
	keyPath := fs.String("key", "", "ruta a clave privada Ed25519 (.hex)")
	outPath := fs.String("out", "latest.bpack", "archivo .bpack de salida")
	ver := fs.Uint64("version", 1, "versión monotónica del pack (>=1)")
	days := fs.Int("valid-days", 90, "validez del pack en días (anti-freeze)")
	ecuPath := fs.String("ecu", "", "opcional: archivo JSON de []ECUProfileRule")
	csPath := fs.String("checksums", "", "opcional: archivo JSON de []PluginChecksumArchivo")
	tplPath := fs.String("templates", "", "opcional: archivo JSON de []MapTemplateRule")
	modelPath := fs.String("model", "", "opcional: modelo neuronal entrenado (.bnn) a empaquetar")
	notes := fs.String("notes", "Binols signed compatibility pack", "notas de versión")
	_ = fs.Parse(args)

	priv, err := loadPrivateKeyHex(*keyPath)
	if err != nil {
		return err
	}
	model := binols.NewBootstrappedNeuralEngine().Model
	if strings.TrimSpace(*modelPath) != "" {
		rawModel, err := os.ReadFile(*modelPath)
		if err != nil {
			return fmt.Errorf("leer modelo %s: %w", *modelPath, err)
		}
		loadedModel, _, err := neural.LoadBNN(rawModel, neural.LoadOptions{})
		if err != nil {
			return fmt.Errorf("cargar modelo BNN %s: %w", *modelPath, err)
		}
		model = loadedModel
	}
	in := binols.CompatPackInput{
		PackVersion: *ver,
		IssuedAt:    time.Now().UTC(),
		ExpiresAt:   time.Now().UTC().Add(time.Duration(*days) * 24 * time.Hour),
		KeyID:       "main-ed25519",
		Notes:       *notes,
		Model:       model,
		QuantMode:   neural.QuantInt8,
	}
	in.Model.ModelVersion = *ver

	if *ecuPath != "" {
		if err := readJSONFile(*ecuPath, &in.ECUProfiles); err != nil {
			return err
		}
	}
	if *csPath != "" {
		if err := readJSONFile(*csPath, &in.ChecksumRules); err != nil {
			return err
		}
	}
	if *tplPath != "" {
		if err := readJSONFile(*tplPath, &in.MapTemplates); err != nil {
			return err
		}
	}
	zipBytes, manifest, err := binols.BuildSignedCompatPack(in, priv)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*outPath, zipBytes, 0o644); err != nil {
		return err
	}
	fmt.Printf("Pack v%d firmado correctamente -> %s (%d bytes, %d artefactos)\n",
		manifest.PackVersion, *outPath, len(zipBytes), len(manifest.Artifacts))
	return nil
}

func runSignCandidate(args []string) error {
	fs := flag.NewFlagSet("sign", flag.ExitOnError)
	keyPath := fs.String("key", "", "ruta a clave privada Ed25519 (.hex)")
	candPath := fs.String("candidate", "", "ruta a candidate-vN.json")
	outPath := fs.String("out", "latest.bpack", "ruta de salida del .bpack firmado")
	days := fs.Int("valid-days", 90, "validez en días")
	_ = fs.Parse(args)

	priv, err := loadPrivateKeyHex(*keyPath)
	if err != nil {
		return err
	}
	var cand hub.CandidateBundle
	if err := readJSONFile(*candPath, &cand); err != nil {
		return err
	}
	var model *neural.Model
	if len(cand.ModelBNNBase64) > 0 {
		m, _, err := neural.LoadBNN(cand.ModelBNNBase64, neural.LoadOptions{})
		if err != nil {
			return err
		}
		model = m
	}
	zipBytes, manifest, err := binols.BuildSignedCompatPack(binols.CompatPackInput{
		PackVersion:   cand.PackVersion,
		IssuedAt:      time.Now().UTC(),
		ExpiresAt:     time.Now().UTC().Add(time.Duration(*days) * 24 * time.Hour),
		KeyID:         "offline-ed25519",
		Notes:         cand.Notes,
		Model:         model,
		QuantMode:     neural.QuantInt8,
		ECUProfiles:   cand.ECUProfiles,
		ChecksumRules: cand.ChecksumRules,
		MapTemplates:  cand.MapTemplates,
	}, priv)
	if err != nil {
		return err
	}
	if err := os.WriteFile(*outPath, zipBytes, 0o644); err != nil {
		return err
	}
	fmt.Printf("Candidato v%d firmado offline -> %s (%d bytes)\n", manifest.PackVersion, *outPath, len(zipBytes))
	return nil
}

func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	dataDir := fs.String("data-dir", "./binols-hub-data", "directorio raíz de datos del hub")
	listen := fs.String("listen", "127.0.0.1:8787", "dirección de escucha (detrás de Caddy/Cloudflare)")
	keyPath := fs.String("key", "", "opcional: clave privada Ed25519 (.hex) para auto-firma (si se omite, genera candidatos offline)")
	qMode := fs.String("quorum-mode", "auto", "modo de quórum: auto | fixed")
	qMin := fs.Int("quorum-min", 2, "quórum mínimo")
	qMax := fs.Int("quorum-max", 10, "quórum máximo en modo auto")
	ttlDays := fs.Int("quarantine-ttl-days", 30, "TTL de cuarentena en días")
	interval := fs.Duration("consolidate-interval", 6*time.Hour, "intervalo de consolidación automática (0 desactiva)")
	adminToken := fs.String("admin-token", os.Getenv("BINOLS_HUB_ADMIN_TOKEN"), "token Bearer obligatorio para /v1/admin/* (salvo --insecure-loopback-admin)")
	insecureAdmin := fs.Bool("insecure-loopback-admin", false, "permitir /v1/admin/* desde loopback sin token (NUNCA usar detrás de reverse proxy)")
	trustedProxies := fs.String("trusted-proxies", "", "lista separada por comas de IPs/CIDRs de proxies confiables (ej. 127.0.0.1,::1)")
	requirePoW := fs.Bool("require-pow", true, "exigir identidad Ed25519 anónima + PoW anti-Sybil en POST /v1/contribute")
	powBits := fs.Int("pow-bits", binols.DefaultHubPoWDifficulty, "dificultad PoW en bits cero iniciales")
	maxNodesIP := fs.Int("max-nodes-per-ip", 3, "máximo de node_id únicos por IP/hora")
	_ = fs.Parse(args)

	if strings.TrimSpace(*adminToken) == "" && !*insecureAdmin {
		return fmt.Errorf("seguridad: defina --admin-token (o BINOLS_HUB_ADMIN_TOKEN), o pase --insecure-loopback-admin solo en desarrollo local sin proxy")
	}

	var priv ed25519.PrivateKey
	if strings.TrimSpace(*keyPath) != "" {
		var err error
		priv, err = loadPrivateKeyHex(*keyPath)
		if err != nil {
			return err
		}
	}

	mode := hub.QuorumAuto
	if strings.EqualFold(*qMode, "fixed") {
		mode = hub.QuorumFixed
	}

	var proxyList []string
	if strings.TrimSpace(*trustedProxies) != "" {
		proxyList = strings.Split(*trustedProxies, ",")
	}

	h, err := hub.New(hub.Config{
		DataDir: *dataDir,
		Quorum: hub.QuorumConfig{
			Mode: mode,
			Min:  *qMin,
			Max:  *qMax,
		},
		QuarantineTTL:              time.Duration(*ttlDays) * 24 * time.Hour,
		ConsolidateInterval:        *interval,
		AdminToken:                 *adminToken,
		AllowInsecureLoopbackAdmin: *insecureAdmin,
		TrustedProxies:             proxyList,
		RequireSignedPoW:           *requirePoW,
		PoWDifficulty:              *powBits,
		MaxNodesPerIP:              *maxNodesIP,
		SignKey:                    priv,
		KeyID:                      "hub-ed25519",
	})
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h.StartAutoConsolidator(ctx)

	srv := &http.Server{
		Addr:              *listen,
		Handler:           h.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shCtx)
	}()

	fmt.Printf("Binols Hub escuchando en http://%s (data-dir=%s, quorum=%s [%d..%d], auto-sign=%v)\n",
		*listen, *dataDir, mode, *qMin, *qMax, len(priv) == ed25519.PrivateKeySize)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

func loadPrivateKeyHex(path string) (ed25519.PrivateKey, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("se requiere --key <signing_private.hex>")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw, err := hex.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(raw) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("clave privada Ed25519 inválida en %s", path)
	}
	return ed25519.PrivateKey(raw), nil
}

func readJSONFile(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}
