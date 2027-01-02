//go:build windows

// Main Win32 native GUI controller for Binols 7.3.2:
// manages window lifecycle, layout, native menus, keyboard shortcuts,
// saturation-clamped cell editing, atomic file saving with .bak backups,
// unsaved-changes close confirmation, and asynchronous checksum scanning.
//
// Co-Developer: pucho
// License: PolyForm-Noncommercial-1.0.0 (see LICENSE in repository root)
package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"binols"
	"binols/ui"
)

var (
	u32                  = syscall.NewLazyDLL("user32.dll")
	g32                  = syscall.NewLazyDLL("gdi32.dll")
	k32                  = syscall.NewLazyDLL("kernel32.dll")
	comdlg32             = syscall.NewLazyDLL("comdlg32.dll")
	comctl32             = syscall.NewLazyDLL("comctl32.dll")
	fnRegisterClassExW   = u32.NewProc("RegisterClassExW")
	fnCreateWindowExW    = u32.NewProc("CreateWindowExW")
	fnDefWindowProcW     = u32.NewProc("DefWindowProcW")
	fnDestroyWindow      = u32.NewProc("DestroyWindow")
	fnDispatchMessageW   = u32.NewProc("DispatchMessageW")
	fnGetMessageW        = u32.NewProc("GetMessageW")
	fnTranslateMessage   = u32.NewProc("TranslateMessage")
	fnShowWindow         = u32.NewProc("ShowWindow")
	fnUpdateWindow       = u32.NewProc("UpdateWindow")
	fnPostQuitMessage    = u32.NewProc("PostQuitMessage")
	fnPostMessageW       = u32.NewProc("PostMessageW")
	fnSetTimer           = u32.NewProc("SetTimer")
	fnSendMessageW       = u32.NewProc("SendMessageW")
	fnMoveWindow         = u32.NewProc("MoveWindow")
	fnGetClientRect      = u32.NewProc("GetClientRect")
	fnSetWindowTextW     = u32.NewProc("SetWindowTextW")
	fnGetWindowTextW     = u32.NewProc("GetWindowTextW")
	fnGetWindowTextLenW  = u32.NewProc("GetWindowTextLengthW")
	fnLoadCursorW        = u32.NewProc("LoadCursorW")
	fnCreateMenu         = u32.NewProc("CreateMenu")
	fnCreatePopupMenu    = u32.NewProc("CreatePopupMenu")
	fnAppendMenuW        = u32.NewProc("AppendMenuW")
	fnSetMenu            = u32.NewProc("SetMenu")
	fnMessageBoxW        = u32.NewProc("MessageBoxW")
	fnFillRect           = u32.NewProc("FillRect")
	fnFrameRect          = u32.NewProc("FrameRect")
	fnDrawTextW          = u32.NewProc("DrawTextW")
	fnInvalidateRect     = u32.NewProc("InvalidateRect")
	fnRedrawWindow       = u32.NewProc("RedrawWindow")
	fnCreateFontW        = g32.NewProc("CreateFontW")
	fnCreateSolidBrush   = g32.NewProc("CreateSolidBrush")
	fnSetTextColor       = g32.NewProc("SetTextColor")
	fnSetBkColor         = g32.NewProc("SetBkColor")
	fnSetBkMode          = g32.NewProc("SetBkMode")
	fnSelectObject       = g32.NewProc("SelectObject")
	fnDeleteObject       = g32.NewProc("DeleteObject")
	fnStretchDIBits      = g32.NewProc("StretchDIBits")
	fnGetModuleHandleW   = k32.NewProc("GetModuleHandleW")
	fnGetOpenFileNameW   = comdlg32.NewProc("GetOpenFileNameW")
	fnGetSaveFileNameW   = comdlg32.NewProc("GetSaveFileNameW")
	fnInitCommonControls = comctl32.NewProc("InitCommonControlsEx")
)

const (
	gWSOverlappedWindow = 0x00CF0000
	gWSChild            = 0x40000000
	gWSVisible          = 0x10000000
	gWSTabStop          = 0x00010000
	gWSBorder           = 0x00800000
	gWSVScroll          = 0x00200000
	gWSHScroll          = 0x00100000
	gWSClipChildren     = 0x02000000
	gWSExClientEdge     = 0x00000200

	gESMultiline     = 0x0004
	gESAutoVScroll   = 0x0040
	gESAutoHScroll   = 0x0080
	gESReadOnly      = 0x0800
	gCBSDropDownList = 0x0003
	gBSOwnerDraw     = 0x000B
	gSSLeft          = 0x0000

	gLVSReport        = 0x0001
	gLVSSingleSel     = 0x0004
	gLVSShowSelAlways = 0x0008
	gLVMFirst         = 0x1000
	gLVMSetBkColor    = gLVMFirst + 1
	gLVMDeleteAll     = gLVMFirst + 9
	gLVMGetNextItem   = gLVMFirst + 12
	gLVMSetTextColor  = gLVMFirst + 36
	gLVMSetTextBkCol  = gLVMFirst + 38
	gLVMSetExtStyle   = gLVMFirst + 54
	gLVMInsertItemW   = gLVMFirst + 77
	gLVMInsertColumnW = gLVMFirst + 97
	gLVMSetItemTextW  = gLVMFirst + 116
	gLVSExFullRowSel  = 0x00000020
	gLVSExGridLines   = 0x00000001
	gLVIFText         = 0x0001
	gLVCFFmt          = 0x0001
	gLVCFWidth        = 0x0002
	gLVCFText         = 0x0004
	gLVNISelected     = 0x0002
	gLVNItemChanged   = ^uint32(100) // -101

	gTCMFirst       = 0x1300
	gTCMGetCurSel   = gTCMFirst + 11
	gTCMSetCurSel   = gTCMFirst + 12
	gTCMInsertItemW = gTCMFirst + 62
	gTCIFText       = 0x0001
	gTCNSelChange   = ^uint32(550) // -551

	gWMDestroy        = 0x0002
	gWMMove           = 0x0003
	gWMSize           = 0x0005
	gWMDrawItem       = 0x002B
	gWMSetFont        = 0x0030
	gWMNotify         = 0x004E
	gWMCommand        = 0x0111
	gWMTimer          = 0x0113
	gWMCtlColorEdit   = 0x0133
	gWMCtlColorList   = 0x0134
	gWMCtlColorBtn    = 0x0135
	gWMCtlColorStatic = 0x0138

	gCBAddString  = 0x0143
	gCBGetCurSel  = 0x0147
	gCBSetCurSel  = 0x014E
	gCBNSelChange = 1
	gENChange     = 0x0300

	gMFString    = 0x0000
	gMFPopup     = 0x0010
	gMFSeparator = 0x0800

	gSWShowDefault = 10
	gIDCArrow      = 32512
	gOFNFileMustEx = 0x00001000
	gOFNPathMustEx = 0x00000800
	gOFNOverwrite  = 0x00000002
	gMBIconInfo    = 0x00000040
	gDTVCenter     = 0x0004
	gDTSingleLine  = 0x0020
	gDTCenter      = 0x0001
	gDTLeft        = 0x0000
	gTransparent   = 1
	gODSSelected   = 0x0001
	gDIBRGBColors  = 0
	gSRCCOPY       = 0x00CC0020
)

const (
	idMenuAbrirA2L   = 1001
	idMenuAbrirBin   = 1002
	idMenuGuardarBin = 1003
	idMenuExportCSV  = 1004
	idMenuSalir      = 1005
	idMenuExportXLSX     = 1006
	idMenuAbrirOLCKP     = 1007
	idMenuCompararBin    = 1008
	idMenuGuardarComo    = 1009
	idMenuExpA2L         = 1010
	idMenuExpPatch       = 1011
	idMenuImpPatch       = 1012
	idMenuSaveProj       = 1013
	idMenuOpenProj       = 1014
	idMenuNewVer         = 1015
	idMenuSwitchVer      = 1016
	idMenuSmooth         = 1116
	idMenuInterpolate    = 1117
	idMenuRamp           = 1118
	idMenuRevertMap      = 1119

	idMenuAplicarVal = 1101
	idMenuRestaurar  = 1102
	idMenuChecksums  = 1103
	idMenuQuickFix   = 1104
	idMenuMasPct     = 1105
	idMenuMenosPct  = 1106
	idMenuAutoFixCS = 1115

	idMenuHexdump    = 1201
	idMenuMapa2D     = 1202
	idMenuSegmentos  = 1203
	idMenuVerificar  = 1204
	idMenuLimpiarFlt = 1205
	idMenuGrafica2D  = 1206
	idMenuSup3D          = 1207
	idMenuMotor3D        = 1208
	idMenuDetectarMapas  = 1209
	idMenuCargarPluginCS = 1210
	idMenuToggle2D3D     = 1740

	idMenuBit8    = 1251
	idMenuBit16   = 1252
	idMenuBit32   = 1253
	idMenuLoHi    = 1254
	idMenuHiLo    = 1255
	idMenuBaseHex = 1256
	idMenuBaseDec = 1257
	idMenuSigned  = 1258
	idMenuFloat   = 1259
	idMenuRawPhys = 1260
	idMenuBin2D   = 1261
	idMenuPrev3D  = 1262
	idMenuMapProp        = 1263
	idMenuMarkMap        = 1264
	idMenuExpXDF         = 1265
	idMenuViewPct        = 1266
	idMenuViewDelta      = 1267
	idMenuDiffOffset     = 1268
	idMenuBg2D3DToggle   = 1741
	idMenuBg2D3DCustom   = 1742
	idMenuBg2D3DWorkshop = 1743
	idMenuMapCell75      = 1744
	idMenuMapCell88      = 1745
	idMenuMapCell100     = 1746
	idMenuMapCell120     = 1747

	idMenuHwInfo   = 1300
	idMenuAyuda    = 1301
	idMenuAcercaDe = 1302

	idCtrlComboVista = 2000
	idCtrlFiltro     = 2001
	idCtrlLista      = 2002
	idCtrlValorEdit  = 2003
	idCtrlDetalle    = 2004
	idCtrlEstado     = 2005
	idCtrlLblPanel   = 2006
	idCtrlBtnSesion  = 2008
	idCtrlLblValor   = 2009
	idCtrlTabs       = 2010
	idCtrlCanvas     = 2011
	idCtrlLblSelInfo = 2012
	idCtrlCellInline = 2014

	gESCenter   = 0x0001
	gENSetFocus = 0x0100
	gENKillFoc  = 0x0200

	gWMAppChecksumsDone = 0x8001
)

type gWndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     syscall.Handle
	hIcon         syscall.Handle
	hCursor       syscall.Handle
	hbrBackground syscall.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       syscall.Handle
}

type gRect struct{ Left, Top, Right, Bottom int32 }

type gMsg struct {
	hwnd    syscall.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      struct{ x, y int32 }
}

type initCommonControlsEx struct {
	dwSize uint32
	dwICC  uint32
}

type nmHdr struct {
	hwndFrom syscall.Handle
	idFrom   uintptr
	code     uint32
}

type drawItemStruct struct {
	ctlType    uint32
	ctlID      uint32
	itemID     uint32
	itemAction uint32
	itemState  uint32
	hwndItem   syscall.Handle
	hDC        syscall.Handle
	rcItem     gRect
	itemData   uintptr
}

type lvColumnW struct {
	mask       uint32
	fmt        int32
	cx         int32
	pszText    *uint16
	cchTextMax int32
	iSubItem   int32
	iImage     int32
	iOrder     int32
}

type lvItemW struct {
	mask       uint32
	iItem      int32
	iSubItem   int32
	state      uint32
	stateMask  uint32
	pszText    *uint16
	cchTextMax int32
	iImage     int32
	lParam     uintptr
}

type tcItemW struct {
	mask        uint32
	dwState     uint32
	dwStateMask uint32
	pszText     *uint16
	cchTextMax  int32
	iImage      int32
	lParam      uintptr
}

type gBitmapInfoHeader struct {
	biSize          uint32
	biWidth         int32
	biHeight        int32
	biPlanes        uint16
	biBitCount      uint16
	biCompression   uint32
	biSizeImage     uint32
	biXPelsPerMeter int32
	biYPelsPerMeter int32
	biClrUsed       uint32
	biClrImportant  uint32
}

type openFileNameW struct {
	lStructSize       uint32
	hwndOwner         syscall.Handle
	hInstance         syscall.Handle
	lpstrFilter       *uint16
	lpstrCustomFilter *uint16
	nMaxCustFilter    uint32
	nFilterIndex      uint32
	lpstrFile         *uint16
	nMaxFile          uint32
	lpstrFileTitle    *uint16
	nMaxFileTitle     uint32
	lpstrInitialDir   *uint16
	lpstrTitle        *uint16
	flags             uint32
	nFileOffset       uint16
	nFileExtension    uint16
	lpstrDefExt       *uint16
	lCustData         uintptr
	lpfnHook          uintptr
	lpTemplateName    *uint16
	pvReserved        unsafe.Pointer
	dwReserved        uint32
	flagsEx           uint32
}

type iconCacheEntry struct {
	bgra []byte
	w, h int
}

type guiAppState struct {
	hwnd         syscall.Handle
	hInst        syscall.Handle
	fontUI          syscall.Handle
	fontMono        syscall.Handle
	fontCellCompact syscall.Handle
	fontTitle       syscall.Handle
	fontKPI      syscall.Handle
	fontBold     syscall.Handle
	brushBg      syscall.Handle
	brushPanel   syscall.Handle
	brushBtn     syscall.Handle
	brushBtnDown syscall.Handle
	brushAccent  syscall.Handle
	brushBorder  syscall.Handle
	brushBlack   syscall.Handle
	brushEditor  syscall.Handle

	// Barra de menú superior oscura personalizada (sin HMENU blanco clásico)
	menuBtns    [8]syscall.Handle
	btnThemeCfg syscall.Handle
	openMenuBtn uint32 // ctlID del botón de menú desplegado (0 = ninguno)

	// Banda 1: barra "Vista"
	btn8Bit   syscall.Handle
	btn16Bit  syscall.Handle
	btn32Bit  syscall.Handle
	btnFloat  syscall.Handle
	btnLoHi   syscall.Handle
	btnHiLo   syscall.Handle
	btnHex    syscall.Handle
	btnDec    syscall.Handle
	btnSigned      syscall.Handle
	btnPhys        syscall.Handle
	btnDiffPct     syscall.Handle
	btnDiffDelta   syscall.Handle
	btnViewOrigTop syscall.Handle
	btnBin2D       syscall.Handle
	btnPrev3D      syscall.Handle

	// Banda 2: barra de herramientas con iconos reales embebidos
	btnAbrirA2L   syscall.Handle
	btnAbrirBin   syscall.Handle
	btnGuardar    syscall.Handle
	btnToggle2D3D syscall.Handle
	btnHexdump    syscall.Handle
	btnMapa2D     syscall.Handle
	btnGrafica2D  syscall.Handle
	btnSup3D      syscall.Handle
	btnVerificar syscall.Handle
	btnChecksums syscall.Handle
	btnQuickFix  syscall.Handle
	btnDTC       syscall.Handle
	btnModules   syscall.Handle
	btnCSV       syscall.Handle
	btnAI        syscall.Handle
	btnNeural    syscall.Handle

	// Panel izquierdo "Seleccion de mapas" (100% oscuro nativo: botones segmentados + BinolsListClass)
	lblPanelHdr    syscall.Handle
	btnListZoomOut syscall.Handle
	btnListZoomIn  syscall.Handle
	btnSesion      syscall.Handle
	btnFltTodos    syscall.Handle
	btnFltMapas    syscall.Handle
	btnFltVals     syscall.Handle
	btnFltCurvas   syscall.Handle
	btnFltModif    syscall.Handle
	btnFltMarc     syscall.Handle
	edtFiltro      syscall.Handle
	btnFiltroOff   syscall.Handle
	lvCaracts      syscall.Handle
	splitter       syscall.Handle

	// Barra de pestañas multiproyecto en ventana única (Bloque B)
	wsTabBar     syscall.Handle
	wsTabs       []*docSession
	wsActiveTab  int
	wsNextID     int
	wsTabHits    []wsTabHit
	wsAddRect    gRect
	wsHoverTab   int
	wsHoverClose int
	wsHoverAdd   bool
	wsScrollX    int32

	// Area derecha: pestanas oscuras owner-draw + barra inline contexto + edicion + visor + lienzo grafico nativo
	tabBtns      [8]syscall.Handle
	btnCtxVer      syscall.Handle
	btnCtxNewVer   syscall.Handle
	btnCtxCmp      syscall.Handle
	btnCtxViewOrig syscall.Handle
	lblCtxGoto     syscall.Handle
	edtCtxGoto     syscall.Handle
	btnCtxGoto     syscall.Handle
	cmpRefLabel    string
	viewOrigPreview bool
	pan3DStartX    int32
	pan3DStartY    int32
	lastCustomPct  float64

	// Panel izquierdo Pro: historial MRU de mapas recientes + zoom de fuente
	recentMapIdxs  []int
	recentChipHits []recentChipHit
	listZoomDelta  int
	fontListUI     syscall.Handle
	fontListMono   syscall.Handle

	// Welcome Hub interactivo (hit-testing y hover en canvas vacío)
	welcomeHits     []welcomeHitRect
	welcomeHoverIdx int

	// 2D Bin HD: slider interactivo de Zoom horizontal
	bin2DZoomTrackX1  int32
	bin2DZoomTrackX2  int32
	bin2DZoomTrackY1  int32
	bin2DZoomTrackY2  int32
	bin2DZoomDragging bool

	lblValor     syscall.Handle
	edtValor     syscall.Handle
	btnAplicar   syscall.Handle
	btnMasPct    syscall.Handle
	btnMenosPct  syscall.Handle
	btnRestaurar syscall.Handle
	lblSelInfo   syscall.Handle
	edtDetalle   syscall.Handle
	canvas       syscall.Handle
	statusBar    syscall.Handle
	hTooltip     syscall.Handle
	statusMsg    string

	iconos map[uint32]iconCacheEntry

	a2lPath     string
	a2l         *binols.A2l
	ecu         *binols.Ecu
	binPath     string
	img         *binols.MemoryImage
	imgOrig     []byte
	imgFmt      binols.Formato
	perfilECU   binols.PerfilECU
	proyecto    *binols.ProyectoBinols
	projPath    string
	dirty       bool
	viewBits      int
	viewBigEnd    bool
	viewDec       bool
	viewSigned    bool
	viewFloat     bool
	viewPhys      bool
	viewDiffMode  int // 0=Valores absolutos, 1=Diferencia %, 2=Diferencia Δ
	diffOffset    int64
	viewBin2D     bool
	viewTranspose bool
	showPreview3D bool
	bin2DOff      uint64
	bin2DSamples  int
	bin2DZoomY    int // Zoom vertical independiente 2D Bin HD (100..1000%, estilo WinOLS 5)
	displayOffset uint64
	pointerTable  binols.PointerTableInfo
	lastClipboard string
	bin2DSelValid bool
	bin2DSelStart uint64
	bin2DSelEnd   uint64
	bin2DDragging bool
	bin2DPlotL        int32
	bin2DPlotW        int32
	bin2DPlotT        int32
	bin2DPlotH        int32
	bin2DMiniY1       int32
	bin2DMiniY2       int32
	bin2DMiniDragging bool
	bin2DHoverOn      bool
	bin2DHoverAddr    uint64
	bin2DInspectValid bool
	bin2DInspectAddr  uint64
	bin2DAutoScale    bool
	listSortCol   int
	listSortDesc  bool
	vistaFiltro   int
	tabActiva   int // 0=Tabla 2D+Calor, 1=Grafica 2D, 2=Superficie 3D, 3=Hexdump, 4=Proyecto, 5=Verificacion, 6=Checksums, 7=QuickFix

	filtradas    []int
	listModCache map[int]bool
	listSelIdx   int
	listHoverIdx int
	listScroll   int
	selCharIdx   int
	selRow       int
	selCol       int
	selRowStart  int
	selColStart  int
	drag2D       bool

	gridOriginX      int32
	gridOriginY      int32
	gridCellW        int32
	gridCellH        int32
	gridRows         int
	gridCols         int
	gridTotalR       int
	gridTotalC       int
	gridRowOff       int
	gridColOff       int
	gridRowHdrLeft   int32
	gridColHdrTop    int32
	gridAxisXBandTop int32
	gridAxisXBandBot int32
	gridAxisYBandR   int32

	// Edición directa inline en celda / ejes de Tabla 2D (doble clic izquierdo)
	edtCellInline    syscall.Handle
	inlineCellActive bool
	inlineEditKind   int // 0=celda Z 2D, 1=eje X (cabecera col), 2=eje Y (cabecera fila), 3=celda/bloque Hexdump
	inlineEditIdx    int // índice del eje X/Y en el modelo (sin transponer)
	inlineCellRow    int
	inlineCellCol    int
	inlineBoxRect    gRect

	// Scrollbars oscuras interactivas (clic en pista + arrastre thumb) en Lista y Canvas
	listSBDragging bool
	listSBDragOff  int32
	vSBVisible     bool
	vSBRect        gRect
	vSBThumbY1     int32
	vSBThumbY2     int32
	vSBDragging    bool
	vSBDragOff     int32
	vSBTotal       int64
	vSBVis         int64
	vSBPos         int64
	hSBVisible     bool
	hSBRect        gRect
	hSBThumbX1     int32
	hSBThumbX2     int32
	hSBDragging    bool
	hSBDragOff     int32
	hSBTotal       int64
	hSBVis         int64
	hSBPos         int64
	dashContentH   int32

	rot3DYaw         float64
	rot3DPitch       float64
	rot3DVelYaw      float64
	rot3DVelPitch    float64
	drag3DLastMs     int64
	rot3DInertiaOn   bool
	pan3DX           float64
	pan3DY           float64
	zScale3D         float64
	mesh3DMode       int // 0=Sólido+Malla, 1=Solo Sólido, 2=Wireframe
	hideWorkshopBg3D bool
	pan3DDragging    bool
	pan3DLastX       int32
	pan3DLastY       int32
	canvasMemDC      uintptr
	canvasMemBmp     uintptr
	canvasOldBmp     uintptr
	canvasMemW       int32
	canvasMemH       int32
	drag3D           bool
	drag3DEdit       bool
	dragChart2D      bool
	dragChart2DRange bool
	dragChart2DBell  bool
	drag3DStartX     int32
	drag3DStartY     int32
	dragLastX        int32
	dragLastY        int32
	chart2DBuf       chart2DBuffer
	chart2DFocus     bool
	chart2DSpline    bool
	chart2DShowVals  bool
	chart2DZoomY     float64
	chart2DPlotL     int32
	chart2DPlotT     int32
	chart2DPlotW     int32
	chart2DPlotH     int32
	chart2DMinV      float64
	chart2DMaxV      float64
	chart2DHoverOn   bool
	chart2DHoverCol  int
	chart2DHoverX    int32
	chart2DHoverY    int32
	chart2DCols      int
	chart2DRows      int
	hover3DOn        bool
	hover3DRow       int
	hover3DCol       int
	last2DTab        int
	dragEditAddr     uint64
	dragEditAntes    []byte
	dragEditCells    []dragCellOrig
	dragEditStartY   int32
	dragEditStartRaw float64
	dragEditSpan     float64
	dragEditMoved    bool
	eng3D            engine3D
	useOpenGL3D   bool
	hexScrollOff  uint64
	hexCols       int // 0 = default (16/step); 1..32 = columnas personalizadas (W/M estilo WinOLS 5)
	hexPhaseOff   int // 0..rowBytes-1 desplazamiento de fase de inicio de fila (Ctrl+←/→)
	hexSelValid   bool
	hexSelStart   uint64
	hexSelEnd     uint64
	hexDragging   bool
	hexNibbleHas  bool
	hexNibbleHi   byte
	hexViewAddr   uint64
	hexViewRows     int
	hexViewStep     int
	hexViewCellW    int32
	hexViewRowH     int32
	hexMiniRect     gRect
	hexMiniDragging bool
	leftPanelW    int
	leftCollapsed bool
	dragSplit     bool
	explorerDock  DockZone
	diffDock      DockZone
	diffBottomH   int
	zoom2D        float64
	zoom3D        float64

	csMu            sync.Mutex
	csRunning       bool
	csFixRunning    bool
	csFixPatches    []editPatch
	csFixFixed      int
	csFixProfiles   int
	detMapsRunning  bool
	detMapsAuto     bool
	detMapsGen      uint64
	detMapsRes      *binols.Ecu
	detMapsBinName  string
	autoFixCSOnSave bool
	csText    string
	csStatus  string

	undoStack   []editOp
	redoStack   []editOp
	autoCloseMs int
	dashScroll  int32
	dash        dashData
	csPerfilesT []dashProfileStat
	csRowsT     []dashChecksumRow
	csMsT       int64
	csOKT       int
	csDiffT     int
	csExT       bool

	aiCfg         binols.AIConfig
	lastAITx      *binols.AIApplyTransaction
	neuralMu      sync.Mutex
	neuralEng     *binols.NeuralEngine
	activePackVer uint64

	// Etapa 4A: Panel Diferencias en vivo, selección condicional y repetir última edición (F9)
	diffPanel         syscall.Handle
	diffBtnClose      syscall.Handle
	diffEdtFrom       syscall.Handle
	diffEdtMax        syscall.Handle
	diffBtnApply      syscall.Handle
	diffBtnP1         syscall.Handle
	diffBtnM1         syscall.Handle
	diffBtnOrig       syscall.Handle
	diffBtnP100       syscall.Handle
	diffBtnM100       syscall.Handle
	diffPanelVisible  bool
	diffPanelFromAddr uint64
	diffPanelMaxRows  int
	diffPanelScroll   int
	diffPanelSel      int
	diffPanelHover    int
	diffEntries       []diffPanelEntry

	selMask        map[[2]int]bool
	lastEditOp     lastEditAction
	lastSmoothOpts smoothOptions
	lastInterpOpts interpOptions
	lastRoundOpts  roundLimitOptions

	// Etapa 4B: Tri-View sincronizado y Mapas Paralelos en vivo
	triViewActive       bool
	triView2DTop        bool
	triRectLeft         gRect
	triRectTopR         gRect
	triRectBotR         gRect
	triBtnToggleTop     gRect
	triBtnClose         gRect
	triDrag2D           bool
	triDrag3D           bool
	triLeftVSBVisible   bool
	triLeftVSBRect      gRect
	triLeftVSBThumbY1   int32
	triLeftVSBThumbY2   int32
	triLeftVSBPos       int64
	triLeftVSBVis       int64
	triLeftVSBTotal     int64
	triVSBTarget        int // 0=normal, 1=Tri-View Tabla 2D, 2=Tri-View Hexdump
	parallelSyncEnabled bool
	parallelSyncMode    int // 0 = Δ absoluto, 1 = % relativo
	parallelPropagating bool
	parallelMasterAddr  uint64
	parallelMasterSpan  uint64
	parallelMasterFmt   binols.ValueFormat
	parallelMasterBO    string
	parallelLinkedAddrs []uint64

	// Etapa 4C: Hexdump Pro, Leyenda 8 categorías, Bookmarks, Ir a, Importar similar, Propiedades proyecto y sub-barra contextual
	hexRelOrigin       uint64
	hexRelOriginActive bool
	hexJumpStack       []uint64
	hexCellBars        bool
	hexShowLegend      bool
	viewRowBar         bool
	bookmarks          []binols.ProyectoBookmark

	hexPillBar      gRect
	hexPillOrig     gRect
	hexPillPtr      gRect
	hexPillLeg      gRect
	hexPillPadZeros gRect
	hexPillRows     gRect
	hexPillColsDec      gRect
	hexPillColsInc      gRect
	hexPillFind         gRect
	hexPillBin2D        gRect
	hexPillMaps         gRect
	hexPillSelMode      gRect
	hexSelLinear        bool
	hexContextMapIdx    int
	hexHideMapHighlight bool
	hexSearchHlValid    bool
	hexSearchHlStart    uint64
	hexSearchHlEnd      uint64
	hexMapHitSpans      []hexMapLabelHit
	hdrPillProps        gRect
	hdrPillTriView      gRect
	pendingDropBinPath  string
	listFoldersMode     bool
	listCollapsedFolders map[string]bool
	listDisplayRows     []listDisplayRow
	listContextCharIdx  int
	drag3DBox           bool
	drag3DBoxStartX     int32
	drag3DBoxStartY     int32
	drag3DBoxCurX       int32
	drag3DBoxCurY       int32
	hdrPillDiffs    gRect

	// Fase 1: Autosave asíncrono 1.5 s (.bproj v2)
	autosave *binols.AutosaveDebouncer

	// Fase 5: Telemetría Datalogs, PullDetector, Live Cell Tracing 2D/3D y Absorción Neuronal
	datalogPrimary    *binols.Datalog
	datalogCompare    *binols.Datalog
	datalogCursorRow  int
	datalogViewStart  int
	datalogViewEnd    int
	datalogTraceOn    bool
	datalogLastNeural binols.NeuralTelemetryReport

	// Fase 6: AI 56-Tools, Traductor DAMOS 1-Clic y Biblioteca MinHash + Consenso LEGION -> LoRA
	damosCache         *binols.DAMOSTranslationCache
	damosTranslated    map[string]string
	damosDisplayMode   binols.DAMOSDisplayMode
	catalogIndex       *binols.LocalCatalogIndex
	lastConsensus      *binols.ConsensusMineReport
	aiPolicy           binols.AIAgentPolicy
	aiSessionPromptTok int
	aiSessionCompTok   int
}

var guiApp *guiAppState

func gRGB(r, g, b uint8) uintptr {
	return uintptr(uint32(r) | (uint32(g) << 8) | (uint32(b) << 16))
}

func utf16Ptr(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func setCtrlText(h syscall.Handle, s string) {
	if h == 0 {
		return
	}
	norm := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	fnSetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(utf16Ptr(norm))))
}

func getCtrlText(h syscall.Handle) string {
	if h == 0 {
		return ""
	}
	n, _, _ := fnGetWindowTextLenW.Call(uintptr(h))
	if n == 0 {
		return ""
	}
	buf := make([]uint16, n+2)
	fnGetWindowTextW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func makeFilterUTF16(pairs ...string) *uint16 {
	var u []uint16
	for _, s := range pairs {
		u = append(u, syscall.StringToUTF16(s)...)
	}
	u = append(u, 0)
	return &u[0]
}

func dialogAbrirArchivo(owner syscall.Handle, titulo string, filter *uint16) (string, bool) {
	buf := make([]uint16, 1024)
	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   owner,
		lpstrFilter: filter,
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  utf16Ptr(titulo),
		flags:       gOFNFileMustEx | gOFNPathMustEx,
	}
	r, _, _ := fnGetOpenFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func dialogGuardarArchivo(owner syscall.Handle, titulo, defecto string, filter *uint16) (string, bool) {
	buf := make([]uint16, 1024)
	if defecto != "" {
		copy(buf, syscall.StringToUTF16(defecto))
	}
	ofn := openFileNameW{
		lStructSize: uint32(unsafe.Sizeof(openFileNameW{})),
		hwndOwner:   owner,
		lpstrFilter: filter,
		lpstrFile:   &buf[0],
		nMaxFile:    uint32(len(buf)),
		lpstrTitle:  utf16Ptr(titulo),
		flags:       gOFNPathMustEx | gOFNOverwrite,
	}
	r, _, _ := fnGetSaveFileNameW.Call(uintptr(unsafe.Pointer(&ofn)))
	if r == 0 {
		return "", false
	}
	return syscall.UTF16ToString(buf), true
}

func (g *guiAppState) cargarIconosReales() {
	g.iconos = map[uint32]iconCacheEntry{}
	// PNG reales extraidos de WinOLS 5.87 y embebidos en binols/ui
	mapa := map[uint32]string{
		idMenuAbrirA2L:   "17056__0x0407.png",
		idMenuAbrirBin:   "17056__0x0407.png",
		idMenuGuardarBin: "17078__0x0407.png",
		idMenuHexdump:    "17104__0x0407.png",
		idMenuMapa2D:     "17064__0x0407.png",
		idMenuChecksums:  "17075__0x0407.png",
		idMenuQuickFix:   "17087__0x0407.png",
	}
	for id, name := range mapa {
		im, err := ui.LoadEmbeddedPNG(name)
		if err != nil || im == nil {
			continue
		}
		b := im.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			continue
		}
		bgra := make([]byte, w*h*4)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, gr, bl, a := im.At(b.Min.X+x, b.Min.Y+y).RGBA()
				// Componer alpha sobre fondo oscuro Precision Telemetry (#26262C)
				al := float64(a>>8) / 255.0
				rr := uint8(float64(r>>8)*al + 0x26*(1-al))
				gg := uint8(float64(gr>>8)*al + 0x26*(1-al))
				bb := uint8(float64(bl>>8)*al + 0x2C*(1-al))
				dst := (y*w + x) * 4
				bgra[dst+0] = bb
				bgra[dst+1] = gg
				bgra[dst+2] = rr
				bgra[dst+3] = 255
			}
		}
		g.iconos[id] = iconCacheEntry{bgra: bgra, w: w, h: h}
	}
}

