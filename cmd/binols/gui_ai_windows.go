//go:build windows

// Native dark Win32 dialogs synchronized live with currentTheme() (zero light-mode controls):
//   1) AI Assistant (Analyze / Propose DAMOS & BIN with Preview JSON, Cancel, Apply, Undo)
//   2) AI Settings (Plug & Play local auto-detect + 1-click model picker + DPAPI API key)
//   3) Neural Engine & Signed Compatibility Packs (Factory Ed25519 key & v1 pack embedded)
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"binols"
)

const (
	// IDs de menú principal y botones de barra de herramientas
	idMenuAIAssistant = 1275
	idMenuAIConfig    = 1276
	idMenuNeuralPacks = 1277

	// IDs controles diálogo Asistente IA (Chat directo Local / Gratuito / Pago)
	idAICfgBtn       = 3401
	idAIPreviewBtn   = 3402
	idAIQuick1       = 3403
	idAIQuick2       = 3404
	idAIQuick3       = 3405
	idAIQuick4       = 3406
	idAIRunBtn       = 3407
	idAICancelBtn    = 3408
	idAIApplyBtn     = 3409
	idAIUndoBtn      = 3410
	idAICloseBtn     = 3411
	idAITierLocal    = 3412
	idAITierFree     = 3413
	idAITierPaid     = 3414
	idAIBtnProv      = 3415
	idAIBtnModel     = 3416
	idAIClearChatBtn = 3417
	idAIProvPopBase  = 3510 // 3510..3525
	idAIModelPopBase = 3530 // 3530..3559

	// IDs controles diálogo Configuración IA (100% OwnerDraw, sin COMBOBOX ni CHECKBOX blancos)
	idAICfgChkEnable   = 3421
	idAICfgBtnProv     = 3422
	idAICfgSaveBtn     = 3423
	idAICfgCancelBtn   = 3424
	idAICfgBtnDetect   = 3425
	idAICfgBtnModelSel = 3426
	idAICfgBtnMode     = 3427
	idAICfgTestBtn     = 3428
	idAICfgProvBase    = 3450 // 3450..3465
	idAICfgModeBase    = 3470 // 3470..3471
	idAICfgModelBase   = 3480 // 3480..3504

	// IDs controles diálogo Motor Neuronal & Packs
	idNNImportBtn     = 3431
	idNNCheckBtn      = 3432
	idNNRollbackBtn   = 3433
	idNNResetBtn      = 3434
	idNNCloseBtn      = 3435
	idNNAutoShareChk  = 3436
	idNNContributeBtn = 3437

	// Mensajes WM_APP asíncronos (hilo en segundo plano -> UI Win32)
	gWMAppAIDone       = 0x8010
	gWMAppNeuralDone   = 0x8011
	gWMAppAIDetect     = 0x8014
	gWMAppAIChatModels = 0x8015
	gWMAppAITestDone   = 0x8016
	gWMAppNeuralStatus = 0x8017

	gESPassword      = 0x0020
	gESWantReturn    = 0x1000
	gEMScrollC       = 0x00B7
	gWMGetMinMaxInfo = 0x0024
)

type aiPoint struct {
	X, Y int32
}

type aiMinMaxInfo struct {
	Reserved     aiPoint
	MaxSize      aiPoint
	MaxPosition  aiPoint
	MinTrackSize aiPoint
	MaxTrackSize aiPoint
}

type aiAssistantDlgState struct {
	parent       *guiAppState
	hwnd         syscall.Handle
	btnTierLocal syscall.Handle
	btnTierFree  syscall.Handle
	btnTierPaid  syscall.Handle
	btnProv      syscall.Handle
	btnModel     syscall.Handle
	btnCfg       syscall.Handle
	lblStatus    syscall.Handle
	btnPreview   syscall.Handle
	btnClearChat syscall.Handle
	edtOut       syscall.Handle
	btnQuick1    syscall.Handle
	btnQuick2    syscall.Handle
	btnQuick3    syscall.Handle
	btnQuick4    syscall.Handle
	btnApply     syscall.Handle
	btnUndo      syscall.Handle
	lblInputHint syscall.Handle
	edtPrompt    syscall.Handle
	btnRun       syscall.Handle
	btnCancel    syscall.Handle
	btnClose     syscall.Handle

	activeTier     string // "local" | "free" | "paid"
	tierPresets    []binols.AIProviderPreset
	modelChoices   []string
	history        []binols.AIChatMessage
	transcript     strings.Builder
	showingPreview bool

	mu             sync.Mutex
	running        bool
	querySeq       uint64
	respSeq        uint64
	cancelFn       context.CancelFunc
	pendingUser    string
	lastPlan       *binols.AIActionPlan
	actionablePlan *binols.AIActionPlan
	lastErr        error
	resolvedModel  string
	bgModels       []string
	bgModelProv    binols.AIProviderID
}

type aiConfigDlgState struct {
	parent        *guiAppState
	hwnd          syscall.Handle
	btnEnable     syscall.Handle
	lblProv       syscall.Handle
	btnProv       syscall.Handle
	btnDetect     syscall.Handle
	lblModel      syscall.Handle
	edtModel      syscall.Handle
	btnModelSel   syscall.Handle
	lblMode       syscall.Handle
	btnMode       syscall.Handle
	lblKey        syscall.Handle
	edtKey        syscall.Handle
	lblLocalOk    syscall.Handle
	lblURL        syscall.Handle
	edtURL        syscall.Handle
	lblTestStatus syscall.Handle
	btnTest       syscall.Handle
	btnSave       syscall.Handle
	btnCancel     syscall.Handle

	enabledFlag    bool
	selProvIdx     int
	selModeIdx     int // 0=readonly, 1=propose
	presets        []binols.AIProviderPreset
	modelList      []string
	draftKeys      map[binols.AIProviderID]string
	draftModels    map[binols.AIProviderID]string
	draftCustomURL string

	detectMu       sync.Mutex
	detectModels   []string
	detectProv     binols.AIProviderID
	detectURL      string
	detectModel    string
	detectFound    bool
	detectNotFound bool

	testMu     sync.Mutex
	testBusy   bool
	testOK     bool
	testMsg    string
	testModels []string
	testProv   binols.AIProviderID
}

type neuralPacksDlgState struct {
	parent        *guiAppState
	hwnd          syscall.Handle
	lblStatus     syscall.Handle
	lblAuto       syscall.Handle
	btnCheck      syscall.Handle
	btnImport     syscall.Handle
	btnRollback   syscall.Handle
	btnReset      syscall.Handle
	btnClose      syscall.Handle
	btnAutoShare  syscall.Handle
	btnContribute syscall.Handle
	edtLog        syscall.Handle
	autoShareFlag bool
	mu            sync.Mutex
	busy          bool
	lastMsg       string
}

var (
	activeAIAssistantDlg *aiAssistantDlgState
	activeAIConfigDlg    *aiConfigDlgState
	activeNeuralPacksDlg *neuralPacksDlgState
)

func aiDialogOpen() bool {
	return (activeAIConfigDlg != nil && activeAIConfigDlg.hwnd != 0) ||
		(activeNeuralPacksDlg != nil && activeNeuralPacksDlg.hwnd != 0) ||
		(activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd != 0)
}

func cerrarDialogoIAActivo() bool {
	if activeAIConfigDlg != nil && activeAIConfigDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeAIConfigDlg.hwnd))
		return true
	}
	if activeNeuralPacksDlg != nil && activeNeuralPacksDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeNeuralPacksDlg.hwnd))
		return true
	}
	if activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeAIAssistantDlg.hwnd))
		return true
	}
	return false
}

// inicializarMotorNeuronalYConfig arranca en segundo plano el motor neuronal local + adaptador LoRA,
// instala/activa de fábrica el pack oficial firmado v1 (sin pedir claves al usuario) y deja el
// asistente IA listo para usar por defecto con autodetección automática de motores locales.
func (g *guiAppState) inicializarMotorNeuronalYConfig() {
	cfgPath := "ai_config.json"
	if dir, errD := os.UserConfigDir(); errD == nil && dir != "" {
		cfgPath = filepath.Join(dir, "Binols", "ai_config.json")
	}
	_, statErr := os.Stat(cfgPath)
	if statErr == nil {
		if cfg, err := binols.LoadAIConfig(cfgPath); err == nil {
			g.aiCfg = cfg
		}
	}
	if statErr != nil || g.aiCfg.Provider == "" {
		cfg := binols.DefaultAIConfig()
		cfg.Enabled = true
		cfg.Mode = binols.AIModePropose
		g.aiCfg = cfg
	}

	go func() {
		eng := &binols.NeuralEngine{}
		var packVer uint64
		var compatStore *binols.CompatStore
		// 1) Cargar/instalar primero el pack oficial firmado v3 (<15 ms, sin perder 2s en bootstrap)
		if st, pack, err := binols.InitDefaultCompatStoreAndPack("", eng); err == nil {
			compatStore = st
			if pack != nil {
				packVer = pack.Manifest.PackVersion
			}
		}
		if eng.ModelVersion() == 0 {
			eng = binols.NewBootstrappedNeuralEngine()
		}
		// 2) Aplicar después el adaptador LoRA local del usuario y restaurar hallazgos pendientes
		_, _ = eng.LoadLocalAdapter("")
		if pending, errF := binols.LoadPendingFindings(""); errF == nil && len(pending) > 0 {
			eng.RestoreFindings(pending)
			go func(e *binols.NeuralEngine) {
				_, _, _ = binols.TryAutoContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), e, binols.DailyAutoShareInterval)
			}(eng)
		}
		g.neuralMu.Lock()
		if g.neuralEng == nil {
			g.neuralEng = eng
		}
		if packVer > 0 {
			g.activePackVer = packVer
		}
		g.neuralMu.Unlock()

		// 3) Comprobación automática diaria (24 h) de actualizaciones OTA firmadas en segundo plano (ETag 304)
		if compatStore != nil {
			go func(st *binols.CompatStore, e *binols.NeuralEngine) {
				res, attempted, errU := st.TryAutoUpdate(context.Background(), binols.CompatUpdateConfig{
					Enabled: true,
					PackURL: binols.DefaultCompatPackURL,
					Timeout: 15 * time.Second,
				}, binols.DailyAutoUpdateInterval)
				if errU == nil && attempted && res.Updated && res.Pack != nil {
					binols.ApplyCompatPackHot(res.Pack, e)
					g.neuralMu.Lock()
					g.activePackVer = res.Pack.Manifest.PackVersion
					g.neuralMu.Unlock()
					if dlg := activeNeuralPacksDlg; dlg != nil && dlg.hwnd != 0 {
						fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppNeuralStatus, 0, 0)
					}
				}
			}(compatStore, eng)
		}

		// Si el usuario aún no guardó configuración manual y está en proveedor local, autodetectar motor real instalado
		if statErr != nil {
			if provID, baseURL, modName, _, ok := binols.AutoDetectLocalAI(context.Background()); ok {
				g.neuralMu.Lock()
				g.aiCfg.Provider = provID
				g.aiCfg.BaseURL = baseURL
				g.aiCfg.Model = modName
				g.neuralMu.Unlock()
			}
		}
	}()
}

// obtenerNeuralEngine devuelve el motor neuronal local (cargando primero pack activo y después LoRA/hallazgos).
func (g *guiAppState) obtenerNeuralEngine() *binols.NeuralEngine {
	g.neuralMu.Lock()
	defer g.neuralMu.Unlock()
	if g.neuralEng == nil {
		eng := &binols.NeuralEngine{}
		if _, pack, err := binols.InitDefaultCompatStoreAndPack("", eng); err == nil && pack != nil {
			g.activePackVer = pack.Manifest.PackVersion
		}
		if eng.ModelVersion() == 0 {
			eng = binols.NewBootstrappedNeuralEngine()
		}
		_, _ = eng.LoadLocalAdapter("")
		if pending, errF := binols.LoadPendingFindings(""); errF == nil && len(pending) > 0 {
			eng.RestoreFindings(pending)
		}
		g.neuralEng = eng
	}
	return g.neuralEng
}

// guardarAdaptadorLoRALocal persiste el aprendizaje local y la cola anónima de hallazgos al salir o confirmar mapas.
func (g *guiAppState) guardarAdaptadorLoRALocal() {
	g.neuralMu.Lock()
	eng := g.neuralEng
	g.neuralMu.Unlock()
	if eng != nil {
		_ = eng.SaveLocalAdapter("")
		_ = binols.SavePendingFindings("", eng.PendingFindings())
	}
}

// aprenderMapaConfirmado alimenta el adaptador LoRA local en segundo plano al guardar un mapa (K/F2),
// resolviendo direcciones virtuales A2L/HEX mediante el contexto ECU actual.
func (g *guiAppState) aprenderMapaConfirmado(ch binols.Characteristic) {
	if g.img == nil {
		return
	}
	perfil := g.perfilECU
	segs := make([]binols.Segmento, len(g.img.Segmentos))
	for i, s := range g.img.Segmentos {
		segs[i] = binols.Segmento{Inicio: s.Inicio, Bytes: append([]byte(nil), s.Bytes...)}
	}
	imgSnap := &binols.MemoryImage{Segmentos: segs}
	var ecuSnap *binols.Ecu
	if g.ecu != nil {
		cp := *g.ecu
		ecuSnap = &cp
	}
	go func() {
		eng := g.obtenerNeuralEngine()
		if binols.AprenderMapaConfirmadoConEcu(imgSnap, ecuSnap, ch, perfil, eng) {
			_ = eng.SaveLocalAdapter("")
			_ = binols.SavePendingFindings("", eng.PendingFindings())
			_, _, _ = binols.TryAutoContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), eng, binols.DailyAutoShareInterval)
			if dlg := activeNeuralPacksDlg; dlg != nil && dlg.hwnd != 0 {
				fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppNeuralStatus, 0, 0)
			}
		}
	}()
}

// aprenderYCompartirProyectoGuardado alimenta el Motor Neuronal local (LoRA + cola anónima)
// con los mapas clasificados del proyecto/binario recién guardado y dispara el envío automático
// al Hub oficial (BinECU) en segundo plano sin bloquear la interfaz.
func (g *guiAppState) aprenderYCompartirProyectoGuardado() {
	if g == nil || g.hwnd == 0 {
		return
	}
	if g.img == nil {
		go func() {
			eng := g.obtenerNeuralEngine()
			if len(eng.PendingFindings()) > 0 {
				_, _, _ = binols.TryAutoContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), eng, binols.DailyAutoShareInterval)
				if dlg := activeNeuralPacksDlg; dlg != nil && dlg.hwnd != 0 {
					fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppNeuralStatus, 0, 0)
				}
			}
		}()
		return
	}
	perfil := g.perfilECU
	segs := make([]binols.Segmento, len(g.img.Segmentos))
	for i, s := range g.img.Segmentos {
		segs[i] = binols.Segmento{Inicio: s.Inicio, Bytes: append([]byte(nil), s.Bytes...)}
	}
	imgSnap := &binols.MemoryImage{Segmentos: segs}

	var ecuSnap *binols.Ecu
	if g.ecu != nil {
		cp := *g.ecu
		cp.Caracteristicas = append([]binols.Characteristic(nil), g.ecu.Caracteristicas...)
		cp.Segmentos = append([]binols.MemorySegment(nil), g.ecu.Segmentos...)
		ecuSnap = &cp
	}

	go func() {
		eng := g.obtenerNeuralEngine()
		learned := 0
		if ecuSnap != nil && len(ecuSnap.Caracteristicas) > 0 {
			learned = binols.AprenderProyectoGuardadoConEcu(imgSnap, ecuSnap, perfil, eng, 24)
		}
		if learned > 0 {
			_ = eng.SaveLocalAdapter("")
			_ = binols.SavePendingFindings("", eng.PendingFindings())
		}
		if learned > 0 || len(eng.PendingFindings()) > 0 {
			_, _, _ = binols.TryAutoContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), eng, binols.DailyAutoShareInterval)
		}
		if dlg := activeNeuralPacksDlg; dlg != nil && dlg.hwnd != 0 {
			fnPostMessageW.Call(uintptr(dlg.hwnd), gWMAppNeuralStatus, 0, 0)
		}
	}()
}

