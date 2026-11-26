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
	ID         string
	UsuarioID  string
	Nombre     string
	Tipo       string
	Ventas     *FiltroVentas
	Inventario *FiltroInventario
	CreadoEn   time.Time
}

type NuevoFiltro struct {
	UsuarioID     string
	NombreUsuario string
	Nombre        string
	Tipo          string
	Ventas        *FiltroVentas
	Inventario    *FiltroInventario
}

func (s *Servicio) CrearFiltro(ctx context.Context, u Usuario, f NuevoFiltro) (FiltroGuardado, error) {
	f.Nombre = strings.TrimSpace(f.Nombre)
	if n := utf8.RuneCountInString(f.Nombre); n < 1 || n > 80 {
		return FiltroGuardado{}, ErrValidacion("nombre", "nombre debe tener entre 1 y 80 caracteres")
	}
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
