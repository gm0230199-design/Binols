//go:build !windows

package ui

import (
	"errors"
	"image"
)

func AplicaIconoNativo587(titulo string) bool { return false }

func AplicaIconoNativoAsync587(titulo string) {}

func LoadEmbeddedICOImagen(nombre string, lado int) (image.Image, error) {
	return nil, errors.New("win32 ico loader disabled on non-windows targets")
}
