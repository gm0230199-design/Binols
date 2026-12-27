package binols

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"binols/neural"
)

func TestDatalogParsersAll5FormatsAndUnitNormalization(t *testing.T) {
	// 1. VehiCAL CSV (mbar -> bar, °F -> °C, Lambda)
	vehical := "VehiCAL Log v2.1\n" +
		"Time [s],Engine Speed [rpm],Boost Pressure [mbar],Intake Air Temp [°F],Pedal [%],Lambda [λ],Knock Cyl 1 [°KW]\n" +
		"0.00,2200,1050,86.0,100,0.85,0.0\n" +
		"0.50,3500,2150,95.0,100,0.82,-1.5\n" +
		"1.00,5200,2400,104.0,100,0.80,-3.0\n"
	dlV, err := ParseDatalog([]byte(vehical), "vehical.csv")
	if err != nil {
		t.Fatalf("VehiCAL parse failed: %v", err)
	}
	if dlV.Format != DatalogFmtVehiCAL {
		t.Fatalf("expected VehiCAL format, got %s", dlV.Format)
	}
	if bst, ok := dlV.ValueAt(ChanBoost, 2); !ok || math.Abs(bst-2.40) > 0.01 {
		t.Fatalf("expected boost 2.40 bar from 2400 mbar, got %.3f (ok=%v)", bst, ok)
	}
	if iat, ok := dlV.ValueAt(ChanIAT, 0); !ok || math.Abs(iat-30.0) > 0.1 {
		t.Fatalf("expected IAT 30.0°C from 86°F, got %.2f (ok=%v)", iat, ok)
	}
	if afr, ok := dlV.AFRAt(2); !ok || math.Abs(afr-0.80*14.7) > 0.05 {
		t.Fatalf("expected AFR %.2f from lambda 0.80, got %.2f", 0.80*14.7, afr)
	}

	// 2. Autotuner CSV (semicolon + psi -> bar)
	autotuner := "# Autotuner Datalogger\n" +
		"Time;RPM;Boost;Pedal;Torque\n" +
		"s;rpm;psi;%;Nm\n" +
		"0,00;2000;14,5;98;320\n" +
		"0,50;4000;29,0;100;450\n"
	dlA, err := ParseDatalog([]byte(autotuner), "autotuner.csv")
	if err != nil {
		t.Fatalf("Autotuner parse failed: %v", err)
	}
	if dlA.Format != DatalogFmtAutotuner {
		t.Fatalf("expected Autotuner format, got %s", dlA.Format)
	}
	if bst, ok := dlA.ValueAt(ChanBoost, 1); !ok || math.Abs(bst-29.0*0.06894757) > 0.02 {
		t.Fatalf("expected boost ~2.00 bar from 29 psi, got %.3f", bst)
	}

	// 3. Ross-Tech VCDS CSV (Marker/STAMP + kPa -> bar)
	vcds := "VCDS Version: Release 23.11\n" +
		"Marker,TIME,Engine speed,Boost Pressure,Throttle Valve,STAMP,IAT\n" +
		",STAMP,/min,kPa,%,STAMP,°C\n" +
		",0.10,2400,150,99.5,0.10,34.0\n" +
		",0.60,4800,230,100.0,0.60,41.0\n"
	dlVCDS, err := ParseDatalog([]byte(vcds), "vcds.csv")
	if err != nil {
		t.Fatalf("VCDS parse failed: %v", err)
	}
	if dlVCDS.Format != DatalogFmtVCDS {
		t.Fatalf("expected VCDS format, got %s", dlVCDS.Format)
	}
	if bst, ok := dlVCDS.ValueAt(ChanBoost, 1); !ok || math.Abs(bst-2.30) > 0.01 {
		t.Fatalf("expected boost 2.30 bar from 230 kPa, got %.3f", bst)
	}

	// 4. ME7Logger CSV (semicolon comments + nmot_w/rl_w/pvdkds_w/wkrma_0)
	me7 := "; ME7Logger v1.20\n" +
		"; ECU: 8E0909518AK\n" +
		"TimeStamp,nmot_w,rl_w,pvdkds_w,wped_w,wkrma_0,wkrma_1\n" +
		"s,rpm,%,mbar,%,°KW,°KW\n" +
		"10.00,2500,145.0,1950,100.0,0.0,0.0\n" +
		"10.50,4500,192.5,2450,100.0,-2.25,-1.50\n"
	dlM, err := ParseDatalog([]byte(me7), "me7.csv")
	if err != nil {
		t.Fatalf("ME7Logger parse failed: %v", err)
	}
	if dlM.Format != DatalogFmtME7Logger {
		t.Fatalf("expected ME7Logger format, got %s", dlM.Format)
	}
	kSum, kMax := dlM.KnockMagnitudeAt(1)
	if math.Abs(kSum-3.75) > 0.01 || math.Abs(kMax-2.25) > 0.01 {
		t.Fatalf("expected knock sum 3.75 / max 2.25, got %.2f / %.2f", kSum, kMax)
	}

	// 5. Generic OBD/CAN TSV
	obd := "elapsed\trpm\tload\tafr\n0.0\t1800\t40\t14.7\n1.0\t4200\t95\t11.8\n"
	dlG, err := ParseDatalog([]byte(obd), "obd.log")
	if err != nil {
		t.Fatalf("Generic TSV parse failed: %v", err)
	}
	if dlG.Format != DatalogFmtGenericCSV || dlG.SampleCount != 2 {
		t.Fatalf("unexpected generic format=%s samples=%d", dlG.Format, dlG.SampleCount)
	}
}

