package api

import (
	"time"

	"historial-inventario/apps/api/internal/service"
)

// ---------- Entradas comunes ----------

type PaginacionQuery struct {
	Pagina int `query:"pagina" minimum:"1" default:"1" doc:"Página, desde 1"`
	Tamano int `query:"tamano" minimum:"1" maximum:"200" default:"50" doc:"Elementos por página"`
}

func (p PaginacionQuery) dominio() service.Paginacion {
	return service.Paginacion{Pagina: p.Pagina, Tamano: p.Tamano}
}

type FiltroVentasQuery struct {
	Desde      string `query:"desde" format:"date" example:"2026-11-01" doc:"Día inicial inclusivo, hora de Chile. Por defecto, 29 días antes de hasta"`
	Hasta      string `query:"hasta" format:"date" example:"2026-11-30" doc:"Día final inclusivo, hora de Chile. Por defecto, hoy"`
	Estado     string `query:"estado" enum:"emitida,anulada"`
	MedioPago  string `query:"medio_pago" enum:"efectivo,debito,credito,transferencia"`
	ProductoID string `query:"producto_id" format:"uuid" doc:"Solo ventas que incluyen este producto"`
	MontoMin   int64  `query:"monto_min" minimum:"0" doc:"Total mínimo en pesos (0 = sin límite)"`
	MontoMax   int64  `query:"monto_max" minimum:"0" doc:"Total máximo en pesos (0 = sin límite)"`
}

func (f FiltroVentasQuery) dominio() service.FiltroVentas {
	return service.FiltroVentas{
		Desde: f.Desde, Hasta: f.Hasta, Estado: f.Estado, MedioPago: f.MedioPago,
		ProductoID: f.ProductoID, MontoMin: ceroNil(f.MontoMin), MontoMax: ceroNil(f.MontoMax),
	}
}

func ceroNil(n int64) *int64 {
	if n == 0 {
		return nil
	}
	return &n
}

type FiltroInventarioQuery struct {
	Busqueda      string `query:"busqueda" maxLength:"100" doc:"Texto contenido en el SKU o el nombre"`
	SoloBajoStock bool   `query:"solo_bajo_stock" doc:"Solo productos con cantidad <= stock mínimo"`
	SoloSinStock  bool   `query:"solo_sin_stock" doc:"Solo productos sin unidades"`
	Orden         string `query:"orden" enum:"nombre,sku,cantidad-asc,cantidad-desc" default:"nombre"`
}

func (f FiltroInventarioQuery) dominio() service.FiltroInventario {
	return service.FiltroInventario{
		Busqueda: f.Busqueda, SoloBajoStock: f.SoloBajoStock, SoloSinStock: f.SoloSinStock, Orden: f.Orden,
	}
}

// FiltroVentasJSON es el filtro de ventas en cuerpos JSON (reportes y filtros guardados).
type FiltroVentasJSON struct {
	Desde      string `json:"desde,omitempty" format:"date" example:"2026-11-01"`
	Hasta      string `json:"hasta,omitempty" format:"date" example:"2026-11-30"`
	Estado     string `json:"estado,omitempty" example:"anulada" enum:"emitida,anulada"`
	MedioPago  string `json:"medio_pago,omitempty" example:"credito" enum:"efectivo,debito,credito,transferencia"`
	ProductoID string `json:"producto_id,omitempty" example:"5b0a2c8e-1d4f-4a6b-9c3e-7f8a9b0c1d2e" format:"uuid"`
	MontoMin   *int64 `json:"monto_min,omitempty" example:"1000" minimum:"0"`
	MontoMax   *int64 `json:"monto_max,omitempty" example:"50000" minimum:"0"`
}

func (f *FiltroVentasJSON) dominio() *service.FiltroVentas {
	if f == nil {
		return nil
	}
	d := service.FiltroVentas(*f)
	return &d
}

func filtroVentasJSON(f *service.FiltroVentas) *FiltroVentasJSON {
	if f == nil {
		return nil
	}
	j := FiltroVentasJSON(*f)
	return &j
}

type FiltroInventarioJSON struct {
	Busqueda      string `json:"busqueda,omitempty" example:"arroz" maxLength:"100"`
	SoloBajoStock bool   `json:"solo_bajo_stock,omitempty" example:"true"`
	SoloSinStock  bool   `json:"solo_sin_stock,omitempty"`
	Orden         string `json:"orden,omitempty" example:"nombre" enum:"nombre,sku,cantidad-asc,cantidad-desc"`
}

func (f *FiltroInventarioJSON) dominio() *service.FiltroInventario {
	if f == nil {
		return nil
	}
	d := service.FiltroInventario(*f)
	return &d
}

