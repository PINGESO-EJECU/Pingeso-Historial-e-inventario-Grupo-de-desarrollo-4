package store

import (
	"context"
	"fmt"

	"historial-inventario/apps/api/internal/repository"
	"historial-inventario/apps/api/internal/service"
)

func (s *Store) CrearCorte(ctx context.Context, c service.NuevoCorte) (service.Corte, bool, error) {
	var (
		fila   repository.CortesInventario
		creado bool
	)
	err := s.enTx(ctx, func(q *repository.Queries) error {
		var err error
		fila, err = q.InsertarCorte(ctx, repository.InsertarCorteParams{
			Nota:               c.Nota,
			CreadoPor:          c.CreadoPor,
			TotalProductos:     int32(c.Resumen.TotalProductos),
			TotalUnidades:      c.Resumen.TotalUnidades,
			ProductosSinStock:  int32(c.Resumen.ProductosSinStock),
			ProductosBajoStock: int32(c.Resumen.ProductosBajoStock),
			ClaveIdempotencia:  textoOpcional(c.ClaveIdempotencia),
			HashSolicitud:      c.HashSolicitud,
		})
		if sinFilas(err) && c.ClaveIdempotencia != "" {
			// Otra solicitud con la misma clave ya confirmó el corte: se devuelve ese.
			fila, err = q.ObtenerCortePorClave(ctx, repository.ObtenerCortePorClaveParams{
				CreadoPor: c.CreadoPor, ClaveIdempotencia: textoOpcional(c.ClaveIdempotencia),
			})
			if err != nil {
				return fmt.Errorf("obtener corte por clave: %w", err)
			}
			return nil
		}
		if err != nil {
			return fmt.Errorf("insertar corte: %w", err)
		}
		creado = true

		items := make([]repository.InsertarItemsCorteParams, 0, len(c.Items))
		for _, it := range c.Items {
			pid, ok := uuidDesde(it.ProductoID)
			if !ok {
				return service.ErrExterno("stock", false,
					fmt.Errorf("producto_id inválido %q", it.ProductoID))
			}
			items = append(items, repository.InsertarItemsCorteParams{
				CorteID: fila.ID, ProductoID: pid, Sku: it.SKU, Nombre: it.Nombre,
				Cantidad: it.Cantidad, StockMinimo: it.StockMinimo,
			})
		}
		if _, err := q.InsertarItemsCorte(ctx, items); err != nil {
			return fmt.Errorf("insertar items de corte: %w", err)
		}
		return auditar(ctx, q, c.CreadoPor, c.NombreUsuario, "crear", "corte_inventario", fila.ID,
			map[string]any{"total_productos": c.Resumen.TotalProductos, "nota": c.Nota})
	})
	if err != nil {
		return service.Corte{}, false, err
	}
	return corteDesdeFila(fila), creado, nil
}

func (s *Store) ObtenerCorte(ctx context.Context, id string) (service.Corte, error) {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.Corte{}, service.ErrNoEncontrado("corte no encontrado")
	}
	fila, err := s.q.ObtenerCorte(ctx, uid)
	if sinFilas(err) {
		return service.Corte{}, service.ErrNoEncontrado("corte no encontrado")
	}
	if err != nil {
		return service.Corte{}, fmt.Errorf("obtener corte: %w", err)
	}
	filasItems, err := s.q.ListarItemsCorte(ctx, uid)
	if err != nil {
		return service.Corte{}, fmt.Errorf("listar items de corte: %w", err)
	}
	c := corteDesdeFila(fila)
	c.Items = make([]service.ItemCorte, len(filasItems))
	for i, it := range filasItems {
		c.Items[i] = service.ItemCorte{
			ProductoID: uuidTexto(it.ProductoID), SKU: it.Sku, Nombre: it.Nombre,
			Cantidad: it.Cantidad, StockMinimo: it.StockMinimo,
		}
	}
	return c, nil
}

func (s *Store) ListarCortes(ctx context.Context, p service.Paginacion) ([]service.Corte, int, error) {
	filas, err := s.q.ListarCortes(ctx, repository.ListarCortesParams{
		Limite: int32(p.Tamano), Desplazamiento: int32(p.Desplazamiento()),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("listar cortes: %w", err)
	}
	total, err := s.q.ContarCortes(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("contar cortes: %w", err)
	}
	cortes := make([]service.Corte, len(filas))
	for i, f := range filas {
		cortes[i] = corteDesdeFila(f)
	}
	return cortes, int(total), nil
}

func corteDesdeFila(f repository.CortesInventario) service.Corte {
	return service.Corte{
		ID:        uuidTexto(f.ID),
		Nota:      f.Nota,
		CreadoPor: f.CreadoPor,
		CreadoEn:  f.CreadoEn,
		Resumen: service.ResumenInventario{
			TotalProductos:     int(f.TotalProductos),
			TotalUnidades:      f.TotalUnidades,
			ProductosSinStock:  int(f.ProductosSinStock),
			ProductosBajoStock: int(f.ProductosBajoStock),
		},
		HashSolicitud: f.HashSolicitud,
	}
}