func TestPullDetectorDemoCompareAndSidecars(t *testing.T) {
	dlStage1 := GenerateDemoDatalog(true)
	dlStock := GenerateDemoDatalog(false)
	if dlStage1 == nil || dlStock == nil {
		t.Fatal("demo datalogs returned nil")
	}
	if len(dlStage1.Pulls) < 2 {
		t.Fatalf("expected >= 2 pulls detected in demo log, got %d", len(dlStage1.Pulls))
	}
	p1 := dlStage1.Pulls[0]
	if p1.GearEst != 3 {
		t.Fatalf("expected Pull #1 gear 3, got %d", p1.GearEst)
	}
	if p1.RPMPeak < 6000 || p1.PeakBoostBar < 2.2 || p1.PeakTorqueNm < 400 || p1.PeakHP < 250 {
		t.Fatalf("unexpected Pull #1 metrics: %+v", p1)
	}
	if p1.KnockSumDeg < 3.5 || p1.KnockEvents == 0 {
		t.Fatalf("expected knock detection in Stage 1 Pull #1, got sum=%.2f events=%d", p1.KnockSumDeg, p1.KnockEvents)
	}

	// Comparación Stock vs Stage 1
	cmp := CompareDatalogs(dlStock, dlStage1)
	if cmp.DeltaPeakBoost <= 0.3 || cmp.DeltaPeakTorque <= 50 {
		t.Fatalf("expected Stage 1 to show positive boost & torque gains vs Stock: %+v", cmp)
	}

	// Adjuntar lanzada a .bproj v2 DynoLogs
	proj := &ProyectoBinols{Name: "TestECU"}
	entry := AttachPullToProjectDynoLogs(proj, dlStage1, p1)
	if len(proj.DynoLogs) != 1 || entry.PeakHP <= 0 || entry.PeakBoost <= 0 {
		t.Fatalf("failed to attach pull to project DynoLogs: %+v", entry)
	}

	// Sidecar auto-discovery
	tmp := t.TempDir()
	binPath := filepath.Join(tmp, "golf_gti.bin")
	_ = os.WriteFile(binPath, []byte{0x00}, 0o600)
	_ = os.WriteFile(filepath.Join(tmp, "golf_gti_pull1.csv"), []byte("time,rpm\n0,2000\n"), 0o600)
	_ = os.MkdirAll(filepath.Join(tmp, "logs"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "logs", "dyno_run.log"), []byte("time,rpm\n0,2000\n"), 0o600)
	sidecars := DiscoverDatalogSidecars(binPath)
	if len(sidecars) != 2 {
		t.Fatalf("expected 2 discovered sidecars, got %d (%v)", len(sidecars), sidecars)
	}
}

func TestDecimateChannel120kRowsPerformanceAndPeaks(t *testing.T) {
	const n = 120000
	vals := make([]float64, n)
	for i := 0; i < n; i++ {
		vals[i] = 100.0 + math.Sin(float64(i)*0.01)*20.0
	}
	// Inyectar pico agudo único de knock/overboost en fila 77777
	vals[77777] = 999.5

	t0 := time.Now()
	buckets := DecimateChannelMinMax(vals, 0, n-1, 800)
	elapsed := time.Since(t0)

	if len(buckets) != 800 {
		t.Fatalf("expected 800 buckets, got %d", len(buckets))
	}
	if elapsed > 80*time.Millisecond {
		t.Fatalf("decimation too slow for 120k rows: %v", elapsed)
	}
	foundPeak := false
	for _, b := range buckets {
		if b.MaxVal >= 999.0 {
			foundPeak = true
			break
		}
	}
	if !foundPeak {
		t.Fatal("min/max pixel decimation lost single-sample peak!")
	}
}

