package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Tipos de reporte exportable.
const (
	ReporteHistorialVentas = "historial-ventas" // una fila por venta
	ReporteDetalleVentas   = "detalle-ventas"   // una fila por línea de venta
	ReporteResumenVentas   = "resumen-ventas"   // una fila por día + total
	ReporteInventario      = "inventario"       // una fila por producto
	FormatoCSV             = "csv"
)

var TiposReporte = []string{ReporteHistorialVentas, ReporteDetalleVentas, ReporteResumenVentas, ReporteInventario}

type SolicitudReporte struct {
	Tipo              string            `json:"tipo"`
	FiltrosVentas     *FiltroVentas     `json:"filtros_ventas,omitempty"`
	FiltrosInventario *FiltroInventario `json:"filtros_inventario,omitempty"`
}

// FiltrosReporte son los filtros efectivamente aplicados (con el rango ya resuelto), para que
// un reporte guardado se pueda reproducir.
type FiltrosReporte struct {
	Ventas     *FiltroVentas     `json:"ventas,omitempty"`
	Inventario *FiltroInventario `json:"inventario,omitempty"`
}

type Reporte struct {
	ID            string
	Tipo          string
	Formato       string
	Filtros       FiltrosReporte
	Filas         int
	NombreArchivo string
	TamanoBytes   int64
	CreadoPor     string
	CreadoEn      time.Time
	HashSolicitud string
}

type NuevoReporte struct {
	Tipo              string
	Formato           string
	Filtros           FiltrosReporte
	Filas             int
	NombreArchivo     string
	Contenido         []byte
	CreadoPor         string
	NombreUsuario     string
	ClaveIdempotencia string
	HashSolicitud     string
}

type ArchivoReporte struct {
	NombreArchivo string
	Contenido     []byte
}

// GenerarReporte arma el CSV, lo guarda y devuelve sus metadatos. Con la misma
// Idempotency-Key y la misma solicitud devuelve el reporte ya generado (creado=false).
func (s *Servicio) GenerarReporte(ctx context.Context, u Usuario, sol SolicitudReporte, clave string) (Reporte, bool, error) {
	if !slices.Contains(TiposReporte, sol.Tipo) {
		return Reporte{}, false, ErrValidacion("tipo", "tipo debe ser uno de: "+strings.Join(TiposReporte, ", "))
	}
	hash := hashSolicitud(sol)

	var (
		filtros FiltrosReporte
		tabla   [][]string
		nombre  string
		err     error
	)
	if sol.Tipo == ReporteInventario {
		f := FiltroInventario{}
		if sol.FiltrosInventario != nil {
			f = *sol.FiltrosInventario
		}
		filtros.Inventario = &f
		tabla, err = s.tablaInventario(ctx, f)
		nombre = fmt.Sprintf("inventario_%s.csv", FechaDe(s.ahora()))
	} else {
		f := FiltroVentas{}
		if sol.FiltrosVentas != nil {
			f = *sol.FiltrosVentas
		}
		var rango Rango
		rango, tabla, err = s.tablaVentas(ctx, sol.Tipo, f)
		f.Desde, f.Hasta = rango.Desde.String(), rango.Hasta.String()
		filtros.Ventas = &f
		nombre = fmt.Sprintf("%s_%s_%s.csv", sol.Tipo, rango.Desde, rango.Hasta)
	}
	if err != nil {
		return Reporte{}, false, err
	}
	contenido, err := escribirCSV(tabla)
	if err != nil {
		return Reporte{}, false, err
	}
	rep, creado, err := s.repo.CrearReporte(ctx, NuevoReporte{
		Tipo:              sol.Tipo,
		Formato:           FormatoCSV,
		Filtros:           filtros,
		Filas:             len(tabla) - 1,
		NombreArchivo:     nombre,
		Contenido:         contenido,
		CreadoPor:         u.ID,
		NombreUsuario:     u.Nombre,
		ClaveIdempotencia: clave,
		HashSolicitud:     hash,
	})
	if err != nil {
		return Reporte{}, false, err
	}
	if !creado {
		if err := verificarRepeticion(rep.HashSolicitud, hash); err != nil {
			return Reporte{}, false, err
		}
	}
	return rep, creado, nil
}

func (s *Servicio) ObtenerReporte(ctx context.Context, id string) (Reporte, error) {
	return s.repo.ObtenerReporte(ctx, id)
}

func (s *Servicio) DescargarReporte(ctx context.Context, id string) (ArchivoReporte, error) {
	return s.repo.ObtenerArchivoReporte(ctx, id)
}