func (g *guiAppState) origMemoryImage() *binols.MemoryImage {
	if len(g.imgOrig) == 0 {
		return nil
	}
	base := uint64(0)
	if g.img != nil && len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	return &binols.MemoryImage{
		Segmentos: []binols.Segmento{{Inicio: base, Bytes: g.imgOrig}},
	}
}

func (g *guiAppState) buildCurrentAIContext() binols.AIProjectContext {
	selIdx := g.selCharIdx
	if (selIdx < 0 || (g.ecu != nil && selIdx >= len(g.ecu.Caracteristicas))) &&
		g.ecu != nil && g.listSelIdx >= 0 && g.listSelIdx < len(g.filtradas) {
		selIdx = g.filtradas[g.listSelIdx]
	}
	neuralHint := ""
	if g.img != nil && g.ecu != nil && selIdx >= 0 && selIdx < len(g.ecu.Caracteristicas) {
		ch := g.ecu.Caracteristicas[selIdx]
		eng := g.obtenerNeuralEngine()
		var res binols.NeuralEnsembleResult
		if ch.Address != nil && len(ch.Dims) > 0 {
			r, col := 1, ch.Dims[0]
			if len(ch.Dims) >= 2 {
				r, col = ch.Dims[0], ch.Dims[1]
			}
			addr := *ch.Address
			if off, ok := g.ecu.ResolverDireccion(g.img, addr); ok {
				addr = off
			}
			res = binols.EvaluarMapaConMotorNeuronal(g.img, addr, r, col, ch.Format, strings.EqualFold(ch.ByteOrder, "MSB_LAST"), ch.AxisX, ch.AxisY, ch.AxisXName, ch.AxisYName, ch.Unit, g.perfilECU, eng)
		} else {
			wm := binols.WaveformMapMatch{
				Valido:    true,
				Formato:   ch.Format,
				BigEndian: strings.EqualFold(ch.ByteOrder, "MSB_LAST"),
				Unidad:    ch.Unit,
			}
			res = eng.EvaluateWithEnsemble(wm, &ch, g.perfilECU, nil, g.img.TotalBytes())
		}
		if res.FinalMapType != "" {
			neuralHint = fmt.Sprintf("%s (%d%%) [%s]", res.FinalMapType, res.FinalConf, res.Source)
		}
	}
	return binols.BuildAIProjectContextAt(g.ecu, g.img, g.origMemoryImage(), g.perfilECU, selIdx, neuralHint)
}

func (g *guiAppState) refrescarTrasCambioIA() {
	prevChar := g.selCharIdx
	prevScroll := g.listScroll
	g.refrescarLista()
	if prevChar >= 0 && len(g.filtradas) > 0 {
		for i, ci := range g.filtradas {
			if ci == prevChar {
				g.listSelIdx = i
				g.selCharIdx = prevChar
				break
			}
		}
	}
	if prevScroll > 0 && prevScroll < len(g.filtradas) {
		g.listScroll = prevScroll
	}
	g.sincronizarValorCeldaSeleccionada()
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado("")
}

// ============================================================================
// CONTROLES OWNER-DRAW 100% SINCRONIZADOS CON currentTheme()
// ============================================================================

func dibujarBotonDialogoOscuro(dis *drawItemStruct, primary, danger bool, font syscall.Handle) {
	if dis == nil || dis.hDC == 0 {
		return
	}
	hdc := dis.hDC
	rc := dis.rcItem
	th := currentTheme()
	pressed := (dis.itemState & gODSSelected) != 0

	bg := th.Surface
	bd := th.Border
	fg := th.Text
	if primary {
		bg = blendRGB(th.Surface, th.Accent, 0.72)
		bd = lightenRGB(th.Accent, 0.18)
		if pressed {
			bg = darkenRGB(bg, 0.16)
		}
		luma := 0.299*float64(bg.r) + 0.587*float64(bg.g) + 0.114*float64(bg.b)
		if luma >= 145.0 {
			fg = rgbColor{0x11, 0x13, 0x18}
		} else {
			fg = rgbColor{0xFF, 0xFF, 0xFF}
		}
	} else if danger {
		dn := th.Danger()
		bg = blendRGB(th.Surface, dn, 0.24)
		bd = blendRGB(th.Border, dn, 0.58)
		fg = lightenRGB(dn, 0.45)
		if pressed {
			bg = blendRGB(th.Surface, dn, 0.36)
		}
	} else if pressed {
		bg = lightenRGB(th.Surface, 0.08)
		bd = blendRGB(th.Border, th.Accent, 0.55)
	}

	fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, bg.r, bg.g, bg.b)
	frameSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, bd.r, bd.g, bd.b)
	txt := getCtrlText(dis.hwndItem)
	drawTextAt(hdc, font, txt, rc.Left+6, rc.Top, rc.Right-6, rc.Bottom, fg.r, fg.g, fg.b, gDTCenter|gDTVCenter|gDTSingleLine|0x00008000)
}

func dibujarComboDialogoOscuro(dis *drawItemStruct, font syscall.Handle) {
	if dis == nil || dis.hDC == 0 {
		return
	}
	hdc := dis.hDC
	rc := dis.rcItem
	th := currentTheme()
	pressed := (dis.itemState & gODSSelected) != 0 || (activeDarkMenu != nil && activeDarkMenu.btnID == dis.ctlID)

	bg := darkenRGB(th.Bg, 0.10)
	bd := th.Border
	if pressed {
		bg = blendRGB(th.Panel, th.Accent, 0.18)
		bd = th.Accent
	}
	fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, bg.r, bg.g, bg.b)
	frameSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, bd.r, bd.g, bd.b)

	// Área derecha del chevron oscuro
	chevX := rc.Right - 24
	if chevX > rc.Left+16 {
		fillSolidRect(hdc, chevX, rc.Top+1, rc.Right-1, rc.Bottom-1, th.Surface.r, th.Surface.g, th.Surface.b)
		drawLine(hdc, chevX, rc.Top+2, chevX, rc.Bottom-2, 1, bd.r, bd.g, bd.b)
		drawTextAt(hdc, font, "▾", chevX, rc.Top, rc.Right-1, rc.Bottom, th.Accent.r, th.Accent.g, th.Accent.b, gDTCenter|gDTVCenter|gDTSingleLine)
	}
	txt := getCtrlText(dis.hwndItem)
	drawTextAt(hdc, font, txt, rc.Left+10, rc.Top, chevX-4, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine|0x00008000)
}

func dibujarCheckDialogoOscuro(dis *drawItemStruct, checked bool, font syscall.Handle) {
	if dis == nil || dis.hDC == 0 {
		return
	}
	hdc := dis.hDC
	rc := dis.rcItem
	th := currentTheme()

	fillSolidRect(hdc, rc.Left, rc.Top, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
	boxSz := int32(18)
	bx := rc.Left + 2
	by := rc.Top + (rc.Bottom-rc.Top-boxSz)/2
	boxBg := darkenRGB(th.Bg, 0.14)
	boxBd := th.Border
	if checked {
		boxBg = blendRGB(th.Surface, th.Accent, 0.72)
		boxBd = lightenRGB(th.Accent, 0.20)
	}
	fillSolidRect(hdc, bx, by, bx+boxSz, by+boxSz, boxBg.r, boxBg.g, boxBg.b)
	frameSolidRect(hdc, bx, by, bx+boxSz, by+boxSz, boxBd.r, boxBd.g, boxBd.b)
	if checked {
		drawTextAt(hdc, font, "✓", bx, by-1, bx+boxSz, by+boxSz, 0xFF, 0xFF, 0xFF, gDTCenter|gDTVCenter|gDTSingleLine)
	}
	txt := getCtrlText(dis.hwndItem)
	drawTextAt(hdc, font, txt, bx+boxSz+10, rc.Top, rc.Right-4, rc.Bottom, th.Text.r, th.Text.g, th.Text.b, gDTLeft|gDTVCenter|gDTSingleLine)
}

func pintarFondoDialogoTema(hwnd syscall.Handle) {
	var ps gPaintStruct
	hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	if hdc != 0 {
		var rc gRect
		fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
		th := currentTheme()
		fillSolidRect(syscall.Handle(hdc), 0, 0, rc.Right, rc.Bottom, th.Bg.r, th.Bg.g, th.Bg.b)
		fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
	}
}

// ============================================================================
// 1. DIÁLOGO OSCURO: ASISTENTE IA (ANALIZAR / PROPONER DAMOS & BIN)
// ============================================================================

func (g *guiAppState) abrirDialogoAsistenteIA() {
	if activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeAIAssistantDlg.hwnd))
	}

	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsAIAssistantDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiAIAssistantWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	var rc gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	dw, dh := int32(980), int32(660)
	dx := (rc.Left + rc.Right - dw) / 2
	dy := (rc.Top + rc.Bottom - dh) / 2
	if dy < 20 {
		dy = 20
	}

	hwnd, _, _ := fnCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("ai_title", "Asistente IA — Binols 7.2.2")))),
		gWSOverlappedWindow|gWSVisible,
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarScrollbarOscuraWin32(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	st := &aiAssistantDlgState{
		parent:     g,
		hwnd:       syscall.Handle(hwnd),
		activeTier: binols.AIProviderTier(g.aiCfg.Provider),
	}
	activeAIAssistantDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		if ch != 0 && (style&(gWSVScroll|gWSHScroll)) != 0 {
			aplicarScrollbarOscuraWin32(syscall.Handle(ch))
		}
		return syscall.Handle(ch)
	}

	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080) // SS_NOPREFIX: '&' literal sin subrayado
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	// Caja de entrada multilínea limpia sin flechas grises fijas de Win32 (scroll vertical automático y Shift+Enter)
	edtMulti := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESMultiline | gESAutoVScroll | gESWantReturn)
	edtRO := uint32(gWSChild | gWSVisible | gWSBorder | gESMultiline | gESAutoVScroll | gWSVScroll | gESReadOnly)

	// Fila 1: Selector directo de motor [Local] [Gratuito] [Pago] + [Proveedor ▼] + [Modelo ▼] + [API Key...]
	st.btnTierLocal = mk("BUTTON", tr("ai_tier_local", "Local"), btnS, idAITierLocal, 16, 12, 82, 28, g.fontUI)
	st.btnTierFree = mk("BUTTON", tr("ai_tier_free", "Gratuito"), btnS, idAITierFree, 102, 12, 94, 28, g.fontUI)
	st.btnTierPaid = mk("BUTTON", tr("ai_tier_paid", "Pago"), btnS, idAITierPaid, 200, 12, 82, 28, g.fontUI)
	st.btnProv = mk("BUTTON", "", btnS, idAIBtnProv, 292, 12, 232, 28, g.fontUI)
	st.btnModel = mk("BUTTON", "", btnS, idAIBtnModel, 532, 12, 186, 28, g.fontUI)
	st.btnCfg = mk("BUTTON", tr("ai_btn_apikey", "API Key..."), btnS, idAICfgBtn, 726, 12, 102, 28, g.fontUI)

	// Fila 2: Estado en vivo + Ver contexto JSON + Nuevo chat
	st.lblStatus = mk("STATIC", "", lblS, 0, 16, 50, 514, 20, g.fontUI)
	st.btnPreview = mk("BUTTON", tr("ai_btn_preview", "Ver contexto JSON"), btnS, idAIPreviewBtn, 536, 46, 168, 26, g.fontUI)
	st.btnClearChat = mk("BUTTON", tr("ai_btn_new_chat", "Nuevo chat"), btnS, idAIClearChatBtn, 710, 46, 118, 26, g.fontUI)

	// Fila 3: Historial continuo de conversación (Chat multi-turno)
	st.edtOut = mk("EDIT", "", edtRO, 0, 16, 80, 812, 330, g.fontUI)

	// Fila 4: Acciones rápidas + Aplicar cambios / Deshacer IA
	st.btnQuick1 = mk("BUTTON", tr("ai_q_analyze", "Analizar mapa"), btnS, idAIQuick1, 16, 418, 124, 26, g.fontUI)
	st.btnQuick2 = mk("BUTTON", tr("ai_q_diff", "Revisar Diff"), btnS, idAIQuick2, 146, 418, 112, 26, g.fontUI)
	st.btnQuick3 = mk("BUTTON", tr("ai_q_damos", "Identificar DAMOS"), btnS, idAIQuick3, 264, 418, 166, 26, g.fontUI)
	st.btnQuick4 = mk("BUTTON", tr("ai_q_tune", "Sugerir ajuste"), btnS, idAIQuick4, 434, 418, 124, 26, g.fontUI)
	st.btnApply = mk("BUTTON", tr("ai_btn_apply_short", "Aplicar cambios"), btnS, idAIApplyBtn, 564, 418, 144, 26, g.fontUI)
	st.btnUndo = mk("BUTTON", tr("ai_btn_undo_short", "Deshacer IA"), btnS, idAIUndoBtn, 714, 418, 114, 26, g.fontUI)

	// Fila 5-6: Cuadro de escritura libre para conversar con el modelo elegido
	st.lblInputHint = mk("STATIC", tr("ai_lbl_chat_input", "Escribe tu mensaje al modelo IA (Enter = enviar, Shift+Enter = nueva línea):"), lblS, 0, 16, 452, 812, 18, g.fontUI)
	st.edtPrompt = mk("EDIT", "", edtMulti, 0, 16, 474, 812, 76, g.fontUI)

	// Fila 7: Enviar mensaje / Cancelar / Cerrar
	st.btnRun = mk("BUTTON", tr("ai_btn_send", "Enviar mensaje"), btnS, idAIRunBtn, 16, 560, 170, 34, g.fontUI)
	st.btnCancel = mk("BUTTON", tr("ai_btn_cancel", "Cancelar"), btnS, idAICancelBtn, 196, 560, 124, 34, g.fontUI)
	st.btnClose = mk("BUTTON", tr("ai_btn_close", "Cerrar"), btnS, idAICloseBtn, 704, 560, 124, 34, g.fontUI)

	st.layoutControls()
	st.syncFromConfig()
	st.resetChatWelcome()
	st.refreshProviderModelsAsync()
	fnSetFocus.Call(uintptr(st.edtPrompt))
}