func TestMapTraceOverlayAndNeuralEngineAbsorption(t *testing.T) {
	dl := GenerateDemoDatalog(true)

	// Construir ROM + ECU sintético con mapa de Encendido KFZW (8x8 RPM x Load)
	const rows, cols = 8, 8
	rom := make([]byte, 0x4000)
	mapAddr := uint64(0x1000)
	for r := 0; r < rows; r++ {
		for c := 0; c < cols; c++ {
			v := uint16(200 + r*15 + c*22)
			binary.LittleEndian.PutUint16(rom[int(mapAddr)+(r*cols+c)*2:], v)
		}
	}
	axX := []float64{1500, 2200, 3000, 3800, 4600, 5400, 6000, 6800}
	axY := []float64{30, 55, 80, 105, 130, 155, 175, 195}

	img := &MemoryImage{
		Segmentos: []Segmento{{Inicio: 0, Bytes: rom}},
	}
	ecu := &Ecu{
		Nombre: "Bosch_MED17_Test",
		Caracteristicas: []Characteristic{
			{
				Nombre:      "KFZW_Ignition_Base",
				Descripcion: "Base Ignition Advance",
				TipoASAP2:   "MAP",
				Address:     &mapAddr,
				Format:      FormatUWord,
				ByteOrder:   "MSB_FIRST",
				Unit:        "°KW",
				Dims:        []int{rows, cols},
				AxisX:       axX,
				AxisY:       axY,
				AxisXName:   "RPM",
				AxisXUnit:   "rpm",
				AxisYName:   "Load",
				AxisYUnit:   "%",
			},
		},
	}

	// 1. Verificar Live Cell Tracing Overlay
	ov := BuildMapTraceOverlay(dl, rows, cols, axX, axY, "RPM", "Load", 0, dl.SampleCount-1, 70)
	if ov == nil || !ov.HasActive || ov.VisitedCells == 0 {
		t.Fatalf("expected active cell trace overlay, got %+v", ov)
	}
	if ov.KnockCells == 0 {
		t.Fatalf("expected knock cells flagged in trace overlay for Stage 1 log")
	}

	// 2. Verificar Absorción Real en Motor Neuronal v3 (LoRA + FindingRecord + RiskCells + Persistencia)
	ne := NewBootstrappedNeuralEngine()
	beforeSamples := ne.Model.LocalSamplesCount()
	perfil := PerfilECU{Familia: "Bosch MED17.5"}

	rep := IngestDatalogIntoNeuralEngine(ne, dl, img, ecu, perfil, 16)
	if rep.MapsCorrelated < 1 || rep.SamplesAbsorbed < 1 {
		t.Fatalf("expected neural engine to absorb correlated map telemetry, got: %+v", rep)
	}
	if rep.LoRASamplesNow <= beforeSamples {
		t.Fatalf("expected LoRA local samples to increase (%d -> %d)", beforeSamples, rep.LoRASamplesNow)
	}
	if len(rep.RiskCells) == 0 {
		t.Fatalf("expected knock risk cells localized on KFZW map, got 0")
	}
	findings := ne.PendingFindings()
	if len(findings) == 0 || findings[0].SchemaVersion != neural.FeatureSchemaVersion {
		t.Fatalf("expected valid anonymous FindingRecord queued (schema=%d), got %d", neural.FeatureSchemaVersion, len(findings))
	}

	// Verificar persistencia atómica y recarga del adaptador LoRA entrenado con telemetría
	adapterDir := t.TempDir()
	if err := ne.SaveLocalAdapter(adapterDir); err != nil {
		t.Fatalf("SaveLocalAdapter failed: %v", err)
	}
	ne2 := NewBootstrappedNeuralEngine()
	loaded, err := ne2.LoadLocalAdapter(adapterDir)
	if err != nil || !loaded {
		t.Fatalf("LoadLocalAdapter failed: loaded=%v err=%v", loaded, err)
	}

	// 3. Verificar también absorción standalone (sin proyecto/ECU abierto)
	neStandalone := NewBootstrappedNeuralEngine()
	repSA := IngestDatalogIntoNeuralEngine(neStandalone, dl, nil, nil, perfil, 8)
	if repSA.SamplesAbsorbed < 3 || repSA.LoRASamplesNow <= 0 {
		t.Fatalf("expected standalone telemetry absorption into neural engine, got %+v", repSA)
	}
}
