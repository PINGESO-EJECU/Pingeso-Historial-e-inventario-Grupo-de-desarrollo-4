package store

import (
	"context"
	"encoding/json"
	"fmt"

	"historial-inventario/apps/api/internal/repository"
	"historial-inventario/apps/api/internal/service"
)

func (s *Store) CrearReporte(ctx context.Context, r service.NuevoReporte) (service.Reporte, bool, error) {
	filtros, err := json.Marshal(r.Filtros)
	if err != nil {
		return service.Reporte{}, false, fmt.Errorf("serializar filtros: %w", err)
	}
	var (
		fila   repository.ObtenerReporteRow
		creado bool
	)
	err = s.enTx(ctx, func(q *repository.Queries) error {
		ins, err := q.InsertarReporte(ctx, repository.InsertarReporteParams{
			Tipo: r.Tipo, Formato: r.Formato, Filtros: filtros, Filas: int32(r.Filas),
			NombreArchivo: r.NombreArchivo, Contenido: r.Contenido, CreadoPor: r.CreadoPor,
			ClaveIdempotencia: textoOpcional(r.ClaveIdempotencia), HashSolicitud: r.HashSolicitud,
		})
		if sinFilas(err) && r.ClaveIdempotencia != "" {
			existente, err := q.ObtenerReportePorClave(ctx, repository.ObtenerReportePorClaveParams{
				CreadoPor: r.CreadoPor, ClaveIdempotencia: textoOpcional(r.ClaveIdempotencia),
			})
			if err != nil {
				return fmt.Errorf("obtener reporte por clave: %w", err)
			}
			fila = repository.ObtenerReporteRow(existente)
			return nil
		}
		if err != nil {
			return fmt.Errorf("insertar reporte: %w", err)
		}
		fila, creado = repository.ObtenerReporteRow(ins), true
		return auditar(ctx, q, r.CreadoPor, r.NombreUsuario, "generar", "reporte", ins.ID,
			map[string]any{"tipo": r.Tipo, "filas": r.Filas})
	})
	if err != nil {
		return service.Reporte{}, false, err
	}
	rep, err := reporteDesdeFila(fila)
	return rep, creado, err
}

func (s *Store) ObtenerReporte(ctx context.Context, id string) (service.Reporte, error) {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.Reporte{}, service.ErrNoEncontrado("reporte no encontrado")
	}
	fila, err := s.q.ObtenerReporte(ctx, uid)
	if sinFilas(err) {
		return service.Reporte{}, service.ErrNoEncontrado("reporte no encontrado")
	}
	if err != nil {
		return service.Reporte{}, fmt.Errorf("obtener reporte: %w", err)
	}
	return reporteDesdeFila(fila)
}

func (s *Store) ObtenerArchivoReporte(ctx context.Context, id string) (service.ArchivoReporte, error) {
	uid, ok := uuidDesde(id)
	if !ok {
		return service.ArchivoReporte{}, service.ErrNoEncontrado("reporte no encontrado")
	}
	fila, err := s.q.ObtenerContenidoReporte(ctx, uid)
	if sinFilas(err) {
		return service.ArchivoReporte{}, service.ErrNoEncontrado("reporte no encontrado")
	}
	if err != nil {
		return service.ArchivoReporte{}, fmt.Errorf("obtener contenido de reporte: %w", err)
	}
	return service.ArchivoReporte{NombreArchivo: fila.NombreArchivo, Contenido: fila.Contenido}, nil
}

func (s *Store) ListarReportes(ctx context.Context, tipo string, p service.Paginacion) ([]service.Reporte, int, error) {
	filas, err := s.q.ListarReportes(ctx, repository.ListarReportesParams{
		Tipo: textoOpcional(tipo), Limite: int32(p.Tamano), Desplazamiento: int32(p.Desplazamiento()),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("listar reportes: %w", err)
	}
	total, err := s.q.ContarReportes(ctx, textoOpcional(tipo))
	if err != nil {
		return nil, 0, fmt.Errorf("contar reportes: %w", err)
	}
	reportes := make([]service.Reporte, len(filas))
	for i, f := range filas {
		if reportes[i], err = reporteDesdeFila(repository.ObtenerReporteRow(f)); err != nil {
			return nil, 0, err
		}
	}
	return reportes, int(total), nil
}

func reporteDesdeFila(f repository.ObtenerReporteRow) (service.Reporte, error) {
	var filtros service.FiltrosReporte
	if err := json.Unmarshal(f.Filtros, &filtros); err != nil {
		return service.Reporte{}, fmt.Errorf("leer filtros de reporte: %w", err)
	}
	return service.Reporte{
		ID:            uuidTexto(f.ID),
		Tipo:          f.Tipo,
		Formato:       f.Formato,
		Filtros:       filtros,
		Filas:         int(f.Filas),
		NombreArchivo: f.NombreArchivo,
		TamanoBytes:   f.TamanoBytes,
		CreadoPor:     f.CreadoPor,
		CreadoEn:      f.CreadoEn,
		HashSolicitud: f.HashSolicitud,
	}, nil
}
