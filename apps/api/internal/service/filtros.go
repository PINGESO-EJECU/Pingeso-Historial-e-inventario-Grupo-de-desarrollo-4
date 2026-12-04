package service

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"
)

// Tipos de filtro guardado.
const (
	TipoFiltroVentas     = "ventas"
	TipoFiltroInventario = "inventario"
)

// FiltroGuardado permite a cada usuario reutilizar combinaciones de filtros frecuentes.
type FiltroGuardado struct {
	ID            string
	UsuarioID     string
	Nombre        string
	Tipo          string
	Ventas        *FiltroVentas
	Inventario    *FiltroInventario
	CreadoEn      time.Time
	ActualizadoEn *time.Time
}

type NuevoFiltro struct {
	UsuarioID     string
	NombreUsuario string
	Nombre        string
	Tipo          string
	Ventas        *FiltroVentas
	Inventario    *FiltroInventario
}

// CambiosFiltro son los campos que se pueden modificar de un filtro guardado. Un campo nil
// no cambia. El tipo de un filtro no se puede cambiar.
type CambiosFiltro struct {
	Nombre     *string
	Ventas     *FiltroVentas
	Inventario *FiltroInventario
}

func normalizarNombreFiltro(nombre string) (string, error) {
	nombre = strings.TrimSpace(nombre)
	if n := utf8.RuneCountInString(nombre); n < 1 || n > 80 {
		return "", ErrValidacion("nombre", "nombre debe tener entre 1 y 80 caracteres")
	}
	return nombre, nil
}

func (s *Servicio) CrearFiltro(ctx context.Context, u Usuario, f NuevoFiltro) (FiltroGuardado, error) {
	nombre, err := normalizarNombreFiltro(f.Nombre)
	if err != nil {
		return FiltroGuardado{}, err
	}
	f.Nombre = nombre
	switch f.Tipo {
	case TipoFiltroVentas:
		if f.Ventas == nil {
			return FiltroGuardado{}, ErrValidacion("ventas", "un filtro de tipo ventas requiere el campo ventas")
		}
		if err := f.Ventas.validarCampos(); err != nil {
			return FiltroGuardado{}, err
		}
		f.Inventario = nil
	case TipoFiltroInventario:
		if f.Inventario == nil {
			return FiltroGuardado{}, ErrValidacion("inventario", "un filtro de tipo inventario requiere el campo inventario")
		}
		if err := f.Inventario.validar(); err != nil {
			return FiltroGuardado{}, err
		}
		f.Ventas = nil
	default:
		return FiltroGuardado{}, ErrValidacion("tipo", "tipo debe ser ventas o inventario")
	}
	f.UsuarioID = u.ID
	f.NombreUsuario = u.Nombre
	return s.repo.CrearFiltro(ctx, f)
}

func (s *Servicio) ListarFiltros(ctx context.Context, u Usuario, tipo string) ([]FiltroGuardado, error) {
	if tipo != "" && tipo != TipoFiltroVentas && tipo != TipoFiltroInventario {
		return nil, ErrValidacion("tipo", "tipo debe ser ventas o inventario")
	}
	return s.repo.ListarFiltros(ctx, u.ID, tipo)
}

// EliminarFiltro solo elimina filtros del propio usuario; uno ajeno se informa como no
// encontrado para no revelar que existe.
func (s *Servicio) EliminarFiltro(ctx context.Context, u Usuario, id string) error {
	return s.repo.EliminarFiltro(ctx, u.ID, id)
}

// ActualizarFiltro modifica el nombre o los filtros de un filtro del propio usuario. Uno ajeno
// se informa como no encontrado, igual que al eliminar.
func (s *Servicio) ActualizarFiltro(ctx context.Context, u Usuario, id string, c CambiosFiltro) (FiltroGuardado, error) {
	if c.Nombre == nil && c.Ventas == nil && c.Inventario == nil {
		return FiltroGuardado{}, ErrValidacion("body", "indique al menos uno de: nombre, ventas o inventario")
	}
	if c.Ventas != nil && c.Inventario != nil {
		return FiltroGuardado{}, ErrValidacion("body", "un filtro tiene un solo tipo: envíe ventas o inventario, no ambos")
	}
	if c.Nombre != nil {
		nombre, err := normalizarNombreFiltro(*c.Nombre)
		if err != nil {
			return FiltroGuardado{}, err
		}
		c.Nombre = &nombre
	}
	actual, err := s.repo.ObtenerFiltro(ctx, u.ID, id)
	if err != nil {
		return FiltroGuardado{}, err
	}
	switch actual.Tipo {
	case TipoFiltroVentas:
		if c.Inventario != nil {
			return FiltroGuardado{}, ErrValidacion("inventario", "el filtro es de tipo ventas: no acepta el campo inventario")
		}
		if c.Ventas != nil {
			if err := c.Ventas.validarCampos(); err != nil {
				return FiltroGuardado{}, err
			}
		}
	case TipoFiltroInventario:
		if c.Ventas != nil {
			return FiltroGuardado{}, ErrValidacion("ventas", "el filtro es de tipo inventario: no acepta el campo ventas")
		}
		if c.Inventario != nil {
			if err := c.Inventario.validar(); err != nil {
				return FiltroGuardado{}, err
			}
		}
	}
	return s.repo.ActualizarFiltro(ctx, u.ID, u.Nombre, id, c)
}