// layoutControls redistribuye dinámicamente todos los controles al 100 % del área cliente
// (sin espacio muerto a la derecha ni abajo ante DPI scaling, redimensionado o maximización).
func (st *aiAssistantDlgState) layoutControls() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 700 {
		cw = 700
	}
	if ch < 480 {
		ch = 480
	}

	mv := func(h syscall.Handle, x, y, w, hi int32) {
		if h != 0 {
			fnMoveWindow.Call(uintptr(h), uintptr(x), uintptr(y), uintptr(w), uintptr(hi), 1)
		}
	}

	const m = int32(16)
	const gap = int32(8)
	usableW := cw - 2*m

	// Fila 1 (y=12..40): [Local][Gratuito][Pago] + [Proveedor ▼] + [Modelo ▼] + [API Key...]
	y1 := int32(12)
	h1 := int32(28)
	wLocal, wFree, wPaid, wCfg := int32(82), int32(94), int32(80), int32(104)
	x := m
	mv(st.btnTierLocal, x, y1, wLocal, h1)
	x += wLocal + 6
	mv(st.btnTierFree, x, y1, wFree, h1)
	x += wFree + 6
	mv(st.btnTierPaid, x, y1, wPaid, h1)
	x += wPaid + gap

	xCfg := cw - m - wCfg
	flexW := xCfg - gap - x - gap
	if flexW < 220 {
		flexW = 220
	}
	wProv := (flexW * 54) / 100
	wMod := flexW - wProv
	mv(st.btnProv, x, y1, wProv, h1)
	mv(st.btnModel, x+wProv+gap, y1, wMod, h1)
	mv(st.btnCfg, xCfg, y1, wCfg, h1)

	// Fila 2 (y=46..72): Estado + [Ver contexto JSON] + [Nuevo chat]
	y2 := int32(46)
	h2 := int32(26)
	wClear := int32(118)
	wPrev := int32(190)
	xClear := cw - m - wClear
	xPrev := xClear - 6 - wPrev
	wStat := xPrev - 8 - m
	if wStat < 120 {
		wStat = 120
	}
	mv(st.lblStatus, m, y2+4, wStat, 20)
	mv(st.btnPreview, xPrev, y2, wPrev, h2)
	mv(st.btnClearChat, xClear, y2, wClear, h2)

	// Bloque inferior anclado al borde inferior (ch - m)
	hFooter := int32(34)
	yFooter := ch - m - hFooter
	hPrompt := int32(82)
	yPrompt := yFooter - 10 - hPrompt
	hHint := int32(18)
	yHint := yPrompt - 4 - hHint
	hQuick := int32(28)
	yQuick := yHint - 10 - hQuick

	// Fila 3: Historial de chat ocupando TODO el alto y ancho disponibles
	yChat := y2 + h2 + 8
	hChat := yQuick - 10 - yChat
	if hChat < 120 {
		hChat = 120
	}
	mv(st.edtOut, m, yChat, usableW, hChat)

	// Fila 4: 6 botones de acciones rápidas + Aplicar cambios + Deshacer IA repartidos de margen a margen
	weights := [6]int32{155, 135, 200, 155, 195, 140} // suma = 980
	totalWt := int32(980)
	qBtns := [6]syscall.Handle{st.btnQuick1, st.btnQuick2, st.btnQuick3, st.btnQuick4, st.btnApply, st.btnUndo}
	qAvail := usableW - 5*6
	qx := m
	for i, bh := range qBtns {
		bw := (qAvail * weights[i]) / totalWt
		if i == len(qBtns)-1 {
			bw = (cw - m) - qx
		}
		mv(bh, qx, yQuick, bw, hQuick)
		qx += bw + 6
	}

	// Fila 5-6: Etiqueta y caja de escritura libre ocupando 100 % del ancho
	mv(st.lblInputHint, m, yHint, usableW, hHint)
	mv(st.edtPrompt, m, yPrompt, usableW, hPrompt)

	// Fila 7: Enviar mensaje / Cancelar a la izquierda, Cerrar a la derecha
	mv(st.btnRun, m, yFooter, 174, hFooter)
	mv(st.btnCancel, m+184, yFooter, 124, hFooter)
	mv(st.btnClose, cw-m-124, yFooter, 124, hFooter)
}

func (st *aiAssistantDlgState) resetChatWelcome() {
	st.history = nil
	st.transcript.Reset()
	st.showingPreview = false
	st.mu.Lock()
	st.querySeq++
	if st.cancelFn != nil {
		st.cancelFn()
		st.cancelFn = nil
	}
	st.running = false
	st.lastPlan = nil
	st.actionablePlan = nil
	st.mu.Unlock()
	if st.btnPreview != 0 {
		setCtrlText(st.btnPreview, tr("ai_btn_preview", "Ver contexto JSON"))
		fnInvalidateRect.Call(uintptr(st.btnPreview), 0, 1)
	}
	st.updateApplyButtonLabel()
	initMsg := tr("ai_chat_welcome", "Chat IA listo. Elige Local, Gratuito o Pago arriba, escribe tu pregunta abajo y pulsa Enviar (o Enter).")
	if !st.parent.aiCfg.Enabled {
		initMsg = tr("ai_disabled_msg", "El asistente IA está pausado. Pulsa 'API Key...' para reactivarlo.")
	}
	setCtrlText(st.edtOut, initMsg)
}

func countValidPlanActions(plan *binols.AIActionPlan) (validD, validB, blocked int, blockedReasons []string) {
	if plan == nil {
		return 0, 0, 0, nil
	}
	for _, a := range plan.DAMOSActions {
		if a.ValidationErr == "" {
			validD++
		} else {
			blocked++
			blockedReasons = append(blockedReasons, fmt.Sprintf("• DAMOS %s (%s): %s", a.Action, a.TargetMap, a.ValidationErr))
		}
	}
	for _, b := range plan.BinActions {
		if b.ValidationErr == "" {
			validB++
		} else {
			blocked++
			blockedReasons = append(blockedReasons, fmt.Sprintf("• BIN %s (%s): %s", b.Op, b.TargetMap, b.ValidationErr))
		}
	}
	return validD, validB, blocked, blockedReasons
}

func (st *aiAssistantDlgState) updateApplyButtonLabel() {
	if st == nil || st.btnApply == 0 {
		return
	}
	st.mu.Lock()
	plan := st.actionablePlan
	if plan == nil {
		plan = st.lastPlan
	}
	st.mu.Unlock()
	validD, validB, _, _ := countValidPlanActions(plan)
	lbl := tr("ai_btn_apply_short", "Aplicar cambios")
	if n := validD + validB; n > 0 {
		lbl = fmt.Sprintf("%s (%d)", lbl, n)
	}
	setCtrlText(st.btnApply, lbl)
	fnInvalidateRect.Call(uintptr(st.btnApply), 0, 1)
}

func (st *aiAssistantDlgState) appendSystemNote(note string) {
	if st == nil || st.edtOut == 0 {
		return
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(note), "\r\n", "\n"), "\n", "\r\n")
	if norm == "" {
		return
	}
	if st.transcript.Len() > 0 {
		st.transcript.WriteString("\r\n\r\n")
	}
	st.transcript.WriteString("[Binols] " + norm)
	st.setChatTextAndScroll(st.transcript.String())
}

