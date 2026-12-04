package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"historial-inventario/apps/api/internal/service"
)

// Entradas y salidas de cada operación. Los handlers solo traducen HTTP <-> service.

type IDPath struct {
	ID string `path:"id" format:"uuid" example:"3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77"`
}

type ClaveIdempotencia struct {
	Clave string `header:"Idempotency-Key" maxLength:"128" example:"corte-2026-11-04-1" doc:"Clave única por intento lógico; un reintento con la misma clave no duplica"`
}

// ---------- Historial ----------

type ListarHistorialEntrada struct {
	FiltroVentasQuery
	PaginacionQuery
}

type ListarHistorialSalida struct{ Body PaginaVentasJSON }

func (h *Handlers) listarHistorial(ctx context.Context, in *ListarHistorialEntrada) (*ListarHistorialSalida, error) {
	p, err := h.svc.ListarHistorial(ctx, in.FiltroVentasQuery.dominio(), in.PaginacionQuery.dominio())
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &ListarHistorialSalida{Body: PaginaVentasJSON{
		Rango: rangoJSON(p.Rango), Items: make([]VentaJSON, len(p.Items)),
		Pagina: in.Pagina, Tamano: in.Tamano, Total: p.Total,
	}}
	for i, v := range p.Items {
		out.Body.Items[i] = ventaJSON(v)
	}
	return out, nil
}

type ResumirHistorialEntrada struct{ FiltroVentasQuery }
type ResumirHistorialSalida struct{ Body ResumenVentasJSON }

func (h *Handlers) resumirHistorial(ctx context.Context, in *ResumirHistorialEntrada) (*ResumirHistorialSalida, error) {
	r, err := h.svc.ResumirVentas(ctx, in.FiltroVentasQuery.dominio())
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &ResumirHistorialSalida{Body: resumenVentasJSON(r)}, nil
}

type VentaSalida struct{ Body VentaJSON }

func (h *Handlers) obtenerVenta(ctx context.Context, in *IDPath) (*VentaSalida, error) {
	v, err := h.svc.ObtenerVenta(ctx, in.ID)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &VentaSalida{Body: ventaJSON(v)}, nil
}

// ---------- Inventario ----------

type ListarInventarioEntrada struct {
	FiltroInventarioQuery
	PaginacionQuery
}

type ListarInventarioSalida struct{ Body PaginaInventarioJSON }

func (h *Handlers) listarInventario(ctx context.Context, in *ListarInventarioEntrada) (*ListarInventarioSalida, error) {
	p, err := h.svc.ListarInventario(ctx, in.FiltroInventarioQuery.dominio(), in.PaginacionQuery.dominio())
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &ListarInventarioSalida{Body: PaginaInventarioJSON{
		Items: make([]ExistenciaJSON, len(p.Items)), Resumen: ResumenInventarioJSON(p.Resumen),
		Pagina: in.Pagina, Tamano: in.Tamano, Total: p.Total,
	}}
	for i, e := range p.Items {
		out.Body.Items[i] = ExistenciaJSON{
			ProductoID: e.ProductoID, SKU: e.SKU, Nombre: e.Nombre, Cantidad: e.Cantidad,
			StockMinimo: e.StockMinimo, BajoStock: e.BajoStock(), SinStock: e.SinStock(),
			ActualizadoEn: e.ActualizadoEn.In(service.ZonaNegocio),
		}
	}
	return out, nil
}

// ---------- Cortes ----------

type CrearCorteEntrada struct {
	ClaveIdempotencia
	Body *struct {
		Nota string `json:"nota,omitempty" maxLength:"500" example:"Cierre de noviembre"`
	}
}

type CorteSalida struct {
	Status int
	Body   CorteJSON
}

func estadoCreacion(creado bool) int {
	if creado {
		return http.StatusCreated
	}
	return http.StatusOK
}

func (h *Handlers) crearCorte(ctx context.Context, in *CrearCorteEntrada) (*CorteSalida, error) {
	nota := ""
	if in.Body != nil {
		nota = in.Body.Nota
	}
	c, creado, err := h.svc.CrearCorte(ctx, usuarioDe(ctx), nota, in.Clave)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &CorteSalida{Status: estadoCreacion(creado), Body: corteJSON(c)}, nil
}

type ListarCortesEntrada struct{ PaginacionQuery }