func (g *guiAppState) botonActivo(id uint32) bool {
	switch id {
	case idMenuBit8:
		return g.viewBits == 8 && !g.viewFloat
	case idMenuBit16:
		return g.viewBits == 16 && !g.viewFloat
	case idMenuBit32:
		return g.viewBits == 32 && !g.viewFloat
	case idMenuFloat:
		return g.viewFloat
	case idMenuLoHi:
		return !g.viewBigEnd
	case idMenuHiLo:
		return g.viewBigEnd
	case idMenuBaseHex:
		return !g.viewDec
	case idMenuBaseDec:
		return g.viewDec
	case idMenuSigned:
		return g.viewSigned
	case idMenuRawPhys:
		return g.viewPhys
	case idMenuViewPct:
		return g.viewDiffMode == 1
	case idMenuViewDelta:
		return g.viewDiffMode == 2
	case idCtxBtnViewOrig:
		return g.viewOrigPreview
	case idMenuToggle2D3D:
		return g.tabActiva == 2
	case idMenuBin2D:
		return g.viewBin2D && g.tabActiva == 1
	case idMenuPrev3D:
		return g.showPreview3D && g.tabActiva == 1
	case idMenuMapa2D:
		return g.tabActiva == 0
	case idMenuGrafica2D:
		return g.tabActiva == 1
	case idMenuSup3D:
		return g.tabActiva == 2
	case idMenuHexdump:
		return g.tabActiva == 3
	case idMenuVerificar:
		return g.tabActiva == 5
	case idMenuChecksums:
		return g.tabActiva == 6
	case idMenuQuickFix:
		return g.tabActiva == 7
	}
	return false
}

func (g *guiAppState) pintarBotonOwnerDraw(dis *drawItemStruct) {
	bg := g.brushBtn
	if (dis.itemState & gODSSelected) != 0 {
		bg = g.brushBtnDown
	} else if g.botonActivo(dis.ctlID) {
		bg = g.brushAccent
	}
	fnFillRect.Call(uintptr(dis.hDC), uintptr(unsafe.Pointer(&dis.rcItem)), uintptr(bg))
	fnFrameRect.Call(uintptr(dis.hDC), uintptr(unsafe.Pointer(&dis.rcItem)), uintptr(g.brushBorder))

	txtRect := dis.rcItem
	if ic, ok := g.iconos[dis.ctlID]; ok && len(ic.bgra) > 0 {
		ih := 15
		iy := int(dis.rcItem.Top) + (int(dis.rcItem.Bottom-dis.rcItem.Top)-ih)/2
		ix := int(dis.rcItem.Left) + 5
		bih := gBitmapInfoHeader{
			biSize:     uint32(unsafe.Sizeof(gBitmapInfoHeader{})),
			biWidth:    int32(ic.w),
			biHeight:   -int32(ic.h),
			biPlanes:   1,
			biBitCount: 32,
		}
		fnStretchDIBits.Call(
			uintptr(dis.hDC),
			uintptr(ix), uintptr(iy), uintptr(ih), uintptr(ih),
			0, 0, uintptr(ic.w), uintptr(ic.h),
			uintptr(unsafe.Pointer(&ic.bgra[0])),
			uintptr(unsafe.Pointer(&bih)),
			gDIBRGBColors, gSRCCOPY,
		)
		txtRect.Left += int32(ih + 9)
	}

	txt := getCtrlText(dis.hwndItem)
	fnSetBkMode.Call(uintptr(dis.hDC), gTransparent)
	fnSetTextColor.Call(uintptr(dis.hDC), gRGB(0xEC, 0xEE, 0xF1))
	fnSelectObject.Call(uintptr(dis.hDC), uintptr(g.fontUI))
	flags := uint32(gDTVCenter | gDTSingleLine | gDTCenter | 0x00008000) // DT_END_ELLIPSIS
	if _, hasIcon := g.iconos[dis.ctlID]; hasIcon {
		flags = gDTVCenter | gDTSingleLine | gDTLeft | 0x00008000
	} else {
		txtRect.Left += 3
		txtRect.Right -= 3
	}
	fnDrawTextW.Call(uintptr(dis.hDC), uintptr(unsafe.Pointer(utf16Ptr(txt))), ^uintptr(0), uintptr(unsafe.Pointer(&txtRect)), uintptr(flags))
}