func filtroInventarioJSON(f *service.FiltroInventario) *FiltroInventarioJSON {
	if f == nil {
		return nil
	}
	j := FiltroInventarioJSON(*f)
	return &j
}

// ---------- Historial de ventas ----------

type RangoJSON struct {
	Desde string `json:"desde" example:"2026-11-01" format:"date"`
	Hasta string `json:"hasta" example:"2026-11-03" format:"date"`
}

func rangoJSON(r service.Rango) RangoJSON {
	return RangoJSON{Desde: r.Desde.String(), Hasta: r.Hasta.String()}
}

type LineaVentaJSON struct {
	ProductoID     string `json:"producto_id" example:"5b0a2c8e-1d4f-4a6b-9c3e-7f8a9b0c1d2e" format:"uuid"`
	SKU            string `json:"sku" example:"SKU-002"`
	Nombre         string `json:"nombre" example:"Aceite maravilla 1 L"`
	Cantidad       int64  `json:"cantidad" example:"1"`
	PrecioUnitario int64  `json:"precio_unitario" example:"2890" doc:"Pesos"`
	Subtotal       int64  `json:"subtotal" example:"2890" doc:"Pesos"`
}

type VentaJSON struct {
	ID         string           `json:"id" example:"8d3e5f7a-2b4c-4d6e-8f0a-1b2c3d4e5f60" format:"uuid"`
	Fecha      time.Time        `json:"fecha" example:"2026-11-01T23:30:00-03:00" doc:"Instante de la venta, expresado en hora de Chile"`
	Dia        string           `json:"dia" example:"2026-11-01" format:"date" doc:"Día civil de la venta en hora de Chile"`
	Estado     string           `json:"estado" example:"emitida" enum:"emitida,anulada"`
	MedioPago  string           `json:"medio_pago" example:"debito"`
	Total      int64            `json:"total" example:"8880" doc:"Pesos, IVA incluido"`
	Unidades   int64            `json:"unidades" example:"2"`
	VendedorID string           `json:"vendedor_id" example:"1a2b3c4d-5e6f-4a7b-8c9d-0e1f2a3b4c5d"`
	Detalle    []LineaVentaJSON `json:"detalle"`
}

func ventaJSON(v service.Venta) VentaJSON {
	j := VentaJSON{
		ID: v.ID, Fecha: v.Fecha.In(service.ZonaNegocio), Dia: service.FechaDe(v.Fecha).String(),
		Estado: v.Estado, MedioPago: v.MedioPago, Total: v.Total, VendedorID: v.VendedorID,
		Detalle: make([]LineaVentaJSON, len(v.Detalle)),
	}
	for i, l := range v.Detalle {
		j.Detalle[i] = LineaVentaJSON(l)
		j.Unidades += l.Cantidad
	}
	return j
}

type PaginaVentasJSON struct {
	Rango  RangoJSON   `json:"rango"`
	Items  []VentaJSON `json:"items"`
	Pagina int         `json:"pagina" example:"1"`
	Tamano int         `json:"tamano" example:"50"`
	Total  int         `json:"total" example:"6"`
}

type ResumenMedioPagoJSON struct {
	MedioPago string `json:"medio_pago" example:"credito"`
	Cantidad  int    `json:"cantidad" example:"2"`
	Monto     int64  `json:"monto" example:"7600"`
}

type ResumenDiaJSON struct {
	Dia              string `json:"dia" example:"2026-11-01" format:"date"`
	CantidadEmitidas int    `json:"cantidad_emitidas" example:"2"`
	MontoEmitido     int64  `json:"monto_emitido" example:"11860"`
	CantidadAnuladas int    `json:"cantidad_anuladas" example:"0"`
	MontoAnulado     int64  `json:"monto_anulado" example:"0"`
}

type ResumenVentasJSON struct {
	Rango            RangoJSON              `json:"rango"`
	CantidadEmitidas int                    `json:"cantidad_emitidas" example:"5"`
	MontoEmitido     int64                  `json:"monto_emitido" example:"27530" doc:"Suma de ventas emitidas (las anuladas no suman)"`
	CantidadAnuladas int                    `json:"cantidad_anuladas" example:"1"`
	MontoAnulado     int64                  `json:"monto_anulado" example:"14900"`
	TicketPromedio   int64                  `json:"ticket_promedio" example:"5506" doc:"Monto emitido / ventas emitidas, redondeado al peso"`
	UnidadesVendidas int64                  `json:"unidades_vendidas" example:"14"`
	PorMedioPago     []ResumenMedioPagoJSON `json:"por_medio_pago"`
	PorDia           []ResumenDiaJSON       `json:"por_dia" doc:"Un elemento por cada día del rango, incluso sin ventas"`
}

