package capturas

import (
	"context"
	"errors"
	"io"
)

// iniciarSesion no existe en Windows (ExtraFiles no pasa fd extra): tomar
// cae al navegador por captura.
func iniciarSesion(context.Context, string, string, string, io.Writer) (func(url, foto string, ancho, alto int) error, func(), error) {
	return nil, nil, errors.New("sin sesión de navegador en windows")
}