func (g *guiAppState) crearMenuNativo() syscall.Handle {
	hBar, _, _ := fnCreateMenu.Call()

	hProy, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hProy, gMFString, idMenuAbrirA2L, uintptr(unsafe.Pointer(utf16Ptr("&Abrir archivo A2L..."))))
	fnAppendMenuW.Call(hProy, gMFString, idMenuAbrirBin, uintptr(unsafe.Pointer(utf16Ptr("Abrir &Binario (.bin / .hex / .s19)..."))))
	fnAppendMenuW.Call(hProy, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hProy, gMFString, idMenuGuardarBin, uintptr(unsafe.Pointer(utf16Ptr("&Guardar binario (con copia .bak)"))))
	fnAppendMenuW.Call(hProy, gMFString, idMenuExportCSV, uintptr(unsafe.Pointer(utf16Ptr("&Exportar lista de mapas a CSV..."))))
	fnAppendMenuW.Call(hProy, gMFString, idMenuSegmentos, uintptr(unsafe.Pointer(utf16Ptr("&Propiedades del proyecto y segmentos"))))
	fnAppendMenuW.Call(hProy, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hProy, gMFString, idMenuSalir, uintptr(unsafe.Pointer(utf16Ptr("&Salir"))))

	hEdit, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hEdit, gMFString, idMenuDeshacer, uintptr(unsafe.Pointer(utf16Ptr("&Deshacer\tCtrl+Z"))))
	fnAppendMenuW.Call(hEdit, gMFString, idMenuRehacer, uintptr(unsafe.Pointer(utf16Ptr("Re&hacer\tCtrl+Y"))))
	fnAppendMenuW.Call(hEdit, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hEdit, gMFString, idMenuAplicarVal, uintptr(unsafe.Pointer(utf16Ptr("&Aplicar valor editado\tEnter"))))
	fnAppendMenuW.Call(hEdit, gMFString, idMenuRestaurar, uintptr(unsafe.Pointer(utf16Ptr("&Restaurar valor original"))))
	fnAppendMenuW.Call(hEdit, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hEdit, gMFString, idMenuVerDiff, uintptr(unsafe.Pointer(utf16Ptr("&Ver diferencias (Original vs Modificado)"))))
	fnAppendMenuW.Call(hEdit, gMFString, idMenuChecksums, uintptr(unsafe.Pointer(utf16Ptr("Escanear &checksums"))))
	fnAppendMenuW.Call(hEdit, gMFString, idMenuFixChecksums, uintptr(unsafe.Pointer(utf16Ptr("Recalcular checksums [&DIFF]"))))
	fnAppendMenuW.Call(hEdit, gMFString, idMenuQuickFix, uintptr(unsafe.Pointer(utf16Ptr("Ejecutar &QuickFix"))))

	hVista, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hVista, gMFString, idMenuMapa2D, uintptr(unsafe.Pointer(utf16Ptr("Vista de &Tabla 2D + Mapa de calor"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuGrafica2D, uintptr(unsafe.Pointer(utf16Ptr(tr("tab_g2d", "Gráfica 2D")))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuSup3D, uintptr(unsafe.Pointer(utf16Ptr("Superficie &3D interactiva"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuHexdump, uintptr(unsafe.Pointer(utf16Ptr("Volcado &Hexadecimal (Hexdump)"))))
	fnAppendMenuW.Call(hVista, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hVista, gMFString, idMenuBit8, uintptr(unsafe.Pointer(utf16Ptr("Formato &8 bits"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuBit16, uintptr(unsafe.Pointer(utf16Ptr("Formato &16 bits"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuBit32, uintptr(unsafe.Pointer(utf16Ptr("Formato &32 bits"))))
	fnAppendMenuW.Call(hVista, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hVista, gMFString, idMenuLoHi, uintptr(unsafe.Pointer(utf16Ptr("Orden &LoHi (Little Endian)"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuHiLo, uintptr(unsafe.Pointer(utf16Ptr("Orden &HiLo (Big Endian)"))))
	fnAppendMenuW.Call(hVista, gMFSeparator, 0, 0)
	fnAppendMenuW.Call(hVista, gMFString, idMenuBaseHex, uintptr(unsafe.Pointer(utf16Ptr("Base &Hexadecimal (FF)"))))
	fnAppendMenuW.Call(hVista, gMFString, idMenuBaseDec, uintptr(unsafe.Pointer(utf16Ptr("Base &Decimal (255)"))))

	hHw, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hHw, gMFString, idMenuHwInfo, uintptr(unsafe.Pointer(utf16Ptr("&Estado de hardware (modo offline)"))))

	hVar, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hVar, gMFString, idMenuVerificar, uintptr(unsafe.Pointer(utf16Ptr("&Verificar calibracion (A2L + Binario)"))))
	fnAppendMenuW.Call(hVar, gMFString, idMenuLimpiarFlt, uintptr(unsafe.Pointer(utf16Ptr("&Limpiar filtro de busqueda"))))

	hVent, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hVent, gMFString, idMenuSegmentos, uintptr(unsafe.Pointer(utf16Ptr("&Resumen de proyecto"))))
	fnAppendMenuW.Call(hVent, gMFString, idMenuHexdump, uintptr(unsafe.Pointer(utf16Ptr("&Ventana Hexdump"))))
	fnAppendMenuW.Call(hVent, gMFString, idMenuMapa2D, uintptr(unsafe.Pointer(utf16Ptr("Ventana &Tabla 2D"))))

	hAyu, _, _ := fnCreatePopupMenu.Call()
	fnAppendMenuW.Call(hAyu, gMFString, idMenuAyuda, uintptr(unsafe.Pointer(utf16Ptr("&Guia rapida"))))
	fnAppendMenuW.Call(hAyu, gMFString, idMenuAcercaDe, uintptr(unsafe.Pointer(utf16Ptr("&Acerca de Binols 7.3.2"))))

	fnAppendMenuW.Call(hBar, gMFPopup, hProy, uintptr(unsafe.Pointer(utf16Ptr("&Proyecto"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hEdit, uintptr(unsafe.Pointer(utf16Ptr("&Editar"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hHw, uintptr(unsafe.Pointer(utf16Ptr("&Hardware"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hVista, uintptr(unsafe.Pointer(utf16Ptr("&Vista"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hVar, uintptr(unsafe.Pointer(utf16Ptr("V&arios"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hVent, uintptr(unsafe.Pointer(utf16Ptr("Ve&ntana"))))
	fnAppendMenuW.Call(hBar, gMFPopup, hAyu, uintptr(unsafe.Pointer(utf16Ptr("&?"))))
	return syscall.Handle(hBar)
}

func (g *guiAppState) mkCtrl(exStyle uint32, cls, txt string, style uint32, id uintptr, font syscall.Handle) syscall.Handle {
	hw, _, _ := fnCreateWindowExW.Call(
		uintptr(exStyle),
		uintptr(unsafe.Pointer(utf16Ptr(cls))),
		uintptr(unsafe.Pointer(utf16Ptr(txt))),
		uintptr(style),
		0, 0, 100, 24,
		uintptr(g.hwnd), id, uintptr(g.hInst), 0,
	)
	if hw != 0 && font != 0 {
		fnSendMessageW.Call(hw, gWMSetFont, uintptr(font), 1)
	}
	if hw != 0 && (style&(gWSVScroll|gWSHScroll)) != 0 {
		aplicarScrollbarOscuraWin32(syscall.Handle(hw))
	}
	return syscall.Handle(hw)
}

func (g *guiAppState) crearControles() {
	g.crearBarraMenuOscura()
	btnStyle := uint32(gWSChild | gWSVisible | gWSTabStop | gBSOwnerDraw)
	// Banda 1: Vista
	g.btn8Bit = g.mkCtrl(0, "BUTTON", "8", btnStyle, idMenuBit8, g.fontUI)
	g.btn16Bit = g.mkCtrl(0, "BUTTON", "16", btnStyle, idMenuBit16, g.fontUI)
	g.btn32Bit = g.mkCtrl(0, "BUTTON", "32", btnStyle, idMenuBit32, g.fontUI)
	g.btnFloat = g.mkCtrl(0, "BUTTON", "Fl.", btnStyle, idMenuFloat, g.fontUI)
	g.btnLoHi = g.mkCtrl(0, "BUTTON", "LoHi", btnStyle, idMenuLoHi, g.fontUI)
	g.btnHiLo = g.mkCtrl(0, "BUTTON", "HiLo", btnStyle, idMenuHiLo, g.fontUI)
	g.btnHex = g.mkCtrl(0, "BUTTON", "FF", btnStyle, idMenuBaseHex, g.fontUI)
	g.btnDec = g.mkCtrl(0, "BUTTON", "255", btnStyle, idMenuBaseDec, g.fontUI)
	g.btnSigned = g.mkCtrl(0, "BUTTON", "+/-", btnStyle, idMenuSigned, g.fontUI)
	g.btnPhys = g.mkCtrl(0, "BUTTON", "Phys", btnStyle, idMenuRawPhys, g.fontUI)
	g.btnDiffPct = g.mkCtrl(0, "BUTTON", "%", btnStyle, idMenuViewPct, g.fontUI)
	g.btnDiffDelta = g.mkCtrl(0, "BUTTON", "Δ", btnStyle, idMenuViewDelta, g.fontUI)
	g.btnViewOrigTop = g.mkCtrl(0, "BUTTON", "Orig", btnStyle, idCtxBtnViewOrig, g.fontUI)
	g.btnBin2D = g.mkCtrl(0, "BUTTON", "2D Bin", btnStyle, idMenuBin2D, g.fontUI)
	g.btnPrev3D = g.mkCtrl(0, "BUTTON", "Prev 3D", btnStyle, idMenuPrev3D, g.fontUI)

	// Banda 2: Acciones con iconos reales embebidos (con botón único 2D ⇄ 3D sin duplicar las pestañas de abajo)
	g.btnAbrirA2L = g.mkCtrl(0, "BUTTON", tr("open_a2l", "Abrir A2L"), btnStyle, idMenuAbrirA2L, g.fontUI)
	g.btnAbrirBin = g.mkCtrl(0, "BUTTON", tr("open_bin", "Abrir Bin"), btnStyle, idMenuAbrirBin, g.fontUI)
	g.btnGuardar = g.mkCtrl(0, "BUTTON", tr("save", "Guardar"), btnStyle, idMenuGuardarBin, g.fontUI)
	g.btnToggle2D3D = g.mkCtrl(0, "BUTTON", "2D ⇄ 3D", btnStyle, idMenuToggle2D3D, g.fontUI)
	g.btnVerificar = g.mkCtrl(0, "BUTTON", tr("tab_ver", "Verificar"), btnStyle, idMenuVerificar, g.fontUI)
	g.btnChecksums = g.mkCtrl(0, "BUTTON", tr("tab_cs", "Checksums"), btnStyle, idMenuChecksums, g.fontUI)
	g.btnQuickFix = g.mkCtrl(0, "BUTTON", tr("tab_qf", "QuickFix"), btnStyle, idMenuQuickFix, g.fontUI)
	g.btnDTC = g.mkCtrl(0, "BUTTON", tr("tb_dtc", "DTC Off"), btnStyle, idMenuDTCManager, g.fontUI)
	g.btnModules = g.mkCtrl(0, "BUTTON", tr("tb_modules", "Módulos OFF"), btnStyle, idMenuRecipesHub, g.fontUI)
	g.btnCSV = g.mkCtrl(0, "BUTTON", "CSV", btnStyle, idMenuExportCSV, g.fontUI)
	g.btnAI = g.mkCtrl(0, "BUTTON", tr("tb_ai", "Asistente IA"), btnStyle, idMenuAIAssistant, g.fontUI)
	g.btnNeural = g.mkCtrl(0, "BUTTON", tr("tb_neural", "Motor Neuronal"), btnStyle, idMenuNeuralPacks, g.fontUI)

	// Panel explorador acoplable (arrastrable Izquierda <-> Derecha)
	registerDockClasses(g.hInst)
	g.explorerDock = DockLeft
	g.diffDock = DockRight
	g.diffBottomH = defaultDiffBottomH
	g.lblPanelHdr = g.mkCtrl(0, "BinolsDockHeaderClass", tr("map_sel", "Selección de mapas"), gWSChild|gWSVisible, idCtrlLblPanel, g.fontBold)
	g.btnSesion = g.mkCtrl(0, "BUTTON", tr("session", "Sesión")+": Default", btnStyle, idCtrlBtnSesion, g.fontUI)
	g.btnFltTodos = g.mkCtrl(0, "BUTTON", tr("all", "Todos"), btnStyle, idFiltroTodos, g.fontUI)
	g.btnFltMapas = g.mkCtrl(0, "BUTTON", tr("maps", "Mapas 2D/3D"), btnStyle, idFiltroMapas, g.fontUI)
	g.btnFltVals = g.mkCtrl(0, "BUTTON", tr("values", "Valores"), btnStyle, idFiltroVals, g.fontUI)

	g.edtFiltro = g.mkCtrl(0, "EDIT", "", gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll, idCtrlFiltro, g.fontUI)
	g.btnFiltroOff = g.mkCtrl(0, "BUTTON", tr("clear", "Limpiar"), btnStyle, idMenuLimpiarFlt, g.fontUI)

	g.lvCaracts = g.mkCtrl(0, "BinolsListClass", "", gWSChild|gWSVisible|gWSTabStop, idCtrlLista, g.fontMono)
	g.splitter = g.mkCtrl(0, "BinolsSplitterClass", "", gWSChild|gWSVisible, idCtrlSplitter, 0)

	// Area derecha: pestanas oscuras owner-draw + barra de edicion + lienzo grafico + visor texto
	tabTitulos := [8]string{
		tr("tab_2d", "Tabla 2D"), tr("tab_g2d", "Gráfica 2D"), tr("tab_3d", "Vista 3D"), tr("tab_hex", "Hexdump"),
		tr("tab_proj", "Proyecto"), tr("tab_ver", "Verificar"), tr("tab_cs", "Checksums"), tr("tab_qf", "QuickFix"),
	}
	for i, t := range tabTitulos {
		g.tabBtns[i] = g.mkCtrl(0, "BUTTON", t, btnStyle, uintptr(idTabBase+i), g.fontUI)
	}
	g.tabActiva = 4

	g.lblValor = g.mkCtrl(0, "STATIC", tr("cell_val", "Valor celda:"), gWSChild|gWSVisible|gSSLeft, idCtrlLblValor, g.fontUI)
	g.edtValor = g.mkCtrl(0, "EDIT", "", gWSChild|gWSVisible|gWSTabStop|gWSBorder|gESAutoHScroll, idCtrlValorEdit, g.fontMono)
	g.btnAplicar = g.mkCtrl(0, "BUTTON", tr("apply", "Aplicar"), btnStyle, idMenuAplicarVal, g.fontUI)
	g.btnMasPct = g.mkCtrl(0, "BUTTON", "+1%", btnStyle, idMenuMasPct, g.fontUI)
	g.btnMenosPct = g.mkCtrl(0, "BUTTON", "-1%", btnStyle, idMenuMenosPct, g.fontUI)
	g.btnRestaurar = g.mkCtrl(0, "BUTTON", "Orig", btnStyle, idMenuRestaurar, g.fontUI)
	g.lblSelInfo = g.mkCtrl(0, "STATIC", "", gWSChild|gWSVisible|gSSLeft, idCtrlLblSelInfo, g.fontMono)
	g.edtDetalle = g.mkCtrl(0, "EDIT", "", gWSChild|gWSTabStop|gWSBorder|gWSVScroll|gWSHScroll|gESMultiline|gESAutoVScroll|gESAutoHScroll|gESReadOnly, idCtrlDetalle, g.fontMono)
	g.canvas = g.mkCtrl(0, "BinolsCanvasClass", "", gWSChild|gWSVisible|gWSTabStop|gWSClipChildren, idCtrlCanvas, 0)
	if g.canvas != 0 {
		hc, _, _ := fnCreateWindowExW.Call(
			0,
			uintptr(unsafe.Pointer(utf16Ptr("EDIT"))),
			uintptr(unsafe.Pointer(utf16Ptr(""))),
			uintptr(gWSChild|gESCenter|gESAutoHScroll),
			0, 0, 60, 18,
			uintptr(g.canvas), idCtrlCellInline, uintptr(g.hInst), 0,
		)
		if hc != 0 {
			g.edtCellInline = syscall.Handle(hc)
			fnSendMessageW.Call(hc, gWMSetFont, uintptr(g.fontUI), 1)
		}
	}

	g.statusMsg = tr("ready", "Listo — Ctrl+O: Abrir A2L | Ctrl+B: Abrir Bin | Ctrl+F: Buscar")
	g.statusBar = g.mkCtrl(0, "BinolsStatusClass", "", gWSChild|gWSVisible, idCtrlEstado, g.fontUI)
	g.crearBarraPestanasProyecto()
	g.crearBarraContextoInline()
	g.crearControlesPanelDiferencias()
	g.crearTooltips()
}

func (g *guiAppState) layout() {
	if g.inlineCellActive {
		g.cancelarEdicionCeldaInline()
	}
	var rc gRect
	fnGetClientRect.Call(uintptr(g.hwnd), uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w < 420 || h < 280 {
		return
	}
	pad := 6
	mh := uiMenuBarH()
	b1H := uiPx(28)
	b2H := uiPx(32)
	wsH := uiWsTabBarH()

	g.posicionarBarraMenuOscura(w)

	// Banda 1: Formato agrupado (Bits | Endian | Base) escalada dinámicamente para 0 recortes en HiDPI
	type band1Item struct {
		h   syscall.Handle
		w   int
		gap int
	}
	band1 := []band1Item{
		{g.btn8Bit, uiPx(40), 4}, {g.btn16Bit, uiPx(42), 4}, {g.btn32Bit, uiPx(42), 4}, {g.btnFloat, uiPx(44), uiPx(10)},
		{g.btnLoHi, uiPx(56), 4}, {g.btnHiLo, uiPx(56), uiPx(10)},
		{g.btnHex, uiPx(44), 4}, {g.btnDec, uiPx(48), 4}, {g.btnSigned, uiPx(48), uiPx(10)},
		{g.btnPhys, uiPx(58), 4}, {g.btnDiffPct, uiPx(40), 4}, {g.btnDiffDelta, uiPx(40), 4}, {g.btnViewOrigTop, uiPx(52), uiPx(10)},
		{g.btnBin2D, uiPx(74), 4}, {g.btnPrev3D, uiPx(82), 4},
	}
	b1TotalW, b1Gaps := 0, 0
	for i := range band1 {
		b1TotalW += band1[i].w
		if i < len(band1)-1 {
			b1Gaps += band1[i].gap
		}
	}
	b1Avail := w - pad*2
	if b1TotalW+b1Gaps > b1Avail && b1Avail > 200 {
		for i := range band1 {
			if band1[i].gap > 2 {
				band1[i].gap = 2
			}
		}
		b1Gaps = 2 * (len(band1) - 1)
		b1Budget := b1Avail - b1Gaps
		if b1TotalW > b1Budget && b1Budget > 0 {
			for i := range band1 {
				nw := (band1[i].w * b1Budget) / b1TotalW
				if nw < 28 {
					nw = 28
				}
				band1[i].w = nw
			}
		}
	}
	bx := pad
	b1Y := mh + uiPx(4)
	for _, b := range band1 {
		fnMoveWindow.Call(uintptr(b.h), uintptr(bx), uintptr(b1Y), uintptr(b.w), uintptr(b1H), 1)
		bx += b.w + b.gap
	}

	// Banda 2: Acciones agrupadas con ancho medido dinámicamente (Archivo | Vistas | Análisis | CSV | IA | Neural)
	// para que los 15 botones quepan íntegros sin desbordar ni recortar en los 36 idiomas ni en HiDPI.
	type band2Item struct {
		h   syscall.Handle
		gap int
		w   int
	}
	band2 := []band2Item{
		{g.btnAbrirA2L, 3, 0}, {g.btnAbrirBin, 3, 0}, {g.btnGuardar, 7, 0},
		{g.btnToggle2D3D, 7, 0},
		{g.btnVerificar, 3, 0}, {g.btnChecksums, 3, 0}, {g.btnQuickFix, 3, 0}, {g.btnDTC, 3, 0}, {g.btnModules, 7, 0}, {g.btnCSV, 7, 0},
		{g.btnAI, 3, 0}, {g.btnNeural, 0, 0},
	}
	hdcB2, _, _ := fnMenuGetDC.Call(uintptr(g.hwnd))
	var oldFontB2 uintptr
	if hdcB2 != 0 && g.fontUI != 0 {
		oldFontB2, _, _ = fnSelectObject.Call(hdcB2, uintptr(g.fontUI))
	}
	totalW := 0
	totalGaps := 0
	for i := range band2 {
		txt := getCtrlText(band2[i].h)
		tw := len(txt) * uiPx(7)
		if hdcB2 != 0 && txt != "" {
			u16, err := syscall.UTF16FromString(txt)
			if err == nil && len(u16) > 1 {
				var sz gSize
				fnGetTextExtentPoint32.Call(hdcB2, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
				if int(sz.CX) > 0 {
					tw = int(sz.CX)
				}
			}
		}
		padIcon := uiPx(52)
		if padIcon < 52 {
			padIcon = 52
		}
		bw := tw + padIcon // icono + separación + holgura DPI/auditor exacta
		if bw < uiPx(66) {
			bw = uiPx(66)
		}
		band2[i].w = bw
		totalW += bw
		totalGaps += band2[i].gap
	}
	if hdcB2 != 0 {
		if oldFontB2 != 0 {
			fnSelectObject.Call(hdcB2, oldFontB2)
		}
		fnMenuReleaseDC.Call(uintptr(g.hwnd), hdcB2)
	}
	availW := w - pad*2
	if totalW+totalGaps > availW && availW > 200 {
		for i := range band2 {
			if band2[i].gap > 2 {
				band2[i].gap = 2
			}
		}
	}
	bx = pad
	b2Y := b1Y + b1H + uiPx(4)
	for _, b := range band2 {
		if bx+b.w <= w-pad {
			fnShowWindow.Call(uintptr(b.h), gSWShow)
			fnMoveWindow.Call(uintptr(b.h), uintptr(bx), uintptr(b2Y), uintptr(b.w), uintptr(b2H), 1)
			bx += b.w + b.gap
		} else {
			// Ocultar botones excedentes limpiamente en anchos estrechos / 200% DPI (accesibles en menús y Ctrl+K)
			fnShowWindow.Call(uintptr(b.h), gSWHide)
		}
	}

	// Barra de pestañas multiproyecto
	wsTabY := b2Y + b2H + uiPx(3)
	if g.wsTabBar != 0 {
		fnMoveWindow.Call(uintptr(g.wsTabBar), 0, uintptr(wsTabY), uintptr(w), uintptr(wsH), 1)
	}

	bodyY := wsTabY + wsH + uiPx(3)
	statusH := uiPx(28)
	bodyH := h - bodyY - statusH - 4
	if bodyH < 120 {
		bodyH = 120
	}

	leftCtrls := []syscall.Handle{g.lblPanelHdr, g.btnListZoomOut, g.btnListZoomIn, g.btnSesion, g.btnFltTodos, g.btnFltMapas, g.btnFltCurvas, g.btnFltVals, g.btnFltModif, g.btnFltMarc, g.edtFiltro, g.btnFiltroOff, g.lvCaracts}
	leftW := g.leftPanelW
	if leftW < minLeftPanelW {
		leftW = defaultLeftW
	}
	maxLeft := w - minRightPanelW - splitterW - 18
	if maxLeft < minLeftPanelW {
		maxLeft = minLeftPanelW
	}
	if leftW > maxLeft {
		leftW = maxLeft
	}
	dk := computeWorkspaceDockRects(
		w, bodyY, bodyH, pad, splitterW,
		g.explorerDock, leftW, g.leftCollapsed,
		g.diffDock, g.diffPanelVisible, g.diffBottomH,
	)
	if g.leftCollapsed || dk.expW <= 0 {
		for _, hc := range leftCtrls {
			fnShowWindow.Call(uintptr(hc), gSWHide)
		}
		fnMoveWindow.Call(uintptr(g.splitter), uintptr(dk.splitX), uintptr(dk.splitY), uintptr(dk.splitW), uintptr(dk.splitH), 1)
	} else {
		ex := dk.expX
		ew := dk.expW
		for _, hc := range leftCtrls {
			fnShowWindow.Call(uintptr(hc), gSWShow)
		}
		hdrH := uiPx(20)
		zmW := uiPx(22)
		sesH := uiPx(28)
		fltH := uiPx(24)
		edtH := uiPx(26)
		yCur := bodyY
		fnMoveWindow.Call(uintptr(g.lblPanelHdr), uintptr(ex), uintptr(yCur), uintptr(ew-zmW*2-6), uintptr(hdrH), 1)
		fnMoveWindow.Call(uintptr(g.btnListZoomOut), uintptr(ex+ew-zmW*2-2), uintptr(yCur), uintptr(zmW), uintptr(hdrH), 1)
		fnMoveWindow.Call(uintptr(g.btnListZoomIn), uintptr(ex+ew-zmW), uintptr(yCur), uintptr(zmW), uintptr(hdrH), 1)
		yCur += hdrH + 2
		fnMoveWindow.Call(uintptr(g.btnSesion), uintptr(ex), uintptr(yCur), uintptr(ew), uintptr(sesH), 1)
		yCur += sesH + 4
		segAvail := ew - 6
		w1 := segAvail * 24 / 100
		w2 := segAvail * 42 / 100
		w3 := segAvail - w1 - w2
		fnMoveWindow.Call(uintptr(g.btnFltTodos), uintptr(ex), uintptr(yCur), uintptr(w1), uintptr(fltH), 1)
		fnMoveWindow.Call(uintptr(g.btnFltMapas), uintptr(ex+w1+3), uintptr(yCur), uintptr(w2), uintptr(fltH), 1)
		fnMoveWindow.Call(uintptr(g.btnFltCurvas), uintptr(ex+w1+w2+6), uintptr(yCur), uintptr(w3), uintptr(fltH), 1)
		yCur += fltH + 4
		w4 := segAvail * 30 / 100
		w5 := segAvail * 37 / 100
		w6 := segAvail - w4 - w5
		fnMoveWindow.Call(uintptr(g.btnFltVals), uintptr(ex), uintptr(yCur), uintptr(w4), uintptr(fltH), 1)
		fnMoveWindow.Call(uintptr(g.btnFltModif), uintptr(ex+w4+3), uintptr(yCur), uintptr(w5), uintptr(fltH), 1)
		fnMoveWindow.Call(uintptr(g.btnFltMarc), uintptr(ex+w4+w5+6), uintptr(yCur), uintptr(w6), uintptr(fltH), 1)
		yCur += fltH + 4
		clrW := uiPx(76)
		if ew < uiPx(250) {
			clrW = uiPx(64)
		}
		fnMoveWindow.Call(uintptr(g.edtFiltro), uintptr(ex), uintptr(yCur), uintptr(ew-clrW-4), uintptr(edtH), 1)
		fnMoveWindow.Call(uintptr(g.btnFiltroOff), uintptr(ex+ew-clrW), uintptr(yCur), uintptr(clrW), uintptr(edtH), 1)
		yCur += edtH + 4
		listH := bodyH - (yCur - bodyY)
		if listH < 40 {
			listH = 40
		}
		fnMoveWindow.Call(uintptr(g.lvCaracts), uintptr(ex), uintptr(yCur), uintptr(ew), uintptr(listH), 1)
		fnMoveWindow.Call(uintptr(g.splitter), uintptr(dk.splitX), uintptr(dk.splitY), uintptr(dk.splitW), uintptr(dk.splitH), 1)
	}

	rightX := dk.mainX
	rightW := dk.mainW
	mainH := dk.mainH
	diffW := dk.diffW
	// Fila de 8 pestañas oscuras proporcionales al ancho real del texto (cero solapamiento ni recorte de Checksums/Gráfica 2D)
	var tabWeights [8]int
	totalTabW := 0
	hdcTabs, _, _ := fnMenuGetDC.Call(uintptr(g.hwnd))
	var oldFontTabs uintptr
	if hdcTabs != 0 && g.fontUI != 0 {
		oldFontTabs, _, _ = fnSelectObject.Call(hdcTabs, uintptr(g.fontUI))
	}
	for i := 0; i < 8; i++ {
		txt := getCtrlText(g.tabBtns[i])
		wEst := len(txt)*8 + 14
		if hdcTabs != 0 && txt != "" {
			if u16, err := syscall.UTF16FromString(txt); err == nil && len(u16) > 1 {
				var sz gSize
				fnGetTextExtentPoint32.Call(hdcTabs, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)-1), uintptr(unsafe.Pointer(&sz)))
				if int(sz.CX) > 0 {
					wEst = int(sz.CX) + 14
				}
			}
		}
		if wEst < 42 {
			wEst = 42
		}
		tabWeights[i] = wEst
		totalTabW += wEst
	}
	if hdcTabs != 0 {
		if oldFontTabs != 0 {
			fnSelectObject.Call(hdcTabs, oldFontTabs)
		}
		fnMenuReleaseDC.Call(uintptr(g.hwnd), hdcTabs)
	}
	accW := 0
	for i := 0; i < 8; i++ {
		tx := rightX + (accW*rightW)/totalTabW
		accW += tabWeights[i]
		txNext := rightX + (accW*rightW)/totalTabW
		if i == 7 {
			txNext = rightX + rightW
		}
		tw := txNext - tx
		if tw < 24 {
			tw = 24
		}
		fnMoveWindow.Call(uintptr(g.tabBtns[i]), uintptr(tx), uintptr(bodyY), uintptr(tw), uintptr(uiPx(32)), 1)
	}
	// Fila 2: Barra inline de contexto de proyecto (Versión | + Ver | Comparar | Ir a)
	ctxBarY := bodyY + uiPx(36)
	g.posicionarBarraContextoInline(rightX, ctxBarY, rightW)

	// Fila 3: Barra de edición rápida de celda
	editRowY := ctxBarY + uiPx(30)
	editH := uiPx(28)
	editEdtH := uiPx(26)
	editLblH := uiPx(20)
	editLblOff := (editH - editLblH) / 2
	maxEditX := rightX + rightW
	compactEdit := diffW > 0 && rightW < uiPx(640)
	lw, ew, aw, pw, rw := uiPx(110), uiPx(124), uiPx(80), uiPx(48), uiPx(60)
	gapE := 6
	if compactEdit {
		lw, ew, aw, pw, rw = uiPx(96), uiPx(76), uiPx(68), uiPx(44), uiPx(48)
		gapE = 4
	}
	placeEdit := func(h syscall.Handle, x, y, cw, ch int) bool {
		if x+cw <= maxEditX {
			fnShowWindow.Call(uintptr(h), gSWShow)
			fnMoveWindow.Call(uintptr(h), uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), 1)
			return true
		}
		fnShowWindow.Call(uintptr(h), gSWHide)
		return false
	}
	cx := rightX
	if placeEdit(g.lblValor, cx, editRowY+editLblOff, lw, editLblH) {
		cx += lw + 4
	}
	if placeEdit(g.edtValor, cx, editRowY+1, ew, editEdtH) {
		cx += ew + gapE
	}
	if placeEdit(g.btnAplicar, cx, editRowY, aw, editH) {
		cx += aw + 4
	}
	if placeEdit(g.btnMasPct, cx, editRowY, pw, editH) {
		cx += pw + 4
	}
	if placeEdit(g.btnMenosPct, cx, editRowY, pw, editH) {
		cx += pw + 4
	}
	if placeEdit(g.btnRestaurar, cx, editRowY, rw, editH) {
		cx += rw + gapE
	}
	selInfoW := maxEditX - cx
	if selInfoW >= uiPx(40) {
		fnShowWindow.Call(uintptr(g.lblSelInfo), gSWShow)
		fnMoveWindow.Call(uintptr(g.lblSelInfo), uintptr(cx), uintptr(editRowY+editLblOff), uintptr(selInfoW), uintptr(editLblH), 1)
	} else {
		fnShowWindow.Call(uintptr(g.lblSelInfo), gSWHide)
	}
	canvasY := editRowY + editH + 4
	canvasH := mainH - (canvasY - bodyY)
	if canvasH < 40 {
		canvasH = 40
	}
	fnMoveWindow.Call(uintptr(g.edtDetalle), uintptr(rightX), uintptr(canvasY), uintptr(rightW), uintptr(canvasH), 1)
	fnMoveWindow.Call(uintptr(g.canvas), uintptr(rightX), uintptr(canvasY), uintptr(rightW), uintptr(canvasH), 1)
	if dk.diffW > 0 && dk.diffH > 0 {
		g.layoutPanelDiferencias(dk.diffX, dk.diffY, dk.diffW, dk.diffH)
	} else {
		g.layoutPanelDiferencias(0, 0, 0, 0)
	}

	fnMoveWindow.Call(uintptr(g.statusBar), 0, uintptr(h-statusH), uintptr(w), uintptr(statusH), 1)
	// Repintado limpio de fondo + todos los hijos (elimina fantasmas/duplicaciones al arrastrar o redimensionar)
	// RDW_INVALIDATE(0x1) | RDW_ERASE(0x4) | RDW_ALLCHILDREN(0x80) | RDW_UPDATENOW(0x100)
	fnRedrawWindow.Call(uintptr(g.hwnd), 0, 0, 0x0185)
}

func (g *guiAppState) seleccionarTab(idx int) {
	if idx < 0 || idx > 7 {
		return
	}
	g.cancelarEdicionCeldaInline()
	if g.triViewActive && idx <= 3 {
		g.triViewActive = false
		g.triDrag2D = false
		g.triDrag3D = false
	}
	prevTab := g.tabActiva
	prev3D := prevTab == 2
	if idx == 0 || idx == 1 {
		g.last2DTab = idx
	}
	if idx != 2 {
		g.hover3DOn = false
	}
	// Sincronización de cursor al saltar desde Tabla 2D / Gráfica / 3D hacia Hexdump o 2D Bin
	if prevTab <= 2 && idx == 3 && g.img != nil {
		if a, _, ok := g.offsetCeldaSeleccionada(); ok {
			g.hexCentrarEnDireccion(a, a)
		}
	}
	g.tabActiva = idx
	if prev3D != (idx == 2) {
		g.aplicarEfectoVentanaEnVivo()
	}
	g.dashScroll = 0
	g.hexNibbleHas = false
	if idx == 4 {
		g.dash.infoKind = ""
		g.dash.infoTitulo = ""
	}
	fnShowWindow.Call(uintptr(g.edtDetalle), gSWHide)
	fnShowWindow.Call(uintptr(g.canvas), gSWShow)
	if idx == 3 {
		g.hexEnsureSelection()
	}
	if idx <= 3 {
		g.sincronizarValorCeldaSeleccionada()
	} else {
		g.actualizarIndicadorSeleccion()
	}
	for i := 0; i < 8; i++ {
		fnInvalidateRect.Call(uintptr(g.tabBtns[i]), 0, 1)
	}
	for _, h := range []syscall.Handle{g.btnToggle2D3D, g.btnMapa2D, g.btnGrafica2D, g.btnSup3D, g.btnHexdump, g.btnBin2D, g.btnPrev3D, g.btnVerificar, g.btnChecksums, g.btnQuickFix} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
	fnInvalidateRect.Call(uintptr(g.statusBar), 0, 0)
	switch idx {
	case 4:
		g.mostrarResumenProyecto()
	case 5:
		g.ejecutarVerificacion()
	case 6:
		g.ejecutarChecksums()
	case 7:
		g.ejecutarQuickFix()
	}
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
}

func (g *guiAppState) modoVistaTexto() string {
	// En vistas de mapa calibrable (Tabla 2D / Gráfica 2D / Vista 3D), reflejar el formato real del mapa activo.
	if g.tabActiva <= 2 && !(g.tabActiva == 1 && g.viewBin2D) && g.ecu != nil && g.selCharIdx >= 0 && g.selCharIdx < len(g.ecu.Caracteristicas) {
		c := &g.ecu.Caracteristicas[g.selCharIdx]
		fmtName := c.Format.Nombre()
		ord := "LoHi"
		if strings.EqualFold(c.ByteOrder, "MSB_LAST") {
			ord = "HiLo"
		}
		mode := "Dec"
		if g.viewDiffMode == 1 {
			mode = "%"
		} else if g.viewDiffMode == 2 {
			mode = "Δ"
		} else if _, usePhys := g.compuMethodActivo(c); usePhys {
			mode = "Phys"
		}
		return fmt.Sprintf("%s %s %s", fmtName, ord, mode)
	}
	ord := "LoHi"
	if g.viewBigEnd {
		ord = "HiLo"
	}
	if g.viewFloat {
		return fmt.Sprintf("Float32 %s", ord)
	}
	base := "Hex(FF)"
	if g.viewDec {
		base = "Dec(255)"
	}
	if g.viewSigned {
		base += " ±"
	}
	return fmt.Sprintf("%d-bit %s %s", g.viewBits, ord, base)
}

func (g *guiAppState) actualizarTituloYEstado(msg string) {
	partes := []string{"Binols 7.3.2"}
	if g.a2lPath != "" {
		partes = append(partes, filepath.Base(g.a2lPath))
	}
	if g.binPath != "" {
		b := filepath.Base(g.binPath)
		if g.dirty {
			b += " *"
		}
		partes = append(partes, b)
	}
	setCtrlText(g.hwnd, strings.Join(partes, " — "))
	if msg != "" {
		g.statusMsg = msg
	}
	if g.statusBar != 0 {
		fnInvalidateRect.Call(uintptr(g.statusBar), 0, 0)
	}
	if g.btnGuardar != 0 {
		fnInvalidateRect.Call(uintptr(g.btnGuardar), 0, 1)
	}
	g.invalidarCacheModificadosLista()
	g.sincronizarPestanaActivaBarra()
}

func (g *guiAppState) invalidarCacheModificadosLista() {
	if g != nil {
		g.listModCache = nil
	}
}

func (g *guiAppState) mapaModificadoEnLista(ci int) bool {
	if g == nil || g.ecu == nil || g.img == nil || len(g.imgOrig) == 0 || ci < 0 || ci >= len(g.ecu.Caracteristicas) {
		return false
	}
	if g.listModCache == nil {
		g.listModCache = make(map[int]bool, 64)
	}
	if v, ok := g.listModCache[ci]; ok {
		return v
	}
	v := g.mapaTieneModificaciones(&g.ecu.Caracteristicas[ci])
	g.listModCache[ci] = v
	return v
}

func (g *guiAppState) toggleVista2D3D() {
	if g == nil {
		return
	}
	if g.tabActiva == 2 {
		dst := g.last2DTab
		if dst != 0 && dst != 1 {
			dst = 0
		}
		g.seleccionarTab(dst)
		return
	}
	if g.tabActiva == 0 || g.tabActiva == 1 {
		g.last2DTab = g.tabActiva
	}
	g.seleccionarTab(2)
}

func (g *guiAppState) aplicarFondo2D3D(mode, customPath string) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode != "off" && mode != "custom" {
		mode = "workshop"
	}
	activeUIConfig.Bg2D3DMode = mode
	if mode == "custom" && strings.TrimSpace(customPath) != "" {
		activeUIConfig.Bg2D3DImagePath = customPath
	}
	g.hideWorkshopBg3D = mode == "off"
	invalidateWorkshopBgCache()
	saveUIConfig()
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	lbl := tr("bg2d3d_workshop", "Workshop")
	if mode == "off" {
		lbl = tr("bg2d3d_off", "Off")
	} else if mode == "custom" {
		lbl = filepath.Base(activeUIConfig.Bg2D3DImagePath)
	}
	g.actualizarTituloYEstado(fmt.Sprintf("%s: %s", tr("ui_bg2d3d_lbl", "Fondo 2D/3D"), lbl))
}

func (g *guiAppState) seleccionarImagenFondo2D3D() {
	flt := makeFilterUTF16(
		tr("flt_images", "Images (*.png;*.jpg;*.jpeg)"), "*.png;*.jpg;*.jpeg",
		tr("flt_all", "All Files (*.*)"), "*.*",
	)
	if p, ok := dialogAbrirArchivo(g.hwnd, tr("dlg_select_bg_img", "Select custom 2D/3D background image"), flt); ok {
		g.aplicarFondo2D3D("custom", p)
	}
}

func (g *guiAppState) aplicarTamanoCeldaMapa(pct int) {
	activeUIConfig.MapCellScalePct = normalizeMapCellScalePct(pct)
	saveUIConfig()
	if g != nil {
		if g.canvas != 0 {
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf("%s: %d%%", tr("ui_cell_size_lbl", "Tamaño de celda"), activeUIConfig.MapCellScalePct))
	}
}

func (g *guiAppState) refrescarLista() {
	g.filtradas = nil
	g.listModCache = nil
	g.listScroll = 0
	// Soporte de salto directo a dirección (0x...) y búsqueda de bytes (hex:AA BB CC) en Hexdump
	qRaw := strings.TrimSpace(getCtrlText(g.edtFiltro))
	if g.img != nil && len(qRaw) >= 3 {
		lo := strings.ToLower(qRaw)
		if strings.HasPrefix(lo, "0x") {
			if addr, err := strconv.ParseUint(lo[2:], 16, 64); err == nil {
				g.hexScrollOff = addr & ^uint64(0xF)
				g.actualizarTituloYEstado(fmt.Sprintf("Hexdump -> 0x%X", g.hexScrollOff))
				if g.tabActiva == 3 && g.canvas != 0 {
					fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
				}
			}
		} else if strings.HasPrefix(lo, "hex:") {
			toks := strings.Fields(strings.TrimSpace(lo[4:]))
			var pat []byte
			okHex := len(toks) > 0
			for _, tk := range toks {
				v, err := strconv.ParseUint(tk, 16, 8)
				if err != nil {
					okHex = false
					break
				}
				pat = append(pat, byte(v))
			}
			if okHex {
				if pos, found := binols.BuscarSecuenciaHex(g.img, pat); found {
					g.hexScrollOff = pos & ^uint64(0xF)
					g.seleccionarTab(3)
					g.actualizarTituloYEstado(fmt.Sprintf("Hex -> 0x%X (%d B)", pos, len(pat)))
				} else {
					g.actualizarTituloYEstado(tr("st_hex_not_found", "Secuencia Hex no encontrada en el binario"))
				}
			}
		}
	}
	if g.ecu == nil {
		g.listSelIdx = -1
		if g.lvCaracts != 0 {
			fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
		}
		return
	}
	q := strings.ToLower(strings.TrimSpace(getCtrlText(g.edtFiltro)))
	for i, c := range g.ecu.Caracteristicas {
		esMapa := len(c.Dims) >= 2
		esCurva := len(c.Dims) == 1 && c.Dims[0] > 1
		switch g.vistaFiltro {
		case 1: // Mapas 2D/3D
			if !esMapa {
				continue
			}
		case 2: // Valores escalares
			if esMapa || esCurva {
				continue
			}
		case 3: // Curvas 1D
			if !esCurva {
				continue
			}
		case 4: // Modificados
			if !g.mapaTieneModificaciones(&g.ecu.Caracteristicas[i]) {
				continue
			}
		case 5: // Marcados
			if !c.Marcado {
				continue
			}
		}
		if q != "" {
			catInfo := binols.ClasificarMapa(c)
			catStr := strings.ToLower(catInfo.Tag + " " + catInfo.Nombre)
			if strings.HasPrefix(q, "cat:") {
				cq := strings.TrimSpace(strings.TrimPrefix(q, "cat:"))
				if cq != "" && !strings.Contains(catStr, cq) {
					continue
				}
			} else if !strings.Contains(strings.ToLower(c.Nombre), q) &&
				!strings.Contains(strings.ToLower(c.Descripcion), q) &&
				!strings.Contains(strings.ToLower(c.Folder), q) &&
				!strings.Contains(strings.ToLower(c.Unit), q) &&
				!strings.Contains(catStr, q) {
				continue
			}
		}
		g.filtradas = append(g.filtradas, i)
	}
	if g.listSortCol > 0 && len(g.filtradas) > 1 {
		sort.SliceStable(g.filtradas, func(i, j int) bool {
			ci := &g.ecu.Caracteristicas[g.filtradas[i]]
			cj := &g.ecu.Caracteristicas[g.filtradas[j]]
			less := false
			switch g.listSortCol {
			case 1: // Dirección
				ai, aj := uint64(0), uint64(0)
				if ci.Address != nil {
					ai = *ci.Address
				}
				if cj.Address != nil {
					aj = *cj.Address
				}
				less = ai < aj
			case 2: // Nombre
				less = strings.ToLower(ci.Nombre) < strings.ToLower(cj.Nombre)
			case 3: // Size (área F*C)
				ai, aj := 1, 1
				for _, d := range ci.Dims {
					if d > 0 {
						ai *= d
					}
				}
				for _, d := range cj.Dims {
					if d > 0 {
						aj *= d
					}
				}
				less = ai < aj
			}
			if g.listSortDesc {
				return !less
			}
			return less
		})
	}
	if len(g.filtradas) == 0 {
		g.listSelIdx = -1
	} else if g.listSelIdx < 0 || g.listSelIdx >= len(g.filtradas) {
		g.listSelIdx = 0
	}
	g.reconstruirFilasExplorador()
	if g.lvCaracts != 0 {
		fnInvalidateRect.Call(uintptr(g.lvCaracts), 0, 0)
	}
}

func (g *guiAppState) cargarA2L(ruta string) {
	g.csMu.Lock()
	g.detMapsGen++
	g.csMu.Unlock()
	g.lastAITx = nil
	ext := strings.ToLower(filepath.Ext(ruta))
	if ext == ".bproj" {
		g.cargarProyectoBProj(ruta)
		return
	}
	if ext == ".zip" {
		g.cargarDesdeZIP(ruta)
		return
	}
	if ext == ".ols" || ext == ".olsx" {
		g.cargarProyectoOLS(ruta)
		return
	}
	if ext == ".kp" || ext == ".olc" {
		ecu, resumen, err := binols.LeerArchivoPropietario(ruta, nil)
		if err != nil {
			errMsg := fmt.Sprintf(tr("err_open_fmt", "Error opening %s"), strings.ToUpper(ext))
			setCtrlText(g.edtDetalle, fmt.Sprintf("%s:\n%v", errMsg, err))
			g.actualizarTituloYEstado(errMsg)
			return
		}
		if ecu != nil {
			g.a2lPath = ruta
			g.a2l = nil
			g.ecu = ecu
			g.selCharIdx = -1
			g.sincronizarEndianDesdeEcu()
			if g.detectarCarpetasRealesEnEcu() {
				g.listFoldersMode = true
			}
			setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+filepath.Base(ruta))
			g.refrescarLista()
			if g.img != nil && len(g.filtradas) > 0 {
				g.listSelectFilteredIndex(0)
				g.seleccionarTab(0)
				g.actualizarTituloYEstado(fmt.Sprintf("WinOLS %s: %s (%d mapas)", strings.ToUpper(ext), filepath.Base(ruta), len(g.ecu.Caracteristicas)))
				return
			}
		}
		g.seleccionarTab(4)
		setCtrlText(g.edtDetalle, resumen)
		if ecu == nil && strings.TrimSpace(resumen) != "" {
			g.dash.infoTitulo = fmt.Sprintf("WinOLS %s — %s", strings.ToUpper(ext), filepath.Base(ruta))
			g.dash.infoLineas = strings.Split(strings.TrimSpace(resumen), "\n")
			fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		}
		g.actualizarTituloYEstado(fmt.Sprintf("WinOLS %s: %s", strings.ToUpper(ext), filepath.Base(ruta)))
		return
	}
	if ext == ".xdf" {
		ecu, err := binols.LeerXDF(ruta)
		if err != nil {
			errMsg := fmt.Sprintf(tr("err_open_fmt", "Error opening %s"), "XDF")
			setCtrlText(g.edtDetalle, fmt.Sprintf("%s:\n%v", errMsg, err))
			g.actualizarTituloYEstado(errMsg)
			return
		}
		g.a2lPath = ruta
		g.a2l = nil
		g.ecu = ecu
		g.selCharIdx = -1
		g.sincronizarEndianDesdeEcu()
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+filepath.Base(ruta))
		g.refrescarLista()
		g.seleccionarTab(4)
		g.actualizarTituloYEstado(fmt.Sprintf("XDF: %s | %d características", filepath.Base(ruta), len(g.ecu.Caracteristicas)))
		return
	}
	if ext == ".dam" {
		ecu, err := binols.LeerDAM(ruta)
		if err != nil {
			setCtrlText(g.edtDetalle, fmt.Sprintf("Error opening DAMOS (.dam):\n%v", err))
			g.actualizarTituloYEstado("Error opening DAMOS (.dam)")
			return
		}
		registrarArchivoReciente(ruta)
		g.a2lPath = ruta
		g.a2l = nil
		g.ecu = ecu
		if g.img != nil {
			binols.AutoAjustarByteOrderConBinario(g.ecu, g.img)
		}
		g.selCharIdx = -1
		g.sincronizarEndianDesdeEcu()
		g.postCargarDefinicionECU(ruta, "DAMOS")
		return
	}
	if ext == ".csv" {
		raw, err := os.ReadFile(ruta)
		if err != nil {
			setCtrlText(g.edtDetalle, fmt.Sprintf("Error opening CSV Map Pack:\n%v", err))
			g.actualizarTituloYEstado("Error opening CSV Map Pack")
			return
		}
		ecu, err := binols.ImportarListaMapasCSV(string(raw), filepath.Base(ruta))
		if err != nil {
			setCtrlText(g.edtDetalle, fmt.Sprintf("Error parsing CSV Map Pack:\n%v", err))
			g.actualizarTituloYEstado("Error parsing CSV Map Pack")
			return
		}
		registrarArchivoReciente(ruta)
		g.a2lPath = ruta
		g.a2l = nil
		g.ecu = ecu
		if g.img != nil {
			binols.AutoAjustarByteOrderConBinario(g.ecu, g.img)
		}
		g.selCharIdx = -1
		g.sincronizarEndianDesdeEcu()
		g.postCargarDefinicionECU(ruta, "CSV Map Pack")
		return
	}
	a2l, err := leerA2l(ruta)
	if err != nil || a2l == nil || len(binols.EcuDesdeA2l(a2l).Caracteristicas) == 0 {
		// T11b: Fallback automático si el usuario renombró un archivo Bosch DAMOS .dam a .a2l
		if raw, errR := os.ReadFile(ruta); errR == nil && binols.PareceDAMOS(raw) {
			if ecuDam, errD := binols.ParsearDAM(raw, filepath.Base(ruta)); errD == nil && len(ecuDam.Caracteristicas) > 0 {
				registrarArchivoReciente(ruta)
				g.a2lPath = ruta
				g.a2l = nil
				g.ecu = ecuDam
				if g.img != nil {
					binols.AutoAjustarByteOrderConBinario(g.ecu, g.img)
				}
				g.selCharIdx = -1
				g.sincronizarEndianDesdeEcu()
				g.postCargarDefinicionECU(ruta, "DAMOS")
				return
			}
		}
		if err != nil {
			setCtrlText(g.edtDetalle, fmt.Sprintf("Error opening A2L:\n%v", err))
			g.actualizarTituloYEstado("Error opening A2L")
			return
		}
	}
	registrarArchivoReciente(ruta)
	g.a2lPath = ruta
	g.a2l = a2l
	g.ecu = binols.EcuDesdeA2l(a2l)
	if g.img != nil && binols.AutoAjustarByteOrderConBinario(g.ecu, g.img) > 0 {
		g.a2l = nil
	}
	g.selCharIdx = -1
	g.sincronizarEndianDesdeEcu()
	g.postCargarDefinicionECU(ruta, "A2L")
}

// autoAlinearFlashBaseA2L detecta si el A2L/definición usa direcciones de flash mapeadas
// (ej. 0x800000 / 0x80000 / 0x100000 / 0x80000000) sin MEMORY_SEGMENT compatible con el .bin cargado,
// y registra un segmento virtual automático para que los mapas se resuelvan de inmediato.
func (g *guiAppState) autoAlinearFlashBaseA2L() (uint64, bool) {
	if g == nil || g.ecu == nil || g.img == nil || len(g.ecu.Caracteristicas) == 0 {
		return 0, false
	}
	total, inRange := 0, 0
	for i := range g.ecu.Caracteristicas {
		c := &g.ecu.Caracteristicas[i]
		if c.Address == nil {
			continue
		}
		total++
		if _, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
			inRange++
		}
	}
	if total == 0 || inRange*4 >= total {
		return 0, false
	}
	imgSize := uint64(g.img.TotalBytes())
	imgBase := uint64(0)
	if len(g.img.Segmentos) > 0 {
		imgBase = g.img.Segmentos[0].Inicio
	}
	candidates := []uint64{0x800000, 0x80000, 0x40000, 0x100000, 0x200000, 0x400000, 0x80000000, 0xA0000000, 0x80040000}
	bestBase := uint64(0)
	bestHits := inRange
	for _, base := range candidates {
		hits := 0
		for i := range g.ecu.Caracteristicas {
			c := &g.ecu.Caracteristicas[i]
			if c.Address == nil || *c.Address < base {
				continue
			}
			rel := *c.Address - base
			if rel < imgSize {
				hits++
			}
		}
		if hits > bestHits {
			bestHits = hits
			bestBase = base
		}
	}
	if bestBase == 0 || bestHits <= inRange {
		return 0, false
	}
	addrCopy := bestBase
	sizeCopy := imgSize
	g.ecu.Segmentos = append(g.ecu.Segmentos, binols.MemorySegment{
		Nombre:       "AUTO_FLASH_BASE",
		Address:      &addrCopy,
		Size:         &sizeCopy,
		MemoryType:   "FLASH",
		TieneOffsets: true,
		Offsets:      [5]int64{int64(imgBase), -1, -1, -1, -1},
	})
	return bestBase, true
}

// postCargarDefinicionECU normaliza filtros, auto-alinea flashBase si aplica, selecciona el primer mapa
// válido y abre Tabla 2D cuando hay un binario cargado (evita la sensación de "no pasó nada" al cargar A2L).
func (g *guiAppState) postCargarDefinicionECU(ruta, kindTag string) {
	if g == nil || g.ecu == nil {
		return
	}
	sesName := filepath.Base(ruta)
	if len(sesName) > 22 {
		sesName = sesName[:19] + "..."
	}
	setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+sesName)

	autoBase, aligned := g.autoAlinearFlashBaseA2L()
	if g.detectarCarpetasRealesEnEcu() {
		g.listFoldersMode = true
	}
	g.refrescarLista()
	// Si un filtro previo ocultó todos los mapas del nuevo archivo, limpiarlo automáticamente
	if len(g.filtradas) == 0 && len(g.ecu.Caracteristicas) > 0 {
		g.vistaFiltro = 0
		if g.edtFiltro != 0 {
			setCtrlText(g.edtFiltro, "")
		}
		g.refrescarLista()
	}

	if g.img != nil && len(g.filtradas) > 0 {
		// Priorizar el primer mapa 2D/3D válido dentro del binario para mostrar algo inmediato
		pickIdx := 0
		for i, ci := range g.filtradas {
			c := &g.ecu.Caracteristicas[ci]
			if c.Address != nil && len(c.Dims) >= 2 {
				if _, ok := g.ecu.ResolverDireccion(g.img, *c.Address); ok {
					pickIdx = i
					break
				}
			}
		}
		g.listSelectFilteredIndex(pickIdx)
		g.seleccionarTab(0)
	} else {
		g.seleccionarTab(4)
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(fmt.Sprintf("%s: %s — %s", kindTag, filepath.Base(ruta), tr("st_def_empty", "0 mapas/características detectados en el archivo.")))
		return
	}
	extra := ""
	if aligned {
		extra = fmt.Sprintf(" | Auto-Base 0x%X", autoBase)
	}
	g.actualizarTituloYEstado(fmt.Sprintf("%s: %s | %d %s | %d segs%s",
		kindTag, filepath.Base(ruta), len(g.ecu.Caracteristicas), tr("maps_word", "mapas"), len(g.ecu.Segmentos), extra))
}

func (g *guiAppState) sincronizarEndianDesdeEcu() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		return
	}
	bigEnd := false
	if g.a2l != nil && !binols.A2lUsaOrdenEstandarASAP2(g.a2l) {
		// Solo activar HiLo si el A2L declara explícitamente BYTE_ORDER (evita falsos positivos
		// por el valor por defecto interno de EcuDesdeA2l cuando el archivo omite BYTE_ORDER).
		beCnt, leCnt := 0, 0
		for _, blk := range g.a2l.BlocksKeyword("CHARACTERISTIC") {
			if v, ok := g.a2l.ValorEnBloque(&blk, "BYTE_ORDER"); ok {
				if strings.EqualFold(v, "MSB_LAST") {
					beCnt++
				} else {
					leCnt++
				}
			}
		}
		if beCnt+leCnt > 0 {
			bigEnd = beCnt > leCnt
		} else {
			for _, blk := range g.a2l.BlocksKeyword("MOD_COMMON") {
				if v, ok := g.a2l.ValorEnBloque(&blk, "BYTE_ORDER"); ok {
					bigEnd = strings.EqualFold(v, "MSB_LAST")
					break
				}
			}
		}
	} else {
		beCnt, leCnt := 0, 0
		for i := range g.ecu.Caracteristicas {
			if strings.EqualFold(g.ecu.Caracteristicas[i].ByteOrder, "MSB_LAST") {
				beCnt++
			} else {
				leCnt++
			}
		}
		bigEnd = beCnt > leCnt
	}
	g.viewBigEnd = bigEnd
	for _, h := range []syscall.Handle{g.btnLoHi, g.btnHiLo} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
	if g.statusBar != 0 {
		fnInvalidateRect.Call(uintptr(g.statusBar), 0, 0)
	}
}

// cargarDesdeZIP inspecciona en memoria un contenedor .zip (con límites anti Zip-Bomb),
// carga la definición ECU (.a2l/.xdf/.kp/.olc) y/o imagen binaria (.bin/.ori/.mod/.hex/.s19),
// y si detecta un par original + modificado activa automáticamente el comparador Diff.
func (g *guiAppState) cargarDesdeZIP(rutaZip string) {
	cont, err := binols.AbrirDesdeZIP(rutaZip)
	if err != nil && errors.Is(err, binols.ErrZIPProtegido) {
		msg := filepath.Base(rutaZip)
		for {
			clave, ok := mostrarDialogoClaveOscuro(g.hwnd, "Binols 7.3.2 — ZIP", "ZIP", msg)
			if !ok {
				g.actualizarTituloYEstado("ZIP")
				return
			}
			cont, err = binols.AbrirDesdeZIPConClave(rutaZip, clave)
			if err == nil {
				break
			}
			if errors.Is(err, binols.ErrZIPClaveIncorrecta) {
				msg = fmt.Sprintf("%s — %v", filepath.Base(rutaZip), err)
				continue
			}
			break
		}
	}
	if err != nil {
		errMsg := fmt.Sprintf(tr("err_open_fmt", "Error opening %s"), "ZIP")
		setCtrlText(g.edtDetalle, fmt.Sprintf("%s:\n%v", errMsg, err))
		g.actualizarTituloYEstado(errMsg)
		return
	}
	tmpDir, err := os.MkdirTemp("", "binols-zip-*")
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error temporal ZIP: %v", err))
		return
	}
	defer os.RemoveAll(tmpDir)

	var cargados []string
	if len(cont.DefBytes) > 0 {
		defTmp := filepath.Join(tmpDir, cont.DefNombre)
		if err := os.WriteFile(defTmp, cont.DefBytes, 0600); err == nil {
			g.cargarA2L(defTmp)
			g.a2lPath = filepath.Base(rutaZip) + "::" + cont.DefNombre
			cargados = append(cargados, cont.DefNombre)
		}
	}
	if len(cont.BinBytes) > 0 {
		binTmp := filepath.Join(tmpDir, cont.BinNombre)
		if err := os.WriteFile(binTmp, cont.BinBytes, 0600); err == nil {
			g.cargarBinario(binTmp)
			g.binPath = filepath.Base(rutaZip) + "::" + cont.BinNombre
			cargados = append(cargados, cont.BinNombre)
		}
	}
	// Auto-Diff: si el ZIP trae par original + modificado, cargar original en imgOrig y mostrar Diff
	if len(cont.OrigBytes) > 0 && g.img != nil {
		origTmp := filepath.Join(tmpDir, cont.OrigNombre)
		if err := os.WriteFile(origTmp, cont.OrigBytes, 0600); err == nil {
			if origImg, _, errO := binols.LeerImagenConFormato(origTmp); errO == nil {
				g.imgOrig = append([]byte(nil), origImg.ABin()...)
				cargados = append(cargados, "Orig:"+cont.OrigNombre)
				g.mostrarDiferenciasBinario()
			}
		}
	}
	if len(cargados) > 0 {
		g.actualizarTituloYEstado(fmt.Sprintf("ZIP %s -> %s", filepath.Base(rutaZip), strings.Join(cargados, " + ")))
	}
}

// cargarProyectoOLS abre un proyecto WinOLS (.ols o .olsx) en memoria, cargando
// sus definiciones de mapas y binarios embebidos (con Auto-Diff si trae Original + Modificado).
func (g *guiAppState) cargarProyectoOLS(ruta string) {
	extUpper := strings.ToUpper(strings.TrimPrefix(filepath.Ext(ruta), "."))
	proy, err := binols.LeerProyectoOLSArchivo(ruta, "")
	if err != nil && errors.Is(err, binols.ErrZIPProtegido) {
		msg := filepath.Base(ruta)
		for {
			clave, ok := mostrarDialogoClaveOscuro(g.hwnd, "Binols 7.3.2 — "+extUpper, extUpper, msg)
			if !ok {
				g.actualizarTituloYEstado(extUpper)
				return
			}
			proy, err = binols.LeerProyectoOLSArchivo(ruta, clave)
			if err == nil {
				break
			}
			if errors.Is(err, binols.ErrZIPClaveIncorrecta) {
				msg = fmt.Sprintf("%s — %v", filepath.Base(ruta), err)
				continue
			}
			break
		}
	}
	if err != nil {
		errTxt := fmt.Sprintf("WinOLS %s (%s):\n%v", extUpper, filepath.Base(ruta), err)
		setCtrlText(g.edtDetalle, errTxt)
		g.seleccionarTab(4)
		g.dash.infoTitulo = fmt.Sprintf("WinOLS %s — %s", extUpper, filepath.Base(ruta))
		g.dash.infoLineas = strings.Split(errTxt, "\n")
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		g.actualizarTituloYEstado(fmt.Sprintf("WinOLS %s: %s", extUpper, filepath.Base(ruta)))
		return
	}
	registrarArchivoReciente(ruta)

	var cargados []string
	if proy.Ecu != nil {
		g.a2lPath = ruta
		g.a2l = nil
		g.ecu = proy.Ecu
		g.selCharIdx = -1
		g.sincronizarEndianDesdeEcu()
		sesName := filepath.Base(ruta)
		if len(sesName) > 22 {
			sesName = sesName[:19] + "..."
		}
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+sesName)
		g.refrescarLista()
		cargados = append(cargados, fmt.Sprintf("%d maps", len(proy.Ecu.Caracteristicas)))
	}

	if len(proy.Versiones) > 0 {
		tmpDir, errTmp := os.MkdirTemp("", "binols-ols-*")
		if errTmp == nil {
			defer os.RemoveAll(tmpDir)
			mainVer := proy.Versiones[len(proy.Versiones)-1]
			binTmp := filepath.Join(tmpDir, "ols_main.bin")
			if errW := os.WriteFile(binTmp, mainVer.Data, 0600); errW == nil {
				g.cargarBinario(binTmp)
				g.binPath = filepath.Base(ruta) + "::" + mainVer.Nombre
				cargados = append(cargados, mainVer.Nombre)
			}
			// Auto-Diff si el proyecto trae Original + versión modificada
			if len(proy.Versiones) >= 2 && g.img != nil {
				origVer := proy.Versiones[0]
				g.imgOrig = append([]byte(nil), origVer.Data...)
				cargados = append(cargados, "Orig:"+origVer.Nombre)
				g.mostrarDiferenciasBinario()
			}
		}
	} else if proy.Ecu != nil && len(proy.Ecu.Caracteristicas) > 0 && g.img != nil {
		// Map-pack WinOLS 5 (v800+/v834 sin ROM embebida en claro): aplicarlo en vivo sobre el binario abierto
		g.selCharIdx = 0
		g.listSelIdx = 0
		g.seleccionarTab(0)
		g.sincronizarValorCeldaSeleccionada()
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ols_applied", "WinOLS %s map-pack applied: %d maps on %s"),
			proy.Formato, len(proy.Ecu.Caracteristicas), filepath.Base(g.binPath)))
		return
	} else {
		g.seleccionarTab(4)
		setCtrlText(g.edtDetalle, proy.Resumen)
		g.dash.infoTitulo = fmt.Sprintf("WinOLS %s — %s", proy.Formato, filepath.Base(ruta))
		g.dash.infoLineas = strings.Split(strings.TrimSpace(proy.Resumen), "\n")
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}

	if len(cargados) > 0 {
		g.actualizarTituloYEstado(fmt.Sprintf("WinOLS %s %s -> %s", proy.Formato, filepath.Base(ruta), strings.Join(cargados, " + ")))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf("WinOLS %s: %s", proy.Formato, filepath.Base(ruta)))
	}
}

func (g *guiAppState) cargarBinario(ruta string) {
	ext := strings.ToLower(filepath.Ext(ruta))
	if ext == ".bproj" {
		g.cargarProyectoBProj(ruta)
		return
	}
	if ext == ".zip" {
		g.cargarDesdeZIP(ruta)
		return
	}
	if ext == ".ols" || ext == ".olsx" {
		g.cargarProyectoOLS(ruta)
		return
	}
	img, f, err := binols.LeerImagenConFormato(ruta)
	if err != nil {
		errMsg := fmt.Sprintf(tr("err_open_fmt", "Error opening %s"), "BIN")
		setCtrlText(g.edtDetalle, fmt.Sprintf("%s:\n%v", errMsg, err))
		g.actualizarTituloYEstado(errMsg)
		return
	}
	registrarArchivoReciente(ruta)
	g.binPath = ruta
	g.img = img
	// Alinear imgOrig al inicio del primer segmento (soporta .bin base 0 y .hex/.s19 con base != 0)
	if len(img.Segmentos) > 0 {
		base := img.Segmentos[0].Inicio
		fin := base
		for _, s := range img.Segmentos {
			end := s.Inicio + uint64(len(s.Bytes))
			if end > fin {
				fin = end
			}
		}
		orig := make([]byte, fin-base)
		for _, s := range img.Segmentos {
			if s.Inicio >= base {
				copy(orig[s.Inicio-base:], s.Bytes)
			}
		}
		g.imgOrig = orig
	} else {
		g.imgOrig = append([]byte(nil), img.ABin()...)
	}
	g.imgFmt = f
	g.csMu.Lock()
	g.detMapsGen++
	g.csMu.Unlock()
	g.lastAITx = nil
	if g.ecu != nil && strings.HasSuffix(g.a2lPath, "[Potential Maps]") {
		g.ecu = nil
		g.a2lPath = ""
		g.selCharIdx = -1
		g.listSelIdx = -1
		setCtrlText(g.btnSesion, tr("session", "Sesión")+": Default")
		g.refrescarLista()
	}
	g.perfilECU = binols.DetectarPerfilECU(g.imgOrig)
	g.pointerTable = binols.DetectarTablaPunteros(g.imgOrig)
	if g.pointerTable.Found && g.pointerTable.BaseAddr != 0 {
		g.displayOffset = g.pointerTable.BaseAddr
	} else {
		g.displayOffset = 0
	}
	g.bin2DZoomY = 100
	g.diffOffset = 0
	g.dirty = false
	g.undoStack = nil
	g.redoStack = nil
	g.lastAITx = nil
	g.hexScrollOff = 0
	g.hexSelValid = false
	g.hexDragging = false
	g.bin2DOff = 0
	g.bin2DSelValid = false
	g.bin2DInspectValid = false
	g.bin2DHoverOn = false
	if g.ecu != nil && g.img != nil && binols.AutoAjustarByteOrderConBinario(g.ecu, g.img) > 0 {
		g.a2l = nil
		g.sincronizarEndianDesdeEcu()
	}
	if g.ecu != nil && g.selCharIdx < 0 && len(g.filtradas) > 0 {
		g.selCharIdx = g.filtradas[0]
		g.listSelIdx = 0
	}
	if g.ecu != nil && g.selCharIdx >= 0 {
		g.seleccionarTab(0)
	} else {
		g.seleccionarTab(3)
	}
	ecuTag := ""
	if g.perfilECU.Confianza > 0 {
		ecuTag = " | ECU: " + g.perfilECU.Resumen()
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_bin_loaded", "Binary: %s (%d B, %s)%s"), filepath.Base(ruta), img.TotalBytes(), nombreFormatoI18n(f), ecuTag))
	// Reconocimiento automático opcional (controlado por ECU -> Auto-detectar mapas al abrir .bin)
	if g.ecu == nil && g.hwnd != 0 && activeUIConfig.AutoDetectMapsOnOpen {
		g.iniciarDeteccionMapasPotenciales(true)
	}
	// T8 + K14: Autodetectar proyecto existente/similar en biblioteca local; si no hay coincidencia, ofrecer Propiedades del Proyecto
	if g.hwnd != 0 && os.Getenv("BINOLS_NO_IMPORT_POPUP") != "1" &&
		!strings.HasPrefix(strings.ToLower(ruta), strings.ToLower(os.TempDir())) {
		if !g.ofrecerProyectoSimilarAlImportar(ruta) && activeUIConfig.ShowProjPropsOnImport {
			fnPostMessageW.Call(uintptr(g.hwnd), gWMCommand, idMenuProjProps, 0)
		}
	}
}

func nombreFormatoI18n(f binols.Formato) string {
	n := f.Nombre()
	if n == "binario plano" {
		return tr("fmt_raw_bin", "raw binary")
	}
	return n
}

func (g *guiAppState) origSliceAt(rel, sz int) ([]byte, bool) {
	if g == nil || len(g.imgOrig) == 0 || sz <= 0 {
		return nil, false
	}
	idx := int64(rel) + g.diffOffset
	if idx < 0 || idx+int64(sz) > int64(len(g.imgOrig)) {
		return nil, false
	}
	return g.imgOrig[idx : idx+int64(sz)], true
}

func (g *guiAppState) origByteAt(rel int) (byte, bool) {
	s, ok := g.origSliceAt(rel, 1)
	if !ok {
		return 0, false
	}
	return s[0], true
}

func (g *guiAppState) mostrarResumenProyecto() {
	var sb strings.Builder
	sb.WriteString("=== PROYECTO BINOLS 7.3.2 ===\n")
	if g.ecu == nil {
		sb.WriteString("Ningún archivo A2L cargado.\nPulsa 'Abrir A2L' y 'Abrir Bin' en la barra superior para trabajar con tu ECU.\n")
	} else {
		fmt.Fprintf(&sb, "Archivo A2L:        %s\n", g.a2lPath)
		fmt.Fprintf(&sb, "ECU:                %s\n", g.ecu.Nombre)
		if g.perfilECU.Confianza > 0 {
			fmt.Fprintf(&sb, "Perfil ECU (BIN):   %s\n", g.perfilECU.Resumen())
		}
		fmt.Fprintf(&sb, "Características:    %d\n", len(g.ecu.Caracteristicas))
		fmt.Fprintf(&sb, "Segmentos memoria:  %d\n", len(g.ecu.Segmentos))
		fmt.Fprintf(&sb, "Record layouts:     %d\n", len(g.ecu.RecordLayouts))
		fmt.Fprintf(&sb, "Compu methods:      %d\n", len(g.ecu.CompuMethods))
		v := binols.VersionDesdeEcu("Original", g.binPath, g.ecu)
		fmt.Fprintf(&sb, "Mapas 2D/3D:        %d\n", len(v.Mapas))
		if len(g.ecu.Segmentos) > 0 {
			sb.WriteString("\n--- Segmentos de memoria ---\n")
			for _, s := range g.ecu.Segmentos {
				dir, sz := uint64(0), uint64(0)
				if s.Address != nil {
					dir = *s.Address
				}
				if s.Size != nil {
					sz = *s.Size
				}
				fmt.Fprintf(&sb, "  %-18s dir=0x%08X  tam=0x%06X  %s / %s\n", s.Nombre, dir, sz, s.PrgType, s.MemoryType)
			}
		}
	}
	if g.img != nil {
		fmt.Fprintf(&sb, "\nBinario cargado:    %s (%d bytes, %s)\n", g.binPath, g.img.TotalBytes(), g.imgFmt.Nombre())
	}
	setCtrlText(g.edtDetalle, sb.String())
}

func (g *guiAppState) formatearDumpVista(img *binols.MemoryImage, base uint64, n int) string {
	var sb strings.Builder
	step := g.viewBits / 8
	if step < 1 {
		step = 1
	}
	perRow := 16 / step
	for fila := 0; fila < n; fila += 16 {
		addr := base + uint64(fila)
		var vals, asc strings.Builder
		any := false
		for i := 0; i < perRow && fila+i*step < n; i++ {
			b, err := img.Read(addr+uint64(i*step), step)
			if err != nil {
				break
			}
			any = true
			switch step {
			case 1:
				if g.viewDec {
					fmt.Fprintf(&vals, "%3d ", b[0])
				} else {
					fmt.Fprintf(&vals, "%02X ", b[0])
				}
			case 2:
				var u uint16
				if g.viewBigEnd {
					u = binary.BigEndian.Uint16(b)
				} else {
					u = binary.LittleEndian.Uint16(b)
				}
				if g.viewDec {
					fmt.Fprintf(&vals, "%5d ", u)
				} else {
					fmt.Fprintf(&vals, "%04X ", u)
				}
			case 4:
				var u uint32
				if g.viewBigEnd {
					u = binary.BigEndian.Uint32(b)
				} else {
					u = binary.LittleEndian.Uint32(b)
				}
				if g.viewDec {
					fmt.Fprintf(&vals, "%10d ", u)
				} else {
					fmt.Fprintf(&vals, "%08X ", u)
				}
			}
			for _, ch := range b {
				if ch >= 32 && ch < 127 {
					asc.WriteByte(ch)
				} else {
					asc.WriteByte('.')
				}
			}
		}
		if !any {
			break
		}
		fmt.Fprintf(&sb, "%08X  %-48s |%s|\n", addr, vals.String(), asc.String())
	}
	return sb.String()
}

func (g *guiAppState) mostrarSeleccion() {
	if g.ecu == nil {
		return
	}
	idx := g.listSelIdx
	if idx < 0 || idx >= len(g.filtradas) {
		return
	}
	ci := g.filtradas[idx]
	if ci != g.selCharIdx {
		g.registrarMapaReciente(ci)
		g.cancelarEdicionCeldaInline()
		g.selRow = 0
		g.selCol = 0
		g.selRowStart = 0
		g.selColStart = 0
		g.gridRowOff = 0
		g.gridColOff = 0
		g.viewTranspose = false
		if ci >= 0 && ci < len(g.ecu.Caracteristicas) {
			g.viewTranspose = g.ecu.Caracteristicas[ci].Transposed
		}
		g.hexScrollOff = 0
		if g.img != nil && ci >= 0 && ci < len(g.ecu.Caracteristicas) {
			ch := &g.ecu.Caracteristicas[ci]
			if ch.Address != nil {
				if off, ok := g.ecu.ResolverDireccion(g.img, *ch.Address); ok {
					baseImg := g.hexOriginAddr()
					if off >= baseImg {
						g.hexScrollOff = ((off - baseImg) / 16) * 16
					}
				}
			}
		}
		g.hexSelValid = false
		g.hexNibbleHas = false
	}
	g.selCharIdx = ci
	g.centrarBin2DEnMapaActivo()
	c := &g.ecu.Caracteristicas[ci]

	if g.tabActiva == 0 || g.tabActiva == 1 || g.tabActiva == 2 || g.tabActiva == 3 {
		g.sincronizarValorCeldaSeleccionada()
		if g.triViewActive {
			g.sincronizarTriViewHexConCelda()
		}
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		g.notificarVistasFlotantes()
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== %s ===\n", c.Nombre)
	fmt.Fprintf(&sb, "Formato: %s (%d B) | Orden: %s | Unidad: %s | Layout: %s\n",
		c.Format.Nombre(), c.Format.Tamano(), c.ByteOrder, c.Unit, c.Deposit)
	if len(c.Dims) > 0 {
		fmt.Fprintf(&sb, "Dimensiones: %v\n", c.Dims)
	}
	if c.Lower != nil || c.Upper != nil {
		fmt.Fprintf(&sb, "Límites: [%s .. %s]\n", fmtFloatPtr(c.Lower), fmtFloatPtr(c.Upper))
	}
	if c.Address == nil {
		sb.WriteString("Dirección: (sin dirección)\n")
		setCtrlText(g.edtValor, "")
		setCtrlText(g.edtDetalle, sb.String())
		return
	}
	dir := *c.Address
	fmt.Fprintf(&sb, "Dir. ECU: 0x%X", dir)
	if g.img != nil {
		if off, ok := g.ecu.ResolverDireccion(g.img, dir); ok {
			fmt.Fprintf(&sb, "  ->  Offset binario: 0x%X\n", off)
			if v, err := binols.LeerValor(g.img, off, c.Format, c.ByteOrder, c.Format.Tamano()); err == nil {
				fmt.Fprintf(&sb, "Valor crudo: %s", v.String())
				if cm, usePhys := g.compuMethodActivo(c); usePhys {
					var rawF float64
					if v.Kind == binols.ValorReal {
						rawF = v.Real
					} else {
						rawF = float64(v.Entero)
					}
					setCtrlText(g.edtValor, cm.FormatearFisico(cm.AValorFisico(rawF)))
				} else {
					setCtrlText(g.edtValor, v.String())
				}
				if cm, ok := g.ecu.CompuMethods[c.Conversion]; ok {
					var rawF float64
					if v.Kind == binols.ValorEntero {
						rawF = float64(v.Entero)
					} else if v.Kind == binols.ValorReal {
						rawF = v.Real
					}
					fmt.Fprintf(&sb, "   |   Valor físico: %g %s", cm.AValorFisico(rawF), c.Unit)
				}
				sb.WriteString("\n")
			}
			if len(c.Dims) >= 2 {
				sb.WriteString("\n--- Tabla 2D ---\n")
				g.escribirTabla2D(&sb, c, off)
			}
			fmt.Fprintf(&sb, "\n--- Hexdump (%s) ---\n", g.modoVistaTexto())
			sb.WriteString(g.formatearDumpVista(g.img, off, 128))
		} else {
			sb.WriteString("  (fuera de la imagen)\n")
			setCtrlText(g.edtValor, "")
		}
	} else {
		sb.WriteString("\n\n(Abre un binario con 'Abrir Bin' para ver valores, tabla 2D y hexdump.)\n")
		setCtrlText(g.edtValor, "")
	}
	setCtrlText(g.edtDetalle, sb.String())
}

func (g *guiAppState) escribirTabla2D(sb *strings.Builder, c *binols.Characteristic, off uint64) {
	filas, cols := c.Dims[0], c.Dims[1]
	if filas > 24 {
		filas = 24
	}
	if cols > 16 {
		cols = 16
	}
	sz := c.Format.Tamano()
	for r := 0; r < filas; r++ {
		fmt.Fprintf(sb, "%02d | ", r)
		for col := 0; col < cols; col++ {
			a := off + uint64((r*c.Dims[1]+col)*sz)
			v, err := binols.LeerValor(g.img, a, c.Format, c.ByteOrder, sz)
			if err != nil {
				sb.WriteString("   --- ")
				continue
			}
			fmt.Fprintf(sb, "%6s ", v.String())
		}
		sb.WriteString("\n")
	}
}

func fmtFloatPtr(p *float64) string {
	if p == nil {
		return "-"
	}
	return fmt.Sprintf("%g", *p)
}

func (g *guiAppState) mostrarHexdump(base uint64, n int) {
	if g.img == nil {
		setCtrlText(g.edtDetalle, "Ningún binario cargado. Pulsa 'Abrir Bin' primero.")
		return
	}
	if base == 0 && len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== VOLCADO HEXADECIMAL (%s @ 0x%X, %s) ===\n\n", filepath.Base(g.binPath), base, g.modoVistaTexto())
	sb.WriteString(g.formatearDumpVista(g.img, base, n))
	setCtrlText(g.edtDetalle, sb.String())
}

func (g *guiAppState) mostrarMapa2D() {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
		setCtrlText(g.edtDetalle, "Carga A2L + Binario y selecciona un mapa en 'Selección de mapas'.")
		return
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== TABLA 2D: %s @ 0x%X (offset 0x%X) ===\n\n", c.Nombre, *c.Address, off)
	if len(c.Dims) >= 2 {
		g.escribirTabla2D(&sb, c, off)
	} else {
		tmp := *c
		tmp.Dims = []int{8, 8}
		g.escribirTabla2D(&sb, &tmp, off)
	}
	setCtrlText(g.edtDetalle, sb.String())
}

func (g *guiAppState) rango2DSeleccionado() (r0, c0, r1, c1 int) {
	r0, c0 = g.selRow, g.selCol
	r1, c1 = g.selRow, g.selCol
	if g.tabActiva == 0 {
		r0, c0 = g.selRowStart, g.selColStart
		if r1 < r0 {
			r0, r1 = r1, r0
		}
		if c1 < c0 {
			c0, c1 = c1, c0
		}
	}
	if r0 < 0 {
		r0 = 0
	}
	if c0 < 0 {
		c0 = 0
	}
	if r1 < r0 {
		r1 = r0
	}
	if c1 < c0 {
		c1 = c0
	}
	return r0, c0, r1, c1
}

func (g *guiAppState) textoIndicadorSeleccion() string {
	switch g.tabActiva {
	case 3:
		lo, hi, cnt, _, ok := g.hexSelRange()
		if !ok {
			return ""
		}
		if g.hexNibbleHas {
			return fmt.Sprintf("Sel: 0x%06X  [%X_]", g.hexSelEnd, g.hexNibbleHi)
		}
		rCnt, cCnt := g.hexSelBlockDims()
		if !g.hexSelLinear && rCnt > 1 && cCnt >= 1 {
			return fmt.Sprintf("Sel: %dx%d (%d)", rCnt, cCnt, cnt)
		}
		if cnt > 1 {
			return fmt.Sprintf("Sel: 0x%06X..0x%06X (%d)", lo, hi, cnt)
		}
		return fmt.Sprintf("Sel: 0x%06X", lo)
	case 0, 1, 2:
		if g.ecu == nil || g.img == nil || g.selCharIdx < 0 {
			return ""
		}
		if len(g.selMask) > 0 {
			return fmt.Sprintf("Sel: %d", len(g.selMask))
		}
		r0, c0, r1, c1 := g.rango2DSeleccionado()
		cnt := (r1 - r0 + 1) * (c1 - c0 + 1)
		rowA := tr("row_abbr", "F")
		colA := tr("col_abbr", "C")
		if cnt > 1 {
			return fmt.Sprintf("Sel: [%s%02d,%s%02d..%s%02d,%s%02d] (%d)", rowA, r0, colA, c0, rowA, r1, colA, c1, cnt)
		}
		return fmt.Sprintf("Sel: [%s%02d,%s%02d]", rowA, r0, colA, c0)
	default:
		return ""
	}
}

// textoTelemetriaCursor devuelve la telemetría viva del cursor estilo WinOLS 5 para la barra de estado:
// "0x0151C2 => 58 (57) -> +1 (+1.8%) | Sel: 12".
func (g *guiAppState) textoTelemetriaCursor() string {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.tabActiva > 2 {
		return ""
	}
	addr, c, ok := g.offsetCeldaSeleccionada()
	if !ok || c == nil {
		return ""
	}
	sz := c.Format.Tamano()
	cm, usePhys := g.compuMethodActivo(c)
	v, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
	if err != nil {
		return ""
	}
	var curVal float64
	if v.Kind == binols.ValorReal {
		curVal = v.Real
	} else {
		curVal = float64(v.Entero)
	}
	if usePhys {
		curVal = cm.AValorFisico(curVal)
	}
	origVal := curVal
	base := g.hexOriginAddr()
	if len(g.imgOrig) > 0 && addr >= base {
		rel := int(addr - base)
		oSlice := make([]byte, sz)
		okO := true
		for k := 0; k < sz; k++ {
			b, okB := g.origByteAt(rel + k)
			if !okB {
				okO = false
				break
			}
			oSlice[k] = b
		}
		if okO {
			if ov, okR := leerValorEnBytes(oSlice, 0, c.Format, c.ByteOrder); okR {
				if usePhys {
					origVal = cm.AValorFisico(ov)
				} else {
					origVal = ov
				}
			}
		}
	}
	cnt := len(g.celdasSeleccionadas2D())
	delta := curVal - origVal
	var pct float64
	if math.Abs(origVal) > 1e-9 {
		pct = (delta / math.Abs(origVal)) * 100.0
	} else if math.Abs(delta) > 1e-9 {
		if delta > 0 {
			pct = 100.0
		} else {
			pct = -100.0
		}
	}
	curTxt := formatearNumDiff(curVal, c.Format, cm, false)
	oriTxt := formatearNumDiff(origVal, c.Format, cm, false)
	delTxt := formatearNumDiff(delta, c.Format, cm, true)
	if math.Abs(delta) > 1e-9 {
		return fmt.Sprintf("0x%06X => %s (%s) -> %s (%+.1f%%) | Sel: %d", g.dispAddr(addr), curTxt, oriTxt, delTxt, pct, cnt)
	}
	return fmt.Sprintf("0x%06X => %s | Sel: %d", g.dispAddr(addr), curTxt, cnt)
}

func (g *guiAppState) actualizarIndicadorSeleccion() {
	if g.lblSelInfo != 0 {
		setCtrlText(g.lblSelInfo, g.textoIndicadorSeleccion())
	}
	if g.statusBar != 0 {
		fnInvalidateRect.Call(uintptr(g.statusBar), 0, 0)
	}
}

func (g *guiAppState) offsetCeldaEn(r, col int) (uint64, *binols.Characteristic, bool) {
	if g.ecu == nil || g.img == nil || g.selCharIdx < 0 || g.selCharIdx >= len(g.ecu.Caracteristicas) {
		return 0, nil, false
	}
	c := &g.ecu.Caracteristicas[g.selCharIdx]
	if c.Address == nil {
		return 0, c, false
	}
	off, ok := g.ecu.ResolverDireccion(g.img, *c.Address)
	if !ok {
		return 0, c, false
	}
	rows, colStride := 1, 1
	if len(c.Dims) >= 2 && c.Dims[0] > 0 && c.Dims[1] > 0 {
		rows, colStride = c.Dims[0], c.Dims[1]
	} else if len(c.Dims) == 1 && c.Dims[0] > 0 {
		rows, colStride = 1, c.Dims[0]
	} else {
		rows, colStride = 8, 8
	}
	if r < 0 {
		r = 0
	}
	if col < 0 {
		col = 0
	}
	if g.viewTranspose && g.tabActiva <= 2 {
		r, col = col, r
	}
	addr := binols.CellByteOffset(off, r, col, rows, colStride, c.Format.Tamano(), c.SkipBytes, c.RowSkipBytes, c.AxisXMirror, c.AxisYMirror)
	return addr, c, true
}

func (g *guiAppState) offsetCeldaSeleccionada() (uint64, *binols.Characteristic, bool) {
	return g.offsetCeldaEn(g.selRow, g.selCol)
}

func (g *guiAppState) compuMethodActivo(c *binols.Characteristic) (*binols.CompuMethod, bool) {
	if !g.viewPhys || g.ecu == nil || c == nil || c.Conversion == "" || g.ecu.CompuMethods == nil {
		return nil, false
	}
	cm, ok := g.ecu.CompuMethods[c.Conversion]
	if !ok {
		return nil, false
	}
	return &cm, true
}

func (g *guiAppState) sincronizarValorCeldaSeleccionada() {
	if g.tabActiva == 3 {
		g.hexSincronizarValorSeleccionado()
		return
	}
	addr, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		setCtrlText(g.edtValor, "")
		g.actualizarIndicadorSeleccion()
		return
	}
	sz := c.Format.Tamano()
	var v binols.Valor
	var err error
	if g.viewOrigPreview && len(g.imgOrig) > 0 {
		base := g.hexOriginAddr()
		if addr >= base {
			if origSlice, okS := g.origSliceAt(int(addr-base), sz); okS {
				tmpImg := &binols.MemoryImage{Segmentos: []binols.Segmento{{Inicio: 0, Bytes: origSlice}}}
				v, err = binols.LeerValor(tmpImg, 0, c.Format, c.ByteOrder, sz)
			} else {
				v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
			}
		} else {
			v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
		}
	} else {
		v, err = binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
	}
	if err == nil {
		if cm, usePhys := g.compuMethodActivo(c); usePhys {
			var rawF float64
			if v.Kind == binols.ValorReal {
				rawF = v.Real
			} else {
				rawF = float64(v.Entero)
			}
			setCtrlText(g.edtValor, cm.FormatearFisico(cm.AValorFisico(rawF)))
		} else {
			setCtrlText(g.edtValor, v.String())
		}
	}
	g.actualizarIndicadorSeleccion()
}

func (g *guiAppState) aplicarValorEditado() {
	if g.tabActiva == 3 {
		g.hexAplicarValorEditado(getCtrlText(g.edtValor))
		return
	}
	g.aplicarValorEditadoTexto(getCtrlText(g.edtValor))
}

// evaluarExpresionCeldaWinOLS evalúa literales y expresiones matemáticas estilo WinOLS 5 sobre el valor actual:
//   - Porcentaje: "+10%", "-5%", "+=2.5%", "-=5%"
//   - Suma/Resta: "+50", "+=50", "-=25", "+-25" (y "-25" en formatos sin signo)
//   - Factor/División: "*1.08", "/2"
//   - Asignación explícita o literal: "=2200", "2200", "0x800", "-12.5"
func evaluarExpresionCeldaWinOLS(expr string, cur float64, fmtVal binols.ValueFormat) (float64, bool) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return 0, false
	}
	parseNum := func(t string) (float64, bool) {
		t = strings.TrimSpace(strings.ReplaceAll(t, ",", "."))
		if t == "" {
			return 0, false
		}
		if strings.HasPrefix(t, "0x") || strings.HasPrefix(t, "0X") || strings.HasPrefix(t, "-0x") || strings.HasPrefix(t, "+0x") {
			iv, err := strconv.ParseInt(t, 0, 64)
			return float64(iv), err == nil
		}
		fv, err := strconv.ParseFloat(t, 64)
		if err != nil || math.IsNaN(fv) || math.IsInf(fv, 0) {
			return 0, false
		}
		return fv, true
	}

	if strings.HasPrefix(s, "=") {
		return parseNum(s[1:])
	}
	if strings.HasSuffix(s, "%") {
		body := strings.TrimSuffix(s, "%")
		body = strings.TrimPrefix(body, "+=")
		if strings.HasPrefix(body, "-=") {
			body = "-" + body[2:]
		}
		pct, ok := parseNum(body)
		if !ok {
			return 0, false
		}
		res := cur * (1.0 + pct/100.0)
		if fmtVal != binols.FormatFloat && fmtVal != binols.FormatDouble && math.Round(res) == math.Round(cur) && pct != 0 {
			if pct > 0 {
				res = cur + 1
			} else {
				res = cur - 1
			}
		}
		return res, true
	}
	if strings.HasPrefix(s, "+=") {
		d, ok := parseNum(s[2:])
		return cur + d, ok
	}
	if strings.HasPrefix(s, "-=") || strings.HasPrefix(s, "+-") {
		d, ok := parseNum(s[2:])
		return cur - d, ok
	}
	if strings.HasPrefix(s, "*") {
		f, ok := parseNum(s[1:])
		return cur * f, ok
	}
	if strings.HasPrefix(s, "/") {
		f, ok := parseNum(s[1:])
		if !ok || math.Abs(f) < 1e-12 {
			return 0, false
		}
		return cur / f, true
	}
	if strings.HasPrefix(s, "+") {
		d, ok := parseNum(s[1:])
		return cur + d, ok
	}
	esUnsigned := fmtVal == binols.FormatUByte || fmtVal == binols.FormatUWord || fmtVal == binols.FormatULong || fmtVal == binols.FormatU64
	if strings.HasPrefix(s, "-") && esUnsigned {
		d, ok := parseNum(s[1:])
		return cur - d, ok
	}
	return parseNum(s)
}

func escribirCeldaConFormato(img *binols.MemoryImage, addr uint64, fmtVal binols.ValueFormat, byteOrder string, val float64) (string, error) {
	if fmtVal == binols.FormatFloat || fmtVal == binols.FormatDouble {
		err := binols.EscribirValorReal(img, addr, fmtVal, byteOrder, val)
		return strconv.FormatFloat(val, 'g', 6, 64), err
	}
	clamped := clampRawForFormat(fmtVal, val)
	err := binols.EscribirValor(img, addr, fmtVal, byteOrder, clamped)
	return strconv.FormatInt(clamped, 10), err
}

func (g *guiAppState) aplicarValorEditadoTexto(rawStr string) {
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	if a, b, mode, isRamp := parsearRampaProgresiva(rawStr); isRamp {
		if g.aplicarRampaProgresiva(a, b, mode) {
			return
		}
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), rawStr))
		return
	}
	toks := strings.Fields(strings.TrimSpace(rawStr))
	if len(toks) == 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), rawStr))
		return
	}
	cm, usePhys := g.compuMethodActivo(c)
	evalFmt := c.Format
	if usePhys {
		evalFmt = binols.FormatFloat
	}
	// Validar sintaxis de cada token sobre 100 antes de modificar memoria
	for _, tk := range toks {
		if _, okE := evaluarExpresionCeldaWinOLS(tk, 100.0, evalFmt); !okE {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), tk))
			return
		}
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	selCells := g.celdasSeleccionadas2D()
	sz := c.Format.Tamano()
	var patches []editPatch
	idxVal := 0
	lastFormatted := ""
	for _, rc := range selCells {
		r, col := rc[0], rc[1]
		addr, _, okA := g.offsetCeldaEn(r, col)
		if !okA {
			continue
		}
		tk := toks[0]
		if len(toks) > 1 {
			if idxVal < len(toks) {
				tk = toks[idxVal]
			} else {
				tk = toks[len(toks)-1]
			}
			idxVal++
		}
		curRaw := 0.0
		if vCur, errR := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz); errR == nil {
			if vCur.Kind == binols.ValorReal {
				curRaw = vCur.Real
			} else {
				curRaw = float64(vCur.Entero)
			}
		}
		curEval := curRaw
		if usePhys {
			curEval = cm.AValorFisico(curRaw)
		}
		targetVal, okE := evaluarExpresionCeldaWinOLS(tk, curEval, evalFmt)
		if !okE {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_invalid_expr", "Invalid value or expression: '%s'"), tk))
			return
		}
		targetRaw := targetVal
		if usePhys {
			targetRaw = cm.AValorCrudo(targetVal)
		}
		antes, _ := g.img.Read(addr, sz)
		fmtTxt, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, targetRaw)
		if err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_write_err", "Error writing value: %v"), err))
			return
		}
		if usePhys {
			actualRaw := targetRaw
			if vNew, errN := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz); errN == nil {
				if vNew.Kind == binols.ValorReal {
					actualRaw = vNew.Real
				} else {
					actualRaw = float64(vNew.Entero)
				}
			}
			physTxt := cm.FormatearFisico(cm.AValorFisico(actualRaw))
			if c.Unit != "" {
				lastFormatted = physTxt + " " + c.Unit
			} else {
				lastFormatted = physTxt
			}
		} else {
			lastFormatted = fmtTxt
		}
		despues, _ := g.img.Read(addr, sz)
		patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
	}
	if len(patches) == 0 {
		return
	}
	g.lastEditOp = lastEditAction{Kind: "expr", Expr: strings.TrimSpace(rawStr)}
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("%s [%d,%d]=%s", c.Nombre, r0, c0, lastFormatted)
	} else {
		desc = fmt.Sprintf("%s [%d,%d..%d,%d] (%d)", c.Nombre, r0, c0, r1, c1, len(patches))
	}
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	if len(patches) == 1 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_edited_cell_val", "%s [%d,%d] = %s in memory (press 'Save' to write to disk)"), c.Nombre, r0, c0, lastFormatted))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_edited_range", "%s [%d,%d..%d,%d] (%d celdas editadas en memoria)"), c.Nombre, r0, c0, r1, c1, len(patches)))
	}
}