func (st *aiAssistantDlgState) refreshI18n() {
	if st == nil || st.hwnd == 0 {
		return
	}
	setCtrlText(st.hwnd, tr("ai_title", "Asistente IA — Binols 7.2.2"))
	setCtrlText(st.btnTierLocal, tr("ai_tier_local", "Local"))
	setCtrlText(st.btnTierFree, tr("ai_tier_free", "Gratuito"))
	setCtrlText(st.btnTierPaid, tr("ai_tier_paid", "Pago"))
	setCtrlText(st.btnCfg, tr("ai_btn_apikey", "API Key..."))
	if st.showingPreview {
		setCtrlText(st.btnPreview, tr("ai_btn_back_chat", "Volver al chat"))
	} else {
		setCtrlText(st.btnPreview, tr("ai_btn_preview", "Ver contexto JSON"))
	}
	setCtrlText(st.btnClearChat, tr("ai_btn_new_chat", "Nuevo chat"))
	setCtrlText(st.btnQuick1, tr("ai_q_analyze", "Analizar mapa"))
	setCtrlText(st.btnQuick2, tr("ai_q_diff", "Revisar Diff"))
	setCtrlText(st.btnQuick3, tr("ai_q_damos", "Identificar DAMOS"))
	setCtrlText(st.btnQuick4, tr("ai_q_tune", "Sugerir ajuste"))
	setCtrlText(st.btnUndo, tr("ai_btn_undo_short", "Deshacer IA"))
	setCtrlText(st.lblInputHint, tr("ai_lbl_chat_input", "Escribe tu mensaje al modelo IA (Enter = enviar, Shift+Enter = nueva línea):"))
	setCtrlText(st.btnRun, tr("ai_btn_send", "Enviar mensaje"))
	setCtrlText(st.btnCancel, tr("ai_btn_cancel", "Cancelar"))
	setCtrlText(st.btnClose, tr("ai_btn_close", "Cerrar"))
	st.updateApplyButtonLabel()
	st.syncFromConfig()
	if st.transcript.Len() == 0 {
		st.resetChatWelcome()
	}
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func (st *neuralPacksDlgState) refreshI18n() {
	if st == nil || st.hwnd == 0 {
		return
	}
	setCtrlText(st.hwnd, tr("nn_title", "Motor Neuronal & Packs (.bpack) — Binols 7.2.2"))
	setCtrlText(st.lblStatus, st.formatNeuralStatus())
	setCtrlText(st.lblAuto, tr("nn_auto_connected", "✓ Conectado en automático a BinECU — clave oficial Ed25519 y aprendizaje LoRA activos de fábrica."))
	setCtrlText(st.btnCheck, tr("nn_btn_check", "Buscar actualización"))
	setCtrlText(st.btnImport, tr("nn_btn_import", "Importar .bpack..."))
	setCtrlText(st.btnRollback, tr("nn_btn_rollback", "Rollback pack"))
	setCtrlText(st.btnReset, tr("nn_btn_reset", "Reiniciar LoRA"))
	setCtrlText(st.btnClose, tr("ai_btn_close", "Cerrar"))
	setCtrlText(st.btnAutoShare, tr("nn_chk_autoshare", "Compartir automáticamente al Hub oficial (BinECU)"))
	setCtrlText(st.btnContribute, tr("nn_btn_contribute", "Compartir al Hub"))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func (st *aiConfigDlgState) refreshI18n() {
	if st == nil || st.hwnd == 0 {
		return
	}
	setCtrlText(st.hwnd, tr("ai_cfg_title", "Configuración IA (Local / BYOK) — Binols 7.2.2"))
	setCtrlText(st.btnEnable, tr("ai_cfg_enabled_easy", "Asistente IA activo"))
	setCtrlText(st.btnDetect, tr("ai_btn_autodetect", "Autodetectar local"))
	setCtrlText(st.lblProv, tr("ai_cfg_provider", "Proveedor:"))
	setCtrlText(st.lblModel, tr("ai_cfg_model", "Modelo:"))
	setCtrlText(st.btnModelSel, tr("ai_btn_pick_model", "Elegir"))
	setCtrlText(st.lblMode, tr("ai_cfg_mode", "Permisos:"))
	modeLbl := tr("ai_mode_propose", "Propuestas DAMOS/BIN")
	if st.selModeIdx == 0 {
		modeLbl = tr("ai_mode_ro", "Solo lectura")
	}
	setCtrlText(st.btnMode, modeLbl)
	setCtrlText(st.lblLocalOk, tr("ai_local_free_note", "✓ Motor 100% local y gratuito — no requiere API Key ni Internet."))
	setCtrlText(st.lblKey, tr("ai_cfg_key", "API Key (DPAPI):"))
	setCtrlText(st.lblURL, tr("ai_cfg_url", "URL Base:"))
	setCtrlText(st.btnTest, tr("ai_btn_test_conn", "Probar conexión"))
	setCtrlText(st.btnSave, tr("ai_btn_save", "Guardar"))
	setCtrlText(st.btnCancel, tr("ai_btn_cancel", "Cancelar"))
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

// refrescarIdiomaDialogosIA sincroniza en vivo cualquier diálogo IA o Motor Neuronal abierto
// cuando el usuario cambia el idioma en la ventana principal.
func refrescarIdiomaDialogosIA() {
	if activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd != 0 {
		activeAIAssistantDlg.refreshI18n()
	}
	if activeAIConfigDlg != nil && activeAIConfigDlg.hwnd != 0 {
		activeAIConfigDlg.refreshI18n()
	}
	if activeNeuralPacksDlg != nil && activeNeuralPacksDlg.hwnd != 0 {
		activeNeuralPacksDlg.refreshI18n()
	}
}

func (st *aiAssistantDlgState) syncFromConfig() {
	if st == nil || st.parent == nil {
		return
	}
	cfg := st.parent.aiCfg
	st.activeTier = binols.AIProviderTier(cfg.Provider)
	st.tierPresets = binols.AIProviderPresetsByTier(st.activeTier)
	provLabel := string(cfg.Provider)
	if p, ok := binols.FindAIProviderPreset(cfg.Provider); ok {
		provLabel = shortProviderLabel(p)
	}
	setCtrlText(st.btnProv, provLabel)
	modelTxt := strings.TrimSpace(cfg.Model)
	if modelTxt == "" {
		modelTxt = "default"
	}
	setCtrlText(st.btnModel, modelTxt)
	setCtrlText(st.lblStatus, st.formatStatusLine())
	if len(st.modelChoices) == 0 || st.bgModelProv != cfg.Provider {
		st.modelChoices = binols.RecommendedModelsForProvider(cfg.Provider)
		st.bgModelProv = cfg.Provider
	}
	for _, h := range []syscall.Handle{st.btnTierLocal, st.btnTierFree, st.btnTierPaid, st.btnProv, st.btnModel, st.lblStatus} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
}

func shortProviderLabel(p binols.AIProviderPreset) string {
	switch p.ID {
	case binols.AIProviderOllama:
		return "Ollama (Local)"
	case binols.AIProviderLMStudio:
		return "LM Studio (Local)"
	case binols.AIProviderLlamaServer:
		return "llama.cpp (Local)"
	case binols.AIProviderGemini:
		return "Google Gemini (Free)"
	case binols.AIProviderGroq:
		return "Groq (Free)"
	case binols.AIProviderOpenRouter:
		return "OpenRouter (:free)"
	case binols.AIProviderOpenAI:
		return "OpenAI (GPT)"
	case binols.AIProviderDeepSeek:
		return "DeepSeek"
	case binols.AIProviderAnthropic:
		return "Anthropic Claude"
	default:
		return "Custom Endpoint"
	}
}

func (st *aiAssistantDlgState) selectTier(tier string) {
	if st == nil || st.parent == nil {
		return
	}
	presets := binols.AIProviderPresetsByTier(tier)
	if len(presets) == 0 {
		return
	}
	st.activeTier = tier
	st.tierPresets = presets
	// Si el proveedor actual ya pertenece a este tier, mantenerlo; si no, seleccionar el primero del tier
	if binols.AIProviderTier(st.parent.aiCfg.Provider) != tier {
		p := presets[0]
		st.parent.aiCfg.Enabled = true
		st.parent.aiCfg.SwitchProvider(p.ID)
		_ = binols.SaveAIConfig("", st.parent.aiCfg)
	}
	st.modelChoices = binols.RecommendedModelsForProvider(st.parent.aiCfg.Provider)
	st.bgModelProv = st.parent.aiCfg.Provider
	st.syncFromConfig()
	st.refreshProviderModelsAsync()
}

func (st *aiAssistantDlgState) selectProvider(p binols.AIProviderPreset) {
	if st == nil || st.parent == nil {
		return
	}
	st.parent.aiCfg.Enabled = true
	st.parent.aiCfg.SwitchProvider(p.ID)
	_ = binols.SaveAIConfig("", st.parent.aiCfg)
	st.modelChoices = binols.RecommendedModelsForProvider(p.ID)
	st.bgModelProv = p.ID
	st.syncFromConfig()
	st.refreshProviderModelsAsync()
}

func (st *aiAssistantDlgState) refreshProviderModelsAsync() {
	if st == nil || st.parent == nil || st.hwnd == 0 {
		return
	}
	cfg := st.parent.aiCfg
	p, ok := binols.FindAIProviderPreset(cfg.Provider)
	if !ok {
		return
	}
	hwnd := st.hwnd
	prov := cfg.Provider
	if p.LocalOffline {
		baseURL := cfg.BaseURL
		go func() {
			ms, err := binols.FetchLocalProviderModels(context.Background(), baseURL)
			if err != nil || len(ms) == 0 {
				return
			}
			st.mu.Lock()
			st.bgModels = ms
			st.bgModelProv = prov
			st.mu.Unlock()
			fnPostMessageW.Call(uintptr(hwnd), gWMAppAIChatModels, 0, 0)
		}()
		return
	}
	// En nube: OpenRouter /models es público (sin clave) y los demás se consultan si el usuario ya tiene API Key DPAPI
	if prov != binols.AIProviderOpenRouter && cfg.EffectiveAPIKey(prov) == "" {
		return
	}
	go func() {
		ms, err := binols.FetchCloudProviderModels(context.Background(), cfg)
		if err != nil || len(ms) == 0 {
			return
		}
		st.mu.Lock()
		st.bgModels = ms
		st.bgModelProv = prov
		st.mu.Unlock()
		fnPostMessageW.Call(uintptr(hwnd), gWMAppAIChatModels, 0, 0)
	}()
}

func (st *aiAssistantDlgState) needsAPIKey() bool {
	if st == nil || st.parent == nil {
		return false
	}
	if p, ok := binols.FindAIProviderPreset(st.parent.aiCfg.Provider); ok && p.RequiresKey {
		return st.parent.aiCfg.EffectiveAPIKey(p.ID) == ""
	}
	return false
}

func (st *aiAssistantDlgState) formatStatusLine() string {
	cfg := st.parent.aiCfg
	modeStr := tr("ai_mode_ro", "Solo lectura")
	if cfg.Mode == binols.AIModePropose {
		modeStr = tr("ai_mode_propose", "Propuestas DAMOS/BIN")
	}
	if p, ok := binols.FindAIProviderPreset(cfg.Provider); ok {
		if p.LocalOffline {
			return fmt.Sprintf(tr("ai_st_local_ready", "✓ %s listo — %s"), shortProviderLabel(p), modeStr)
		}
		if p.RequiresKey && cfg.EffectiveAPIKey(p.ID) == "" {
			return fmt.Sprintf(tr("ai_st_need_key", "⚠ %s requiere API Key — pulsa 'API Key...'"), shortProviderLabel(p))
		}
		base := fmt.Sprintf(tr("ai_st_cloud_ready", "✓ %s listo (DPAPI) — %s"), shortProviderLabel(p), modeStr)
		if guiApp != nil {
			base += "  |  " + binols.FormatTokenCostChip(cfg.Provider, cfg.Model, guiApp.aiSessionPromptTok, guiApp.aiSessionCompTok)
		}
		return base
	}
	return fmt.Sprintf(tr("ai_hdr_status", "Proveedor: %s | Modelo: %s | Modo: %s"),
		string(cfg.Provider), cfg.Model, modeStr)
}

func formatFriendlyAIError(err error, prov binols.AIProviderID) string {
	if err == nil {
		return ""
	}
	var pe *binols.AIProviderError
	if errors.As(err, &pe) {
		var tip string
		switch pe.Kind {
		case binols.AIErrAuth:
			tip = tr("ai_err_auth_hint", "API Key rechazada o inválida. Pulsa 'API Key...' para pegarla o probar la conexión.")
		case binols.AIErrQuota:
			tip = tr("ai_err_quota_hint", "Sin saldo o cuota agotada en este proveedor. Revisa tu cuenta o cambia a otro proveedor.")
		case binols.AIErrModel:
			tip = tr("ai_err_model_hint", "Modelo no encontrado o retirado en este proveedor. Elige otro modelo en el desplegable.")
		case binols.AIErrRateLimit:
			tip = tr("ai_err_rate_hint", "Límite de peticiones alcanzado (HTTP 429). Espera unos segundos o cambia de proveedor/modelo.")
		}
		if tip != "" {
			return tip + "\r\n(" + pe.Error() + ")"
		}
		return pe.Error()
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	isConnErr := strings.Contains(low, "error de conexión") || strings.Contains(low, "connection refused") ||
		strings.Contains(low, "deadline exceeded") || strings.Contains(low, "dial tcp") || strings.Contains(low, "no such host")
	if isConnErr {
		if p, ok := binols.FindAIProviderPreset(prov); ok && p.LocalOffline {
			return msg + "\r\n" + tr("ai_hint_local", "Sugerencia: inicia Ollama / LM Studio en tu PC o elige 'Gratuito' / 'Pago' arriba.")
		}
		return msg + "\r\n" + tr("ai_err_remote_conn", "No se pudo conectar con el servidor remoto. Verifica tu conexión a Internet o la URL Base.")
	}
	return msg
}

func scrollEditToEnd(h syscall.Handle) {
	if h == 0 {
		return
	}
	fnSendMessageW.Call(uintptr(h), gEMSetSel, 0xFFFFFF, 0xFFFFFF)
	fnSendMessageW.Call(uintptr(h), gEMScrollC, 0, 0)
	fnSendMessageW.Call(uintptr(h), 0x0115, 7, 0) // WM_VSCROLL + SB_BOTTOM
}

func (st *aiAssistantDlgState) setChatTextAndScroll(txt string) {
	setCtrlText(st.edtOut, txt)
	scrollEditToEnd(st.edtOut)
}

func (st *aiAssistantDlgState) startQuery() {
	st.mu.Lock()
	if st.running {
		st.mu.Unlock()
		return
	}
	cfg := st.parent.aiCfg
	if !cfg.Enabled {
		cfg.Enabled = true
		st.parent.aiCfg.Enabled = true
	}
	if st.needsAPIKey() {
		st.mu.Unlock()
		st.appendSystemNote(tr("ai_need_key_chat", "Este proveedor en la nube requiere tu API Key personal.\r\nAbriendo configuración para pegarla de forma segura (cifrada con Windows DPAPI)..."))
		st.parent.abrirDialogoConfigIA()
		return
	}
	st.showingPreview = false
	if st.btnPreview != 0 {
		setCtrlText(st.btnPreview, tr("ai_btn_preview", "Ver contexto JSON"))
		fnInvalidateRect.Call(uintptr(st.btnPreview), 0, 1)
	}
	goal := strings.TrimSpace(getCtrlText(st.edtPrompt))
	if goal == "" {
		goal = tr("ai_prompt_analyze", "Analizar el mapa activo y señalar anomalías o riesgos.")
	}
	setCtrlText(st.edtPrompt, "")
	pctx := st.parent.buildCurrentAIContext()
	histCopy := append([]binols.AIChatMessage(nil), st.history...)
	ctx, cancel := context.WithCancel(context.Background())
	st.querySeq++
	mySeq := st.querySeq
	st.running = true
	st.cancelFn = cancel
	st.pendingUser = goal
	st.lastPlan = nil
	st.lastErr = nil
	st.resolvedModel = ""
	st.mu.Unlock()

	youLbl := tr("ai_chat_you", "Tú")
	aiLbl := tr("ai_chat_ai", "IA")
	var preview strings.Builder
	if st.transcript.Len() > 0 {
		preview.WriteString(st.transcript.String())
		preview.WriteString("\r\n\r\n")
	}
	preview.WriteString(youLbl + ":\r\n" + strings.ReplaceAll(strings.ReplaceAll(goal, "\r\n", "\n"), "\n", "\r\n"))
	preview.WriteString(fmt.Sprintf("\r\n\r\n%s [%s]: %s", aiLbl, cfg.Model, tr("ai_running", "Consultando al modelo IA...")))
	st.setChatTextAndScroll(preview.String())

	ecu := st.parent.ecu
	img := st.parent.img
	hwnd := st.hwnd

	go func() {
		defer cancel()
		if p, ok := binols.FindAIProviderPreset(cfg.Provider); ok && p.LocalOffline {
			if ms, errM := binols.FetchLocalProviderModels(ctx, cfg.BaseURL); errM == nil && len(ms) > 0 {
				foundCur := false
				for _, m := range ms {
					if strings.EqualFold(m, cfg.Model) {
						foundCur = true
						break
					}
				}
				if !foundCur {
					cfg.Model = binols.PickBestLocalModel(ms)
				}
			} else if provID, bURL, modName, _, okDet := binols.AutoDetectLocalAI(ctx); okDet {
				cfg.Provider = provID
				cfg.BaseURL = bURL
				cfg.Model = modName
			}
		}
		client, err := binols.NewAIClient(cfg)
		var plan *binols.AIActionPlan
		if err == nil {
			plan, err = binols.RunAIAgentChat(ctx, client, histCopy, goal, pctx, ecu, img)
		}
		st.mu.Lock()
		if mySeq == st.querySeq {
			st.running = false
			st.cancelFn = nil
			st.respSeq = mySeq
			st.lastPlan = plan
			st.lastErr = err
			st.resolvedModel = cfg.Model
		}
		st.mu.Unlock()
		fnPostMessageW.Call(uintptr(hwnd), gWMAppAIDone, uintptr(mySeq), 0)
	}()
}

func formatAIPlanForView(plan *binols.AIActionPlan) string {
	if plan == nil {
		return ""
	}
	normNL := func(s string) string {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		return strings.ReplaceAll(s, "\n", "\r\n")
	}
	var sb strings.Builder
	sb.WriteString(normNL(plan.Analysis))
	if len(plan.Recommendations) > 0 {
		sb.WriteString("\r\n\r\n--- " + tr("ai_sec_recs", "Recomendaciones") + " ---\r\n")
		for _, r := range plan.Recommendations {
			if strings.TrimSpace(r) == "" {
				continue
			}
			sb.WriteString("• " + normNL(r) + "\r\n")
		}
	}
		if len(plan.Warnings) > 0 {
		sb.WriteString("\r\n--- " + tr("ai_sec_warn", "Advertencias") + " ---\r\n")
		for _, w := range plan.Warnings {
			wt := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(w), "!•-* "))
			if wt == "" {
				continue
			}
			sb.WriteString("! " + normNL(wt) + "\r\n")
		}
	}
	if len(plan.DAMOSActions) > 0 {
		sb.WriteString("\r\n--- " + tr("ai_sec_damos", "Propuestas DAMOS") + " ---\r\n")
		for i, a := range plan.DAMOSActions {
			status := "[OK]"
			if a.ValidationErr != "" {
				status = "[BLOCKED: " + a.ValidationErr + "]"
			}
			detail := a.NewName
			switch a.Action {
			case "set_unit":
				detail = "unit=" + a.Unit
			case "set_axes":
				detail = strings.TrimSpace("X=" + a.AxisXName + " Y=" + a.AxisYName)
			case "create_map":
				detail = fmt.Sprintf("%s @ %s (%dx%d)", a.NewName, a.AddressHex, a.Rows, a.Cols)
			}
			sb.WriteString(fmt.Sprintf("%d. %s %s -> %s (%s) %s\r\n", i+1, a.Action, a.TargetMap, detail, a.Reason, status))
		}
	}
	if len(plan.BinActions) > 0 {
		sb.WriteString("\r\n--- " + tr("ai_sec_bin", "Propuestas BIN") + " ---\r\n")
		for i, b := range plan.BinActions {
			status := fmt.Sprintf("[%s, %d cells]", b.RiskLevel, b.EstimatedCells)
			if b.ValidationErr != "" {
				status = "[BLOCKED: " + b.ValidationErr + "]"
			}
			sb.WriteString(fmt.Sprintf("%d. %s %s [%d..%d,%d..%d] val=%g (%s) %s\r\n",
				i+1, b.Op, b.TargetMap, b.RowStart, b.RowEnd, b.ColStart, b.ColEnd, b.Value, b.Reason, status))
		}
	}
	validD, validB, _, _ := countValidPlanActions(plan)
	if n := validD + validB; n > 0 {
		sb.WriteString("\r\n" + fmt.Sprintf(tr("ai_ready_to_apply_hint", "→ %d cambio(s) válido(s) listo(s). Pulsa 'Aplicar cambios' para revisarlos y aplicarlos."), n))
	}
	return sb.String()
}

func guiAIAssistantWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 760
			mmi.MinTrackSize.Y = 540
			return 0
		}
	case gWMSize:
		if st := activeAIAssistantDlg; st != nil && st.hwnd == hwnd {
			st.layoutControls()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		}
	case gWMPaint:
		pintarFondoDialogoTema(hwnd)
		return 0
	case gWMDrawItem:
		if st := activeAIAssistantDlg; st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idAIBtnProv, idAIBtnModel:
				dibujarComboDialogoOscuro(dis, st.parent.fontUI)
			case idAITierLocal:
				dibujarBotonDialogoOscuro(dis, st.activeTier == "local", false, st.parent.fontUI)
			case idAITierFree:
				dibujarBotonDialogoOscuro(dis, st.activeTier == "free", false, st.parent.fontUI)
			case idAITierPaid:
				dibujarBotonDialogoOscuro(dis, st.activeTier == "paid", false, st.parent.fontUI)
			default:
				isPrimary := dis.ctlID == idAIRunBtn
				if dis.ctlID == idAIApplyBtn {
					st.mu.Lock()
					p := st.actionablePlan
					if p == nil {
						p = st.lastPlan
					}
					st.mu.Unlock()
					vd, vb, _, _ := countValidPlanActions(p)
					isPrimary = (vd + vb) > 0
				}
				dibujarBotonDialogoOscuro(dis, isPrimary, dis.ctlID == idAIUndoBtn, st.parent.fontUI)
			}
			return 1
		}
	case gWMCtlColorStatic:
		if st := activeAIAssistantDlg; st != nil && st.parent != nil {
			th := currentTheme()
			if syscall.Handle(lParam) == st.lblStatus {
				if st.needsAPIKey() {
					fnSetTextColor.Call(wParam, gRGB(0xF5, 0x9E, 0x0B)) // ámbar aviso API Key
				} else {
					okC := th.Success()
					fnSetTextColor.Call(wParam, gRGB(okC.r, okC.g, okC.b))
				}
			} else {
				fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			}
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if activeAIAssistantDlg != nil && activeAIAssistantDlg.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(activeAIAssistantDlg.parent.brushEditor)
		}
	case gWMAppAIChatModels:
		if st := activeAIAssistantDlg; st != nil && st.hwnd == hwnd {
			st.mu.Lock()
			ms := append([]string(nil), st.bgModels...)
			prov := st.bgModelProv
			st.mu.Unlock()
			if len(ms) > 0 && prov == st.parent.aiCfg.Provider {
				st.modelChoices = ms
				if st.activeTier == "local" {
					foundCur := false
					for _, m := range ms {
						if strings.EqualFold(m, st.parent.aiCfg.Model) {
							foundCur = true
							break
						}
					}
					if !foundCur {
						st.parent.aiCfg.Model = binols.PickBestLocalModel(ms)
						if st.parent.aiCfg.ProviderModels == nil {
							st.parent.aiCfg.ProviderModels = make(map[binols.AIProviderID]string)
						}
						st.parent.aiCfg.ProviderModels[prov] = st.parent.aiCfg.Model
						_ = binols.SaveAIConfig("", st.parent.aiCfg)
						st.syncFromConfig()
					}
				}
			}
		}
		return 0
	case gWMAppAIDone:
		if st := activeAIAssistantDlg; st != nil && st.hwnd == hwnd {
			st.mu.Lock()
			if uint64(wParam) != st.querySeq || st.respSeq != st.querySeq {
				st.mu.Unlock()
				return 0
			}
			plan, err, userMsg, resModel := st.lastPlan, st.lastErr, st.pendingUser, st.resolvedModel
			st.mu.Unlock()
			if resModel != "" && !strings.EqualFold(resModel, st.parent.aiCfg.Model) {
				st.parent.aiCfg.Model = resModel
				_ = binols.SaveAIConfig("", st.parent.aiCfg)
				st.syncFromConfig()
			}
			youLbl := tr("ai_chat_you", "Tú")
			aiLbl := tr("ai_chat_ai", "IA")
			normNL := func(s string) string {
				return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					st.appendSystemNote(tr("ai_cancelled_msg", "Consulta cancelada por el usuario."))
					fnSetFocus.Call(uintptr(st.edtPrompt))
					return 0
				}
				hint := formatFriendlyAIError(err, st.parent.aiCfg.Provider)
				var view strings.Builder
				if st.transcript.Len() > 0 {
					view.WriteString(st.transcript.String())
					view.WriteString("\r\n\r\n")
				}
				if userMsg != "" {
					view.WriteString(youLbl + ":\r\n" + normNL(userMsg) + "\r\n\r\n")
				}
				view.WriteString(aiLbl + " [error]:\r\n" + normNL(hint))
				st.setChatTextAndScroll(view.String())
			} else {
				if plan != nil && (len(plan.DAMOSActions) > 0 || len(plan.BinActions) > 0) {
					st.mu.Lock()
					st.actionablePlan = plan
					st.mu.Unlock()
				}
				st.updateApplyButtonLabel()
				replyText := formatAIPlanForView(plan)
				modelTag := st.parent.aiCfg.Model
				if plan != nil && strings.TrimSpace(plan.RawModel) != "" {
					modelTag = plan.RawModel
				}
				if st.transcript.Len() > 0 {
					st.transcript.WriteString("\r\n\r\n────────────────────────────────────────\r\n\r\n")
				}
				st.transcript.WriteString(youLbl + ":\r\n" + normNL(userMsg))
				st.transcript.WriteString(fmt.Sprintf("\r\n\r\n%s [%s]:\r\n%s", aiLbl, modelTag, replyText))
				st.history = append(st.history,
					binols.AIChatMessage{Role: "user", Content: userMsg},
					binols.AIChatMessage{Role: "assistant", Content: replyText},
				)
				// Fase 6: acumular tokens/coste en vivo y persistir turno en .bproj v2 (AIChatHistory)
				if plan != nil {
					st.parent.aiSessionPromptTok += plan.PromptTokens
					st.parent.aiSessionCompTok += plan.CompletionTokens
				}
				if st.parent.proyecto != nil {
					tok := 0
					if plan != nil {
						tok = plan.PromptTokens + plan.CompletionTokens
					}
					binols.AppendAIChatTurnToProject(st.parent.proyecto, "user", userMsg, st.parent.aiCfg.Provider, modelTag, 0)
					binols.AppendAIChatTurnToProject(st.parent.proyecto, "assistant", replyText, st.parent.aiCfg.Provider, modelTag, tok)
				}
				st.syncFromConfig()
				st.setChatTextAndScroll(st.transcript.String())
			}
			fnSetFocus.Call(uintptr(st.edtPrompt))
		}
		return 0
	case gWMCommand:
		st := activeAIAssistantDlg
		if st == nil || st.hwnd != hwnd {
			break
		}
		id := uint32(wParam & 0xFFFF)
		if id >= idAIProvPopBase && id < idAIProvPopBase+16 {
			idx := int(id - idAIProvPopBase)
			if idx >= 0 && idx < len(st.tierPresets) {
				st.selectProvider(st.tierPresets[idx])
			}
			return 0
		}
		if id >= idAIModelPopBase && id < idAIModelPopBase+30 {
			idx := int(id - idAIModelPopBase)
			if idx >= 0 && idx < len(st.modelChoices) {
				st.parent.aiCfg.Model = st.modelChoices[idx]
				if st.parent.aiCfg.ProviderModels == nil {
					st.parent.aiCfg.ProviderModels = make(map[binols.AIProviderID]string)
				}
				st.parent.aiCfg.ProviderModels[st.parent.aiCfg.Provider] = st.parent.aiCfg.Model
				_ = binols.SaveAIConfig("", st.parent.aiCfg)
				st.syncFromConfig()
			}
			return 0
		}
		switch id {
		case idAITierLocal:
			st.selectTier("local")
			return 0
		case idAITierFree:
			st.selectTier("free")
			return 0
		case idAITierPaid:
			st.selectTier("paid")
			return 0
		case idAIBtnProv:
			if len(st.tierPresets) == 0 {
				st.tierPresets = binols.AIProviderPresetsByTier(st.activeTier)
			}
			items := make([]darkMenuItem, len(st.tierPresets))
			for i, p := range st.tierPresets {
				items[i] = darkMenuItem{
					id:      uintptr(idAIProvPopBase + i),
					label:   p.Label,
					checked: p.ID == st.parent.aiCfg.Provider,
				}
			}
			st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnProv, idAIBtnProv, items)
			return 0
		case idAIBtnModel:
			list := st.modelChoices
			if len(list) == 0 {
				list = binols.RecommendedModelsForProvider(st.parent.aiCfg.Provider)
				st.modelChoices = list
			}
			maxN := len(list)
			if maxN > 28 {
				maxN = 28
			}
			items := make([]darkMenuItem, maxN)
			for i := 0; i < maxN; i++ {
				items[i] = darkMenuItem{
					id:      uintptr(idAIModelPopBase + i),
					label:   list[i],
					checked: strings.EqualFold(list[i], st.parent.aiCfg.Model),
				}
			}
			st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnModel, idAIBtnModel, items)
			return 0
		case idAIClearChatBtn:
			st.resetChatWelcome()
			fnSetFocus.Call(uintptr(st.edtPrompt))
			return 0
		case idAICloseBtn:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idAICfgBtn:
			st.parent.abrirDialogoConfigIA()
			return 0
		case idAIPreviewBtn:
			if st.showingPreview {
				st.showingPreview = false
				setCtrlText(st.btnPreview, tr("ai_btn_preview", "Ver contexto JSON"))
				fnInvalidateRect.Call(uintptr(st.btnPreview), 0, 1)
				if st.transcript.Len() > 0 {
					st.setChatTextAndScroll(st.transcript.String())
				} else {
					initMsg := tr("ai_chat_welcome", "Chat IA listo. Elige Local, Gratuito o Pago arriba, escribe tu pregunta abajo y pulsa Enviar (o Enter).")
					setCtrlText(st.edtOut, initMsg)
				}
				return 0
			}
			pctx := st.parent.buildCurrentAIContext()
			prev, err := binols.RenderContextPreview(pctx)
			st.showingPreview = true
			setCtrlText(st.btnPreview, tr("ai_btn_back_chat", "Volver al chat"))
			fnInvalidateRect.Call(uintptr(st.btnPreview), 0, 1)
			if err != nil {
				setCtrlText(st.edtOut, err.Error())
			} else {
				setCtrlText(st.edtOut, strings.ReplaceAll(prev, "\n", "\r\n"))
				fnSendMessageW.Call(uintptr(st.edtOut), gEMSetSel, 0, 0)
				fnSendMessageW.Call(uintptr(st.edtOut), gEMScrollC, 0, 0)
			}
			return 0
		case idAIQuick1:
			setCtrlText(st.edtPrompt, tr("ai_prompt_analyze", "Analizar el mapa activo y señalar anomalías o riesgos."))
			fnSetFocus.Call(uintptr(st.edtPrompt))
			return 0
		case idAIQuick2:
			setCtrlText(st.edtPrompt, tr("ai_prompt_diff", "Revisar las diferencias ORI vs MOD del mapa activo y evaluar su seguridad."))
			fnSetFocus.Call(uintptr(st.edtPrompt))
			return 0
		case idAIQuick3:
			setCtrlText(st.edtPrompt, tr("ai_prompt_damos", "Identificar el mapa activo y proponer damos_actions (rename_map, set_unit o set_axes)."))
			fnSetFocus.Call(uintptr(st.edtPrompt))
			return 0
		case idAIQuick4:
			setCtrlText(st.edtPrompt, tr("ai_prompt_tune", "Sugerir un ajuste conservador (<= 5%) en el mapa activo y generar bin_actions aplicables."))
			fnSetFocus.Call(uintptr(st.edtPrompt))
			return 0
		case idAIRunBtn:
			st.startQuery()
			return 0
		case idAICancelBtn:
			st.mu.Lock()
			if st.cancelFn != nil {
				st.cancelFn()
			}
			st.mu.Unlock()
			return 0
		case idAIApplyBtn:
			st.mu.Lock()
			plan := st.actionablePlan
			if plan == nil {
				plan = st.lastPlan
			}
			st.mu.Unlock()
			if st.parent.aiCfg.Mode != binols.AIModePropose {
				st.appendSystemNote(tr("ai_no_proposals_readonly", "El agente está en modo Solo lectura. Pulsa 'API Key...' y cambia Permisos a 'Propuestas DAMOS/BIN'."))
				return 0
			}
			if plan == nil || (len(plan.DAMOSActions) == 0 && len(plan.BinActions) == 0) {
				st.appendSystemNote(tr("ai_no_proposals_empty", "La última respuesta solo incluyó recomendaciones de texto (0 cambios ejecutables). Pulsa 'Sugerir ajuste' o pide un cambio concreto (ej. '+5% en zona alta')."))
				return 0
			}
			validD, validB, blocked, blockedReasons := countValidPlanActions(plan)
			if validD+validB == 0 {
				st.appendSystemNote(fmt.Sprintf(
					tr("ai_no_proposals_blocked", "Se descartaron %d propuesta(s) del modelo por seguridad/validación:\r\n%s"),
					blocked, strings.Join(blockedReasons, "\r\n"),
				))
				return 0
			}
			ans := mostrarConfirmacionOscura(
				hwnd,
				tr("ai_title", "Asistente IA — Binols 7.2.2"),
				tr("ai_confirm_apply_h", "Confirmar propuestas IA"),
				fmt.Sprintf(tr("ai_confirm_apply_b", "Se aplicarán %d acción(es) DAMOS y %d acción(es) BIN.\nPodrás revertir el lote con 'Deshacer lote IA'.\n¿Deseas continuar?"), validD, validB),
				tr("ai_btn_apply_confirm", "Aplicar"),
				tr("ai_btn_cancel", "Cancelar"),
				true,
			)
			if ans != dlgResYes {
				return 0
			}
			for i := range plan.DAMOSActions {
				if plan.DAMOSActions[i].ValidationErr == "" {
					plan.DAMOSActions[i].Approved = true
				}
			}
			for i := range plan.BinActions {
				if plan.BinActions[i].ValidationErr == "" {
					plan.BinActions[i].Approved = true
				}
			}
			tx, err := binols.ApplyAIPlan(plan, st.parent.ecu, st.parent.img, st.parent.origMemoryImage())
			if err != nil {
				st.appendSystemNote("Error: " + err.Error())
				return 0
			}
			st.mu.Lock()
			st.parent.lastAITx = tx
			st.actionablePlan = nil
			st.lastPlan = nil
			st.mu.Unlock()
			st.updateApplyButtonLabel()
			if tx.ModifiedCells > 0 {
				st.parent.dirty = true
			}
			st.parent.refrescarTrasCambioIA()
			msg := fmt.Sprintf(tr("ai_applied_fmt", "Lote IA aplicado: %d DAMOS, %d BIN (%d celdas)."), tx.AppliedDAMOS, tx.AppliedBin, tx.ModifiedCells)
			st.appendSystemNote(msg)
			st.parent.actualizarTituloYEstado(msg)
			return 0
		case idAIUndoBtn:
			st.mu.Lock()
			tx := st.parent.lastAITx
			st.parent.lastAITx = nil
			st.mu.Unlock()
			if tx == nil {
				st.appendSystemNote(tr("ai_undo_none", "No hay ningún lote IA aplicado para deshacer."))
				return 0
			}
			if err := binols.RevertAIApplyTransaction(tx, st.parent.ecu, st.parent.img); err != nil {
				st.appendSystemNote("Error: " + err.Error())
				return 0
			}
			st.parent.refrescarTrasCambioIA()
			msg := tr("ai_reverted_msg", "Lote IA revertido exactamente byte a byte.")
			st.appendSystemNote(msg)
			st.parent.actualizarTituloYEstado(msg)
			return 0
		}
	case gWMDestroy:
		if activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd == hwnd {
			activeAIAssistantDlg.mu.Lock()
			if activeAIAssistantDlg.cancelFn != nil {
				activeAIAssistantDlg.cancelFn()
			}
			activeAIAssistantDlg.mu.Unlock()
			activeAIAssistantDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// ============================================================================
// 2. DIÁLOGO OSCURO FÁCIL: CONFIGURACIÓN IA (0 COMBOBOX / 0 CHECKBOX BLANCOS)
// ============================================================================

func (g *guiAppState) abrirDialogoConfigIA() {
	if activeAIConfigDlg != nil && activeAIConfigDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeAIConfigDlg.hwnd))
	}
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsAIConfigDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiAIConfigWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	style := uint32(gWSOverlappedWindow | gWSVisible | gWSClipChildren)
	dw, dh := ajustarTamanoVentanaCliente(624, 348, style, 0)
	dx, dy := centrarVentanaSobrePadre(g.hwnd, dw, dh)

	hwnd, _, _ := fnCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("ai_cfg_title", "Configuración IA (Local / BYOK) — Binols 7.2.2")))),
		uintptr(style),
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarScrollbarOscuraWin32(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	presets := binols.AIProviderPresets()
	selP := 0
	for i, p := range presets {
		if p.ID == g.aiCfg.Provider {
			selP = i
			break
		}
	}
	selM := 1
	if g.aiCfg.Mode == binols.AIModeReadOnly {
		selM = 0
	}

	draftKeys := make(map[binols.AIProviderID]string, len(g.aiCfg.ProviderKeys)+1)
	for pid, k := range g.aiCfg.ProviderKeys {
		if tk := strings.TrimSpace(k); tk != "" {
			draftKeys[pid] = tk
		}
	}
	if ak := g.aiCfg.EffectiveAPIKey(g.aiCfg.Provider); ak != "" {
		draftKeys[g.aiCfg.Provider] = ak
	}
	draftModels := make(map[binols.AIProviderID]string, len(g.aiCfg.ProviderModels)+1)
	for pid, m := range g.aiCfg.ProviderModels {
		if tm := strings.TrimSpace(m); tm != "" {
			draftModels[pid] = tm
		}
	}
	if cm := strings.TrimSpace(g.aiCfg.Model); cm != "" {
		draftModels[g.aiCfg.Provider] = cm
	}
	draftCustomURL := strings.TrimSpace(g.aiCfg.CustomBaseURL)
	if draftCustomURL == "" && g.aiCfg.Provider == binols.AIProviderCustom {
		draftCustomURL = strings.TrimSpace(g.aiCfg.BaseURL)
	}
	if draftCustomURL == "" {
		if cp, ok := binols.FindAIProviderPreset(binols.AIProviderCustom); ok {
			draftCustomURL = cp.BaseURL
		}
	}

	st := &aiConfigDlgState{
		parent:         g,
		hwnd:           syscall.Handle(hwnd),
		presets:        presets,
		enabledFlag:    g.aiCfg.Enabled,
		selProvIdx:     selP,
		selModeIdx:     selM,
		modelList:      binols.RecommendedModelsForProvider(presets[selP].ID),
		draftKeys:      draftKeys,
		draftModels:    draftModels,
		draftCustomURL: draftCustomURL,
	}
	activeAIConfigDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		return syscall.Handle(ch)
	}

	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080) // SS_NOPREFIX: '&' literal sin subrayado
	edtS := uint32(gWSChild | gWSVisible | gWSTabStop | gWSBorder | gESAutoHScroll)
	edtPwd := edtS | gESPassword
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)

	y := int32(16)
	st.btnEnable = mk("BUTTON", tr("ai_cfg_enabled_easy", "Asistente IA activo"), btnS, idAICfgChkEnable, 16, y, 360, 26, g.fontUI)
	st.btnDetect = mk("BUTTON", tr("ai_btn_autodetect", "Autodetectar local"), btnS, idAICfgBtnDetect, 434, y, 174, 26, g.fontUI)
	y += 38

	st.lblProv = mk("STATIC", tr("ai_cfg_provider", "Proveedor:"), lblS, 0, 16, y+4, 152, 20, g.fontUI)
	st.btnProv = mk("BUTTON", presets[selP].Label, btnS, idAICfgBtnProv, 176, y, 432, 28, g.fontUI)
	y += 38

	st.lblModel = mk("STATIC", tr("ai_cfg_model", "Modelo:"), lblS, 0, 16, y+4, 152, 20, g.fontUI)
	st.edtModel = mk("EDIT", g.aiCfg.Model, edtS, 0, 176, y+1, 294, 26, g.fontMono)
	st.btnModelSel = mk("BUTTON", tr("ai_btn_pick_model", "Elegir"), btnS, idAICfgBtnModelSel, 478, y, 130, 28, g.fontUI)
	y += 38

	st.lblMode = mk("STATIC", tr("ai_cfg_mode", "Permisos:"), lblS, 0, 16, y+4, 152, 20, g.fontUI)
	modeLbl := tr("ai_mode_propose", "Propuestas DAMOS/BIN")
	if selM == 0 {
		modeLbl = tr("ai_mode_ro", "Solo lectura")
	}
	st.btnMode = mk("BUTTON", modeLbl, btnS, idAICfgBtnMode, 176, y, 432, 28, g.fontUI)
	y += 38

	// Fila adaptativa: mensaje local gratuito O API Key (DPAPI) aislada por proveedor
	st.lblLocalOk = mk("STATIC", tr("ai_local_free_note", "✓ Motor 100% local y gratuito — no requiere API Key ni Internet."), lblS, 0, 16, y+6, 592, 22, g.fontUI)
	st.lblKey = mk("STATIC", tr("ai_cfg_key", "API Key (DPAPI):"), lblS, 0, 16, y+4, 152, 20, g.fontUI)
	st.edtKey = mk("EDIT", draftKeys[presets[selP].ID], edtPwd, 0, 176, y+1, 432, 26, g.fontMono)
	y += 36

	st.lblURL = mk("STATIC", tr("ai_cfg_url", "URL Base:"), lblS, 0, 16, y+4, 152, 20, g.fontUI)
	urlInit := presets[selP].BaseURL
	if presets[selP].ID == binols.AIProviderCustom {
		urlInit = draftCustomURL
	}
	st.edtURL = mk("EDIT", urlInit, edtS, 0, 176, y+1, 432, 26, g.fontMono)
	y += 34

	// Estado de prueba de conexión en vivo (verde si OK, ámbar/rojo si error)
	st.lblTestStatus = mk("STATIC", "", lblS, 0, 16, y, 592, 34, g.fontUI)
	y += 40

	st.btnTest = mk("BUTTON", tr("ai_btn_test_conn", "Probar conexión"), btnS, idAICfgTestBtn, 16, y, 178, 32, g.fontUI)
	st.btnSave = mk("BUTTON", tr("ai_btn_save", "Guardar"), btnS, idAICfgSaveBtn, 344, y, 128, 32, g.fontUI)
	st.btnCancel = mk("BUTTON", tr("ai_btn_cancel", "Cancelar"), btnS, idAICfgCancelBtn, 480, y, 128, 32, g.fontUI)

	st.relayout()
	st.actualizarVisibilidadProveedor()
	st.lanzarAutodeteccionModelosEnVivo()
	if presets[selP].RequiresKey && draftKeys[presets[selP].ID] == "" {
		fnSetFocus.Call(uintptr(st.edtKey))
	}
}