type ListarCortesSalida struct {
	Body struct {
		Items  []CorteJSON `json:"items"`
		Pagina int         `json:"pagina" example:"1"`
		Tamano int         `json:"tamano" example:"50"`
		Total  int         `json:"total" example:"3"`
	}
}

func (h *Handlers) listarCortes(ctx context.Context, in *ListarCortesEntrada) (*ListarCortesSalida, error) {
	cortes, total, err := h.svc.ListarCortes(ctx, in.PaginacionQuery.dominio())
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &ListarCortesSalida{}
	out.Body.Items = make([]CorteJSON, len(cortes))
	for i, c := range cortes {
		out.Body.Items[i] = corteJSON(c)
	}
	out.Body.Pagina, out.Body.Tamano, out.Body.Total = in.Pagina, in.Tamano, total
	return out, nil
}

func (h *Handlers) obtenerCorte(ctx context.Context, in *IDPath) (*CorteSalida, error) {
	c, err := h.svc.ObtenerCorte(ctx, in.ID)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &CorteSalida{Status: http.StatusOK, Body: corteJSON(c)}, nil
}

type DiferenciasSalida struct{ Body DiferenciasCorteJSON }

func (h *Handlers) diferenciasCorte(ctx context.Context, in *IDPath) (*DiferenciasSalida, error) {
	d, err := h.svc.DiferenciasCorte(ctx, in.ID)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &DiferenciasSalida{Body: DiferenciasCorteJSON{
		Corte: corteJSON(d.Corte), Items: make([]DiferenciaJSON, len(d.Items)),
		VariacionUnidades: d.VariacionUnidades,
	}}
	for i, it := range d.Items {
		out.Body.Items[i] = DiferenciaJSON(it)
	}
	return out, nil
}

// ---------- Reportes ----------

type GenerarReporteEntrada struct {
	ClaveIdempotencia
	Body SolicitudReporteJSON
}

type ReporteSalida struct {
	Status int
	Body   ReporteJSON
}

func (h *Handlers) generarReporte(ctx context.Context, in *GenerarReporteEntrada) (*ReporteSalida, error) {
	u := usuarioDe(ctx)
	requerido := PermisoHistorialConsultar
	if in.Body.Tipo == service.ReporteInventario {
		requerido = PermisoInventarioConsultar
	}
	if !tienePermiso(u, requerido) {
		return nil, huma.Error403Forbidden("requiere el permiso " + requerido)
	}
	r, creado, err := h.svc.GenerarReporte(ctx, u, service.SolicitudReporte{
		Tipo:              in.Body.Tipo,
		FiltrosVentas:     in.Body.FiltrosVentas.dominio(),
		FiltrosInventario: in.Body.FiltrosInventario.dominio(),
	}, in.Clave)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &ReporteSalida{Status: estadoCreacion(creado), Body: reporteJSON(r)}, nil
}

type ListarReportesEntrada struct {
	Tipo string `query:"tipo" enum:"historial-ventas,detalle-ventas,resumen-ventas,inventario"`
	PaginacionQuery
}

type ListarReportesSalida struct {
	Body struct {
		Items  []ReporteJSON `json:"items"`
		Pagina int           `json:"pagina" example:"1"`
		Tamano int           `json:"tamano" example:"50"`
		Total  int           `json:"total" example:"3"`
	}
}

func (h *Handlers) listarReportes(ctx context.Context, in *ListarReportesEntrada) (*ListarReportesSalida, error) {
	reps, total, err := h.svc.ListarReportes(ctx, in.Tipo, in.PaginacionQuery.dominio())
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &ListarReportesSalida{}
	out.Body.Items = make([]ReporteJSON, len(reps))
	for i, r := range reps {
		out.Body.Items[i] = reporteJSON(r)
	}
	out.Body.Pagina, out.Body.Tamano, out.Body.Total = in.Pagina, in.Tamano, total
	return out, nil
}

func (h *Handlers) obtenerReporte(ctx context.Context, in *IDPath) (*ReporteSalida, error) {
	r, err := h.svc.ObtenerReporte(ctx, in.ID)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &ReporteSalida{Status: http.StatusOK, Body: reporteJSON(r)}, nil
}