func (g *guiAppState) aplicarAjustePct(pct float64) {
	if g.tabActiva == 3 {
		g.hexAplicarAjustePct(pct)
		return
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	cm, usePhys := g.compuMethodActivo(c)
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	selCells := g.celdasSeleccionadas2D()
	sz := c.Format.Tamano()
	var patches []editPatch
	ultimoTxt := ""
	for _, rc := range selCells {
		r, col := rc[0], rc[1]
		addr, _, okA := g.offsetCeldaEn(r, col)
		if !okA {
			continue
		}
		v, err := binols.LeerValor(g.img, addr, c.Format, c.ByteOrder, sz)
		if err != nil {
			continue
		}
		var cur float64
		if v.Kind == binols.ValorReal {
			cur = v.Real
		} else {
			cur = float64(v.Entero)
		}
		var target float64
		if usePhys {
			curP := cm.AValorFisico(cur)
			target = cm.AValorCrudo(curP * (1.0 + pct/100.0))
		} else {
			target = cur * (1.0 + pct/100.0)
		}
		if c.Format != binols.FormatFloat && c.Format != binols.FormatDouble && math.Round(target) == math.Round(cur) && pct != 0 {
			if pct > 0 {
				target = cur + 1
			} else {
				target = cur - 1
			}
		}
		antes, _ := g.img.Read(addr, sz)
		fmtTxt, err := escribirCeldaConFormato(g.img, addr, c.Format, c.ByteOrder, target)
		if err != nil {
			g.actualizarTituloYEstado(fmt.Sprintf(tr("st_write_err", "Error writing value: %v"), err))
			return
		}
		despues, _ := g.img.Read(addr, sz)
		patches = append(patches, editPatch{addr: addr, antes: antes, despues: despues})
		if usePhys {
			ultimoTxt = cm.FormatearFisico(cm.AValorFisico(target))
		} else {
			ultimoTxt = fmtTxt
		}
	}
	if len(patches) == 0 {
		return
	}
	g.lastEditOp = lastEditAction{Kind: "pct", Pct: pct}
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("%s [%d,%d] %+.0f%%", c.Nombre, r0, c0, pct)
	} else {
		desc = fmt.Sprintf("%s [%d,%d..%d,%d] (%d) %+.0f%%", c.Nombre, r0, c0, r1, c1, len(patches), pct)
	}
	g.registrarEdicionPatches(patches, desc)
	g.dirty = true
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	if len(patches) == 1 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_pct_cell_val", "%s [%d,%d] %+.1f%% -> %s"), c.Nombre, r0, c0, pct, ultimoTxt))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_pct_range", "%s [%d,%d..%d,%d] (%d celdas) %+.0f%%"), c.Nombre, r0, c0, r1, c1, len(patches), pct))
	}
}