func resumenVentasJSON(r service.ResumenVentas) ResumenVentasJSON {
	j := ResumenVentasJSON{
		Rango: rangoJSON(r.Rango), CantidadEmitidas: r.CantidadEmitidas, MontoEmitido: r.MontoEmitido,
		CantidadAnuladas: r.CantidadAnuladas, MontoAnulado: r.MontoAnulado,
		TicketPromedio: r.TicketPromedio, UnidadesVendidas: r.UnidadesVendidas,
		PorMedioPago: make([]ResumenMedioPagoJSON, len(r.PorMedioPago)),
		PorDia:       make([]ResumenDiaJSON, len(r.PorDia)),
	}
	for i, m := range r.PorMedioPago {
		j.PorMedioPago[i] = ResumenMedioPagoJSON(m)
	}
	for i, d := range r.PorDia {
		j.PorDia[i] = ResumenDiaJSON{
			Dia: d.Fecha.String(), CantidadEmitidas: d.CantidadEmitidas, MontoEmitido: d.MontoEmitido,
			CantidadAnuladas: d.CantidadAnuladas, MontoAnulado: d.MontoAnulado,
		}
	}
	return j
}

// ---------- Inventario ----------

type ExistenciaJSON struct {
	ProductoID    string    `json:"producto_id" example:"5b0a2c8e-1d4f-4a6b-9c3e-7f8a9b0c1d2e" format:"uuid"`
	SKU           string    `json:"sku" example:"SKU-002"`
	Nombre        string    `json:"nombre" example:"Aceite maravilla 1 L"`
	Cantidad      int64     `json:"cantidad" example:"5"`
	StockMinimo   int64     `json:"stock_minimo" example:"10"`
	BajoStock     bool      `json:"bajo_stock" example:"true"`
	SinStock      bool      `json:"sin_stock" example:"false"`
	ActualizadoEn time.Time `json:"actualizado_en" example:"2026-11-03T09:00:00-03:00"`
}

type ResumenInventarioJSON struct {
	TotalProductos     int   `json:"total_productos" example:"236"`
	TotalUnidades      int64 `json:"total_unidades" example:"334"`
	ProductosSinStock  int   `json:"productos_sin_stock" example:"1"`
	ProductosBajoStock int   `json:"productos_bajo_stock" example:"3"`
}

type PaginaInventarioJSON struct {
	Items   []ExistenciaJSON      `json:"items"`
	Resumen ResumenInventarioJSON `json:"resumen" doc:"Calculado sobre todos los productos que cumplen el filtro"`
	Pagina  int                   `json:"pagina" example:"1"`
	Tamano  int                   `json:"tamano" example:"50"`
	Total   int                   `json:"total" example:"236"`
}

// ---------- Cortes de inventario ----------

type ItemCorteJSON struct {
	ProductoID  string `json:"producto_id" example:"5b0a2c8e-1d4f-4a6b-9c3e-7f8a9b0c1d2e" format:"uuid"`
	SKU         string `json:"sku" example:"SKU-002"`
	Nombre      string `json:"nombre" example:"Aceite maravilla 1 L"`
	Cantidad    int64  `json:"cantidad" example:"5"`
	StockMinimo int64  `json:"stock_minimo" example:"10"`
}

type CorteJSON struct {
	ID        string                `json:"id" example:"3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77" format:"uuid"`
	Nota      string                `json:"nota" example:"Cierre semana 45"`
	CreadoPor string                `json:"creado_por" example:"usuario-bodeguero"`
	CreadoEn  time.Time             `json:"creado_en" example:"2026-11-04T18:00:00-03:00"`
	Resumen   ResumenInventarioJSON `json:"resumen"`
	Items     []ItemCorteJSON       `json:"items,omitempty" doc:"Solo al obtener un corte por id"`
}

func corteJSON(c service.Corte) CorteJSON {
	j := CorteJSON{
		ID: c.ID, Nota: c.Nota, CreadoPor: c.CreadoPor, CreadoEn: c.CreadoEn.In(service.ZonaNegocio),
		Resumen: ResumenInventarioJSON(c.Resumen),
	}
	if c.Items != nil {
		j.Items = make([]ItemCorteJSON, len(c.Items))
		for i, it := range c.Items {
			j.Items[i] = ItemCorteJSON(it)
		}
	}
	return j
}