func (s *Servicio) ListarReportes(ctx context.Context, tipo string, p Paginacion) ([]Reporte, int, error) {
	if tipo != "" && !slices.Contains(TiposReporte, tipo) {
		return nil, 0, ErrValidacion("tipo", "tipo debe ser uno de: "+strings.Join(TiposReporte, ", "))
	}
	return s.repo.ListarReportes(ctx, tipo, p)
}

func (s *Servicio) tablaVentas(ctx context.Context, tipo string, f FiltroVentas) (Rango, [][]string, error) {
	rango, ventas, err := s.ventasFiltradas(ctx, f)
	if err != nil {
		return Rango{}, nil, err
	}
	// Los reportes van en orden cronológico ascendente, más natural en una planilla.
	slices.Reverse(ventas)
	var tabla [][]string
	switch tipo {
	case ReporteHistorialVentas:
		tabla = append(tabla, []string{"venta_id", "fecha", "hora", "estado", "medio_pago", "unidades", "total"})
		for _, v := range ventas {
			var unidades int64
			for _, l := range v.Detalle {
				unidades += l.Cantidad
			}
			fecha, hora := fechaHoraLocal(v.Fecha)
			tabla = append(tabla, []string{v.ID, fecha, hora, v.Estado, v.MedioPago, entero(unidades), entero(v.Total)})
		}
	case ReporteDetalleVentas:
		tabla = append(tabla, []string{"venta_id", "fecha", "hora", "estado", "medio_pago",
			"producto_id", "sku", "nombre", "cantidad", "precio_unitario", "subtotal"})
		for _, v := range ventas {
			fecha, hora := fechaHoraLocal(v.Fecha)
			for _, l := range v.Detalle {
				tabla = append(tabla, []string{v.ID, fecha, hora, v.Estado, v.MedioPago,
					l.ProductoID, texto(l.SKU), texto(l.Nombre),
					entero(l.Cantidad), entero(l.PrecioUnitario), entero(l.Subtotal)})
			}
		}
	case ReporteResumenVentas:
		r := resumir(rango, ventas)
		tabla = append(tabla, []string{"fecha", "ventas_emitidas", "monto_emitido", "ventas_anuladas", "monto_anulado"})
		for _, d := range r.PorDia {
			tabla = append(tabla, []string{d.Fecha.String(), strconv.Itoa(d.CantidadEmitidas),
				entero(d.MontoEmitido), strconv.Itoa(d.CantidadAnuladas), entero(d.MontoAnulado)})
		}
		tabla = append(tabla, []string{"TOTAL", strconv.Itoa(r.CantidadEmitidas),
			entero(r.MontoEmitido), strconv.Itoa(r.CantidadAnuladas), entero(r.MontoAnulado)})
	}
	return rango, tabla, nil
}

func (s *Servicio) tablaInventario(ctx context.Context, f FiltroInventario) ([][]string, error) {
	items, err := s.inventarioFiltrado(ctx, f)
	if err != nil {
		return nil, err
	}
	tabla := [][]string{{"producto_id", "sku", "nombre", "cantidad", "stock_minimo", "bajo_stock", "sin_stock"}}
	for _, e := range items {
		tabla = append(tabla, []string{e.ProductoID, texto(e.SKU), texto(e.Nombre),
			entero(e.Cantidad), entero(e.StockMinimo), siNo(e.BajoStock()), siNo(e.SinStock())})
	}
	return tabla, nil
}

// escribirCSV usa ';' como separador y BOM UTF-8 para que Excel en español lo abra bien.
func escribirCSV(tabla [][]string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(bomUTF8)
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	if err := w.WriteAll(tabla); err != nil {
		return nil, fmt.Errorf("escribir csv: %w", err)
	}
	return buf.Bytes(), nil
}

// texto neutraliza la inyección de fórmulas en planillas (CSV injection): un texto que
// comienza con = + - @ o un caracter de control se antepone con una comilla simple.
func texto(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// bomUTF8 hace que Excel detecte la codificación.
const bomUTF8 = "\xEF\xBB\xBF"

func entero(n int64) string { return strconv.FormatInt(n, 10) }

func siNo(b bool) string {
	if b {
		return "si"
	}
	return "no"
}

func fechaHoraLocal(t time.Time) (string, string) {
	l := t.In(ZonaNegocio)
	return l.Format(formatoFecha), l.Format("15:04:05")
}