func (g *guiAppState) restaurarValorOriginal() {
	if g.tabActiva == 3 {
		g.hexRestaurarOriginal()
		return
	}
	if len(g.imgOrig) == 0 {
		g.actualizarTituloYEstado(tr("st_select_char", "Select a characteristic with definition and binary loaded."))
		return
	}
	_, c, ok := g.offsetCeldaSeleccionada()
	if !ok {
		return
	}
	sz := c.Format.Tamano()
	base := uint64(0)
	if len(g.img.Segmentos) > 0 {
		base = g.img.Segmentos[0].Inicio
	}
	r0, c0, r1, c1 := g.rango2DSeleccionado()
	selCells := g.celdasSeleccionadas2D()
	var patches []editPatch
	for _, rc := range selCells {
		r, col := rc[0], rc[1]
		addr, _, okA := g.offsetCeldaEn(r, col)
		if !okA || addr < base || int(addr-base)+sz > len(g.imgOrig) {
			continue
		}
		rel := int(addr - base)
		antes, _ := g.img.Read(addr, sz)
		origSlice := make([]byte, sz)
		okOrig := true
		for k := 0; k < sz; k++ {
			b, okB := g.origByteAt(rel + k)
			if !okB {
				okOrig = false
				break
			}
			origSlice[k] = b
		}
		if !okOrig {
			continue
		}
		diff := false
		for k := 0; k < sz && k < len(antes); k++ {
			if antes[k] != origSlice[k] {
				diff = true
				break
			}
		}
		if !diff {
			continue
		}
		if err := g.img.Write(addr, origSlice); err != nil {
			continue
		}
		patches = append(patches, editPatch{addr: addr, antes: antes, despues: origSlice})
	}
	if len(patches) == 0 {
		g.actualizarTituloYEstado(tr("st_sel_already_orig", "Las celdas seleccionadas ya coinciden con el original (0 cambios)"))
		return
	}
	var desc string
	if len(patches) == 1 {
		desc = fmt.Sprintf("Restaurar %s [%d,%d]", c.Nombre, r0, c0)
	} else {
		desc = fmt.Sprintf("Restaurar %s [%d,%d..%d,%d] (%d)", c.Nombre, r0, c0, r1, c1, len(patches))
	}
	g.registrarEdicionPatches(patches, desc)
	g.sincronizarValorCeldaSeleccionada()
	if g.tabActiva <= 3 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	} else {
		g.mostrarSeleccion()
	}
	if len(patches) == 1 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_restored_cell", "%s [%d,%d] restaurado al valor original"), c.Nombre, r0, c0))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_restored_range", "%s [%d,%d..%d,%d] (%d celdas) restauradas al original"), c.Nombre, r0, c0, r1, c1, len(patches)))
	}
}

func (g *guiAppState) guardarBinario() {
	if g.img == nil || g.binPath == "" {
		g.actualizarTituloYEstado(tr("st_no_bin", "No hay binario cargado para guardar."))
		return
	}
	// Si el binario proviene de un contenedor (.ols/.olsx/.zip), redirigir a Guardar como (.bin/.hex/.s19)
	if strings.Contains(g.binPath, "::") {
		g.guardarBinarioComo()
		return
	}
	csFixed := 0
	if g.autoFixCSOnSave && g.dirty {
		csFixed = g.recalcularChecksumsAntesDeGuardar()
	}
	bak := withExtensionBak(g.binPath)
	copyFileBestEffort(g.binPath, bak)
	// Guardado atómico seguro: escribir en temporal y reemplazar tras validar escritura completa
	tmpPath := g.binPath + ".binols.tmp"
	if err := binols.EscribirImagen(tmpPath, g.img, g.imgFmt); err != nil {
		_ = os.Remove(tmpPath)
		g.actualizarTituloYEstado(fmt.Sprintf("Error al guardar: %v", err))
		return
	}
	if err := os.Rename(tmpPath, g.binPath); err != nil {
		_ = os.Remove(g.binPath)
		if err2 := os.Rename(tmpPath, g.binPath); err2 != nil {
			_ = os.Remove(tmpPath)
			g.actualizarTituloYEstado(fmt.Sprintf("Error reemplazando archivo: %v", err2))
			return
		}
	}
	g.dirty = false
	g.limpiarAutosaveActual()
	g.aprenderYCompartirProyectoGuardado()
	oobPreflight := g.verificarPreflightGuardado()
	prefSuf := ""
	if oobPreflight > 0 {
		prefSuf = fmt.Sprintf(" [Preflight: %d OOB]", oobPreflight)
	}
	if csFixed > 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_saved_bak_cs", "Guardado atómico %s (%d checksums recalculados, .bak en %s)"), filepath.Base(g.binPath), csFixed, filepath.Base(bak)) + prefSuf)
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_saved_bak", "Guardado atómico %s (copia en %s)"), filepath.Base(g.binPath), filepath.Base(bak)) + prefSuf)
	}
}

func (g *guiAppState) guardarBinarioComo() {
	if g.img == nil {
		g.actualizarTituloYEstado("No hay binario cargado para guardar.")
		return
	}
	defName := "binols_mod.bin"
	if g.binPath != "" {
		cleanPath := g.binPath
		if idx := strings.Index(cleanPath, "::"); idx > 0 {
			cleanPath = cleanPath[:idx]
		}
		base := strings.TrimSuffix(filepath.Base(cleanPath), filepath.Ext(cleanPath))
		ext := strings.ToLower(filepath.Ext(cleanPath))
		if ext == "" || ext == ".ols" || ext == ".olsx" || ext == ".zip" {
			ext = ".bin"
		}
		defName = base + "_mod" + ext
	}
	flt := makeFilterUTF16(
		tr("flt_bin_raw", "Raw Binary (*.bin;*.mpc;*.fls;*.ori;*.mod)"), "*.bin;*.mpc;*.fls;*.ori;*.mod",
		"Intel HEX (*.hex)", "*.hex",
		"Motorola S-Record (*.s19;*.s28;*.s29)", "*.s19;*.s28;*.s29",
		tr("flt_all", "All Files (*.*)"), "*.*",
	)
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("dlg_save_bin_as", "Save binary as..."), defName, flt)
	if !ok {
		return
	}
	if filepath.Ext(dst) == "" {
		dst += ".bin"
	}
	if !g.preguntarGuardarNuevaVersionAlExportar(dst) {
		return
	}
	dstFmt := binols.FormatoPorExtension(dst)
	csFixed := 0
	if g.autoFixCSOnSave && g.dirty {
		csFixed = g.recalcularChecksumsAntesDeGuardar()
	}
	tmpPath := dst + ".binols.tmp"
	if err := binols.EscribirImagen(tmpPath, g.img, dstFmt); err != nil {
		_ = os.Remove(tmpPath)
		g.actualizarTituloYEstado(fmt.Sprintf("Error al guardar como: %v", err))
		return
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		_ = os.Remove(dst)
		if err2 := os.Rename(tmpPath, dst); err2 != nil {
			_ = os.Remove(tmpPath)
			g.actualizarTituloYEstado(fmt.Sprintf("Error reemplazando archivo: %v", err2))
			return
		}
	}
	g.binPath = dst
	g.imgFmt = dstFmt
	g.dirty = false
	g.limpiarAutosaveActual()
	g.aprenderYCompartirProyectoGuardado()
	if csFixed > 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_saved_as_cs", "Guardado como %s [%s] (%d checksums recalculados)"), filepath.Base(dst), dstFmt.Nombre(), csFixed))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_saved_as", "Guardado como %s [%s]"), filepath.Base(dst), dstFmt.Nombre()))
	}
}

func (g *guiAppState) exportarCSV() {
	if g.ecu == nil {
		g.actualizarTituloYEstado("Carga un A2L primero.")
		return
	}
	flt := makeFilterUTF16(tr("flt_csv", "CSV Files (*.csv)"), "*.csv", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("dlg_exp_csv", "Export map table to CSV"), "export_binols.csv", flt)
	if !ok {
		return
	}
	var sb strings.Builder
	sb.WriteString("nombre,tipo,direccion,valor,unidad\n")
	for _, c := range g.ecu.Caracteristicas {
		dirStr, valStr := "-", ""
		if c.Address != nil {
			dirStr = fmt.Sprintf("0x%X", *c.Address)
			if g.img != nil {
				if off, okR := g.ecu.ResolverDireccion(g.img, *c.Address); okR {
					if v, err := binols.LeerValor(g.img, off, c.Format, c.ByteOrder, c.Format.Tamano()); err == nil {
						valStr = v.String()
					}
				}
			}
		}
		fmt.Fprintf(&sb, "%s,%s,%s,%s,%s\n", c.Nombre, c.Format.Nombre(), dirStr, valStr, c.Unit)
	}
	if err := os.WriteFile(dst, []byte(sb.String()), 0644); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error exportando CSV: %v", err))
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_exp_csv", "Exportadas %d características a %s"), len(g.ecu.Caracteristicas), filepath.Base(dst)))
}

// exportarXLSX genera un libro Excel (.xlsx) OOXML nativo multi-hoja (Resumen, Mapas con
// valores crudos y físicos CompuMethod, Mapa_Activo con ejes reales y Diff) sin dependencias.
func (g *guiAppState) exportarXLSX() {
	if g.ecu == nil && g.img == nil {
		g.actualizarTituloYEstado("Carga una definición (A2L/XDF/KP) o un Binario primero.")
		return
	}
	flt := makeFilterUTF16(tr("flt_xlsx", "Excel Workbook (*.xlsx)"), "*.xlsx", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("dlg_exp_xlsx", "Export project to Excel (.xlsx)"), "export_binols.xlsx", flt)
	if !ok {
		return
	}
	if !strings.EqualFold(filepath.Ext(dst), ".xlsx") {
		dst += ".xlsx"
	}
	if err := binols.ExportarXLSX(dst, g.ecu, g.img, g.imgOrig, g.selCharIdx, g.a2lPath, g.binPath); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error exportando XLSX: %v", err))
		return
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_exp_xlsx", "Exportado Excel (.xlsx): %s"), filepath.Base(dst)))
}

// compararConOtroBinario carga un binario de referencia en g.imgOrig, lo registra en Cmp:/Ver:,
// actualiza el panel de diferencias y refleja las diferencias en vivo en todos los mapas y Hexdump.
func (g *guiAppState) compararConOtroBinario() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		return
	}
	flt := makeFilterUTF16("ECU Images (*.bin;*.mpc;*.fls;*.ori;*.mod;*.bak;*.epr;*.dec;*.read;*.hex;*.s19;*.s28;*.s37)", "*.bin;*.mpc;*.fls;*.ori;*.mod;*.bak;*.epr;*.dec;*.read;*.hex;*.s19;*.s28;*.s37", "All (*.*)", "*.*")
	p, ok := dialogAbrirArchivo(g.hwnd, tr("cmp_bin", "Comparar con otro binario (Diff)..."), flt)
	if !ok || p == "" {
		return
	}
	g.compararConRutaBinario(p)
}

func (g *guiAppState) compararConRutaBinario(p string) bool {
	if g == nil || g.img == nil || p == "" {
		return false
	}
	refImg, _, err := binols.LeerImagenConFormato(p)
	if err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error: %v", err))
		return false
	}
	refBytes := append([]byte(nil), refImg.ABin()...)
	g.imgOrig = refBytes
	refName := filepath.Base(p)
	g.cmpRefLabel = refName

	// Registrar también en el proyecto para que aparezca en Ver: y Cmp: manteniendo activa la imagen actual
	if g.asegurarProyectoInicializado() && g.proyecto != nil {
		prevActive := g.proyecto.ActiveVersion
		exists := false
		for _, v := range g.proyecto.Versions {
			if strings.EqualFold(v.Name, refName) {
				exists = true
				break
			}
		}
		if !exists {
			g.proyecto.AgregarVersion(refName, "Compare reference binary", refBytes)
			if prevActive >= 0 && prevActive < len(g.proyecto.Versions) {
				g.proyecto.ActiveVersion = prevActive
			}
		}
	}

	// Si los tamaños difieren (p.ej. lectura Boot completa vs lectura OBD parcial), auto-alinear diffOffset
	if curBytes := g.img.ABin(); len(curBytes) != len(g.imgOrig) {
		g.diffOffset = autoDetectarDiffOffset(curBytes, g.imgOrig)
	} else {
		g.diffOffset = 0
	}
	g.sincronizarBarraContextoInline()
	g.recalcularListaDiferencias()
	g.refrescarLista()
	if !g.diffPanelVisible && g.hwnd != 0 {
		g.togglePanelDiferencias()
	}
	if g.tabActiva >= 4 && g.ecu != nil && len(g.ecu.Caracteristicas) > 0 && g.selCharIdx >= 0 {
		g.seleccionarTab(0)
	} else if g.tabActiva >= 4 {
		g.mostrarDiferenciasBinario()
	}
	if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_active", "Diff active: %s vs %s (%d diffs)"), refName, filepath.Base(g.binPath), len(g.diffEntries)))
	return true
}

// detectarMapasPotencialesGUI escanea el binario actual sin A2L/XDF y carga
// los mapas 16-bit plausibles clasificados con el Motor Neuronal en el explorador de mapas.
func (g *guiAppState) detectarMapasPotencialesGUI() {
	g.iniciarDeteccionMapasPotenciales(false)
}

func (g *guiAppState) iniciarDeteccionMapasPotenciales(autoMode bool) {
	if g.img == nil {
		if !autoMode {
			g.actualizarTituloYEstado(tr("st_open_bin_first", "Open a main binary (Ctrl+B) first."))
		}
		return
	}
	if g.hwnd == 0 {
		eng := g.obtenerNeuralEngine()
		ecu := binols.DetectarMapasPotencialesConMotor(g.img, filepath.Base(g.binPath), 512, eng)
		g.aplicarMapasPotencialesDetectados(ecu, filepath.Base(g.binPath), autoMode)
		return
	}
	g.csMu.Lock()
	if g.detMapsRunning {
		if !autoMode {
			// Si el usuario solicitó explícitamente detección manual mientras corría la automática, promover a manual
			g.detMapsAuto = false
		}
		g.csMu.Unlock()
		return
	}
	g.detMapsRunning = true
	g.detMapsAuto = autoMode
	gen := g.detMapsGen
	g.csMu.Unlock()

	segs := make([]binols.Segmento, len(g.img.Segmentos))
	for i, s := range g.img.Segmentos {
		segs[i] = binols.Segmento{Inicio: s.Inicio, Bytes: append([]byte(nil), s.Bytes...)}
	}
	imgSnap := &binols.MemoryImage{Segmentos: segs}
	binBase := filepath.Base(g.binPath)
	hwnd := g.hwnd
	if !autoMode {
		g.actualizarTituloYEstado(tr("st_detecting_maps_bg", "Detectando mapas potenciales en segundo plano..."))
	}

	go func() {
		eng := g.obtenerNeuralEngine()
		ecu := binols.DetectarMapasPotencialesConMotor(imgSnap, binBase, 512, eng)
		g.csMu.Lock()
		if g.detMapsGen == gen {
			g.detMapsRes = ecu
			g.detMapsBinName = binBase
		} else {
			g.detMapsRes = nil
		}
		g.detMapsRunning = false
		g.csMu.Unlock()
		fnPostMessageW.Call(uintptr(hwnd), gWMAppDetectMapsDone, 0, 0)
	}()
}

func (g *guiAppState) aplicarMapasPotencialesDetectados(ecu *binols.Ecu, binBase string, autoMode bool) {
	if ecu == nil || len(ecu.Caracteristicas) == 0 {
		if !autoMode {
			g.actualizarTituloYEstado(tr("st_no_pot_maps", "No potential maps detected in this binary."))
		}
		return
	}
	if autoMode && (g.ecu != nil || g.img == nil) {
		return
	}
	nnCount := 0
	for _, c := range ecu.Caracteristicas {
		if strings.Contains(c.NotaOrigen, "[NN ") {
			nnCount++
		}
	}
	g.ecu = ecu
	g.a2l = nil
	g.a2lPath = binBase + " [Potential Maps]"
	g.selCharIdx = 0
	g.gridRowOff = 0
	g.gridColOff = 0
	g.listSortCol = 3
	g.listSortDesc = true
	setCtrlText(g.btnSesion, tr("session", "Sesión")+": "+truncFase3(g.a2lPath, 24))
	g.refrescarLista()
	if !autoMode {
		g.viewBin2D = true
		g.showPreview3D = true
		g.centrarBin2DEnMapaActivo()
		g.seleccionarTab(1)
		g.actualizarVista()
	} else if g.canvas != 0 {
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	}
	if nnCount > 0 {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_pot_maps_nn", "Detectados %d mapas potenciales (%d clasificados por Motor Neuronal) en %s"), len(ecu.Caracteristicas), nnCount, binBase))
	} else {
		g.actualizarTituloYEstado(fmt.Sprintf(tr("st_pot_maps_found", "Detectados %d mapas potenciales (ordenados por Size) en %s"), len(ecu.Caracteristicas), binBase))
	}
}

func (g *guiAppState) exportarXDFGUI() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(tr("st_no_maps_export", "No hay mapas definidos para exportar."))
		return
	}
	flt := makeFilterUTF16("TunerPro Map Pack (*.xdf)", "*.xdf", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("dlg_exp_xdf", "Export Map Pack (.xdf)"), "binols_mappack.xdf", flt)
	if !ok {
		return
	}
	if !strings.EqualFold(filepath.Ext(dst), ".xdf") {
		dst += ".xdf"
	}
	if err := binols.ExportarXDF(dst, g.ecu); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error exportando XDF: %v", err))
		return
	}
	g.aprenderYCompartirProyectoGuardado()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_exp_xdf", "Map Pack exportado (%d mapas): %s"), len(g.ecu.Caracteristicas), filepath.Base(dst)))
}

func (g *guiAppState) exportarA2LGUI() {
	if g.ecu == nil || len(g.ecu.Caracteristicas) == 0 {
		g.actualizarTituloYEstado(tr("st_no_maps_export", "No hay mapas definidos para exportar."))
		return
	}
	defName := "binols_mappack.a2l"
	if g.binPath != "" {
		base := strings.TrimSuffix(filepath.Base(g.binPath), filepath.Ext(g.binPath))
		if base != "" {
			defName = base + ".a2l"
		}
	}
	flt := makeFilterUTF16("ASAP2 / A2L (*.a2l)", "*.a2l", tr("flt_all", "All Files (*.*)"), "*.*")
	dst, ok := dialogGuardarArchivo(g.hwnd, tr("dlg_exp_a2l", "Export definitions to A2L (.a2l)"), defName, flt)
	if !ok {
		return
	}
	if !strings.EqualFold(filepath.Ext(dst), ".a2l") {
		dst += ".a2l"
	}
	if err := binols.ExportarA2L(dst, g.ecu); err != nil {
		g.actualizarTituloYEstado(fmt.Sprintf("Error exportando A2L: %v", err))
		return
	}
	g.aprenderYCompartirProyectoGuardado()
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_exp_a2l", "A2L exportado (%d mapas): %s"), len(g.ecu.Caracteristicas), filepath.Base(dst)))
}

// evaluarPluginChecksumGUI carga un archivo JSON externo de reglas de checksum
// y muestra el resultado de verificación sobre la imagen abierta.
func (g *guiAppState) evaluarPluginChecksumGUI() {
	if g.img == nil {
		g.actualizarTituloYEstado(tr("st_open_bin_first", "Abre un binario primero (Ctrl+B)."))
		return
	}
	flt := makeFilterUTF16(tr("flt_cs_plugin", "Checksum Plugin JSON (*.json)"), "*.json", tr("flt_all", "All Files (*.*)"), "*.*")
	p, ok := dialogAbrirArchivo(g.hwnd, tr("dlg_load_cs_plugin", "Select Checksum plugin (.json)"), flt)
	if !ok {
		return
	}
	res, err := binols.EvaluarPluginChecksumJSON(p, g.img)
	if err != nil {
		g.seleccionarTab(4)
		g.dash.infoTitulo = fmt.Sprintf("Plugin Checksum — Error (%s)", filepath.Base(p))
		g.dash.infoLineas = []string{fmt.Sprintf("No se pudo evaluar el plugin: %v", err)}
		setCtrlText(g.edtDetalle, fmt.Sprintf("Error en plugin Checksum:\n%v", err))
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		g.actualizarTituloYEstado("Error cargando plugin Checksum")
		return
	}
	var sb strings.Builder
	var infoLines []string
	fmt.Fprintf(&sb, "=== PLUGIN CHECKSUM: %s ===\n\n", filepath.Base(p))
	okCnt, diffCnt := 0, 0
	for _, r := range res {
		var line string
		if r.Error != "" {
			line = fmt.Sprintf("[ERR]  %-22s (%s) -> %s", r.Regla, r.Algoritmo, r.Error)
		} else if r.OK {
			okCnt++
			line = fmt.Sprintf("[OK]   %-22s (%s @ 0x%X) = 0x%X", r.Regla, r.Algoritmo, r.OffsetCS, r.Calculado)
		} else {
			diffCnt++
			line = fmt.Sprintf("[DIFF] %-22s (%s @ 0x%X) almacen=0x%X calc=0x%X", r.Regla, r.Algoritmo, r.OffsetCS, r.Almacen, r.Calculado)
		}
		sb.WriteString(line + "\n")
		infoLines = append(infoLines, line)
	}
	g.seleccionarTab(4)
	g.dash.infoTitulo = fmt.Sprintf("Plugin Checksum: %s (%d OK, %d DIFF)", filepath.Base(p), okCnt, diffCnt)
	g.dash.infoLineas = infoLines
	setCtrlText(g.edtDetalle, sb.String())
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf("Plugin %s: %d OK, %d DIFF", filepath.Base(p), okCnt, diffCnt))
}

