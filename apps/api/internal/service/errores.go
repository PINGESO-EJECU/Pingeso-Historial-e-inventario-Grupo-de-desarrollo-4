package service

import (
	"errors"
	"fmt"
)

// TipoError clasifica los errores de negocio para que la capa HTTP elija el código.
type TipoError int

const (
	TipoNoEncontrado TipoError = iota + 1
	TipoValidacion
	TipoConflicto
	TipoExternoNoDisponible // el otro servicio respondió con error o no se pudo conectar
	TipoExternoTimeout      // el otro servicio no respondió dentro del timeout
)

// Error es el error de negocio. Mensaje es seguro de mostrar al usuario;
// Causa queda solo para logs.
type Error struct {
	Tipo    TipoError
	Mensaje string
	Campo   string
	Causa   error
}

func (e *Error) Error() string {
	if e.Causa != nil {
		return fmt.Sprintf("%s: %v", e.Mensaje, e.Causa)
	}
	return e.Mensaje
}

func (e *Error) Unwrap() error { return e.Causa }

// ComoError extrae un *Error de la cadena, si existe.
func ComoError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}

func ErrNoEncontrado(mensaje string) *Error {
	return &Error{Tipo: TipoNoEncontrado, Mensaje: mensaje}
}

func ErrValidacion(campo, mensaje string) *Error {
	return &Error{Tipo: TipoValidacion, Campo: campo, Mensaje: mensaje}
}

func ErrConflicto(mensaje string) *Error {
	return &Error{Tipo: TipoConflicto, Mensaje: mensaje}
}

func ErrExterno(servicio string, timeout bool, causa error) *Error {
	if timeout {
		return &Error{
			Tipo:    TipoExternoTimeout,
			Mensaje: fmt.Sprintf("el servicio de %s no respondió a tiempo", servicio),
			Causa:   causa,
		}
	}
	return &Error{
		Tipo:    TipoExternoNoDisponible,
		Mensaje: fmt.Sprintf("el servicio de %s no está disponible", servicio),
		Causa:   causa,
	}
}