type ArchivoSalida struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func (h *Handlers) descargarReporte(ctx context.Context, in *IDPath) (*ArchivoSalida, error) {
	a, err := h.svc.DescargarReporte(ctx, in.ID)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &ArchivoSalida{
		ContentType:        "text/csv; charset=utf-8",
		ContentDisposition: `attachment; filename="` + a.NombreArchivo + `"`,
		Body:               a.Contenido,
	}, nil
}

// ---------- Filtros guardados ----------

type CrearFiltroEntrada struct {
	Body struct {
		Nombre     string                `json:"nombre" minLength:"1" maxLength:"80" example:"Anuladas del mes"`
		Tipo       string                `json:"tipo" enum:"ventas,inventario"`
		Ventas     *FiltroVentasJSON     `json:"ventas,omitempty" doc:"Obligatorio si tipo = ventas"`
		Inventario *FiltroInventarioJSON `json:"inventario,omitempty" doc:"Obligatorio si tipo = inventario"`
	}
}

type FiltroSalida struct{ Body FiltroGuardadoJSON }

func (h *Handlers) crearFiltro(ctx context.Context, in *CrearFiltroEntrada) (*FiltroSalida, error) {
	u := usuarioDe(ctx)
	requerido := PermisoHistorialConsultar
	if in.Body.Tipo == service.TipoFiltroInventario {
		requerido = PermisoInventarioConsultar
	}
	if !tienePermiso(u, requerido) {
		return nil, huma.Error403Forbidden("requiere el permiso " + requerido)
	}
	f, err := h.svc.CrearFiltro(ctx, u, service.NuevoFiltro{
		Nombre: in.Body.Nombre, Tipo: in.Body.Tipo,
		Ventas: in.Body.Ventas.dominio(), Inventario: in.Body.Inventario.dominio(),
	})
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &FiltroSalida{Body: filtroGuardadoJSON(f)}, nil
}

type ListarFiltrosEntrada struct {
	Tipo string `query:"tipo" enum:"ventas,inventario"`
}

type ListarFiltrosSalida struct {
	Body struct {
		Items []FiltroGuardadoJSON `json:"items"`
	}
}

func (h *Handlers) listarFiltros(ctx context.Context, in *ListarFiltrosEntrada) (*ListarFiltrosSalida, error) {
	fs, err := h.svc.ListarFiltros(ctx, usuarioDe(ctx), in.Tipo)
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	out := &ListarFiltrosSalida{}
	out.Body.Items = make([]FiltroGuardadoJSON, len(fs))
	for i, f := range fs {
		out.Body.Items[i] = filtroGuardadoJSON(f)
	}
	return out, nil
}

type ActualizarFiltroEntrada struct {
	IDPath
	Body struct {
		Nombre     *string               `json:"nombre,omitempty" minLength:"1" maxLength:"80" example:"Anuladas de noviembre"`
		Ventas     *FiltroVentasJSON     `json:"ventas,omitempty" doc:"Reemplaza los filtros de un filtro de tipo ventas"`
		Inventario *FiltroInventarioJSON `json:"inventario,omitempty" doc:"Reemplaza los filtros de un filtro de tipo inventario"`
	}
}

func (h *Handlers) actualizarFiltro(ctx context.Context, in *ActualizarFiltroEntrada) (*FiltroSalida, error) {
	u := usuarioDe(ctx)
	if in.Body.Ventas != nil && !tienePermiso(u, PermisoHistorialConsultar) {
		return nil, huma.Error403Forbidden("requiere el permiso " + PermisoHistorialConsultar)
	}
	if in.Body.Inventario != nil && !tienePermiso(u, PermisoInventarioConsultar) {
		return nil, huma.Error403Forbidden("requiere el permiso " + PermisoInventarioConsultar)
	}
	f, err := h.svc.ActualizarFiltro(ctx, u, in.ID, service.CambiosFiltro{
		Nombre: in.Body.Nombre, Ventas: in.Body.Ventas.dominio(), Inventario: in.Body.Inventario.dominio(),
	})
	if err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return &FiltroSalida{Body: filtroGuardadoJSON(f)}, nil
}

func (h *Handlers) eliminarFiltro(ctx context.Context, in *IDPath) (*struct{}, error) {
	if err := h.svc.EliminarFiltro(ctx, usuarioDe(ctx), in.ID); err != nil {
		return nil, errorHTTP(ctx, err)
	}
	return nil, nil
}