func (g *guiAppState) ejecutarVerificacion() {
	if g.ecu == nil || g.img == nil {
		g.dash.verDone = false
		setCtrlText(g.edtDetalle, "Carga un A2L y un Binario primero para verificar.")
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		return
	}
	fuera, sinTipo, conDir := 0, 0, 0
	var fallos []string
	var sb strings.Builder
	sb.WriteString("=== VERIFICACIÓN A2L + BINARIO ===\n\n")
	for _, c := range g.ecu.Caracteristicas {
		if c.Address != nil {
			conDir++
			if _, ok := g.ecu.ResolverDireccion(g.img, *c.Address); !ok {
				fuera++
				if fuera <= 20 {
					line := fmt.Sprintf("FALLO '%s' -> 0x%X fuera de la imagen", c.Nombre, *c.Address)
					fallos = append(fallos, line)
					sb.WriteString(line + "\n")
				}
			}
		}
		if c.Format == binols.FormatOtro {
			sinTipo++
		}
	}
	g.dash.verDone = true
	g.dash.verTotal = len(g.ecu.Caracteristicas)
	g.dash.verConDir = conDir
	g.dash.verFuera = fuera
	g.dash.verSinTipo = sinTipo
	g.dash.verFallos = fallos
	fmt.Fprintf(&sb, "Características comprobadas: %d\n", len(g.ecu.Caracteristicas))
	fmt.Fprintf(&sb, "Con dirección válida:        %d\n", conDir)
	fmt.Fprintf(&sb, "Fuera de la imagen:          %d\n", fuera)
	fmt.Fprintf(&sb, "Tipos no estándar:           %d\n", sinTipo)
	if fuera == 0 && conDir > 0 && sinTipo < len(g.ecu.Caracteristicas) {
		sb.WriteString("\nResultado: OK (0 fallos)\n")
	} else {
		sb.WriteString("\nResultado: CON FALLOS\n")
	}
	setCtrlText(g.edtDetalle, sb.String())
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("st_ver_summary_fmt", "Verificación: %d comprobadas, %d fuera, %d sin tipo"), len(g.ecu.Caracteristicas), fuera, sinTipo))
}

func (g *guiAppState) ejecutarChecksums() {
	if g.img == nil {
		setCtrlText(g.edtDetalle, tr("cs_empty", "Carga un archivo binario para escanear bloques de checksum."))
		return
	}
	g.csMu.Lock()
	if g.csRunning {
		g.csMu.Unlock()
		setCtrlText(g.edtDetalle, tr("st_cs_scanning_bg", "Escaneando checksums en segundo plano..."))
		return
	}
	g.csRunning = true
	g.csMu.Unlock()

	// Clonar segmentos para escanear en goroutine sin bloquear el hilo de la GUI Win32
	segs := make([]binols.Segmento, len(g.img.Segmentos))
	for i, s := range g.img.Segmentos {
		segs[i] = binols.Segmento{Inicio: s.Inicio, Bytes: append([]byte(nil), s.Bytes...)}
	}
	imgSnap := &binols.MemoryImage{Segmentos: segs}
	binName := filepath.Base(g.binPath)
	totalBytes := g.img.TotalBytes()
	hwnd := g.hwnd

	g.dash.csRunning = true
	setCtrlText(g.edtDetalle, fmt.Sprintf("=== %s (%s, %d B) ===\n\n%s", tr("tab_cs", "Checksums"), binName, totalBytes, tr("st_cs_scanning_bg", "Scanning checksums in background...")))
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(tr("st_cs_scanning_bg", "Scanning checksums in background..."))

	go func() {
		t0 := time.Now()
		var aplics []binols.AplicacionPerfil
		ex := true
		rsaWarn := ""
		strRes := binols.DetectarChecksumsEstructurales(imgSnap)
		if strRes.AlertaRSA {
			rsaWarn = tr("cs_rsa_warn", "WARNING: TriCore TPROT/RSA detected — CRC32 blocks are recalculated, but RSA signature requires unlocked bootloader/TPROT-off.")
		}
		if len(strRes.Bloques) > 0 {
			aplics = make([]binols.AplicacionPerfil, 0, len(strRes.Bloques))
			for _, b := range strRes.Bloques {
				aplics = append(aplics, binols.AplicacionPerfil{
					Perfil:            b.PerfilID,
					Familia:           b.Familia,
					Algoritmo:         b.Algoritmo,
					DireccionChecksum: b.ChecksumOff,
					Inicio:            b.Inicio,
					Fin:               b.Fin,
					Esperado:          b.Esperado,
					Actual:            b.Actual,
				})
			}
		} else {
			lim := binols.LimitesDefecto(0, uint64(totalBytes))
			aplics, ex = binols.EscanearTodosPerfilesEstado(imgSnap, lim)
		}
		ms := time.Since(t0).Milliseconds()

		type resumenPerfil struct {
			nombre   string
			ok, diff int
		}
		porPerfil := map[string]*resumenPerfil{}
		okTot, diffTot := 0, 0
		var diffs, oks []binols.AplicacionPerfil
		for _, a := range aplics {
			rp, ok := porPerfil[a.Perfil]
			if !ok {
				rp = &resumenPerfil{nombre: a.Perfil}
				porPerfil[a.Perfil] = rp
			}
			if a.Actual != a.Esperado {
				rp.diff++
				diffTot++
				diffs = append(diffs, a)
			} else {
				rp.ok++
				okTot++
				oks = append(oks, a)
			}
		}
		perfiles := make([]*resumenPerfil, 0, len(porPerfil))
		for _, rp := range porPerfil {
			perfiles = append(perfiles, rp)
		}
		sort.Slice(perfiles, func(i, j int) bool {
			if perfiles[i].diff != perfiles[j].diff {
				return perfiles[i].diff > perfiles[j].diff
			}
			return perfiles[i].nombre < perfiles[j].nombre
		})

		var sb strings.Builder
		fmt.Fprintf(&sb, "=== ESCANEO DE CHECKSUMS (%s) ===\n", binName)
		fmt.Fprintf(&sb, "Tiempo: %d ms  |  Bloques: %d (%d OK, %d DIFF)  |  Perfiles: %d  |  Exhaustivo: %v\n\n",
			ms, len(aplics), okTot, diffTot, len(perfiles), ex)
		if rsaWarn != "" {
			fmt.Fprintf(&sb, "[!] %s\n\n", rsaWarn)
		}
		if len(perfiles) == 0 {
			sb.WriteString("No se encontraron bloques de checksum conocidos en esta imagen.\n")
		} else {
			sb.WriteString("--- Resumen por perfil ---\n")
			for _, rp := range perfiles {
				fmt.Fprintf(&sb, "  %-14s  OK=%-5d  DIFF=%d\n", rp.nombre, rp.ok, rp.diff)
			}
			if len(diffs) > 0 {
				sb.WriteString("\n--- Bloques con diferencia [DIFF] (requieren recálculo) ---\n")
				for i, a := range diffs {
					if i >= 60 {
						fmt.Fprintf(&sb, "  ... (%d bloques DIFF más)\n", len(diffs)-60)
						break
					}
					fmt.Fprintf(&sb, "  [DIFF] %-10s | 0x%06X..0x%06X | actual=0x%X esperado=0x%X\n", a.Perfil, a.Inicio, a.Fin, a.Actual, a.Esperado)
				}
			}
			if len(oks) > 0 {
				sb.WriteString("\n--- Primeros bloques conformes [OK] ---\n")
				for i, a := range oks {
					if i >= 40 {
						fmt.Fprintf(&sb, "  ... (%d bloques OK más)\n", len(oks)-40)
						break
					}
					fmt.Fprintf(&sb, "  [OK]   %-10s | 0x%06X..0x%06X | valor=0x%X\n", a.Perfil, a.Inicio, a.Fin, a.Actual)
				}
			}
		}

		var dPerfs []dashProfileStat
		for _, rp := range perfiles {
			dPerfs = append(dPerfs, dashProfileStat{Nombre: rp.nombre, OK: rp.ok, Diff: rp.diff})
		}
		var dRows []dashChecksumRow
		if rsaWarn != "" {
			dRows = append(dRows, dashChecksumRow{
				Estado:  "RSA!",
				Perfil:  "TPROT/RSA",
				Rango:   "TriCore Signature",
				Detalle: "Unlocked bootloader / TPROT-off required",
				EsDiff:  true,
			})
		}
		for i, a := range diffs {
			if i >= 60 {
				break
			}
			dRows = append(dRows, dashChecksumRow{
				Estado:  "DIFF",
				Perfil:  a.Perfil,
				Rango:   fmt.Sprintf("0x%06X .. 0x%06X", a.Inicio, a.Fin),
				Detalle: fmt.Sprintf("act=0x%X esp=0x%X", a.Actual, a.Esperado),
				EsDiff:  true,
			})
		}
		for i, a := range oks {
			if i >= 40 {
				break
			}
			dRows = append(dRows, dashChecksumRow{
				Estado:  "OK",
				Perfil:  a.Perfil,
				Rango:   fmt.Sprintf("0x%06X .. 0x%06X", a.Inicio, a.Fin),
				Detalle: fmt.Sprintf("0x%X", a.Actual),
				EsDiff:  false,
			})
		}

		g.csMu.Lock()
		g.csText = sb.String()
		g.csStatus = fmt.Sprintf(tr("st_cs_done_fmt", "Checksums: %d OK, %d DIFF across %d profile(s) (%d ms)"), okTot, diffTot, len(perfiles), ms)
		g.csPerfilesT = dPerfs
		g.csRowsT = dRows
		g.csMsT = ms
		g.csOKT = okTot
		g.csDiffT = diffTot
		g.csExT = ex
		g.csRunning = false
		g.csMu.Unlock()
		fnPostMessageW.Call(uintptr(hwnd), gWMAppChecksumsDone, 0, 0)
	}()
}

func (g *guiAppState) ejecutarQuickFix() {
	if g.ecu == nil || g.img == nil {
		g.dash.qfDone = false
		setCtrlText(g.edtDetalle, tr("qf_empty", "Carga un A2L y un Binario primero para ejecutar QuickFix."))
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		return
	}
	props := binols.ProponerQuickFix(g.ecu, g.ecu.Caracteristicas, binols.ReglasPorDefecto(), g.img)
	g.dash.qfDone = true
	g.dash.qfProps = nil
	var sb strings.Builder
	fmt.Fprintf(&sb, "=== %s (%d %s) ===\n\n", tr("tab_qf", "QuickFix"), len(props), tr("qf_props_badge", "PROPUESTAS"))
	if len(props) == 0 {
		sb.WriteString(tr("qf_ok_sub", "Ningún QuickFix pendiente: la calibración está conforme.") + "\n")
	} else {
		for i := range props {
			if i >= 150 {
				fmt.Fprintf(&sb, "... (+%d)\n", len(props)-150)
				break
			}
			txt := props[i].Texto()
			g.dash.qfProps = append(g.dash.qfProps, txt)
			fmt.Fprintf(&sb, "  %s\n", txt)
		}
	}
	setCtrlText(g.edtDetalle, sb.String())
	fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
	g.actualizarTituloYEstado(fmt.Sprintf(tr("qf_status_fmt", "QuickFix: %d propuesta(s)"), len(props)))
}

var fnNativaGetClassNameW = u32.NewProc("GetClassNameW")

func isWin32EditControl(h syscall.Handle) bool {
	if h == 0 {
		return false
	}
	var buf [32]uint16
	n, _, _ := fnNativaGetClassNameW.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if n == 0 {
		return false
	}
	return strings.EqualFold(syscall.UTF16ToString(buf[:n]), "Edit")
}

func (g *guiAppState) actualizarVista() {
	for _, h := range []syscall.Handle{g.btn8Bit, g.btn16Bit, g.btn32Bit, g.btnFloat, g.btnLoHi, g.btnHiLo, g.btnHex, g.btnDec, g.btnSigned, g.btnPhys, g.btnDiffPct, g.btnDiffDelta, g.btnViewOrigTop, g.btnBin2D, g.btnPrev3D} {
		if h != 0 {
			fnInvalidateRect.Call(uintptr(h), 0, 1)
		}
	}
	if g.tabActiva <= 3 {
		if g.tabActiva == 3 {
			g.hexSincronizarValorSeleccionado()
		}
		fnInvalidateRect.Call(uintptr(g.canvas), 0, 0)
		fnUpdateWindow.Call(uintptr(g.canvas))
	} else if g.selCharIdx >= 0 {
		g.mostrarSeleccion()
	} else if g.img != nil {
		g.mostrarHexdump(0, 512)
	}
	g.actualizarTituloYEstado(tr("view_updated", "Modo de vista actualizado"))
	g.notificarVistasFlotantes()
}

func guiNativeWndProc(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case gWMPaint:
		if guiApp != nil {
			var ps gPaintStruct
			hdc, _, _ := fnBeginPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
			if hdc != 0 {
				var rc gRect
				fnGetClientRect.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&rc)))
				dc := syscall.Handle(hdc)
				// Pintar barra superior y toda la superficie de fondo oscura para cero fantasmas al redimensionar
				mh := int32(uiMenuBarH())
				fillSolidRect(dc, 0, 0, rc.Right, mh, 0x15, 0x18, 0x20)
				drawLine(dc, 0, mh-1, rc.Right, mh-1, 1, 0x26, 0x2C, 0x38)
				fillSolidRect(dc, 0, mh, rc.Right, rc.Bottom, 0x11, 0x13, 0x18)
				fnEndPaint.Call(uintptr(hwnd), uintptr(unsafe.Pointer(&ps)))
				return 0
			}
		}
	case gWMDrawItem:
		if guiApp != nil && lParam != 0 {
			dis := (*drawItemStruct)(ptrFromLParam(lParam))
			guiApp.pintarBotonSemantico(dis)
			return 1
		}
	case gWMNotify:
		if guiApp != nil && lParam != 0 {
			hdr := (*nmHdr)(ptrFromLParam(lParam))
			if hdr.idFrom == idCtrlLista && hdr.code == gLVNItemChanged {
				guiApp.mostrarSeleccion()
				return 0
			}
		}
	case gWMCtlColorStatic:
		if guiApp != nil {
			th := currentTheme()
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
			return uintptr(guiApp.brushBg)
		}
	case gWMCtlColorEdit:
		if guiApp != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(guiApp.brushEditor)
		}
	case gWMCtlColorList:
		if guiApp != nil {
			th := currentTheme()
			edBg := darkenRGB(th.Bg, 0.12)
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(edBg.r, edBg.g, edBg.b))
			return uintptr(guiApp.brushBlack)
		}
	case gWMCtlColorBtn:
		if guiApp != nil {
			th := currentTheme()
			fnSetTextColor.Call(wParam, gRGB(th.Text.r, th.Text.g, th.Text.b))
			fnSetBkColor.Call(wParam, gRGB(th.Panel.r, th.Panel.g, th.Panel.b))
			return uintptr(guiApp.brushPanel)
		}
	case gWMMove:
		reposicionarWidgetLicencia(hwnd)
		return 0
	case gWMDpiChanged:
		if guiApp != nil {
			guiApp.handleDpiChanged(wParam, lParam)
		}
		return 0
	case gWMSize:
		if guiApp != nil {
			guiApp.layout()
		}
		reposicionarWidgetLicencia(hwnd)
		return 0
	case gWMAppUpdateAvail:
		if guiApp != nil {
			guiApp.mostrarResultadoActualizacionPendiente()
		}
		return 0
	case gWMTimer:
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMAppChecksumsDone:
		if guiApp != nil {
			guiApp.csMu.Lock()
			txt := guiApp.csText
			st := guiApp.csStatus
			guiApp.dash.csRunning = false
			guiApp.dash.csDone = true
			guiApp.dash.csPerfiles = guiApp.csPerfilesT
			guiApp.dash.csRows = guiApp.csRowsT
			guiApp.dash.csMs = guiApp.csMsT
			guiApp.dash.csOK = guiApp.csOKT
			guiApp.dash.csDiff = guiApp.csDiffT
			guiApp.dash.csExhaustivo = guiApp.csExT
			guiApp.csMu.Unlock()
			setCtrlText(guiApp.edtDetalle, txt)
			if guiApp.tabActiva == 6 {
				fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
			}
			guiApp.actualizarTituloYEstado(st)
		}
		return 0
	case gWMAppCSFixDone:
		if guiApp != nil {
			guiApp.csMu.Lock()
			patches := guiApp.csFixPatches
			fixed := guiApp.csFixFixed
			perfiles := guiApp.csFixProfiles
			guiApp.csFixPatches = nil
			guiApp.csMu.Unlock()
			guiApp.dash.csRunning = false
			if fixed > 0 && guiApp.img != nil && len(patches) > 0 {
				for _, p := range patches {
					_ = guiApp.img.Write(p.addr, p.despues)
				}
				guiApp.registrarEdicionPatches(patches, "Checksums Fix")
				guiApp.dirty = true
			}
			guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_cs_fixed", "Checksums (%d perfiles ECU): %d bloque(s) corregidos en memoria"), perfiles, fixed))
			guiApp.ejecutarChecksums()
		}
		return 0
	case gWMAppDetectMapsDone:
		if guiApp != nil {
			guiApp.csMu.Lock()
			ecu := guiApp.detMapsRes
			binBase := guiApp.detMapsBinName
			autoMode := guiApp.detMapsAuto
			guiApp.detMapsRes = nil
			guiApp.csMu.Unlock()
			if ecu != nil {
				guiApp.aplicarMapasPotencialesDetectados(ecu, binBase, autoMode)
			}
		}
		return 0
	case gWMDropFiles:
		if guiApp != nil {
			guiApp.procesarDropFiles(wParam)
			return 0
		}
	case gWMCommand:
		if guiApp == nil {
			break
		}
		id := uint16(wParam & 0xFFFF)
		if id >= idMenuRecentBase && id < idMenuRecentBase+maxRecentFiles {
			rec := cargarArchivosRecientes()
			rIdx := int(id - idMenuRecentBase)
			if rIdx >= 0 && rIdx < len(rec) {
				guiApp.abrirArchivoPorExtension(rec[rIdx])
			}
			return 0
		}
		if id >= idVerItemBase && id < idVerItemBase+maxVerMenuItems {
			guiApp.cambiarVersionProyectoGUI(int(id - idVerItemBase))
			guiApp.sincronizarBarraContextoInline()
			return 0
		}
		if id >= idCmpTabBase && id <= idCmpTabMax {
			guiApp.aplicarReferenciaComparacionPestana(int(id - idCmpTabBase))
			return 0
		}
		if id >= idCmpOrigBase && id <= idCmpLoadFile {
			guiApp.aplicarReferenciaComparacion(uintptr(id))
			return 0
		}
		code := uint16((wParam >> 16) & 0xFFFF)
		if id == idCtrlFiltro && code == gENChange {
			guiApp.refrescarLista()
			return 0
		}
		if id >= idFiltroTodos && id <= idFiltroMarc {
			guiApp.vistaFiltro = int(id - idFiltroTodos)
			guiApp.refrescarLista()
			for _, h := range []syscall.Handle{guiApp.btnFltTodos, guiApp.btnFltMapas, guiApp.btnFltCurvas, guiApp.btnFltVals, guiApp.btnFltModif, guiApp.btnFltMarc} {
				fnInvalidateRect.Call(uintptr(h), 0, 1)
			}
			return 0
		}
		switch id {
		case idListZoomOut:
			guiApp.ajustarZoomLista(-1)
			return 0
		case idListZoomIn:
			guiApp.ajustarZoomLista(1)
			return 0
		case idCtxBtnVer:
			guiApp.abrirPopupVersionInline()
			return 0
		case idCtxBtnNewVer:
			guiApp.crearNuevaVersionProyectoGUI()
			guiApp.sincronizarBarraContextoInline()
			return 0
		case idCtxBtnCmp:
			guiApp.abrirPopupCompararInline()
			return 0
		case idCtxBtnViewOrig, idMenuToggleOrigView:
			guiApp.toggleVistaOriginalPreview()
			return 0
		case idMenuCustomPct:
			guiApp.abrirDialogoCambioPorcentual()
			return 0
		case idMenuSwapAxes:
			guiApp.alternarTransponerEjesMapa()
			return 0
		case idDropAsVersion, idDropAsCompare, idDropNewTab, idDropReplace:
			guiApp.ejecutarAccionDropBinario(id)
			return 0
		case idSimProjOpen, idSimProjImportMaps, idSimProjNew:
			guiApp.ejecutarAccionProyectoSimilar(id)
			return 0
		case idMenuProjectsMgr:
			guiApp.abrirGestorProyectosLocales()
			return 0
		case idMenuListMapProp:
			idx := guiApp.resolverObjetivoContextoLista()
			if idx >= 0 {
				guiApp.abrirDialogoPropiedadesMapaParaIndice(idx, 0)
			} else {
				guiApp.abrirDialogoPropiedadesMapa()
			}
			return 0
		case idMenuOpenMapPinned:
			if idx := guiApp.resolverObjetivoContextoLista(); idx >= 0 {
				guiApp.abrirVistaFlotanteMapa(0, idx, nil)
			}
			return 0
		case idMenuListJumpHex:
			guiApp.saltarMapaEnHexdumpGUI()
			return 0
		case idMenuListDupMap:
			guiApp.duplicarMapaSeleccionadoGUI()
			return 0
		case idMenuListDelMap:
			guiApp.eliminarMapaSeleccionadoGUI()
			return 0
		case idMenuToggleFolders:
			guiApp.toggleModoCarpetasExplorador()
			return 0
		case idMenuExpandAllFolders:
			guiApp.listCollapsedFolders = map[string]bool{}
			guiApp.reconstruirFilasExplorador()
			if guiApp.lvCaracts != 0 {
				fnInvalidateRect.Call(uintptr(guiApp.lvCaracts), 0, 0)
			}
			return 0
		case idMenuCollapseAllFolders:
			if guiApp.listCollapsedFolders == nil {
				guiApp.listCollapsedFolders = map[string]bool{}
			}
			for _, row := range guiApp.listDisplayRows {
				if row.isFolder {
					guiApp.listCollapsedFolders[row.folderName] = true
				}
			}
			guiApp.reconstruirFilasExplorador()
			if guiApp.lvCaracts != 0 {
				fnInvalidateRect.Call(uintptr(guiApp.lvCaracts), 0, 0)
			}
			return 0
		case idCtxBtnGoto:
			guiApp.ejecutarSaltoInlineHex()
			return 0
		case idMenuAbrirA2LSelectivo:
			guiApp.abrirSelectorA2LArchivo()
			return 0
		case idMenuNewTab:
			guiApp.nuevaPestanaProyecto()
			return 0
		case idMenuCloseTab:
			guiApp.cerrarPestanaProyecto(guiApp.wsActiveTab)
			return 0
		case idMenuNextTab:
			guiApp.siguientePestanaProyecto()
			return 0
		}
		if id >= idTopMenuBase && id < idTopMenuBase+8 {
			guiApp.abrirMenuPopup(int(id - idTopMenuBase))
			return 0
		}
		if id == idTopMenuTheme {
			guiApp.mostrarDialogoApariencia()
			return 0
		}
		if id >= idThemeBase && int(id-idThemeBase) < len(allAvailableThemes()) {
			allTh := allAvailableThemes()
			guiApp.aplicarTemaEnVivo(allTh[int(id-idThemeBase)].ID)
			return 0
		}
		if id >= idLangBase && int(id-idLangBase) < len(supportedLangs) {
			guiApp.aplicarIdiomaEnVivo(supportedLangs[int(id-idLangBase)].Code)
			return 0
		}
		if id >= idTabBase && id < idTabBase+8 {
			guiApp.seleccionarTab(int(id - idTabBase))
			return 0
		}
		switch id {
		case idMenuAbrirA2L:
			flt := makeFilterUTF16(
				tr("flt_ecu_defs", "ECU Definitions (*.a2l;*.dam;*.xdf;*.ols;*.olsx;*.kp;*.olc;*.csv;*.zip)"), "*.a2l;*.dam;*.xdf;*.ols;*.olsx;*.kp;*.olc;*.csv;*.zip",
				tr("flt_a2l_dam", "ASAP2 / DAMOS (*.a2l;*.dam)"), "*.a2l;*.dam",
				"TunerPro XDF (*.xdf)", "*.xdf",
				"WinOLS (*.ols;*.olsx;*.kp;*.olc)", "*.ols;*.olsx;*.kp;*.olc",
				tr("flt_csv_mappack", "CSV Map Pack (*.csv)"), "*.csv",
				tr("flt_zip", "ZIP Archive (*.zip)"), "*.zip",
				tr("flt_all", "All Files (*.*)"), "*.*",
			)
			if p, ok := dialogAbrirArchivo(hwnd, tr("dlg_open_def", "Open ECU Definition (A2L, DAMOS .dam, XDF, OLS, KP, CSV, ZIP)"), flt); ok {
				if strings.EqualFold(filepath.Ext(p), ".a2l") {
					if a2l, err := leerA2l(p); err == nil {
						ecu := binols.EcuDesdeA2l(a2l)
						rep := binols.EvaluarCompatibilidadA2L(a2l, ecu, guiApp.img)
						if len(ecu.Caracteristicas) > 250 || rep.OutOfRange > 0 {
							guiApp.abrirDialogoImportarA2LSelectivo(p, a2l, ecu)
							return 0
						}
					}
				}
				guiApp.cargarA2L(p)
			}
			return 0
		case idMenuAbrirBin:
			flt := makeFilterUTF16(
				tr("flt_ecu_imgs", "ECU Images (*.bin;*.mpc;*.fls;*.bak;*.hex;*.s19;*.ori;*.mod;*.epr;*.dec;*.read;*.ols;*.olsx;*.zip)"), "*.bin;*.mpc;*.fls;*.bak;*.hex;*.s19;*.ori;*.mod;*.epr;*.dec;*.read;*.ols;*.olsx;*.zip",
				tr("flt_all", "All Files (*.*)"), "*.*",
			)
			if p, ok := dialogAbrirArchivo(hwnd, tr("dlg_open_bin", "Open ECU Binary Image, OLS/OLSX or ZIP"), flt); ok {
				guiApp.cargarBinario(p)
			}
			return 0
		case idMenuAbrirOLCKP:
			flt := makeFilterUTF16(
				tr("flt_winols_all", "WinOLS / DAMOS / CSV (*.ols;*.olsx;*.kp;*.olc;*.dam;*.csv;*.zip)"), "*.ols;*.olsx;*.kp;*.olc;*.dam;*.csv;*.zip",
				tr("flt_winols_proj", "WinOLS Project (*.ols;*.olsx)"), "*.ols;*.olsx",
				"Map Pack (*.kp)", "*.kp",
				"Bosch DAMOS (*.dam)", "*.dam",
				tr("flt_csv_mappack", "CSV Map Pack (*.csv)"), "*.csv",
				"Chip (*.olc)", "*.olc",
				"ZIP (*.zip)", "*.zip",
				tr("flt_all", "All Files (*.*)"), "*.*",
			)
			if p, ok := dialogAbrirArchivo(hwnd, tr("dlg_imp_ols", "Import WinOLS (.ols/.olsx/.kp/.olc), DAMOS (.dam), CSV or ZIP"), flt); ok {
				guiApp.cargarA2L(p)
			}
			return 0
		case idMenuGuardarBin:
			guiApp.guardarBinario()
			return 0
		case idMenuGuardarComo:
			guiApp.guardarBinarioComo()
			return 0
		case idMenuExpA2L:
			guiApp.exportarA2LGUI()
			return 0
		case idMenuExpPatch:
			guiApp.exportarParcheDiffJSON()
			return 0
		case idMenuImpPatch:
			guiApp.aplicarParcheDiffJSON()
			return 0
		case idMenuSaveProj:
			guiApp.guardarProyectoBProjGUI()
			return 0
		case idMenuOpenProj:
			guiApp.abrirProyectoBProjGUI()
			return 0
		case idMenuNewVer:
			guiApp.crearNuevaVersionProyectoGUI()
			return 0
		case idMenuSwitchVer:
			guiApp.mostrarMenuVersionesProyectoGUI()
			return 0
		case idMenuBranches:
			guiApp.abrirDialogoRamasProyecto()
			return 0
		case idMenuHexCompare:
			guiApp.abrirDialogoComparadorHex()
			return 0
		case idMenuCmdPalette:
			guiApp.abrirPaletaComandos()
			return 0
		case idMenuVehicleDB:
			guiApp.abrirDialogoCatalogoVehiculos()
			return 0
		case idMenuThemeEditor:
			guiApp.abrirEditorTemas()
			return 0
		case idMenuVAGImport:
			guiApp.abrirDialogoImportarVAG("")
			return 0
		case idMenuKPImportPro:
			guiApp.abrirDialogoImportarKPPro("")
			return 0
		case idMenuPatchesHub:
			guiApp.abrirDialogoParchesYFormatos()
			return 0
		case idMenuExportOLS:
			guiApp.exportarProyectoOLSGUI()
			return 0
		case idMenuTuneReport:
			guiApp.generarInformeHTMLGlobalGUI()
			return 0
		case idMenuMapListIO:
			guiApp.exportarListaMapasGUI()
			return 0
		case idMenuDTCManager:
			guiApp.abrirDialogoGestorDTC()
			return 0
		case idMenuRecipesHub:
			guiApp.abrirDialogoRecetasTuning()
			return 0
		case idMenuECUSuite:
			guiApp.abrirDialogoSuiteECU(0)
			return 0
		case idMenuTwinMaps:
			guiApp.abrirDialogoMapasGemelosROM()
			return 0
		case idMenuSlice3D:
			guiApp.abrirDialogoSimulacion3DSlice()
			return 0
		case idMenuFloatView:
			guiApp.abrirVistaFlotante(guiApp.tabActiva, nil)
			return 0
		case idMenuDockExplorerFlip:
			guiApp.flipExplorerDock()
			return 0
		case idMenuDockDiffCycle:
			guiApp.cycleDiffDock()
			return 0
		case idMenuDockSave:
			if err := guardarPerspectivaActual(guiApp, ""); err == nil {
				guiApp.actualizarTituloYEstado(tr("dock_st_saved", "Workspace dock layout saved"))
			}
			return 0
		case idMenuDockLoad:
			if err := guiApp.aplicarPerspectivaGuardada(""); err != nil {
				guiApp.actualizarTituloYEstado(tr("dock_st_load_none", "No saved workspace dock layout found"))
			} else {
				guiApp.actualizarTituloYEstado(tr("dock_st_loaded", "Workspace dock layout restored"))
			}
			return 0
		case idMenuTextScaleUp:
			guiApp.ajustarEscalaTextoPaso(1)
			return 0
		case idMenuTextScaleDown:
			guiApp.ajustarEscalaTextoPaso(-1)
			return 0
		case idMenuTextScaleAuto:
			guiApp.aplicarEscalaTextoEnVivo(0)
			return 0
		case idMenuTextScale75:
			guiApp.aplicarEscalaTextoEnVivo(75)
			return 0
		case idMenuTextScale85:
			guiApp.aplicarEscalaTextoEnVivo(85)
			return 0
		case idMenuTextScale100:
			guiApp.aplicarEscalaTextoEnVivo(100)
			return 0
		case idMenuTextScale125:
			guiApp.aplicarEscalaTextoEnVivo(125)
			return 0
		case idMenuTextScale150:
			guiApp.aplicarEscalaTextoEnVivo(150)
			return 0
		case idMenuTextScale175:
			guiApp.aplicarEscalaTextoEnVivo(175)
			return 0
		case idMenuTextScale200:
			guiApp.aplicarEscalaTextoEnVivo(200)
			return 0
		case idMenuToggle2D3D:
			guiApp.toggleVista2D3D()
			return 0
		case idMenuBg2D3DToggle:
			if bg2D3DEnabled(guiApp) {
				guiApp.aplicarFondo2D3D("off", "")
			} else {
				guiApp.aplicarFondo2D3D("workshop", "")
			}
			return 0
		case idMenuBg2D3DWorkshop:
			guiApp.aplicarFondo2D3D("workshop", "")
			return 0
		case idMenuBg2D3DCustom:
			guiApp.seleccionarImagenFondo2D3D()
			return 0
		case idMenuMapCell75:
			guiApp.aplicarTamanoCeldaMapa(75)
			return 0
		case idMenuMapCell88:
			guiApp.aplicarTamanoCeldaMapa(88)
			return 0
		case idMenuMapCell100:
			guiApp.aplicarTamanoCeldaMapa(100)
			return 0
		case idMenuMapCell120:
			guiApp.aplicarTamanoCeldaMapa(120)
			return 0
		case idMenuCheckUpdates:
			guiApp.iniciarBusquedaActualizacionesManual()
			return 0
		case idMenuImportBinAsVersion:
			guiApp.importarArchivoComoVersionComparar()
			return 0
		case idMenuToggleAutoDetect:
			guiApp.toggleAutoDetectMapasAlAbrir()
			return 0
		case idMenuFullManual:
			guiApp.abrirVisorManualCompleto()
			return 0
		case idMenuExportKP:
			guiApp.exportarMapaPackKP()
			return 0
		case idMenuDockReset:
			guiApp.restablecerLayoutDockPorDefecto()
			return 0
		case idMenuSliderEdit:
			guiApp.abrirDialogoSliderEdit()
			return 0
		case idMenuBulkEdit:
			guiApp.abrirDialogoBulkEdit()
			return 0
		case idMenuValueSearch:
			guiApp.abrirDialogoBusquedaValores()
			return 0
		case idMenuRowBar:
			guiApp.viewRowBar = !guiApp.viewRowBar
			if guiApp.canvas != 0 {
				fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
			}
			return 0
		case idMenuDatalogViewer:
			guiApp.abrirDialogoDatalogViewer("")
			return 0
		case idMenuCellTraceToggle:
			guiApp.datalogTraceOn = !guiApp.datalogTraceOn
			if guiApp.datalogTraceOn && guiApp.datalogPrimary == nil {
				guiApp.cargarDemoDatalogs()
			}
			guiApp.refrescarLiveCellTracing()
			if activeDatalogDlg != nil && activeDatalogDlg.hwnd != 0 {
				activeDatalogDlg.syncButtons()
				fnInvalidateRect.Call(uintptr(activeDatalogDlg.hwnd), 0, 0)
			}
			return 0
		case idMenuConsensusHub:
			guiApp.abrirDialogoConsensoLEGION()
			return 0
		case idMenuTranslateDAMOS:
			guiApp.traducirDAMOS1Clic()
			return 0
		case idMenuDAMOSDisplayMode:
			guiApp.alternarModoVisualizacionDAMOS()
			return 0
		case idMenuAIToolsCatalog:
			guiApp.abrirDialogoCatalogoToolsIA()
			return 0
		case idMenuLuaSandbox:
			guiApp.abrirDialogoLuaSandbox()
			return 0
		case idMenuNextDiffF3:
			guiApp.saltarSiguienteBloqueDiff(1)
			return 0
		case idMenuPrevDiffF3:
			guiApp.saltarSiguienteBloqueDiff(-1)
			return 0
		case idMenuSmooth:
			guiApp.abrirDialogoSuavizar()
			return 0
		case idMenuInterpolate:
			guiApp.abrirDialogoInterpolar()
			return 0
		case idMenuRoundLimit:
			guiApp.abrirDialogoRedondearLimitar()
			return 0
		case idMenuRepeatLast:
			guiApp.repetirUltimaOperacion()
			return 0
		case idMenuDiffPanel:
			guiApp.togglePanelDiferencias()
			return 0
		case idMenuTriView:
			guiApp.toggleTriView()
			return 0
		case idMenuParallelMaps:
			guiApp.abrirDialogoMapasParalelos()
			return 0
		case idMenuCopyProps:
			guiApp.abrirDialogoCopiarPropiedades()
			return 0
		case idMenuBookmarks:
			guiApp.abrirDialogoBookmarks()
			return 0
		case idMenuNextBookmark:
			guiApp.saltarBookmarkGUI(1)
			return 0
		case idMenuPrevBookmark:
			guiApp.saltarBookmarkGUI(-1)
			return 0
		case idMenuGotoAddr:
			guiApp.abrirDialogoIrADireccion()
			return 0
		case idMenuSmartImport:
			guiApp.abrirDialogoSmartImport()
			return 0
		case idMenuProjProps:
			guiApp.abrirDialogoPropiedadesProyecto()
			return 0
		case idMenuHexRelOrig:
			guiApp.hexToggleRelOrigin()
			return 0
		case idMenuHexJumpPtr:
			guiApp.hexJumpPointerUnderCursor()
			return 0
		case idMenuHexJumpBack:
			guiApp.hexJumpBack()
			return 0
		case idMenuHexCellBars:
			guiApp.hexToggleCellBars()
			return 0
		case idMenuHexLegend:
			guiApp.hexToggleLegend()
			return 0
		case idMenuHexToggleSelMode:
			guiApp.hexToggleSelMode()
			return 0
		case idMenuHexOpenMap2D:
			if guiApp.hexContextMapIdx >= 0 {
				idx := guiApp.hexContextMapIdx
				guiApp.hexContextMapIdx = -1
				guiApp.abrirMapaDesdeHexdump(idx)
			}
			return 0
		case idMenuHexOpenMapPin:
			if guiApp.hexContextMapIdx >= 0 {
				idx := guiApp.hexContextMapIdx
				guiApp.hexContextMapIdx = -1
				guiApp.abrirVistaFlotanteMapa(0, idx, nil)
			}
			return 0
		case idMenuSelRow:
			guiApp.seleccionarRapido2D("row")
			return 0
		case idMenuSelCol:
			guiApp.seleccionarRapido2D("col")
			return 0
		case idMenuSelModified:
			guiApp.seleccionarRapido2D("modified")
			return 0
		case idMenuDeselUnchanged:
			guiApp.seleccionarRapido2D("desel_unchanged")
			return 0
		case idMenuDeselPos:
			guiApp.seleccionarRapido2D("desel_pos")
			return 0
		case idMenuDeselNeg:
			guiApp.seleccionarRapido2D("desel_neg")
			return 0
		case idMenuRamp:
			guiApp.iniciarRampaProgresivaUI()
			return 0
		case idMenuRevertMap:
			guiApp.restaurarMapaCompletoOriginal()
			return 0
		case idMenuExportCSV:
			guiApp.exportarCSV()
			return 0
		case idMenuExportXLSX:
			guiApp.exportarXLSX()
			return 0
		case idMenuCompararBin:
			guiApp.compararConOtroBinario()
			return 0
		case idMenuDetectarMapas:
			guiApp.detectarMapasPotencialesGUI()
			return 0
		case idMenuCargarPluginCS:
			guiApp.evaluarPluginChecksumGUI()
			return 0
		case idMenuAIAssistant:
			guiApp.abrirDialogoAsistenteIA()
			return 0
		case idMenuAIConfig:
			guiApp.abrirDialogoConfigIA()
			return 0
		case idMenuNeuralPacks:
			guiApp.abrirDialogoMotorNeuronal()
			return 0
		case idMenuSalir:
			fnSendMessageW.Call(uintptr(hwnd), gWMClose, 0, 0)
			return 0
		case idMenuDeshacer:
			guiApp.deshacer()
			return 0
		case idMenuRehacer:
			guiApp.rehacer()
			return 0
		case idMenuCopiar:
			guiApp.copiarSeleccionGUI()
			return 0
		case idMenuPegar:
			guiApp.pegarDesdePortapapelesGUI()
			return 0
		case idMenuCopiarDir:
			guiApp.copiarDireccionActualGUI()
			return 0
		case idMenuSelTodo:
			guiApp.seleccionarTodoMapaGUI()
			return 0
		case idMenuDeltaMas:
			guiApp.aplicarDeltaEntero(1)
			return 0
		case idMenuDeltaMenos:
			guiApp.aplicarDeltaEntero(-1)
			return 0
		case idMenuSnapMap:
			guiApp.bin2DSnapAMapa()
			fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
			return 0
		case idMenuInfoPlugins:
			guiApp.mostrarInfoPluginsGUI()
			return 0
		case idMenuVerDiff:
			guiApp.mostrarDiferenciasBinario()
			return 0
		case idMenuFixChecksums:
			guiApp.recalcularChecksumsEnMemoria()
			return 0
		case idMenuAutoFixCS:
			guiApp.autoFixCSOnSave = !guiApp.autoFixCSOnSave
			st := "OFF"
			if guiApp.autoFixCSOnSave {
				st = "ON"
			}
			guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_auto_cs_changed", "Auto-recalcular checksums al guardar: %s (%d perfiles ECU)"), st, binols.TotalPerfilesECU()))
			return 0
		case idMenuAplicarVal:
			guiApp.aplicarValorEditado()
			return 0
		case idMenuMasPct:
			guiApp.aplicarAjustePct(1.0)
			return 0
		case idMenuMenosPct:
			guiApp.aplicarAjustePct(-1.0)
			return 0
		case idMenuRestaurar:
			guiApp.restaurarValorOriginal()
			return 0
		case idMenuMapa2D:
			guiApp.seleccionarTab(0)
			return 0
		case idMenuGrafica2D:
			guiApp.seleccionarTab(1)
			return 0
		case idMenuSup3D:
			guiApp.seleccionarTab(2)
			return 0
		case idMenuMotor3D:
			if !guiApp.useOpenGL3D {
				avail, hw, rend, ver := detectarOpenGL()
				if avail {
					guiApp.useOpenGL3D = true
					hwTag := "SW"
					if hw {
						hwTag = "GPU"
					}
					guiApp.actualizarTituloYEstado(fmt.Sprintf("Motor 3D: OpenGL [%s] %s (%s)", hwTag, rend, ver))
				} else {
					guiApp.useOpenGL3D = false
					guiApp.actualizarTituloYEstado("Motor 3D: SW Z-Buffer (OpenGL no disponible en este entorno)")
				}
			} else {
				guiApp.useOpenGL3D = false
				guiApp.actualizarTituloYEstado("Motor 3D: SW Z-Buffer (Go puro)")
			}
			guiApp.seleccionarTab(2)
			fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
			return 0
		case idMenuHexdump:
			guiApp.seleccionarTab(3)
			return 0
		case idMenuSegmentos, idCtrlBtnSesion:
			guiApp.seleccionarTab(4)
			return 0
		case idMenuVerificar:
			guiApp.seleccionarTab(5)
			return 0
		case idMenuChecksums:
			guiApp.seleccionarTab(6)
			return 0
		case idMenuQuickFix:
			guiApp.seleccionarTab(7)
			return 0
		case idMenuLimpiarFlt:
			setCtrlText(guiApp.edtFiltro, "")
			guiApp.refrescarLista()
			return 0
		case idMenuBit8:
			guiApp.viewFloat = false
			guiApp.viewBits = 8
			guiApp.actualizarVista()
			return 0
		case idMenuBit16:
			guiApp.viewFloat = false
			guiApp.viewBits = 16
			guiApp.actualizarVista()
			return 0
		case idMenuBit32:
			guiApp.viewFloat = false
			guiApp.viewBits = 32
			guiApp.actualizarVista()
			return 0
		case idMenuFloat:
			guiApp.viewFloat = !guiApp.viewFloat
			if guiApp.viewFloat {
				guiApp.viewBits = 32
			}
			guiApp.actualizarVista()
			return 0
		case idMenuLoHi:
			guiApp.viewBigEnd = false
			guiApp.actualizarVista()
			return 0
		case idMenuHiLo:
			guiApp.viewBigEnd = true
			guiApp.actualizarVista()
			return 0
		case idMenuBaseHex:
			guiApp.viewDec = false
			guiApp.actualizarVista()
			return 0
		case idMenuBaseDec:
			guiApp.viewDec = true
			guiApp.actualizarVista()
			return 0
		case idMenuSigned:
			guiApp.viewSigned = !guiApp.viewSigned
			guiApp.actualizarVista()
			return 0
		case idMenuRawPhys:
			guiApp.viewPhys = !guiApp.viewPhys
			guiApp.sincronizarValorCeldaSeleccionada()
			guiApp.actualizarVista()
			return 0
		case idMenuViewPct:
			if guiApp.viewDiffMode == 1 {
				guiApp.viewDiffMode = 0
			} else {
				guiApp.viewDiffMode = 1
			}
			guiApp.actualizarVista()
			modeLbl := tr("view_abs_vals", "Absolute Values")
			if guiApp.viewDiffMode == 1 {
				modeLbl = tr("view_pct_diff", "Difference % (Percent)")
			}
			guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_mode", "Table 2D view: %s"), modeLbl))
			return 0
		case idMenuViewDelta:
			if guiApp.viewDiffMode == 2 {
				guiApp.viewDiffMode = 0
			} else {
				guiApp.viewDiffMode = 2
			}
			guiApp.actualizarVista()
			modeLbl := tr("view_abs_vals", "Absolute Values")
			if guiApp.viewDiffMode == 2 {
				modeLbl = tr("view_delta_diff", "Difference Δ (Delta)")
			}
			guiApp.actualizarTituloYEstado(fmt.Sprintf(tr("st_diff_mode", "Table 2D view: %s"), modeLbl))
			return 0
		case idMenuDiffOffset:
			guiApp.abrirDialogoDiffOffsetGUI()
			return 0
		case idMenuBin2D:
			guiApp.viewBin2D = !guiApp.viewBin2D
			if guiApp.viewBin2D {
				guiApp.centrarBin2DEnMapaActivo()
				guiApp.seleccionarTab(1)
			}
			guiApp.actualizarVista()
			return 0
		case idMenuPrev3D:
			guiApp.showPreview3D = !guiApp.showPreview3D
			if guiApp.showPreview3D && guiApp.img != nil && (guiApp.tabActiva != 1 || !guiApp.viewBin2D) {
				guiApp.viewBin2D = true
				guiApp.centrarBin2DEnMapaActivo()
				guiApp.seleccionarTab(1)
			}
			guiApp.actualizarVista()
			return 0
		case idMenuMapProp:
			guiApp.abrirDialogoPropiedadesMapa()
			return 0
		case idMenuMarkMap:
			if idx := guiApp.resolverObjetivoContextoLista(); guiApp.ecu != nil && idx >= 0 && idx < len(guiApp.ecu.Caracteristicas) {
				c := &guiApp.ecu.Caracteristicas[idx]
				c.Marcado = !c.Marcado
				if guiApp.lvCaracts != 0 {
					fnInvalidateRect.Call(uintptr(guiApp.lvCaracts), 0, 0)
				}
				st := "OFF"
				if c.Marcado {
					st = "ON"
				}
				guiApp.actualizarTituloYEstado(fmt.Sprintf("%s: [%s]", c.Nombre, st))
			} else {
				guiApp.actualizarTituloYEstado(tr("st_select_map_mark", "Select a map first to mark or unmark."))
			}
			return 0
		case idMenuExpXDF:
			guiApp.exportarXDFGUI()
			return 0
		case idMenuProcessor:
			guiApp.abrirDialogoProcessorGUI()
			return 0
		case idMenuPrevDiff:
			guiApp.saltarDiferenciaBinGUI(-1)
			return 0
		case idMenuNextDiff:
			guiApp.saltarDiferenciaBinGUI(1)
			return 0
		case idMenuZoomYMas:
			guiApp.ajustarBin2DZoomY(100)
			return 0
		case idMenuZoomYMenos:
			guiApp.ajustarBin2DZoomY(-100)
			return 0
		case idMenuExpGhidra:
			guiApp.exportarScriptGhidraGUI()
			return 0
		case idMenuImpGhidra:
			guiApp.importarGhidraXRefsGUI()
			return 0
		case idMenuHwInfo:
			guiApp.seleccionarTab(4)
			guiApp.cargarInfoPanel("hw")
			return 0
		case idMenuAyuda:
			guiApp.seleccionarTab(4)
			guiApp.cargarInfoPanel("guide")
			return 0
		case idMenuAcercaDe:
			mostrarDialogoOscuro(
				hwnd,
				tr("about_title", "Acerca de Binols 7.3.2"),
				"Binols 7.3.2 — Native ECU Map Editor",
				tr("about_body", "Editor nativo de mapas ECU para Windows x64 (Win32 oscuro, 36 idiomas, licencia PolyForm-NC 1.0 — pucho)."),
				false,
				false,
			)
			return 0
		}
	case gWMClose:
		if guiApp != nil && guiApp.dirty && guiApp.autoCloseMs == 0 {
			bn := filepath.Base(guiApp.binPath)
			if len(bn) > 34 {
				bn = bn[:18] + "..." + bn[len(bn)-13:]
			}
			res := mostrarDialogoOscuro(
				hwnd,
				tr("unsaved_title", "Binols 7.3.2 — Cambios sin guardar"),
				tr("unsaved_heading", "Hay cambios sin guardar"),
				fmt.Sprintf(tr("unsaved_body", "El archivo '%s' tiene modificaciones pendientes.\n¿Deseas guardar los cambios antes de salir?"), bn),
				true,
				true,
			)
			if res == dlgResCancel {
				return 0
			}
			if res == dlgResYes {
				guiApp.guardarBinario()
				if guiApp.dirty {
					return 0
				}
			} else if res == dlgResNo {
				guiApp.limpiarAutosaveActual()
			}
		} else if guiApp != nil && !guiApp.dirty {
			guiApp.limpiarAutosaveActual()
		}
		if guiApp != nil && guiApp.autoCloseMs == 0 {
			if hasDirtyTab, dirtyName := guiApp.hayOtrasPestanasSucias(); hasDirtyTab && !guiApp.dirty {
				res := mostrarDialogoOscuro(
					hwnd,
					tr("unsaved_title", "Binols 7.3.2 — Cambios sin guardar"),
					tr("unsaved_heading", "Hay cambios sin guardar"),
					fmt.Sprintf(tr("ws_exit_dirty_tabs", "La pestaña '%s' tiene cambios sin guardar.\n¿Salir igualmente descartando cambios?"), dirtyName),
					true,
					false,
				)
				if res != dlgResYes {
					return 0
				}
			}
		}
		if guiApp != nil {
			guiApp.guardarAdaptadorLoRALocal()
		}
		fnDestroyWindow.Call(uintptr(hwnd))
		return 0
	case gWMDestroy:
		if startupToast != nil {
			startupToast.cerrarInmediato()
		}
		fnPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := fnDefWindowProcW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// clasificarArgsInicioGUI separa las rutas posicionales de `binols ui` por extensión
