package service

import (
	"context"
	"slices"
	"strings"
)

const (
	// tamanoPaginaVentas respeta el máximo de 100 que acepta GET /api/ventas.
	tamanoPaginaVentas = 100
	// maxVentasPorConsulta acota cuánto se trae del servicio de Ventas en una consulta.
	// Si el rango tiene más, se pide acotar el filtro en vez de colgar la request.
	maxVentasPorConsulta = 20000
)

// FiltroVentas es el filtro del historial. Se persiste como JSON en filtros guardados y reportes.
type FiltroVentas struct {
	Desde      string `json:"desde,omitempty"`
	Hasta      string `json:"hasta,omitempty"`
	Estado     string `json:"estado,omitempty"`
	MedioPago  string `json:"medio_pago,omitempty"`
	ProductoID string `json:"producto_id,omitempty"`
	MontoMin   *int64 `json:"monto_min,omitempty"`
	MontoMax   *int64 `json:"monto_max,omitempty"`
}

// validarCampos valida todo lo que no depende del reloj.
func (f FiltroVentas) validarCampos() error {
	if f.Estado != "" && !slices.Contains(EstadosVenta, f.Estado) {
		return ErrValidacion("estado", "estado debe ser uno de: "+strings.Join(EstadosVenta, ", "))
	}
	if f.MedioPago != "" && !slices.Contains(MediosPago, f.MedioPago) {
		return ErrValidacion("medio_pago", "medio_pago debe ser uno de: "+strings.Join(MediosPago, ", "))
	}
	if f.MontoMin != nil && *f.MontoMin < 0 {
		return ErrValidacion("monto_min", "monto_min no puede ser negativo")
	}
	if f.MontoMin != nil && f.MontoMax != nil && *f.MontoMax < *f.MontoMin {
		return ErrValidacion("monto_max", "monto_max no puede ser menor que monto_min")
	}
	for campo, v := range map[string]string{"desde": f.Desde, "hasta": f.Hasta} {
		if v != "" {
			if _, err := ParsearFecha(v); err != nil {
				return ErrValidacion(campo, campo+" debe tener formato AAAA-MM-DD")
			}
		}
	}
	return nil
}

func (f FiltroVentas) cumple(v Venta) bool {
	if f.Estado != "" && v.Estado != f.Estado {
		return false
	}
	if f.MedioPago != "" && v.MedioPago != f.MedioPago {
		return false
	}
	if f.MontoMin != nil && v.Total < *f.MontoMin {
		return false
	}
	if f.MontoMax != nil && v.Total > *f.MontoMax {
		return false
	}
	if f.ProductoID != "" {
		return slices.ContainsFunc(v.Detalle, func(l LineaVenta) bool {
			return strings.EqualFold(l.ProductoID, f.ProductoID)
		})
	}
	return true
}

// ventasFiltradas resuelve el rango, trae todas las ventas del rango y aplica el filtro.
// El resultado queda ordenado por fecha descendente (y por id para desempatar).
func (s *Servicio) ventasFiltradas(ctx context.Context, f FiltroVentas) (Rango, []Venta, error) {
	if err := f.validarCampos(); err != nil {
		return Rango{}, nil, err
	}
	rango, err := resolverRango(f.Desde, f.Hasta, s.ahora())
	if err != nil {
		return Rango{}, nil, err
	}
	todas, err := s.traerVentas(ctx, rango)
	if err != nil {
		return Rango{}, nil, err
	}
	filtradas := make([]Venta, 0, len(todas))
	for _, v := range todas {
		if f.cumple(v) {
			filtradas = append(filtradas, v)
		}
	}
	slices.SortFunc(filtradas, func(a, b Venta) int {
		if c := b.Fecha.Compare(a.Fecha); c != 0 {
			return c
		}
		return strings.Compare(b.ID, a.ID)
	})
	return rango, filtradas, nil
}