type DiferenciaJSON struct {
	ProductoID     string `json:"producto_id" example:"5b0a2c8e-1d4f-4a6b-9c3e-7f8a9b0c1d2e" format:"uuid"`
	SKU            string `json:"sku" example:"SKU-001"`
	Nombre         string `json:"nombre" example:"Arroz grado 1 kg"`
	CantidadCorte  int64  `json:"cantidad_corte" example:"50"`
	CantidadActual int64  `json:"cantidad_actual" example:"45"`
	Diferencia     int64  `json:"diferencia" example:"-5"`
	Estado         string `json:"estado" example:"disminucion" enum:"aumento,disminucion,nuevo,eliminado"`
}

type DiferenciasCorteJSON struct {
	Corte             CorteJSON        `json:"corte"`
	Items             []DiferenciaJSON `json:"items" doc:"Solo productos cuya cantidad cambió"`
	VariacionUnidades int64            `json:"variacion_unidades" example:"-5"`
}

// ---------- Reportes ----------

type SolicitudReporteJSON struct {
	Tipo              string                `json:"tipo" example:"detalle-ventas" enum:"historial-ventas,detalle-ventas,resumen-ventas,inventario"`
	FiltrosVentas     *FiltroVentasJSON     `json:"filtros_ventas,omitempty" doc:"Para tipos de ventas"`
	FiltrosInventario *FiltroInventarioJSON `json:"filtros_inventario,omitempty" doc:"Para el tipo inventario"`
}

type FiltrosReporteJSON struct {
	Ventas     *FiltroVentasJSON     `json:"ventas,omitempty"`
	Inventario *FiltroInventarioJSON `json:"inventario,omitempty"`
}

type ReporteJSON struct {
	ID            string             `json:"id" example:"3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77" format:"uuid"`
	Tipo          string             `json:"tipo" example:"detalle-ventas"`
	Formato       string             `json:"formato" example:"csv" enum:"csv"`
	Filtros       FiltrosReporteJSON `json:"filtros" doc:"Filtros efectivamente aplicados (rango ya resuelto)"`
	Filas         int                `json:"filas" example:"8"`
	NombreArchivo string             `json:"nombre_archivo" example:"detalle-ventas_2026-11-01_2026-11-03.csv"`
	TamanoBytes   int64              `json:"tamano_bytes" example:"1203"`
	CreadoPor     string             `json:"creado_por" example:"usuario-contador"`
	CreadoEn      time.Time          `json:"creado_en" example:"2026-11-04T18:05:00-03:00"`
	URLDescarga   string             `json:"url_descarga" example:"/api/reportes/3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77/archivo"`
}

func reporteJSON(r service.Reporte) ReporteJSON {
	return ReporteJSON{
		ID: r.ID, Tipo: r.Tipo, Formato: r.Formato,
		Filtros: FiltrosReporteJSON{
			Ventas:     filtroVentasJSON(r.Filtros.Ventas),
			Inventario: filtroInventarioJSON(r.Filtros.Inventario),
		},
		Filas: r.Filas, NombreArchivo: r.NombreArchivo, TamanoBytes: r.TamanoBytes,
		CreadoPor: r.CreadoPor, CreadoEn: r.CreadoEn.In(service.ZonaNegocio),
		URLDescarga: "/api/reportes/" + r.ID + "/archivo",
	}
}

// ---------- Filtros guardados ----------

type FiltroGuardadoJSON struct {
	ID         string                `json:"id" example:"3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77" format:"uuid"`
	Nombre     string                `json:"nombre" example:"Mis anuladas"`
	Tipo       string                `json:"tipo" example:"ventas" enum:"ventas,inventario"`
	Ventas     *FiltroVentasJSON     `json:"ventas,omitempty"`
	Inventario *FiltroInventarioJSON `json:"inventario,omitempty"`
	CreadoEn   time.Time             `json:"creado_en" example:"2026-11-04T18:10:00-03:00"`
	// Solo viene si el filtro se modificó alguna vez.
	ActualizadoEn *time.Time `json:"actualizado_en,omitempty" example:"2026-11-05T09:30:00-03:00"`
}

func filtroGuardadoJSON(f service.FiltroGuardado) FiltroGuardadoJSON {
	j := FiltroGuardadoJSON{
		ID: f.ID, Nombre: f.Nombre, Tipo: f.Tipo,
		Ventas: filtroVentasJSON(f.Ventas), Inventario: filtroInventarioJSON(f.Inventario),
		CreadoEn: f.CreadoEn.In(service.ZonaNegocio),
	}
	if f.ActualizadoEn != nil {
		t := f.ActualizadoEn.In(service.ZonaNegocio)
		j.ActualizadoEn = &t
	}
	return j
}
