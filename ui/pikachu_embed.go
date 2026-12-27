package ui

import _ "embed"

// AppIconICO contiene el icono oficial multi-resolución (16/32/48/256 px PNG) de
// binols ("B" sobre arco térmico) embebido para la barra de título, barra de tareas
// y accesos directos.
//
//go:embed binols.ico
var AppIconICO []byte
