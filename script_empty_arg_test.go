package binols

import "testing"

func TestAnalizarScriptArgumentoVacioEntrecomillado(t *testing.T) {
	src := `requires_winols "2.24"
check_property "chassis" "Sprinter"
check_property "model" ""
begin_insert_map "Test"
set_map_property "Name" "Map 'Bosch II 16'"
set_map_property "IdName" ""
end_insert_map
`
	s, err := AnalizarScript(src)
	if err != nil {
		t.Fatalf("AnalizarScript fallo con argumento vacio entrecomillado: %v", err)
	}
	if len(s.Sentencias) != 7 {
		t.Fatalf("esperadas 7 sentencias, obtenidas %d", len(s.Sentencias))
	}
	if s.Sentencias[2].Verbo != VerboCheckProperty || s.Sentencias[2].Arg1 != "model" || s.Sentencias[2].Arg2 != "" {
		t.Fatalf("check_property inesperado: %+v", s.Sentencias[2])
	}
	if s.Sentencias[5].Verbo != VerboSetMapProperty || s.Sentencias[5].Arg1 != "IdName" || s.Sentencias[5].Arg2 != "" {
		t.Fatalf("set_map_property inesperado: %+v", s.Sentencias[5])
	}
}