// traerVentas recorre todas las páginas del servicio de Ventas para el rango.
// Descarta duplicados (una página puede desplazarse si entra una venta mientras se pagina)
// y ventas fuera del rango (defensa ante un proveedor que no filtre bien).
func (s *Servicio) traerVentas(ctx context.Context, r Rango) ([]Venta, error) {
	desde, hasta := r.Instantes()
	vistas := make(map[string]struct{})
	var ventas []Venta
	maxPaginas := maxVentasPorConsulta/tamanoPaginaVentas + 1
	for pagina := 1; pagina <= maxPaginas; pagina++ {
		p, err := s.ventas.ListarVentas(ctx, desde, hasta, pagina, tamanoPaginaVentas)
		if err != nil {
			return nil, err
		}
		for _, v := range p.Items {
			if _, dup := vistas[v.ID]; dup || !r.Contiene(v.Fecha) {
				continue
			}
			vistas[v.ID] = struct{}{}
			ventas = append(ventas, v)
			if len(ventas) > maxVentasPorConsulta {
				return nil, ErrValidacion("desde",
					"el rango tiene más de 20000 ventas; acote las fechas del filtro")
			}
		}
		if len(p.Items) < tamanoPaginaVentas {
			break
		}
	}
	return ventas, nil
}

// PaginaHistorial es el resultado del historial de ventas filtrado.
type PaginaHistorial struct {
	Rango Rango
	Items []Venta
	Total int
}

func (s *Servicio) ListarHistorial(ctx context.Context, f FiltroVentas, p Paginacion) (PaginaHistorial, error) {
	rango, ventas, err := s.ventasFiltradas(ctx, f)
	if err != nil {
		return PaginaHistorial{}, err
	}
	return PaginaHistorial{Rango: rango, Items: paginar(ventas, p), Total: len(ventas)}, nil
}

func (s *Servicio) ObtenerVenta(ctx context.Context, id string) (Venta, error) {
	return s.ventas.ObtenerVenta(ctx, id)
}

// ResumenVentas agrega el historial filtrado. Los montos de ventas emitidas y anuladas se
// informan por separado: una venta anulada nunca suma al monto total.
type ResumenVentas struct {
	Rango            Rango
	CantidadEmitidas int
	MontoEmitido     int64
	CantidadAnuladas int
	MontoAnulado     int64
	TicketPromedio   int64
	UnidadesVendidas int64
	PorMedioPago     []ResumenMedioPago
	PorDia           []ResumenDia
}

type ResumenMedioPago struct {
	MedioPago string
	Cantidad  int
	Monto     int64
}

type ResumenDia struct {
	Fecha            Fecha
	CantidadEmitidas int
	MontoEmitido     int64
	CantidadAnuladas int
	MontoAnulado     int64
}

func (s *Servicio) ResumirVentas(ctx context.Context, f FiltroVentas) (ResumenVentas, error) {
	rango, ventas, err := s.ventasFiltradas(ctx, f)
	if err != nil {
		return ResumenVentas{}, err
	}
	return resumir(rango, ventas), nil
}

func resumir(rango Rango, ventas []Venta) ResumenVentas {
	r := ResumenVentas{Rango: rango}
	dias := make([]ResumenDia, rango.Dias())
	for i := range dias {
		dias[i].Fecha = rango.Desde.SumarDias(i)
	}
	porMedio := make(map[string]*ResumenMedioPago)
	for _, v := range ventas {
		dia := &dias[rango.Desde.DiasHasta(FechaDe(v.Fecha))]
		if v.Estado == EstadoAnulada {
			r.CantidadAnuladas++
			r.MontoAnulado += v.Total
			dia.CantidadAnuladas++
			dia.MontoAnulado += v.Total
			continue
		}
		r.CantidadEmitidas++
		r.MontoEmitido += v.Total
		dia.CantidadEmitidas++
		dia.MontoEmitido += v.Total
		for _, l := range v.Detalle {
			r.UnidadesVendidas += l.Cantidad
		}
		m, ok := porMedio[v.MedioPago]
		if !ok {
			m = &ResumenMedioPago{MedioPago: v.MedioPago}
			porMedio[v.MedioPago] = m
		}
		m.Cantidad++
		m.Monto += v.Total
	}
	if r.CantidadEmitidas > 0 {
		n := int64(r.CantidadEmitidas)
		r.TicketPromedio = (r.MontoEmitido + n/2) / n // redondeo al peso más cercano
	}
	for _, m := range porMedio {
		r.PorMedioPago = append(r.PorMedioPago, *m)
	}
	slices.SortFunc(r.PorMedioPago, func(a, b ResumenMedioPago) int {
		return strings.Compare(a.MedioPago, b.MedioPago)
	})
	r.PorDia = dias
	return r
}