func (st *aiConfigDlgState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&rc)))
	cw := rc.Right - rc.Left
	ch := rc.Bottom - rc.Top
	if cw < 380 || ch < 280 {
		return
	}
	const (
		pad     = int32(16)
		lblW    = int32(152)
		fieldX  = int32(176)
		detectW = int32(174)
		pickW   = int32(130)
		testW   = int32(178)
		saveW   = int32(128)
		cancelW = int32(128)
	)
	innerW := cw - 2*pad
	fieldW := cw - pad - fieldX
	if fieldW < 180 {
		fieldW = 180
	}

	y := int32(16)
	fnMoveWindow.Call(uintptr(st.btnEnable), uintptr(pad), uintptr(y), uintptr(innerW-detectW-12), 26, 1)
	fnMoveWindow.Call(uintptr(st.btnDetect), uintptr(cw-pad-detectW), uintptr(y), uintptr(detectW), 26, 1)
	y += 38

	fnMoveWindow.Call(uintptr(st.lblProv), uintptr(pad), uintptr(y+4), uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.btnProv), uintptr(fieldX), uintptr(y), uintptr(fieldW), 28, 1)
	y += 38

	fnMoveWindow.Call(uintptr(st.lblModel), uintptr(pad), uintptr(y+4), uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.edtModel), uintptr(fieldX), uintptr(y+1), uintptr(fieldW-pickW-8), 26, 1)
	fnMoveWindow.Call(uintptr(st.btnModelSel), uintptr(cw-pad-pickW), uintptr(y), uintptr(pickW), 28, 1)
	y += 38

	fnMoveWindow.Call(uintptr(st.lblMode), uintptr(pad), uintptr(y+4), uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.btnMode), uintptr(fieldX), uintptr(y), uintptr(fieldW), 28, 1)
	y += 38

	fnMoveWindow.Call(uintptr(st.lblLocalOk), uintptr(pad), uintptr(y+6), uintptr(innerW), 22, 1)
	fnMoveWindow.Call(uintptr(st.lblKey), uintptr(pad), uintptr(y+4), uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.edtKey), uintptr(fieldX), uintptr(y+1), uintptr(fieldW), 26, 1)
	y += 36

	fnMoveWindow.Call(uintptr(st.lblURL), uintptr(pad), uintptr(y+4), uintptr(lblW), 20, 1)
	fnMoveWindow.Call(uintptr(st.edtURL), uintptr(fieldX), uintptr(y+1), uintptr(fieldW), 26, 1)
	y += 34

	footY := ch - 46
	statusH := (footY - 8) - y
	if statusH < 28 {
		statusH = 28
	}
	fnMoveWindow.Call(uintptr(st.lblTestStatus), uintptr(pad), uintptr(y), uintptr(innerW), uintptr(statusH), 1)

	fnMoveWindow.Call(uintptr(st.btnTest), uintptr(pad), uintptr(footY), uintptr(testW), 32, 1)
	fnMoveWindow.Call(uintptr(st.btnCancel), uintptr(cw-pad-cancelW), uintptr(footY), uintptr(cancelW), 32, 1)
	fnMoveWindow.Call(uintptr(st.btnSave), uintptr(cw-pad-cancelW-8-saveW), uintptr(footY), uintptr(saveW), 32, 1)
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func (st *aiConfigDlgState) actualizarVisibilidadProveedor() {
	if st == nil || st.selProvIdx < 0 || st.selProvIdx >= len(st.presets) {
		return
	}
	p := st.presets[st.selProvIdx]
	showCtrl := func(h syscall.Handle, vis bool) {
		if h == 0 {
			return
		}
		if vis {
			fnShowWindow.Call(uintptr(h), gSWShow)
		} else {
			fnShowWindow.Call(uintptr(h), gSWHide)
		}
	}
	isCustom := p.ID == binols.AIProviderCustom
	showCtrl(st.lblLocalOk, p.LocalOffline && !isCustom)
	showCtrl(st.lblKey, !p.LocalOffline || isCustom)
	showCtrl(st.edtKey, !p.LocalOffline || isCustom)
	showCtrl(st.lblURL, isCustom)
	showCtrl(st.edtURL, isCustom)
	fnInvalidateRect.Call(uintptr(st.hwnd), 0, 1)
}

