package binols

import "testing"

func TestClasificarMapaTodasCategorias(t *testing.T) {
	casos := []struct {
		nombre string
		unit   string
		dims   []int
		want   CategoriaMapa
		tag    string
	}{
		{"KFZW_Ignition_Base", "deg", []int{12, 16}, CatIgnicion, "IGN"},
		{"LAMFA_Driver_AFR", "", []int{8, 12}, CatAFR, "AFR"},
		{"Rail_Pressure_Target", "MPa", []int{16, 16}, CatInyeccion, "INJ"},
		{"Boost_Target_12x16", "mbar", []int{12, 16}, CatBoost, "BST"},
		{"KFMIRL_Engine_Torque", "Nm", []int{16, 16}, CatTorque, "TRQ"},
		{"NMAX_Rev_Limiter", "RPM", []int{1}, CatLimitador, "LIM"},
		{"MAF_Air_Linearization", "kg/h", []int{16}, CatAire, "AIR"},
		{"AirCtl_rEGR_MAP", "%", []int{12, 12}, CatEmisiones, "EMI"},
		{"PFlt_swtActv", "", []int{1}, CatEmisiones, "EMI"},
		{"EGT_Protection_Temp", "°C", []int{8, 8}, CatTermico, "THM"},
		{"DSG_Clutch_Pressure", "bar", []int{10, 10}, CatTransmision, "TCU"},
		{"DQ250_Shift_Points", "km/h", []int{10, 10}, CatTransmision, "TCU"},
		{"Custom_Unknown_Table", "", []int{8, 8}, CatGeneral, "MAP"},
		{"Custom_Scalar", "", nil, CatGeneral, "VAL"},
	}
	for _, tc := range casos {
		got := ClasificarMapa(Characteristic{Nombre: tc.nombre, Unit: tc.unit, Dims: tc.dims})
		if got.Cat != tc.want || got.Tag != tc.tag {
			t.Errorf("ClasificarMapa(%q, %q) = (%v, %s), esperado (%v, %s)", tc.nombre, tc.unit, got.Cat, got.Tag, tc.want, tc.tag)
		}
	}
}
