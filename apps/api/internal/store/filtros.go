package store

import (
	"context"
	"encoding/json"
	"fmt"

	"historial-inventario/apps/api/internal/repository"
	"historial-inventario/apps/api/internal/service"
)

func (s *Store) CrearFiltro(ctx context.Context, f service.NuevoFiltro) (service.FiltroGuardado, error) {
	var contenido any = f.Ventas
	if f.Tipo == service.TipoFiltroInventario {
		contenido = f.Inventario
	}
	b, err := json.Marshal(contenido)
	if err != nil {
		return service.FiltroGuardado{}, fmt.Errorf("serializar filtro: %w", err)
	}
	var fila repository.FiltrosGuardados
	err = s.enTx(ctx, func(q *repository.Queries) error {
		fila, err = q.InsertarFiltro(ctx, repository.InsertarFiltroParams{
			UsuarioID: f.UsuarioID, Nombre: f.Nombre, Tipo: f.Tipo, Filtros: b,
		})
		if esViolacionUnica(err) {
			return service.ErrConflicto("ya existe un filtro de ese tipo con ese nombre")
		}
		if err != nil {
			return fmt.Errorf("insertar filtro: %w", err)
		}
		return auditar(ctx, q, f.UsuarioID, f.NombreUsuario, "crear", "filtro_guardado", fila.ID,
			map[string]any{"nombre": f.Nombre, "tipo": f.Tipo})
	})
	if err != nil {
		return service.FiltroGuardado{}, err
	}
	return filtroDesdeFila(fila)
}

func (s *Store) ListarFiltros(ctx context.Context, usuarioID, tipo string) ([]service.FiltroGuardado, error) {
	filas, err := s.q.ListarFiltros(ctx, repository.ListarFiltrosParams{
		UsuarioID: usuarioID, Tipo: textoOpcional(tipo),
	})
	if err != nil {
		return nil, fmt.Errorf("listar filtros: %w", err)
	}
	filtros := make([]service.FiltroGuardado, len(filas))
	for i, f := range filas {
		if filtros[i], err = filtroDesdeFila(f); err != nil {
			return nil, err
		}
	}
	return filtros, nil
}

func (s *Store) EliminarFiltro(ctx context.Context, usuarioID, id string) error {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.ErrNoEncontrado("filtro no encontrado")
	}
	return s.enTx(ctx, func(q *repository.Queries) error {
		n, err := q.EliminarFiltro(ctx, repository.EliminarFiltroParams{ID: uid, UsuarioID: usuarioID})
		if err != nil {
			return fmt.Errorf("eliminar filtro: %w", err)
		}
		if n == 0 {
			return service.ErrNoEncontrado("filtro no encontrado")
		}
		return auditar(ctx, q, usuarioID, "", "eliminar", "filtro_guardado", uid, nil)
	})
}

func (s *Store) ObtenerFiltro(ctx context.Context, usuarioID, id string) (service.FiltroGuardado, error) {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.FiltroGuardado{}, service.ErrNoEncontrado("filtro no encontrado")
	}
	fila, err := s.q.ObtenerFiltro(ctx, repository.ObtenerFiltroParams{ID: uid, UsuarioID: usuarioID})
	if sinFilas(err) {
		return service.FiltroGuardado{}, service.ErrNoEncontrado("filtro no encontrado")
	}
	if err != nil {
		return service.FiltroGuardado{}, fmt.Errorf("obtener filtro: %w", err)
	}
	return filtroDesdeFila(fila)
}

func (s *Store) ActualizarFiltro(ctx context.Context, usuarioID, nombreUsuario, id string,
	c service.CambiosFiltro) (service.FiltroGuardado, error) {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.FiltroGuardado{}, service.ErrNoEncontrado("filtro no encontrado")
	}
	params := repository.ActualizarFiltroParams{ID: uid, UsuarioID: usuarioID}
	campos := []string{}
	if c.Nombre != nil {
		params.Nombre = textoOpcional(*c.Nombre)
		campos = append(campos, "nombre")
	}
	var contenido any
	switch {
	case c.Ventas != nil:
		contenido = c.Ventas
	case c.Inventario != nil:
		contenido = c.Inventario
	}
	if contenido != nil {
		b, err := json.Marshal(contenido)
		if err != nil {
			return service.FiltroGuardado{}, fmt.Errorf("serializar filtro: %w", err)
		}
		params.Filtros = b
		campos = append(campos, "filtros")
	}
	var fila repository.FiltrosGuardados
	err := s.enTx(ctx, func(q *repository.Queries) error {
		var err error
		fila, err = q.ActualizarFiltro(ctx, params)
		if sinFilas(err) {
			return service.ErrNoEncontrado("filtro no encontrado")
		}
		if esViolacionUnica(err) {
			return service.ErrConflicto("ya existe un filtro de ese tipo con ese nombre")
		}
		if err != nil {
			return fmt.Errorf("actualizar filtro: %w", err)
		}
		return auditar(ctx, q, usuarioID, nombreUsuario, "actualizar", "filtro_guardado", fila.ID,
			map[string]any{"campos": campos})
	})
	if err != nil {
		return service.FiltroGuardado{}, err
	}
	return filtroDesdeFila(fila)
}

func filtroDesdeFila(f repository.FiltrosGuardados) (service.FiltroGuardado, error) {
	g := service.FiltroGuardado{
		ID: uuidTexto(f.ID), UsuarioID: f.UsuarioID, Nombre: f.Nombre, Tipo: f.Tipo, CreadoEn: f.CreadoEn,
	}
	if f.ActualizadoEn.Valid {
		t := f.ActualizadoEn.Time
		g.ActualizadoEn = &t
	}
	var destino any
	if f.Tipo == service.TipoFiltroInventario {
		g.Inventario = &service.FiltroInventario{}
		destino = g.Inventario
	} else {
		g.Ventas = &service.FiltroVentas{}
		destino = g.Ventas
	}
	if err := json.Unmarshal(f.Filtros, destino); err != nil {
		return service.FiltroGuardado{}, fmt.Errorf("leer filtro guardado: %w", err)
	}
	return g, nil
}