// en (definición ECU / proyecto, imagen binaria), independientemente del orden en que
// el usuario las pase por línea de comandos (p. ej. `binols ui ori.bin ori.a2l` o viceversa).
func clasificarArgsInicioGUI(arg1, arg2 string) (defPath, binPath string) {
	esDefinicion := func(p string) bool {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".a2l", ".dam", ".csv", ".xdf", ".kp", ".olc", ".ols", ".olsx", ".zip", ".bproj":
			return true
		default:
			return false
		}
	}
	for _, p := range []string{arg1, arg2} {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if esDefinicion(p) {
			if defPath == "" {
				defPath = p
			} else if binPath == "" {
				binPath = p
			}
		} else {
			if binPath == "" {
				binPath = p
			} else if defPath == "" {
				defPath = p
			}
		}
	}
	return defPath, binPath
}

// runNativeGUI abre la GUI Win32 nativa oscura estilo WinOLS 5.87 / Precision Telemetry Dark.
func runNativeGUI(proyectoPath, binExtraPath string, autoCloseMs int) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	loadActiveLang()
	loadActiveTheme()
	activarDPIAwareness()
	actualizarMonitorDPI(0)
	activarModoOscuroWin32Proceso()
	ocultarConsolaSiPropia(autoCloseMs)

	icc := initCommonControlsEx{dwSize: uint32(unsafe.Sizeof(initCommonControlsEx{})), dwICC: 0x00000001 | 0x00000008}
	fnInitCommonControls.Call(uintptr(unsafe.Pointer(&icc)))

	hInst, _, _ := fnGetModuleHandleW.Call(0)
	hCur, _, _ := fnLoadCursorW.Call(0, gIDCArrow)
	th := currentTheme()
	bBg, _, _ := fnCreateSolidBrush.Call(gRGB(th.Bg.r, th.Bg.g, th.Bg.b))
	bPanel, _, _ := fnCreateSolidBrush.Call(gRGB(th.Panel.r, th.Panel.g, th.Panel.b))
	bBtn, _, _ := fnCreateSolidBrush.Call(gRGB(th.Surface.r, th.Surface.g, th.Surface.b))
	bBtnD := lightenRGB(th.Surface, 0.12)
	bBtnDown, _, _ := fnCreateSolidBrush.Call(gRGB(bBtnD.r, bBtnD.g, bBtnD.b))
	bAccent, _, _ := fnCreateSolidBrush.Call(gRGB(th.Accent.r, th.Accent.g, th.Accent.b))
	bBorder, _, _ := fnCreateSolidBrush.Call(gRGB(th.Border.r, th.Border.g, th.Border.b))
	bEdC := darkenRGB(th.Bg, 0.12)
	bBlack, _, _ := fnCreateSolidBrush.Call(gRGB(bEdC.r, bEdC.g, bEdC.b))
	bEd, _, _ := fnCreateSolidBrush.Call(gRGB(bEdC.r, bEdC.g, bEdC.b))

	fUI := uintptr(crearFuenteUI(14, 500))
	fMono := uintptr(crearFuenteMono(13, 400))
	fCellCmp := uintptr(crearFuenteUI(11, 500))
	defer func() {
		for _, h := range []uintptr{bBg, bPanel, bBtn, bBtnDown, bAccent, bBorder, bBlack, bEd} {
			if h != 0 {
				fnDeleteObject.Call(h)
			}
		}
		if guiApp != nil {
			for _, fh := range []syscall.Handle{guiApp.fontUI, guiApp.fontMono, guiApp.fontCellCompact, guiApp.fontListUI, guiApp.fontListMono} {
				if fh != 0 {
					fnDeleteObject.Call(uintptr(fh))
				}
			}
		} else {
			for _, fh := range []uintptr{fUI, fMono, fCellCmp} {
				if fh != 0 {
					fnDeleteObject.Call(fh)
				}
			}
		}
	}()

	hIconBig, hIconSm := crearIconosPikachu()
	className := utf16Ptr("BinolsNativeMainClass")
	wc := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiNativeWndProc),
		hInstance:     syscall.Handle(hInst),
		hIcon:         hIconBig,
		hCursor:       syscall.Handle(hCur),
		hbrBackground: syscall.Handle(bBg),
		lpszClassName: className,
		hIconSm:       hIconSm,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))

	canvasClass := utf16Ptr("BinolsCanvasClass")
	wcCanvas := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(guiCanvasWndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCur),
		hbrBackground: syscall.Handle(bBlack),
		lpszClassName: canvasClass,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcCanvas)))

	statusClass := utf16Ptr("BinolsStatusClass")
	wcStatus := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiStatusWndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCur),
		hbrBackground: syscall.Handle(bBg),
		lpszClassName: statusClass,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcStatus)))

	listClass := utf16Ptr("BinolsListClass")
	wcList := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiListWndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCur),
		hbrBackground: syscall.Handle(bBlack),
		lpszClassName: listClass,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcList)))

	hCurWE, _, _ := fnLoadCursorW.Call(0, gIDCSizeWE)
	splitClass := utf16Ptr("BinolsSplitterClass")
	wcSplit := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		style:         0x0008, // CS_DBLCLKS
		lpfnWndProc:   syscall.NewCallback(guiSplitterWndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCurWE),
		hbrBackground: syscall.Handle(bBg),
		lpszClassName: splitClass,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcSplit)))

	wsTabsClass := utf16Ptr("BinolsWsTabsClass")
	wcWsTabs := gWndClassExW{
		cbSize:        uint32(unsafe.Sizeof(gWndClassExW{})),
		lpfnWndProc:   syscall.NewCallback(guiWsTabsWndProc),
		hInstance:     syscall.Handle(hInst),
		hCursor:       syscall.Handle(hCur),
		hbrBackground: syscall.Handle(bPanel),
		lpszClassName: wsTabsClass,
	}
	fnRegisterClassExW.Call(uintptr(unsafe.Pointer(&wcWsTabs)))

	guiApp = &guiAppState{
		hInst:           syscall.Handle(hInst),
		welcomeHoverIdx: -1,
		fontUI:           syscall.Handle(fUI),
		fontMono:         syscall.Handle(fMono),
		fontCellCompact:  syscall.Handle(fCellCmp),
		brushBg:          syscall.Handle(bBg),
		brushPanel:       syscall.Handle(bPanel),
		brushBtn:         syscall.Handle(bBtn),
		brushBtnDown:     syscall.Handle(bBtnDown),
		brushAccent:      syscall.Handle(bAccent),
		brushBorder:      syscall.Handle(bBorder),
		brushBlack:       syscall.Handle(bBlack),
		brushEditor:      syscall.Handle(bEd),
		viewBits:         8,
		viewPhys:         true,
		hideWorkshopBg3D: strings.EqualFold(activeUIConfig.Bg2D3DMode, "off"),
		listHoverIdx:     -1,
		selCharIdx:       -1,
		rot3DYaw:     0.65,
		rot3DPitch:   0.58,
		leftPanelW:   uiPx(defaultLeftW),
		zoom2D:          1.0,
		zoom3D:          1.0,
		autoFixCSOnSave: true,
		autoCloseMs:     autoCloseMs,
	}
	guiApp.crearFuentesDashboard()
	defer guiApp.liberarFuentesDashboard()
	guiApp.cargarIconosReales()

	scrW, _, _ := fnGetSystemMetrics.Call(gSMCXScreen)
	scrH, _, _ := fnGetSystemMetrics.Call(gSMCYScreen)
	initW, initH := uiPx32(1640), uiPx32(860)
	if int32(scrW) > 640 && initW > int32(scrW)-40 {
		initW = int32(scrW) - 40
	}
	if int32(scrH) > 480 && initH > int32(scrH)-60 {
		initH = int32(scrH) - 60
	}
	hwnd, _, errCreate := fnCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16Ptr("Binols 7.3.2"))),
		gWSOverlappedWindow|gWSClipChildren,
		40, 36, uintptr(initW), uintptr(initH),
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW fallo: %v", errCreate)
	}
	guiApp.hwnd = syscall.Handle(hwnd)
	attachWindowState(guiApp.hwnd, guiApp)
	aplicarIconoVentanaPikachu(guiApp.hwnd, hIconBig, hIconSm)
	activarBarraTituloOscura(guiApp.hwnd)
	guiApp.aplicarEfectoVentanaEnVivo()
	guiApp.crearControles()
	guiApp.layout()
	guiApp.inicializarMotorNeuronalYConfig()

	defPath, binPath := clasificarArgsInicioGUI(proyectoPath, binExtraPath)
	if defPath != "" {
		guiApp.cargarA2L(defPath)
	}
	if binPath != "" {
		guiApp.cargarBinario(binPath)
	}
	if defPath == "" && binPath == "" {
		guiApp.mostrarResumenProyecto()
	}

	if autoCloseMs > 0 {
		fnSetTimer.Call(hwnd, 1, uintptr(autoCloseMs), 0)
	}
	activarDragAndDrop(hwnd)
	fnShowWindow.Call(hwnd, gSWShow)
	fnUpdateWindow.Call(hwnd)
	guiApp.mostrarWidgetLicenciaInicio()
	guiApp.verificarRecuperacionAutosaveInicio()
	if os.Getenv("BINOLS_PREVIEW_UPDATE_DLG") == "1" {
		guiApp.abrirDialogoActualizacionDisponible(binols.AppUpdateInfo{
			CurrentVersion:    binols.AppVersion,
			LatestVersion:     "7.3.2",
			TagName:           "v7.3.2",
			ReleaseName:       "Binols 7.3.2",
			PublishedAt:       "2026-12-28",
			InstallerName:     "Binols-7.3.2-Windows-Setup.exe",
			InstallerSize:     16859136,
			HTMLURL:           binols.DefaultAppReleasesPageURL,
			UpdateAvailable:   true,
			NeuralUpdated:     true,
			NeuralPackVersion: 4,
			ReleaseNotes: binols.FormatReleaseNotesForUI("### What's New in Binols 7.3.2\n" +
				"- **HiDPI & Adjustable Text Size (90%–200%)**: Automatic Per-Monitor V2 DPI scaling plus live text/UI scale presets for compact 13.3\" laptops (Dell XPS, ThinkPad, Surface) without restarting.\n" +
				"- **Daily Auto-Updater**: Automatic 24h update checks for Binols releases alongside the automatic Neural Engine v3 OTA compatibility pack.\n" +
				"- **SHA-256 Verified Downloads**: Official installer downloads are verified against SHA256SUMS.txt before launch.\n\n" +
				"### Improvements & Fixes\n" +
				"- Fixed cross-platform LF line endings for Linux and macOS 1-step installer scripts via .gitattributes.\n" +
				"- Live font reflow across top menu bar, popup menus, toolbars, Map Explorer, 2D Table, Hexdump, Dashboard, and Appearance dialog.\n" +
				"- Added Text Size controls to Appearance Settings, View menu, and Command Palette (Ctrl+K).\n" +
				"- Improved WM_DPICHANGED handling when moving Binols across monitors with different DPI scaling.\n" +
				"- Added manual Check for Updates command in the Help (?) menu and Command Palette.\n" +
				"- Scrollable release notes viewer with dark Win32 scrollbar for long changelogs.\n" +
				"- Full 36-language localization coverage with zero missing keys.\n" +
				"- Zero external dependencies (Pure Go, CGO_ENABLED=0)."),
		})
	}

	var m gMsg
	for {
		ret, _, _ := fnGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		if (m.message == gWMKeyDown || m.message == 0x0104) && guiApp != nil {
			// 0a) Si el foco está en el input inline "Ir a:" (edtCtxGoto), Enter salta y Esc devuelve foco
			if guiApp.edtCtxGoto != 0 && m.hwnd == guiApp.edtCtxGoto {
				if m.wParam == gVKReturn {
					guiApp.ejecutarSaltoInlineHex()
					continue
				}
				if m.wParam == gVKEscape {
					fnSetFocus.Call(uintptr(guiApp.canvas))
					continue
				}
				ctrlGo := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
				if ctrlGo && (m.wParam == 'A' || m.wParam == 'a') {
					fnSendMessageW.Call(uintptr(guiApp.edtCtxGoto), gEMSetSel, 0, ^uintptr(0))
					continue
				}
				fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
				continue
			}
			// 0) Si el editor inline de celda en Tabla 2D está activo, Enter confirma, Esc cancela,
			//    y cualquier otra tecla va directo al control EDIT sin disparar atajos globales.
			if guiApp.inlineCellActive {
				if m.wParam == gVKEscape {
					guiApp.cancelarEdicionCeldaInline()
					continue
				}
				if m.wParam == gVKReturn {
					guiApp.confirmarEdicionCeldaInline()
					continue
				}
				if m.wParam == 0x09 && guiApp.inlineEditKind == 3 { // Tab / Shift+Tab avanza en Hexdump
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					guiApp.confirmarEdicionCeldaInline()
					st := int64(guiApp.hexStep())
					if shiftDown {
						st = -st
					}
					if guiApp.hexMoverSeleccion(st, false) {
						guiApp.abrirEdicionCeldaInlineHex("")
					}
					continue
				}
				if m.wParam == 0x09 && guiApp.inlineEditKind == 0 { // Tab / Shift+Tab avanza a celda siguiente/anterior
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					nr, nc := guiApp.inlineCellRow, guiApp.inlineCellCol
					guiApp.confirmarEdicionCeldaInline()
					if guiApp.gridTotalR > 0 && guiApp.gridTotalC > 0 {
						if shiftDown {
							nc--
							if nc < 0 {
								nc = guiApp.gridTotalC - 1
								nr--
							}
						} else {
							nc++
							if nc >= guiApp.gridTotalC {
								nc = 0
								nr++
							}
						}
						if nr >= 0 && nr < guiApp.gridTotalR {
							guiApp.abrirEdicionCeldaInline2DModo(nr, nc, false)
						}
					}
					continue
				}
				fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
				continue
			}
			// 0a2) Si el foco está dentro de una ventana flotante separada ("Open in Separate Window"),
			//      enrutar la edición 2D y navegación directamente a esa ventana (nunca a la principal).
			if fv := findFloatViewByDescendant(m.hwnd); fv != nil {
				ctrlF := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
				shiftF := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
				altF := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
				if fv.manejarTecla(m.wParam, ctrlF, shiftF, altF, m.hwnd) {
					continue
				}
				fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
				continue
			}
			// 0b) Si hay un diálogo secundario abierto (IA, Configuración IA, Motor Neuronal, Propiedades del Mapa, Paralelos, Copiar Props, Bookmarks, Ir a, SmartImport, Propiedades Proyecto),
			//     solo Escape lo cierra; las demás teclas se entregan a los controles del diálogo.
			if aiDialogOpen() || (activeMapPropsDlg != nil && activeMapPropsDlg.hwnd != 0) ||
				(activeParallelDlg != nil && activeParallelDlg.hwnd != 0) ||
				(activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd != 0) ||
				(activeBookmarksDlg != nil && activeBookmarksDlg.hwnd != 0) ||
				(activeGotoDlg != nil && activeGotoDlg.hwnd != 0) ||
				(activeSmartImportDlg != nil && activeSmartImportDlg.hwnd != 0) ||
				(activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0) ||
				(activeBranchesDlg != nil && activeBranchesDlg.hwnd != 0) ||
				(activeHexCompareDlg != nil && activeHexCompareDlg.hwnd != 0) ||
				(activeCmdPaletteDlg != nil && activeCmdPaletteDlg.hwnd != 0) ||
				(activeVehicleDBDlg != nil && activeVehicleDBDlg.hwnd != 0) ||
				(activeThemeEditorDlg != nil && activeThemeEditorDlg.hwnd != 0) ||
				(activeVAGImportDlg != nil && activeVAGImportDlg.hwnd != 0) ||
				(activeKPImportDlg != nil && activeKPImportDlg.hwnd != 0) ||
				(activePatchesDlg != nil && activePatchesDlg.hwnd != 0) ||
				(activeDTCDlg != nil && activeDTCDlg.hwnd != 0) ||
				(activeRecipesDlg != nil && activeRecipesDlg.hwnd != 0) ||
				(activeECUSuiteDlg != nil && activeECUSuiteDlg.hwnd != 0) ||
				(activeTwinMapsDlg != nil && activeTwinMapsDlg.hwnd != 0) ||
				(activeSlice3DDlg != nil && activeSlice3DDlg.hwnd != 0) ||
				(activeSliderEditDlg != nil && activeSliderEditDlg.hwnd != 0) ||
				(activeBulkEditDlg != nil && activeBulkEditDlg.hwnd != 0) ||
				(activeValueSearchDlg != nil && activeValueSearchDlg.hwnd != 0) ||
				(activeDatalogDlg != nil && activeDatalogDlg.hwnd != 0) ||
				(activeConsensusDlg != nil && activeConsensusDlg.hwnd != 0) ||
				(activeAIToolsDlg != nil && activeAIToolsDlg.hwnd != 0) ||
				(activeLuaSandboxDlg != nil && activeLuaSandboxDlg.hwnd != 0) ||
				(activeAppUpdateDlg != nil && activeAppUpdateDlg.hwnd != 0) ||
				(activeManualDlg != nil && activeManualDlg.hwnd != 0) {
				if m.wParam == 0x1B {
					if activeDarkMenu != nil && activeDarkMenu.hwnd != 0 {
						cerrarPopupOscuro()
						continue
					}
					if activeManualDlg != nil && activeManualDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeManualDlg.hwnd))
						continue
					}
					if activeAppUpdateDlg != nil && activeAppUpdateDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeAppUpdateDlg.hwnd))
						continue
					}
					if activeLuaSandboxDlg != nil && activeLuaSandboxDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeLuaSandboxDlg.hwnd))
						continue
					}
					if activeConsensusDlg != nil && activeConsensusDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeConsensusDlg.hwnd))
						continue
					}
					if activeAIToolsDlg != nil && activeAIToolsDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeAIToolsDlg.hwnd))
						continue
					}
					if activeDatalogDlg != nil && activeDatalogDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeDatalogDlg.hwnd))
						continue
					}
					if activeTwinMapsDlg != nil && activeTwinMapsDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeTwinMapsDlg.hwnd))
						continue
					}
					if activeSlice3DDlg != nil && activeSlice3DDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeSlice3DDlg.hwnd))
						continue
					}
					if activeSliderEditDlg != nil && activeSliderEditDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeSliderEditDlg.hwnd))
						continue
					}
					if activeBulkEditDlg != nil && activeBulkEditDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeBulkEditDlg.hwnd))
						continue
					}
					if activeValueSearchDlg != nil && activeValueSearchDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeValueSearchDlg.hwnd))
						continue
					}
					if activeDTCDlg != nil && activeDTCDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeDTCDlg.hwnd))
						continue
					}
					if activeRecipesDlg != nil && activeRecipesDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeRecipesDlg.hwnd))
						continue
					}
					if activeECUSuiteDlg != nil && activeECUSuiteDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeECUSuiteDlg.hwnd))
						continue
					}
					if activeVAGImportDlg != nil && activeVAGImportDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeVAGImportDlg.hwnd))
						continue
					}
					if activeKPImportDlg != nil && activeKPImportDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeKPImportDlg.hwnd))
						continue
					}
					if activePatchesDlg != nil && activePatchesDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activePatchesDlg.hwnd))
						continue
					}
					if activeCmdPaletteDlg != nil && activeCmdPaletteDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeCmdPaletteDlg.hwnd))
						continue
					}
					if activeVehicleDBDlg != nil && activeVehicleDBDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeVehicleDBDlg.hwnd))
						continue
					}
					if activeThemeEditorDlg != nil && activeThemeEditorDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeThemeEditorDlg.hwnd))
						continue
					}
					if activeHexCompareDlg != nil && activeHexCompareDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeHexCompareDlg.hwnd))
						continue
					}
					if activeBranchesDlg != nil && activeBranchesDlg.hwnd != 0 {
						fnDestroyWindow.Call(uintptr(activeBranchesDlg.hwnd))
						continue
					}
					if !cerrarDialogoIAActivo() {
						if activeMapPropsDlg != nil && activeMapPropsDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeMapPropsDlg.hwnd))
						} else if activeParallelDlg != nil && activeParallelDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeParallelDlg.hwnd))
						} else if activeCopyPropsDlg != nil && activeCopyPropsDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeCopyPropsDlg.hwnd))
						} else if activeBookmarksDlg != nil && activeBookmarksDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeBookmarksDlg.hwnd))
						} else if activeGotoDlg != nil && activeGotoDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeGotoDlg.hwnd))
						} else if activeSmartImportDlg != nil && activeSmartImportDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeSmartImportDlg.hwnd))
						} else if activeProjPropsDlg != nil && activeProjPropsDlg.hwnd != 0 {
							fnDestroyWindow.Call(uintptr(activeProjPropsDlg.hwnd))
						}
					}
					continue
				}
				// Navegación con flechas y Enter en la Paleta de Comandos (Ctrl+K / Ctrl+Shift+P)
				if activeCmdPaletteDlg != nil && activeCmdPaletteDlg.hwnd != 0 {
					switch m.wParam {
					case gVKUp:
						activeCmdPaletteDlg.moveSelection(-1)
						continue
					case gVKDown:
						activeCmdPaletteDlg.moveSelection(1)
						continue
					case 0x21: // VK_PRIOR (PgUp)
						activeCmdPaletteDlg.moveSelection(-activeCmdPaletteDlg.visibleRows())
						continue
					case 0x22: // VK_NEXT (PgDn)
						activeCmdPaletteDlg.moveSelection(activeCmdPaletteDlg.visibleRows())
						continue
					case gVKReturn:
						activeCmdPaletteDlg.executeSelected()
						continue
					}
				}
				// Enter en el diálogo Ir a dirección ejecuta Saltar directamente
				if m.wParam == gVKReturn && activeGotoDlg != nil && activeGotoDlg.hwnd != 0 && m.hwnd == activeGotoDlg.edtExpr {
					fnSendMessageW.Call(uintptr(activeGotoDlg.hwnd), gWMCommand, idGoBtnGo, 0)
					continue
				}
				// Ctrl+A dentro de cajas EDIT de diálogos selecciona todo el texto
				ctrlDlg := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
				if ctrlDlg && (m.wParam == 'A' || m.wParam == 'a') {
					isDlgEdit := (activeAIAssistantDlg != nil && (m.hwnd == activeAIAssistantDlg.edtPrompt || m.hwnd == activeAIAssistantDlg.edtOut)) ||
						(activeAIConfigDlg != nil && (m.hwnd == activeAIConfigDlg.edtModel || m.hwnd == activeAIConfigDlg.edtKey || m.hwnd == activeAIConfigDlg.edtURL)) ||
						(activeNeuralPacksDlg != nil && m.hwnd == activeNeuralPacksDlg.edtLog) ||
						(activeMapPropsDlg != nil && activeMapPropsDlg.esControlEditPropio(m.hwnd)) ||
						isWin32EditControl(m.hwnd)
					if isDlgEdit {
						fnSendMessageW.Call(uintptr(m.hwnd), gEMSetSel, 0, ^uintptr(0))
						continue
					}
				}
				// Enter sin Shift en la caja de chat del Asistente IA envía el mensaje inmediatamente
				if m.wParam == gVKReturn && activeAIAssistantDlg != nil && activeAIAssistantDlg.edtPrompt != 0 && m.hwnd == activeAIAssistantDlg.edtPrompt {
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x10); return r }()) < 0
					if !shiftDown {
						activeAIAssistantDlg.startQuery()
						continue
					}
				}
				fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
				fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
				continue
			}
			ctrlDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKControl); return r }()) < 0
			handled := false
			if ctrlDown {
				switch m.wParam {
				case 'O':
					if int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0 {
						guiApp.abrirGestorProyectosLocales()
					} else {
						fnSendMessageW.Call(hwnd, gWMCommand, idMenuAbrirA2L, 0)
					}
					handled = true
				case 'B':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoRamasProyecto()
					} else {
						fnSendMessageW.Call(hwnd, gWMCommand, idMenuAbrirBin, 0)
					}
					handled = true
				case 'H':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoComparadorHex()
						handled = true
					}
				case 'K':
					guiApp.abrirPaletaComandos()
					handled = true
				case 'S':
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown && !shiftDown {
						guiApp.abrirDialogoSliderEdit()
					} else if shiftDown {
						guiApp.guardarBinarioComo()
					} else {
						guiApp.guardarBinario()
					}
					handled = true
				case 'F':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown || (guiApp.tabActiva == 3 && guiApp.img != nil) {
						guiApp.abrirDialogoBusquedaValores()
					} else {
						fnSetFocus.Call(uintptr(guiApp.edtFiltro))
					}
					handled = true
				case 'Z':
					guiApp.deshacer()
					handled = true
				case 'Y':
					guiApp.rehacer()
					handled = true
				case 'C':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown && guiApp.ecu != nil {
						guiApp.abrirDialogoCopiarPropiedades()
						handled = true
						break
					}
					foc, _, _ := fnGetFocus.Call()
					fh := syscall.Handle(foc)
					if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil && !aiDialogOpen() {
						guiApp.copiarSeleccionGUI()
						handled = true
					}
				case 'P':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					if shiftDown && !altDown {
						guiApp.abrirPaletaComandos()
						handled = true
					} else if altDown && guiApp.ecu != nil && guiApp.img != nil {
						guiApp.abrirDialogoMapasParalelos()
						handled = true
					}
				case 'V':
					foc, _, _ := fnGetFocus.Call()
					fh := syscall.Handle(foc)
					if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil && !aiDialogOpen() {
						guiApp.pegarDesdePortapapelesGUI()
						handled = true
					}
				case 'A':
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					if shiftDown {
						guiApp.abrirDialogoAsistenteIA()
						handled = true
					} else {
						foc, _, _ := fnGetFocus.Call()
						fh := syscall.Handle(foc)
						if fh != 0 && (fh == guiApp.edtValor || fh == guiApp.edtFiltro || fh == guiApp.edtCellInline || fh == guiApp.edtDetalle || isWin32EditControl(fh)) {
							fnSendMessageW.Call(uintptr(fh), gEMSetSel, 0, ^uintptr(0))
							handled = true
						} else if activeMapPropsDlg == nil && !aiDialogOpen() && guiApp.tabActiva <= 2 {
							guiApp.seleccionarTodoMapaGUI()
							handled = true
						}
					}
				case 'R':
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown && !shiftDown && guiApp.ecu != nil && guiApp.img != nil && guiApp.tabActiva <= 2 {
						guiApp.abrirDialogoRedondearLimitar()
						handled = true
					} else if shiftDown {
						guiApp.restaurarMapaCompletoOriginal()
						handled = true
					}
				case '0':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown && guiApp.ecu != nil && guiApp.img != nil && guiApp.tabActiva <= 2 {
						guiApp.seleccionarRapido2D("desel_unchanged")
						handled = true
					}
				case 'D':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoGestorDTC()
					} else {
						guiApp.mostrarDiferenciasBinario()
					}
					handled = true
				case 'E':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoRecetasTuning()
						handled = true
					}
					handled = true
				case 'L':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoDatalogViewer("")
						handled = true
					}
				case 'M':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoConsensoLEGION()
						handled = true
					}
				case 'T':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					if altDown {
						guiApp.traducirDAMOS1Clic()
					} else if !shiftDown && guiApp.ecu != nil && guiApp.img != nil && guiApp.selCharIdx >= 0 && (guiApp.tabActiva == 0 || (guiApp.tabActiva == 1 && !guiApp.viewBin2D) || guiApp.tabActiva == 2) {
						// WinOLS standard: Ctrl+T intercambia ejes X<->Y en el mapa activo
						guiApp.alternarTransponerEjesMapa()
					} else {
						guiApp.nuevaPestanaProyecto()
					}
					handled = true
				case 'W':
					guiApp.cerrarPestanaProyecto(guiApp.wsActiveTab)
					handled = true
				case 0x09: // Ctrl+Tab: siguiente pestaña de proyecto
					guiApp.siguientePestanaProyecto()
					handled = true
				case 'U':
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if altDown {
						guiApp.abrirDialogoLuaSandbox()
						handled = true
					}
				case 'G':
					if guiApp.img != nil {
						guiApp.abrirDialogoIrADireccion()
						handled = true
					}
				case 'J':
					if guiApp.img != nil {
						guiApp.hexToggleRelOrigin()
						handled = true
					}
				case 0x74: // Ctrl+F5 = Marcadores / Comentarios
					if guiApp.img != nil {
						guiApp.abrirDialogoBookmarks()
						handled = true
					}
				case '1':
					guiApp.seleccionarTab(0)
					handled = true
				case '2':
					guiApp.seleccionarTab(1)
					handled = true
				case '3':
					guiApp.toggleTriView()
					handled = true
				case '4':
					guiApp.seleccionarTab(3)
					handled = true
				case 0xBB, 0x6B: // Ctrl++ -> +10 (o Ctrl+Alt++ -> deseleccionar positivos)
					foc, _, _ := fnGetFocus.Call()
					fh := syscall.Handle(foc)
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil && guiApp.tabActiva <= 3 {
						if altDown && guiApp.tabActiva <= 2 {
							guiApp.seleccionarRapido2D("desel_pos")
						} else {
							guiApp.aplicarDeltaEntero(10)
						}
						handled = true
					}
				case 0xBD, 0x6D: // Ctrl+- -> -10 (o Ctrl+Alt+- -> deseleccionar negativos)
					foc, _, _ := fnGetFocus.Call()
					fh := syscall.Handle(foc)
					altDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0
					if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil && guiApp.tabActiva <= 3 {
						if altDown && guiApp.tabActiva <= 2 {
							guiApp.seleccionarRapido2D("desel_neg")
						} else {
							guiApp.aplicarDeltaEntero(-10)
						}
						handled = true
					}
				case gVKLeft: // Ctrl+← en Hexdump: desplazar fase -1 byte
					if guiApp.tabActiva == 3 && guiApp.img != nil {
						foc, _, _ := fnGetFocus.Call()
						fh := syscall.Handle(foc)
						if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
							guiApp.hexShiftPhase(-1)
							handled = true
						}
					}
				case gVKRight: // Ctrl+→ en Hexdump: desplazar fase +1 byte
					if guiApp.tabActiva == 3 && guiApp.img != nil {
						foc, _, _ := fnGetFocus.Call()
						fh := syscall.Handle(foc)
						if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
							guiApp.hexShiftPhase(1)
							handled = true
						}
					}
				}
			} else if m.wParam == 0x74 && !ctrlDown && guiApp.img != nil { // F5 / Shift+F5 = Siguiente / Anterior marcador
				shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
				if shiftDown {
					guiApp.saltarBookmarkGUI(-1)
				} else {
					guiApp.saltarBookmarkGUI(1)
				}
				handled = true
			} else if m.wParam == gVKLeft && !ctrlDown && guiApp.img != nil && int16(func() uintptr { r, _, _ := fnGetKeyState.Call(0x12); return r }()) < 0 { // Alt+← = Volver del salto de puntero / Goto
				guiApp.hexJumpBack()
				handled = true
			} else if m.wParam == 'J' && !ctrlDown && guiApp.tabActiva == 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hexJumpPointerUnderCursor()
					handled = true
				}
			} else if m.wParam == 'L' && !ctrlDown && guiApp.tabActiva == 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hexToggleLegend()
					handled = true
				}
			} else if m.wParam == 'B' && !ctrlDown && guiApp.tabActiva == 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hexToggleCellBars()
					handled = true
				}
			} else if m.wParam == 0x72 && guiApp.img != nil { // F3 / Shift+F3 = Saltar siguiente/anterior bloque Diff
				shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
				if shiftDown {
					guiApp.saltarSiguienteBloqueDiff(-1)
				} else {
					guiApp.saltarSiguienteBloqueDiff(1)
				}
				handled = true
			} else if m.wParam == gVKEscape && startupToast != nil && startupToast.hwnd != 0 {
				startupToast.cerrarInmediato()
				handled = true
			} else if m.wParam == gVKEscape && guiApp.tabActiva == 3 && guiApp.hexNibbleHas {
				guiApp.hexNibbleHas = false
				guiApp.actualizarIndicadorSeleccion()
				fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
				handled = true
			} else if m.wParam == 0x76 && !ctrlDown && guiApp.img != nil { // F7 = Prev Diff
				guiApp.saltarDiferenciaBinGUI(-1)
				handled = true
			} else if m.wParam == 0x77 && !ctrlDown && guiApp.img != nil { // F8 = Next Diff
				guiApp.saltarDiferenciaBinGUI(1)
				handled = true
			} else if m.wParam == 'T' && !ctrlDown && (guiApp.tabActiva == 0 || (guiApp.tabActiva == 1 && !guiApp.viewBin2D) || guiApp.tabActiva == 2) && guiApp.ecu != nil && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.alternarTransponerEjesMapa()
					handled = true
				}
			} else if m.wParam == 'O' && !ctrlDown && guiApp.tabActiva <= 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.toggleVistaOriginalPreview()
					handled = true
				}
			} else if m.wParam == '5' && !ctrlDown && guiApp.img != nil && guiApp.tabActiva <= 3 {
				shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if shiftDown && fh != guiApp.edtFiltro && fh != guiApp.edtValor && fh != guiApp.edtCellInline && activeMapPropsDlg == nil && !isWin32EditControl(fh) {
					guiApp.abrirDialogoCambioPorcentual()
					handled = true
				}
			} else if !ctrlDown && guiApp.tabActiva == 1 && guiApp.img != nil && (guiApp.viewBin2D || guiApp.ecu == nil || guiApp.selCharIdx < 0) {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					if guiApp.manejarTeclaBin2D(m.wParam, shiftDown) {
						handled = true
					}
				}
			}
			if !handled && !ctrlDown && guiApp.tabActiva == 1 && !guiApp.viewBin2D && (m.wParam == 'F' || m.wParam == 'C' || m.wParam == 'V') && guiApp.ecu != nil && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					switch m.wParam {
					case 'F':
						guiApp.chart2DFocus = !guiApp.chart2DFocus
					case 'C':
						guiApp.chart2DSpline = !guiApp.chart2DSpline
					case 'V':
						guiApp.chart2DShowVals = !guiApp.chart2DShowVals
					}
					fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
					handled = true
				}
			} else if (m.wParam == 'K' || m.wParam == 0x71) && !ctrlDown && guiApp.img != nil && (guiApp.tabActiva == 0 || guiApp.tabActiva == 1 || guiApp.tabActiva == 3) { // K o F2 (Propiedades/Crear mapa)
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.abrirDialogoPropiedadesMapa()
					handled = true
				}
			} else if m.wParam == 'M' && !ctrlDown && guiApp.tabActiva == 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hexAdjustCols(1)
					handled = true
				}
			} else if m.wParam == 'W' && !ctrlDown && guiApp.tabActiva == 3 && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hexAdjustCols(-1)
					handled = true
				}
			} else if m.wParam == 'M' && !ctrlDown && guiApp.ecu != nil && guiApp.selCharIdx >= 0 {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					fnSendMessageW.Call(hwnd, gWMCommand, idMenuMarkMap, 0)
					handled = true
				}
			} else if (m.wParam == 0x2E || m.wParam == 0x7A) && !ctrlDown && guiApp.img != nil && guiApp.tabActiva <= 3 { // Del o F11 (Restaurar original)
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.restaurarValorOriginal()
					handled = true
				}
			} else if (m.wParam == 0xBB || m.wParam == 0x6B || m.wParam == 0xBD || m.wParam == 0x6D) && !ctrlDown && guiApp.img != nil && guiApp.tabActiva <= 3 {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				isBin2DMode := guiApp.tabActiva == 1 && (guiApp.viewBin2D || guiApp.ecu == nil || guiApp.selCharIdx < 0)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil && !isBin2DMode {
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					inc := m.wParam == 0xBB || m.wParam == 0x6B
					if shiftDown {
						if inc {
							guiApp.aplicarAjustePct(1.0)
						} else {
							guiApp.aplicarAjustePct(-1.0)
						}
					} else {
						if inc {
							guiApp.aplicarDeltaEntero(1)
						} else {
							guiApp.aplicarDeltaEntero(-1)
						}
					}
					handled = true
				}
			} else if (m.wParam == 0x78 || m.wParam == 0x73) && !ctrlDown && guiApp.img != nil && guiApp.tabActiva <= 3 { // F4 / F9 = Repetir última edición
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.repetirUltimaOperacion()
					handled = true
				}
			} else if m.wParam == 'U' && !ctrlDown && guiApp.img != nil { // U = Panel de Diferencias en vivo
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && fh != guiApp.diffEdtFrom && fh != guiApp.diffEdtMax && activeMapPropsDlg == nil {
					guiApp.togglePanelDiferencias()
					handled = true
				}
			} else if !ctrlDown && (guiApp.tabActiva == 0 || guiApp.tabActiva == 1 || guiApp.tabActiva == 2) && (m.wParam == 'S' || m.wParam == 'I') && guiApp.ecu != nil && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && fh != guiApp.diffEdtFrom && fh != guiApp.diffEdtMax && activeMapPropsDlg == nil {
					if m.wParam == 'S' {
						guiApp.abrirDialogoSuavizar()
					} else {
						guiApp.abrirDialogoInterpolar()
					}
					handled = true
				}
			} else if !ctrlDown && (guiApp.tabActiva == 1 || guiApp.tabActiva == 2) && m.wParam == 'B' {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.hideWorkshopBg3D = !guiApp.hideWorkshopBg3D
					fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
					handled = true
				}
			} else if !ctrlDown && guiApp.tabActiva == 2 && (m.wParam == 'W' || m.wParam == 'Z') {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					if m.wParam == 'W' {
						guiApp.mesh3DMode = (guiApp.mesh3DMode + 1) % 3
					} else if m.wParam == 'B' {
						guiApp.hideWorkshopBg3D = !guiApp.hideWorkshopBg3D
					} else {
						if guiApp.zScale3D < 0.8 {
							guiApp.zScale3D = 1.0
						} else if guiApp.zScale3D < 1.25 {
							guiApp.zScale3D = 1.45
						} else {
							guiApp.zScale3D = 0.65
						}
					}
					fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
					handled = true
				}
			} else if !ctrlDown && guiApp.tabActiva == 2 && (m.wParam == '1' || m.wParam == '2' || m.wParam == '3' || m.wParam == '4') {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && activeMapPropsDlg == nil {
					guiApp.pan3DX, guiApp.pan3DY = 0, 0
					switch m.wParam {
					case '1': // Isométrica
						guiApp.rot3DYaw, guiApp.rot3DPitch, guiApp.zoom3D = 0.65, 0.58, 1.0
					case '2': // Frontal X-Z
						guiApp.rot3DYaw, guiApp.rot3DPitch, guiApp.zoom3D = 0.0, 0.18, 1.0
					case '3': // Lateral Y-Z
						guiApp.rot3DYaw, guiApp.rot3DPitch, guiApp.zoom3D = 1.57, 0.18, 1.0
					case '4': // Cenital X-Y
						guiApp.rot3DYaw, guiApp.rot3DPitch, guiApp.zoom3D = 0.0, 1.34, 1.0
					}
					fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
					handled = true
				}
			} else if m.wParam == gVKReturn {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh == guiApp.edtValor {
					guiApp.aplicarValorEditado()
					handled = true
				} else if (guiApp.tabActiva == 0 || (guiApp.triViewActive && guiApp.tabActiva <= 3)) && guiApp.ecu != nil && guiApp.img != nil && fh != guiApp.edtFiltro && fh != guiApp.lvCaracts {
					if guiApp.abrirEdicionCeldaInline2DModo(guiApp.selRow, guiApp.selCol, true) {
						handled = true
					}
				} else if (guiApp.tabActiva == 1 || guiApp.tabActiva == 2) && !guiApp.viewBin2D && guiApp.ecu != nil && guiApp.img != nil && fh != guiApp.edtFiltro && fh != guiApp.lvCaracts {
					// T7: En Vista 3D y Gráfica 2D, pulsar Enter enfoca la caja 'Valor celda' lista para aplicar a toda la selección
					guiApp.sincronizarValorCeldaSeleccionada()
					if guiApp.edtValor != 0 {
						fnSetFocus.Call(uintptr(guiApp.edtValor))
						fnSendMessageW.Call(uintptr(guiApp.edtValor), gEMSetSel, 0, ^uintptr(0))
					}
					handled = true
				} else if guiApp.tabActiva == 3 && !guiApp.triViewActive && guiApp.img != nil && fh != guiApp.edtFiltro && fh != guiApp.lvCaracts {
					if !guiApp.abrirEdicionCeldaInlineHex("") {
						guiApp.hexSincronizarValorSeleccionado()
						if guiApp.edtValor != 0 {
							fnSetFocus.Call(uintptr(guiApp.edtValor))
							fnSendMessageW.Call(uintptr(guiApp.edtValor), gEMSetSel, 0, ^uintptr(0))
						}
					}
					handled = true
				}
			} else if guiApp.tabActiva == 3 && !guiApp.triViewActive && guiApp.img != nil {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && fh != guiApp.lvCaracts && !isWin32EditControl(fh) {
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					step := int64(guiApp.hexStep())
					rowB := int64(guiApp.hexRowBytes(int(step)))
					switch m.wParam {
					case gVKLeft:
						handled = guiApp.hexMoverSeleccion(-step, shiftDown)
					case gVKRight:
						handled = guiApp.hexMoverSeleccion(step, shiftDown)
					case gVKUp:
						handled = guiApp.hexMoverSeleccion(-rowB, shiftDown)
					case gVKDown:
						handled = guiApp.hexMoverSeleccion(rowB, shiftDown)
					default:
						if nib, okNib := vkToHexNibble(m.wParam); okNib && !shiftDown {
							// 8-bit Hex celda única conserva tecleo rápido nibble a nibble;
							// bloque multi-celda (filas×cols), 16/32-bit o modo Decimal abre edición directa inline sobre la selección.
							if !guiApp.viewDec && guiApp.hexStep() == 1 && !guiApp.hexHasMultiSel() {
								handled = guiApp.hexTeclearNibble(nib)
							} else if guiApp.viewDec {
								if nib <= 9 {
									handled = guiApp.abrirEdicionCeldaInlineHex(fmt.Sprintf("%d", nib))
								}
							} else {
								handled = guiApp.abrirEdicionCeldaInlineHex(fmt.Sprintf("%X", nib))
							}
						} else if (m.wParam == 0x6A || (shiftDown && m.wParam == '8')) && !ctrlDown { // '*'
							handled = guiApp.abrirEdicionCeldaInlineHex("*")
						} else if (m.wParam == 0x6F || m.wParam == 0xBF) && !shiftDown && !ctrlDown { // '/'
							handled = guiApp.abrirEdicionCeldaInlineHex("/")
						}
					}
				}
			} else if (guiApp.tabActiva == 0 || (guiApp.triViewActive && guiApp.tabActiva <= 3)) && guiApp.gridTotalR > 0 && guiApp.gridTotalC > 0 {
				foc, _, _ := fnGetFocus.Call()
				fh := syscall.Handle(foc)
				if fh != guiApp.edtFiltro && fh != guiApp.edtValor && fh != guiApp.lvCaracts && !isWin32EditControl(fh) {
					shiftDown := int16(func() uintptr { r, _, _ := fnGetKeyState.Call(gVKShift); return r }()) < 0
					moved := false
					switch m.wParam {
					case gVKUp:
						if guiApp.selRow > 0 {
							guiApp.selRow--
							moved = true
						}
					case gVKDown:
						if guiApp.selRow+1 < guiApp.gridTotalR {
							guiApp.selRow++
							moved = true
						}
					case gVKLeft:
						if guiApp.selCol > 0 {
							guiApp.selCol--
							moved = true
						}
					case gVKRight:
						if guiApp.selCol+1 < guiApp.gridTotalC {
							guiApp.selCol++
							moved = true
						}
					default:
						// Tecleo numérico directo sobre la rejilla 2D (preservando bloques de filas×columnas sin ir al recuadro superior)
						if !shiftDown && !ctrlDown {
							if m.wParam >= '0' && m.wParam <= '9' {
								handled = guiApp.abrirEdicionCeldaInline2DConPrefijo(guiApp.selRow, guiApp.selCol, true, string(rune(m.wParam)))
							} else if m.wParam >= 0x60 && m.wParam <= 0x69 {
								handled = guiApp.abrirEdicionCeldaInline2DConPrefijo(guiApp.selRow, guiApp.selCol, true, string(rune('0'+(m.wParam-0x60))))
							} else if m.wParam == 0x6A {
								handled = guiApp.abrirEdicionCeldaInline2DConPrefijo(guiApp.selRow, guiApp.selCol, true, "*")
							} else if m.wParam == 0x6F || m.wParam == 0xBF {
								handled = guiApp.abrirEdicionCeldaInline2DConPrefijo(guiApp.selRow, guiApp.selCol, true, "/")
							}
						}
					}
					if moved {
						guiApp.limpiarMascaraSeleccion()
						if !shiftDown {
							guiApp.selRowStart = guiApp.selRow
							guiApp.selColStart = guiApp.selCol
						}
						guiApp.asegurarCelda2DVisible()
						guiApp.sincronizarValorCeldaSeleccionada()
						if guiApp.triViewActive {
							guiApp.sincronizarTriViewHexConCelda()
						}
						fnInvalidateRect.Call(uintptr(guiApp.canvas), 0, 0)
						handled = true
					}
				}
			}
			if handled {
				continue
			}
		}
		fnTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		fnDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	return nil
}
var _ = image.Rect