func (st *aiConfigDlgState) lanzarAutodeteccionModelosEnVivo() {
	if st == nil || st.selProvIdx < 0 || st.selProvIdx >= len(st.presets) {
		return
	}
	p := st.presets[st.selProvIdx]
	st.modelList = binols.RecommendedModelsForProvider(p.ID)
	hwnd := st.hwnd
	if p.LocalOffline {
		baseURL := p.BaseURL
		prov := p.ID
		go func() {
			ms, err := binols.FetchLocalProviderModels(context.Background(), baseURL)
			if err == nil && len(ms) > 0 {
				st.detectMu.Lock()
				st.detectModels = ms
				st.detectProv = prov
				st.detectFound = false
				st.detectMu.Unlock()
				fnPostMessageW.Call(uintptr(hwnd), gWMAppAIDetect, 0, 0)
			}
		}()
		return
	}
	// En cloud: OpenRouter /models es público; los demás si ya tienen API Key cargada en el borrador
	curKey := strings.TrimSpace(st.draftKeys[p.ID])
	if p.ID != binols.AIProviderOpenRouter && curKey == "" {
		return
	}
	probeCfg := binols.AIConfig{
		Provider: p.ID,
		BaseURL:  p.BaseURL,
		APIKey:   curKey,
	}
	if p.ID == binols.AIProviderCustom {
		probeCfg.BaseURL = strings.TrimSpace(st.draftCustomURL)
	}
	prov := p.ID
	go func() {
		ms, err := binols.FetchCloudProviderModels(context.Background(), probeCfg)
		if err == nil && len(ms) > 0 {
			st.detectMu.Lock()
			st.detectModels = ms
			st.detectProv = prov
			st.detectFound = false
			st.detectMu.Unlock()
			fnPostMessageW.Call(uintptr(hwnd), gWMAppAIDetect, 0, 0)
		}
	}()
}

func guiAIConfigWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 520
			mmi.MinTrackSize.Y = 330
			return 0
		}
	case gWMSize:
		if st := activeAIConfigDlg; st != nil && st.hwnd == hwnd {
			st.relayout()
			return 0
		}
	case gWMPaint:
		pintarFondoDialogoTema(hwnd)
		return 0
	case gWMDrawItem:
		if st := activeAIConfigDlg; st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			switch dis.ctlID {
			case idAICfgChkEnable:
				dibujarCheckDialogoOscuro(dis, st.enabledFlag, st.parent.fontUI)
			case idAICfgBtnProv, idAICfgBtnMode, idAICfgBtnModelSel:
				dibujarComboDialogoOscuro(dis, st.parent.fontUI)
			default:
				dibujarBotonDialogoOscuro(dis, dis.ctlID == idAICfgSaveBtn, false, st.parent.fontUI)
			}
			return 1
		}
	case gWMCtlColorStatic:
		if st := activeAIConfigDlg; st != nil && st.parent != nil {
			th := currentTheme()
			if syscall.Handle(lParam) == st.lblLocalOk {
				okC := lightenRGB(th.Success(), 0.35)
				fnSetTextColor.Call(wParam, gRGB(okC.r, okC.g, okC.b))
			} else if syscall.Handle(lParam) == st.lblTestStatus {
				if st.testOK {
					okC := lightenRGB(th.Success(), 0.35)
					fnSetTextColor.Call(wParam, gRGB(okC.r, okC.g, okC.b))
				} else if strings.TrimSpace(st.testMsg) != "" {
					fnSetTextColor.Call(wParam, gRGB(0xF5, 0x9E, 0x0B))
				} else {
					fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
				}
			} else {
				fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			}
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st := activeAIConfigDlg; st != nil && st.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.parent.brushEditor)
		}
	case gWMAppAIDetect:
		if st := activeAIConfigDlg; st != nil && st.hwnd == hwnd {
			st.detectMu.Lock()
			ms := append([]string(nil), st.detectModels...)
			foundFull := st.detectFound
			notFound := st.detectNotFound
			st.detectNotFound = false
			provID := st.detectProv
			bURL := st.detectURL
			modName := st.detectModel
			st.detectMu.Unlock()
			if len(ms) > 0 && (foundFull || (st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) && st.presets[st.selProvIdx].ID == provID)) {
				st.modelList = ms
			}
			if foundFull {
				// Guardar borrador actual antes de cambiar de proveedor
				if st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
					oldID := st.presets[st.selProvIdx].ID
					st.draftKeys[oldID] = strings.TrimSpace(getCtrlText(st.edtKey))
					st.draftModels[oldID] = strings.TrimSpace(getCtrlText(st.edtModel))
				}
				for i, p := range st.presets {
					if p.ID == provID {
						st.selProvIdx = i
						setCtrlText(st.btnProv, p.Label)
						fnInvalidateRect.Call(uintptr(st.btnProv), 0, 1)
						break
					}
				}
				setCtrlText(st.edtURL, bURL)
				setCtrlText(st.edtModel, modName)
				setCtrlText(st.edtKey, st.draftKeys[provID])
				st.actualizarVisibilidadProveedor()
				msg := fmt.Sprintf(tr("ai_autodetect_ok", "Motor IA local detectado: %s (%s)"), string(provID), modName)
				st.testOK = true
				st.testMsg = "✓ " + msg
				setCtrlText(st.lblTestStatus, st.testMsg)
				fnInvalidateRect.Call(uintptr(st.lblTestStatus), 0, 1)
				st.parent.actualizarTituloYEstado(msg)
			} else if notFound {
				msg := tr("ai_autodetect_none", "No se detectó motor IA local activo en :11434/:1234/:8080 (puedes elegir Gemini/Groq/OpenRouter).")
				st.testOK = false
				st.testMsg = msg
				setCtrlText(st.lblTestStatus, st.testMsg)
				fnInvalidateRect.Call(uintptr(st.lblTestStatus), 0, 1)
				st.parent.actualizarTituloYEstado(msg)
			}
		}
		return 0
	case gWMAppAITestDone:
		if st := activeAIConfigDlg; st != nil && st.hwnd == hwnd {
			st.testMu.Lock()
			ok := st.testOK
			msg := st.testMsg
			ms := append([]string(nil), st.testModels...)
			prov := st.testProv
			st.testBusy = false
			st.testMu.Unlock()
			if ok && len(ms) > 0 && st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) && st.presets[st.selProvIdx].ID == prov {
				st.modelList = ms
				if strings.TrimSpace(getCtrlText(st.edtModel)) == "" {
					setCtrlText(st.edtModel, ms[0])
				}
			}
			setCtrlText(st.lblTestStatus, msg)
			fnInvalidateRect.Call(uintptr(st.lblTestStatus), 0, 1)
		}
		return 0
	case gWMCommand:
		st := activeAIConfigDlg
		if st == nil || st.hwnd != hwnd {
			break
		}
		id := uint32(wParam & 0xFFFF)
		if id >= idAICfgProvBase && int(id-idAICfgProvBase) < len(st.presets) {
			// Persistir en borrador la clave/modelo/URL del proveedor saliente para no perder ni mezclar nada
			if st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
				oldP := st.presets[st.selProvIdx]
				st.draftKeys[oldP.ID] = strings.TrimSpace(getCtrlText(st.edtKey))
				st.draftModels[oldP.ID] = strings.TrimSpace(getCtrlText(st.edtModel))
				if oldP.ID == binols.AIProviderCustom {
					st.draftCustomURL = strings.TrimSpace(getCtrlText(st.edtURL))
				}
			}
			st.selProvIdx = int(id - idAICfgProvBase)
			p := st.presets[st.selProvIdx]
			setCtrlText(st.btnProv, p.Label)
			if p.ID == binols.AIProviderCustom && strings.TrimSpace(st.draftCustomURL) != "" {
				setCtrlText(st.edtURL, st.draftCustomURL)
			} else {
				setCtrlText(st.edtURL, p.BaseURL)
			}
			nextModel := strings.TrimSpace(st.draftModels[p.ID])
			if nextModel == "" {
				nextModel = p.DefaultModel
			}
			setCtrlText(st.edtModel, nextModel)
			setCtrlText(st.edtKey, st.draftKeys[p.ID])
			st.testOK = false
			st.testMsg = ""
			setCtrlText(st.lblTestStatus, "")
			st.modelList = binols.RecommendedModelsForProvider(p.ID)
			fnInvalidateRect.Call(uintptr(st.btnProv), 0, 1)
			st.actualizarVisibilidadProveedor()
			st.lanzarAutodeteccionModelosEnVivo()
			return 0
		}
		if id == idAICfgModeBase || id == idAICfgModeBase+1 {
			st.selModeIdx = int(id - idAICfgModeBase)
			lbl := tr("ai_mode_propose", "Propuestas DAMOS/BIN")
			if st.selModeIdx == 0 {
				lbl = tr("ai_mode_ro", "Solo lectura")
			}
			setCtrlText(st.btnMode, lbl)
			fnInvalidateRect.Call(uintptr(st.btnMode), 0, 1)
			return 0
		}
		if id >= idAICfgModelBase && int(id-idAICfgModelBase) < len(st.modelList) {
			m := st.modelList[int(id-idAICfgModelBase)]
			setCtrlText(st.edtModel, m)
			return 0
		}
		switch id {
		case idAICfgChkEnable:
			st.enabledFlag = !st.enabledFlag
			fnInvalidateRect.Call(uintptr(st.btnEnable), 0, 1)
			return 0
		case idAICfgBtnDetect:
			h := st.hwnd
			go func() {
				if provID, bURL, modName, ms, ok := binols.AutoDetectLocalAI(context.Background()); ok {
					st.detectMu.Lock()
					st.detectFound = true
					st.detectNotFound = false
					st.detectProv = provID
					st.detectURL = bURL
					st.detectModel = modName
					st.detectModels = ms
					st.detectMu.Unlock()
					fnPostMessageW.Call(uintptr(h), gWMAppAIDetect, 0, 0)
				} else {
					st.detectMu.Lock()
					st.detectFound = false
					st.detectNotFound = true
					st.detectMu.Unlock()
					fnPostMessageW.Call(uintptr(h), gWMAppAIDetect, 0, 0)
				}
			}()
			return 0
		case idAICfgBtnProv:
			items := make([]darkMenuItem, len(st.presets))
			for i, p := range st.presets {
				items[i] = darkMenuItem{
					id:      uintptr(idAICfgProvBase + i),
					label:   p.Label,
					checked: i == st.selProvIdx,
				}
			}
			st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnProv, idAICfgBtnProv, items)
			return 0
		case idAICfgBtnMode:
			items := []darkMenuItem{
				{id: idAICfgModeBase + 1, label: tr("ai_mode_propose", "Propuestas DAMOS/BIN"), checked: st.selModeIdx == 1},
				{id: idAICfgModeBase, label: tr("ai_mode_ro", "Solo lectura"), checked: st.selModeIdx == 0},
			}
			st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnMode, idAICfgBtnMode, items)
			return 0
		case idAICfgBtnModelSel:
			curM := strings.TrimSpace(getCtrlText(st.edtModel))
			list := st.modelList
			if len(list) == 0 && st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
				list = binols.RecommendedModelsForProvider(st.presets[st.selProvIdx].ID)
				st.modelList = list
			}
			maxN := len(list)
			if maxN > 18 {
				maxN = 18
			}
			items := make([]darkMenuItem, maxN)
			for i := 0; i < maxN; i++ {
				items[i] = darkMenuItem{
					id:      uintptr(idAICfgModelBase + i),
					label:   list[i],
					checked: strings.EqualFold(list[i], curM),
				}
			}
			st.parent.mostrarPopupOscuroDialogo(hwnd, st.btnModelSel, idAICfgBtnModelSel, items)
			return 0
		case idAICfgTestBtn:
			st.testMu.Lock()
			if st.testBusy {
				st.testMu.Unlock()
				return 0
			}
			st.testBusy = true
			st.testOK = false
			st.testMsg = tr("ai_testing_conn", "Probando conexión con el proveedor...")
			st.testMu.Unlock()
			setCtrlText(st.lblTestStatus, st.testMsg)
			fnInvalidateRect.Call(uintptr(st.lblTestStatus), 0, 1)

			var p binols.AIProviderPreset
			if st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
				p = st.presets[st.selProvIdx]
			}
			testCfg := binols.AIConfig{
				Enabled:  true,
				Provider: p.ID,
				BaseURL:  p.BaseURL,
				Model:    strings.TrimSpace(getCtrlText(st.edtModel)),
				APIKey:   strings.TrimSpace(getCtrlText(st.edtKey)),
			}
			if p.ID == binols.AIProviderCustom {
				testCfg.BaseURL = strings.TrimSpace(getCtrlText(st.edtURL))
			}
			if testCfg.Model == "" {
				testCfg.Model = p.DefaultModel
			}
			h := st.hwnd
			go func() {
				ms, err := binols.TestAIConnection(context.Background(), testCfg)
				st.testMu.Lock()
				st.testProv = testCfg.Provider
				if err != nil {
					st.testOK = false
					st.testModels = nil
					oneLine := strings.ReplaceAll(formatFriendlyAIError(err, testCfg.Provider), "\r\n", " ")
					st.testMsg = fmt.Sprintf(tr("ai_test_fail_fmt", "✗ Error de conexión: %s"), oneLine)
				} else {
					st.testOK = true
					st.testModels = ms
					st.testMsg = fmt.Sprintf(tr("ai_test_ok_fmt", "✓ Conexión OK (%d modelos disponibles en tu cuenta)."), len(ms))
				}
				st.testMu.Unlock()
				fnPostMessageW.Call(uintptr(h), gWMAppAITestDone, 0, 0)
			}()
			return 0
		case idAICfgCancelBtn:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idAICfgSaveBtn:
			cfg := st.parent.aiCfg
			cfg.Enabled = st.enabledFlag
			if cfg.ProviderKeys == nil {
				cfg.ProviderKeys = make(map[binols.AIProviderID]string)
			}
			if cfg.ProviderModels == nil {
				cfg.ProviderModels = make(map[binols.AIProviderID]string)
			}
			for pid, k := range st.draftKeys {
				cfg.SetProviderAPIKey(pid, k)
			}
			for pid, m := range st.draftModels {
				if tm := strings.TrimSpace(m); tm != "" {
					cfg.ProviderModels[pid] = tm
				}
			}
			if st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
				p := st.presets[st.selProvIdx]
				cfg.Provider = p.ID
				if p.ID == binols.AIProviderCustom {
					cfg.BaseURL = strings.TrimSpace(getCtrlText(st.edtURL))
					cfg.CustomBaseURL = cfg.BaseURL
				} else {
					cfg.BaseURL = p.BaseURL
					if strings.TrimSpace(st.draftCustomURL) != "" {
						cfg.CustomBaseURL = strings.TrimSpace(st.draftCustomURL)
					}
				}
				cfg.SetProviderAPIKey(p.ID, strings.TrimSpace(getCtrlText(st.edtKey)))
			}
			cfg.Model = strings.TrimSpace(getCtrlText(st.edtModel))
			if cfg.Model == "" && st.selProvIdx >= 0 && st.selProvIdx < len(st.presets) {
				cfg.Model = st.presets[st.selProvIdx].DefaultModel
			}
			if cfg.Provider != "" && cfg.Model != "" {
				cfg.ProviderModels[cfg.Provider] = cfg.Model
			}
			if st.selModeIdx == 1 {
				cfg.Mode = binols.AIModePropose
			} else {
				cfg.Mode = binols.AIModeReadOnly
			}
			if cfg.MaxDeltaPct <= 0 {
				cfg.MaxDeltaPct = 15.0
			}
			cfg.APIKey = cfg.EffectiveAPIKey(cfg.Provider)
			st.parent.aiCfg = cfg
			if err := binols.SaveAIConfig("", cfg); err != nil {
				st.testOK = false
				st.testMsg = fmt.Sprintf(tr("ai_test_fail_fmt", "✗ Error de conexión: %s"), err.Error())
				setCtrlText(st.lblTestStatus, st.testMsg)
				fnInvalidateRect.Call(uintptr(st.lblTestStatus), 0, 1)
				return 0
			}
			st.parent.actualizarTituloYEstado(tr("ai_cfg_saved", "Configuración IA guardada (API key cifrada con Windows DPAPI)."))
			if activeAIAssistantDlg != nil && activeAIAssistantDlg.hwnd != 0 {
				activeAIAssistantDlg.modelChoices = binols.RecommendedModelsForProvider(cfg.Provider)
				activeAIAssistantDlg.bgModelProv = cfg.Provider
				activeAIAssistantDlg.syncFromConfig()
				activeAIAssistantDlg.updateApplyButtonLabel()
				activeAIAssistantDlg.refreshProviderModelsAsync()
			}
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		}
	case gWMDestroy:
		if activeAIConfigDlg != nil && activeAIConfigDlg.hwnd == hwnd {
			activeAIConfigDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// ============================================================================
// 3. DIÁLOGO OSCURO AUTOMÁTICO: MOTOR NEURONAL & PACKS (.bpack — CERO CLAVES)
// ============================================================================

func (g *guiAppState) abrirDialogoMotorNeuronal() {
	if activeNeuralPacksDlg != nil && activeNeuralPacksDlg.hwnd != 0 {
		fnDestroyWindow.Call(uintptr(activeNeuralPacksDlg.hwnd))
	}
	// Asegurar motor y pack base v1 inicializados antes de mostrar estado
	_ = g.obtenerNeuralEngine()

	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsNeuralPacksDlgClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiNeuralPacksWndProc),
		hInstance:     g.hInst,
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: g.brushBg,
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	var rc gRect
	fnGetWindowRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	dw, dh := int32(924), int32(414)
	dx := (rc.Left + rc.Right - dw) / 2
	dy := (rc.Top + rc.Bottom - dh) / 2

	hwnd, _, _ := fnCreateWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr(tr("nn_title", "Motor Neuronal & Packs (.bpack) — Binols 7.2.2")))),
		gWSOverlappedWindow|gWSVisible,
		uintptr(dx), uintptr(dy), uintptr(dw), uintptr(dh),
		uintptr(g.hwnd), 0, uintptr(g.hInst), 0,
	)
	if hwnd == 0 {
		return
	}
	activarBarraTituloOscura(syscall.Handle(hwnd))
	aplicarScrollbarOscuraWin32(syscall.Handle(hwnd))
	aplicarIconoVentanaPikachu(syscall.Handle(hwnd), hIconBig, hIconSm)

	st := &neuralPacksDlgState{parent: g, hwnd: syscall.Handle(hwnd)}
	activeNeuralPacksDlg = st

	mk := func(cls, txt string, style uint32, id uintptr, x, y, w, h int32, font syscall.Handle) syscall.Handle {
		ch, _, _ := fnCreateWindowExW.Call(
			0, uintptr(unsafe.Pointer(utf16Ptr(cls))), uintptr(unsafe.Pointer(utf16Ptr(txt))),
			uintptr(style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
			hwnd, id, uintptr(g.hInst), 0,
		)
		if ch != 0 && font != 0 {
			fnSendMessageW.Call(ch, gWMSetFont, uintptr(font), 1)
		}
		if ch != 0 && (style&(gWSVScroll|gWSHScroll)) != 0 {
			aplicarScrollbarOscuraWin32(syscall.Handle(ch))
		}
		return syscall.Handle(ch)
	}

	lblS := uint32(gWSChild | gWSVisible | gSSLeft | 0x0080) // SS_NOPREFIX: '&' literal sin subrayado
	edtRO := uint32(gWSChild | gWSVisible | gWSBorder | gESMultiline | gESAutoVScroll | gWSVScroll | gESReadOnly)
	btnS := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)

	prefs, _ := binols.LoadHubMeshPrefs("")
	st.autoShareFlag = prefs.AutoShare

	st.lblStatus = mk("STATIC", st.formatNeuralStatus(), lblS, 0, 16, 14, 874, 22, g.fontUI)
	st.lblAuto = mk("STATIC", tr("nn_auto_connected", "✓ Conectado en automático a BinECU — clave oficial Ed25519 y aprendizaje LoRA activos de fábrica."), lblS, 0, 16, 40, 874, 22, g.fontUI)

	st.btnCheck = mk("BUTTON", tr("nn_btn_check", "Buscar actualización"), btnS, idNNCheckBtn, 16, 72, 212, 32, g.fontUI)
	st.btnImport = mk("BUTTON", tr("nn_btn_import", "Importar .bpack..."), btnS, idNNImportBtn, 238, 72, 178, 32, g.fontUI)
	st.btnRollback = mk("BUTTON", tr("nn_btn_rollback", "Rollback pack"), btnS, idNNRollbackBtn, 426, 72, 148, 32, g.fontUI)
	st.btnReset = mk("BUTTON", tr("nn_btn_reset", "Reiniciar LoRA"), btnS, idNNResetBtn, 584, 72, 148, 32, g.fontUI)
	st.btnClose = mk("BUTTON", tr("ai_btn_close", "Cerrar"), btnS, idNNCloseBtn, 742, 72, 148, 32, g.fontUI)

	st.btnAutoShare = mk("BUTTON", tr("nn_chk_autoshare", "Compartir automáticamente al Hub oficial (BinECU)"), btnS, idNNAutoShareChk, 16, 114, 636, 32, g.fontUI)
	st.btnContribute = mk("BUTTON", tr("nn_btn_contribute", "Compartir al Hub"), btnS, idNNContributeBtn, 668, 114, 222, 32, g.fontUI)

	welcomeLog := tr("nn_ready_log", "Motor neuronal en Go puro listo.\r\n• Aprende automáticamente en tu PC y comparte al Hub oficial al confirmar mapas (F2 / K) o guardar proyectos/binarios.\r\n• Verifica e instala paquetes oficiales firmados (.bpack) sin requerir claves manuales.")
	st.edtLog = mk("EDIT", welcomeLog, edtRO, 0, 16, 158, 874, 200, g.fontMono)
	st.relayout()
}

func (st *neuralPacksDlgState) relayout() {
	if st == nil || st.hwnd == 0 {
		return
	}
	var cr gRect
	fnGetClientRect.Call(uintptr(st.hwnd), uintptr(unsafe.Pointer(&cr)))
	cw, ch := cr.Right-cr.Left, cr.Bottom-cr.Top
	if cw < 760 || ch < 300 {
		return
	}
	pad := int32(16)
	innerW := cw - pad*2
	move := func(h syscall.Handle, x, y, w, hh int32) {
		if h != 0 {
			fnMoveWindow.Call(uintptr(h), uintptr(x), uintptr(y), uintptr(w), uintptr(hh), 1)
		}
	}
	move(st.lblStatus, pad, 14, innerW, 22)
	move(st.lblAuto, pad, 40, innerW, 22)

	// Fila superior de botones (sin solapes ni overflows, alineada al margen derecho)
	btnCloseW := cw - pad - 742
	if btnCloseW < 104 {
		btnCloseW = 104
	}
	move(st.btnCheck, pad, 72, 212, 32)
	move(st.btnImport, 238, 72, 178, 32)
	move(st.btnRollback, 426, 72, 148, 32)
	move(st.btnReset, 584, 72, 148, 32)
	move(st.btnClose, 742, 72, btnCloseW, 32)

	// Fila Hub oficial listo de fábrica: switch automático (opt-in) + botón 1 clic
	contribW := int32(222)
	chkW := cw - pad*2 - contribW - 16
	if chkW < 260 {
		chkW = 260
	}
	move(st.btnAutoShare, pad, 114, chkW, 32)
	move(st.btnContribute, cw-pad-contribW, 114, contribW, 32)

	logH := ch - 158 - pad
	if logH < 90 {
		logH = 90
	}
	move(st.edtLog, pad, 158, innerW, logH)
}

func (st *neuralPacksDlgState) formatNeuralStatus() string {
	eng := st.parent.obtenerNeuralEngine()
	mVer := eng.ModelVersion()
	if mVer == 0 {
		mVer = 1
	}
	packVer := st.parent.activePackVer
	if packVer == 0 {
		packVer = mVer
	}
	return fmt.Sprintf(tr("nn_status_fmt", "Motor Neuronal: v%d | Pack activo: v%d | Cola: %d | Repo: %s"),
		mVer, packVer, len(eng.PendingFindings()), binols.DefaultCompatRepoSlug)
}

func formatHubContributeErrMsg(err error, eng *binols.NeuralEngine) string {
	if errors.Is(err, binols.ErrNoPendingContribution) {
		return tr("nn_contrib_empty", "No hay aprendizaje local pendiente para compartir. Confirma o guarda algún mapa (F2 / K) primero.")
	}
	if errors.Is(err, binols.ErrOfficialHubNotPublished) {
		qLen := 0
		if eng != nil {
			qLen = len(eng.PendingFindings())
		}
		return fmt.Sprintf(tr("nn_hub_pending_fmt", "Hub oficial BinECU listo en modo cola local (%d pendiente(s)). El servidor receptor aún no está publicado en BinECU; tus hallazgos quedan guardados y se subirán automáticamente en cuanto esté activo."), qLen)
	}
	return fmt.Sprintf(tr("nn_contrib_err_fmt", "No se pudo enviar la contribución al Hub: %s"), err.Error())
}

func guiNeuralPacksWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMGetMinMaxInfo:
		if lParam != 0 {
			mmi := (*aiMinMaxInfo)(ptrFromLParam(lParam))
			mmi.MinTrackSize.X = 910
			mmi.MinTrackSize.Y = 380
			return 0
		}
	case gWMSize:
		if st := activeNeuralPacksDlg; st != nil && st.hwnd == hwnd {
			st.relayout()
			fnInvalidateRect.Call(uintptr(hwnd), 0, 1)
			return 0
		}
	case gWMPaint:
		pintarFondoDialogoTema(hwnd)
		return 0
	case gWMDrawItem:
		if st := activeNeuralPacksDlg; st != nil && st.parent != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			if dis.ctlID == idNNAutoShareChk {
				dibujarCheckDialogoOscuro(dis, st.autoShareFlag, st.parent.fontUI)
				return 1
			}
			isPrimary := dis.ctlID == idNNCheckBtn || dis.ctlID == idNNContributeBtn
			dibujarBotonDialogoOscuro(dis, isPrimary, dis.ctlID == idNNResetBtn, st.parent.fontUI)
			return 1
		}
	case gWMCtlColorStatic:
		if st := activeNeuralPacksDlg; st != nil && st.parent != nil {
			th := currentTheme()
			if syscall.Handle(lParam) == st.lblAuto {
				okC := lightenRGB(th.Success(), 0.35)
				fnSetTextColor.Call(wParam, gRGB(okC.r, okC.g, okC.b))
			} else {
				fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			}
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(st.parent.brushBg)
		}
	case gWMCtlColorEdit:
		if st := activeNeuralPacksDlg; st != nil && st.parent != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(st.parent.brushEditor)
		}
	case gWMAppNeuralDone:
		if st := activeNeuralPacksDlg; st != nil && st.hwnd == hwnd {
			st.mu.Lock()
			msgText := st.lastMsg
			st.mu.Unlock()
			setCtrlText(st.edtLog, msgText)
			setCtrlText(st.lblStatus, st.formatNeuralStatus())
		}
		return 0
	case gWMAppNeuralStatus:
		if st := activeNeuralPacksDlg; st != nil && st.hwnd == hwnd {
			setCtrlText(st.lblStatus, st.formatNeuralStatus())
		}
		return 0
	case gWMCommand:
		st := activeNeuralPacksDlg
		if st == nil || st.hwnd != hwnd {
			break
		}
		id := uint32(wParam & 0xFFFF)
		switch id {
		case idNNCloseBtn:
			fnDestroyWindow.Call(uintptr(hwnd))
			return 0
		case idNNResetBtn:
			eng := st.parent.obtenerNeuralEngine()
			eng.ResetLocalAdapter()
			_ = eng.SaveLocalAdapter("")
			msg := tr("nn_reset_ok", "Adaptador LoRA local reiniciado a base.")
			setCtrlText(st.edtLog, msg)
			setCtrlText(st.lblStatus, st.formatNeuralStatus())
			return 0
		case idNNImportBtn:
			keys, err := binols.DefaultTrustedPublicKeys()
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			ruta, ok := dialogAbrirArchivo(hwnd, tr("nn_btn_import", "Importar .bpack..."), makeFilterUTF16("Binols Compatibility Pack (*.bpack)", "*.bpack", "All (*.*)", "*.*"))
			if !ok || ruta == "" {
				return 0
			}
			raw, err := os.ReadFile(ruta)
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			store, err := binols.NewCompatStore("", keys)
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			pack, err := store.InstallPackBytes(raw)
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			eng := st.parent.obtenerNeuralEngine()
			binols.ApplyCompatPackHot(pack, eng)
			st.parent.activePackVer = pack.Manifest.PackVersion
			msg := fmt.Sprintf(tr("nn_pack_ok_fmt", "Pack v%d instalado en caliente (%d ECUs, %d checksums)."),
				pack.Manifest.PackVersion, len(pack.ECUProfiles), len(pack.ChecksumRules))
			setCtrlText(st.edtLog, msg)
			setCtrlText(st.lblStatus, st.formatNeuralStatus())
			return 0
		case idNNCheckBtn:
			keys, err := binols.DefaultTrustedPublicKeys()
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			st.mu.Lock()
			if st.busy {
				st.mu.Unlock()
				return 0
			}
			st.busy = true
			st.mu.Unlock()
			setCtrlText(st.edtLog, tr("nn_checking_msg", "Consultando repositorio oficial BinECU..."))
			go func() {
				var outMsg string
				store, err := binols.NewCompatStore("", keys)
				if err != nil {
					outMsg = err.Error()
				} else {
					res, err := store.CheckAndUpdate(context.Background(), binols.CompatUpdateConfig{
						Enabled: true,
						PackURL: binols.DefaultCompatPackURL,
					})
					if err != nil {
						errTxt := err.Error()
						pv := st.parent.activePackVer
						if pv == 0 {
							pv = st.parent.obtenerNeuralEngine().ModelVersion()
						}
						if strings.Contains(errTxt, "HTTP 404") || strings.Contains(strings.ToLower(errTxt), "not found") {
							outMsg = fmt.Sprintf(tr("nn_up_to_date_offline", "Pack base oficial v%d activo. Aún no hay una versión más reciente publicada en el repositorio remoto."), pv)
						} else {
							outMsg = fmt.Sprintf(tr("nn_check_err_fmt", "Error al consultar actualización OTA: %s"), errTxt)
						}
					} else if res.NotModified {
						outMsg = tr("nn_pack_304", "Pack ya actualizado (304 Not Modified).")
					} else if res.Pack != nil {
						eng := st.parent.obtenerNeuralEngine()
						binols.ApplyCompatPackHot(res.Pack, eng)
						st.parent.activePackVer = res.Pack.Manifest.PackVersion
						outMsg = fmt.Sprintf(tr("nn_pack_ok_fmt", "Pack v%d instalado en caliente (%d ECUs, %d checksums)."),
							res.Pack.Manifest.PackVersion, len(res.Pack.ECUProfiles), len(res.Pack.ChecksumRules))
					}
				}
				st.mu.Lock()
				st.busy = false
				st.lastMsg = outMsg
				st.mu.Unlock()
				fnPostMessageW.Call(uintptr(hwnd), gWMAppNeuralDone, 0, 0)
			}()
			return 0
		case idNNAutoShareChk:
			st.autoShareFlag = !st.autoShareFlag
			prefs, _ := binols.LoadHubMeshPrefs("")
			prefs.AutoShare = st.autoShareFlag
			prefs.AutoShareSet = true
			_ = binols.SaveHubMeshPrefs("", prefs)
			fnInvalidateRect.Call(uintptr(st.btnAutoShare), 0, 1)
			if st.autoShareFlag {
				setCtrlText(st.edtLog, tr("nn_autoshare_on", "✓ Envío automático al Hub oficial (BinECU) activado. Tus mapas confirmados (F2 / K) y proyectos guardados se compartirán de forma anónima en segundo plano."))
				eng := st.parent.obtenerNeuralEngine()
				if len(eng.PendingFindings()) > 0 {
					st.mu.Lock()
					canRun := !st.busy
					if canRun {
						st.busy = true
					}
					st.mu.Unlock()
					if canRun {
						go func() {
							res, err := binols.ContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), eng)
							var outMsg string
							if err != nil {
								outMsg = formatHubContributeErrMsg(err, eng)
							} else {
								outMsg = fmt.Sprintf(tr("nn_contrib_ok_fmt", "Contribución aceptada por el Hub (aceptadas: %d | quórum efectivo: %d | nodo: %s)."),
									res.Accepted, res.EffectiveQuorum, res.NodeID)
							}
							st.mu.Lock()
							st.busy = false
							st.lastMsg = outMsg
							st.mu.Unlock()
							fnPostMessageW.Call(uintptr(hwnd), gWMAppNeuralDone, 0, 0)
						}()
					}
				}
			} else {
				setCtrlText(st.edtLog, tr("nn_autoshare_off", "Envío automático al Hub desactivado. Puedes compartir manualmente en 1 clic cuando quieras con 'Compartir al Hub'."))
			}
			return 0
		case idNNContributeBtn:
			st.mu.Lock()
			if st.busy {
				st.mu.Unlock()
				return 0
			}
			st.mu.Unlock()

			ans := mostrarConfirmacionOscura(
				hwnd,
				tr("nn_contrib_confirm_h", "Confirmar contribución anónima (Zero-Trust)"),
				tr("nn_contrib_confirm_h", "Confirmar contribución anónima (Zero-Trust)"),
				tr("nn_contrib_confirm_b", "Se enviará únicamente tu delta LoRA recortado y plantillas canónicas anónimas firmadas (Ed25519 + PoW).\nNunca se envían archivos .bin, VIN ni texto libre.\n¿Deseas enviar esta contribución al Hub?"),
				tr("nn_btn_contribute", "Compartir al Hub"),
				tr("ai_btn_cancel", "Cancelar"),
				false,
			)
			if ans != dlgResYes {
				return 0
			}
			st.mu.Lock()
			if st.busy {
				st.mu.Unlock()
				return 0
			}
			st.busy = true
			st.mu.Unlock()
			setCtrlText(st.edtLog, tr("nn_contrib_sending", "Firmando PoW y enviando contribución anónima al Hub..."))
			go func() {
				eng := st.parent.obtenerNeuralEngine()
				res, err := binols.ContributeToHub(context.Background(), binols.DefaultHubContributeConfig(""), eng)
				var outMsg string
				if err != nil {
					outMsg = formatHubContributeErrMsg(err, eng)
				} else {
					outMsg = fmt.Sprintf(tr("nn_contrib_ok_fmt", "Contribución aceptada por el Hub (aceptadas: %d | quórum efectivo: %d | nodo: %s)."),
						res.Accepted, res.EffectiveQuorum, res.NodeID)
				}
				st.mu.Lock()
				st.busy = false
				st.lastMsg = outMsg
				st.mu.Unlock()
				fnPostMessageW.Call(uintptr(hwnd), gWMAppNeuralDone, 0, 0)
			}()
			return 0
		case idNNRollbackBtn:
			keys, err := binols.DefaultTrustedPublicKeys()
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			store, err := binols.NewCompatStore("", keys)
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			pack, err := store.Rollback()
			if err != nil {
				setCtrlText(st.edtLog, err.Error())
				return 0
			}
			eng := st.parent.obtenerNeuralEngine()
			binols.ApplyCompatPackHot(pack, eng)
			st.parent.activePackVer = pack.Manifest.PackVersion
			msg := fmt.Sprintf(tr("nn_pack_ok_fmt", "Pack v%d instalado en caliente (%d ECUs, %d checksums)."),
				pack.Manifest.PackVersion, len(pack.ECUProfiles), len(pack.ChecksumRules))
			setCtrlText(st.edtLog, msg)
			setCtrlText(st.lblStatus, st.formatNeuralStatus())
			return 0
		}
	case gWMDestroy:
		if activeNeuralPacksDlg != nil && activeNeuralPacksDlg.hwnd == hwnd {
			activeNeuralPacksDlg = nil
		}
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}
