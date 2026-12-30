// Package service contiene las reglas de negocio del servicio de Historial e inventario.
// No conoce HTTP ni SQL: depende de puertos (interfaces) que implementan internal/store
// y los adaptadores de internal/externos.
package service

import (
	"context"
	"time"
)

// Estados y medios de pago aceptados (contrato temporal con Ventas, Grupo 9).
const (
	EstadoEmitida = "emitida"
	EstadoAnulada = "anulada"
)

var (
	EstadosVenta = []string{EstadoEmitida, EstadoAnulada}
	MediosPago   = []string{"efectivo", "debito", "credito", "transferencia"}
)

// Usuario autenticado que origina la operación (viene del JWT).
type Usuario struct {
	ID       string
	Nombre   string
	Permisos []string
}

// Venta tal como la entrega el servicio de Ventas.
type Venta struct {
	ID         string
	Fecha      time.Time
	Estado     string
	MedioPago  string
	Total      int64
	VendedorID string
	Detalle    []LineaVenta
}

type LineaVenta struct {
	ProductoID     string
	SKU            string
	Nombre         string
	Cantidad       int64
	PrecioUnitario int64
	Subtotal       int64
}

// Producto es el resumen del catálogo de Productos que se usa para completar
// sku y nombre en el inventario.
type Producto struct {
	ID     string
	SKU    string
	Nombre string
}

// Existencia de un producto tal como la entrega el servicio de Stock.
type Existencia struct {
	ProductoID    string
	SKU           string
	Nombre        string
	Cantidad      int64
	StockMinimo   int64
	ActualizadoEn time.Time
}

// SinStock indica que no quedan unidades disponibles.
func (e Existencia) SinStock() bool { return e.Cantidad <= 0 }

// BajoStock indica que la existencia está en o bajo el mínimo (incluye sin stock).
func (e Existencia) BajoStock() bool { return e.Cantidad <= e.StockMinimo }

// PaginaExterna es una página devuelta por un servicio del que dependemos.
type PaginaExterna[T any] struct {
	Items []T
	Total int
}

// FuenteVentas es el puerto hacia el servicio de Ventas (Grupo 9).
type FuenteVentas interface {
	// ListarVentas devuelve las ventas con fecha en [desde, hasta).
	ListarVentas(ctx context.Context, desde, hasta time.Time, pagina, tamano int) (PaginaExterna[Venta], error)
	ObtenerVenta(ctx context.Context, id string) (Venta, error)
}

// FuenteStock es el puerto hacia el servicio de Stock (Grupo 8).
type FuenteStock interface {
	ListarExistencias(ctx context.Context, pagina, tamano int) (PaginaExterna[Existencia], error)
}

// FuenteProductos es el puerto hacia el catálogo de Productos (Grupo 3).
type FuenteProductos interface {
	ListarProductos(ctx context.Context) ([]Producto, error)
}

// Paginacion de listados propios.
type Paginacion struct {
	Pagina int
	Tamano int
}

func (p Paginacion) Desplazamiento() int { return (p.Pagina - 1) * p.Tamano }

// paginar devuelve el tramo de items que corresponde a la página pedida.
func paginar[T any](items []T, p Paginacion) []T {
	ini := p.Desplazamiento()
	if ini >= len(items) {
		return []T{}
	}
	return items[ini:min(ini+p.Tamano, len(items))]
}

// Repositorio es el puerto hacia la base de datos propia (implementado en internal/store).
type Repositorio interface {
	// CrearCorte inserta el corte y sus items. Si ya existe uno del mismo usuario con la
	// misma clave de idempotencia, devuelve ese corte y creado=false.
	CrearCorte(ctx context.Context, c NuevoCorte) (corte Corte, creado bool, err error)
	ObtenerCorte(ctx context.Context, id string) (Corte, error)
	ListarCortes(ctx context.Context, p Paginacion) ([]Corte, int, error)

	CrearReporte(ctx context.Context, r NuevoReporte) (reporte Reporte, creado bool, err error)
	ObtenerReporte(ctx context.Context, id string) (Reporte, error)
	ObtenerArchivoReporte(ctx context.Context, id string) (ArchivoReporte, error)
	ListarReportes(ctx context.Context, tipo string, p Paginacion) ([]Reporte, int, error)

	CrearFiltro(ctx context.Context, f NuevoFiltro) (FiltroGuardado, error)
	ListarFiltros(ctx context.Context, usuarioID, tipo string) ([]FiltroGuardado, error)
	EliminarFiltro(ctx context.Context, usuarioID, id string) error
	ObtenerFiltro(ctx context.Context, usuarioID, id string) (FiltroGuardado, error)
	ActualizarFiltro(ctx context.Context, usuarioID, nombreUsuario, id string, c CambiosFiltro) (FiltroGuardado, error)
}

// Dependencias del servicio.
type Dependencias struct {
	Ventas    FuenteVentas
	Stock     FuenteStock
	Productos FuenteProductos
	Repo      Repositorio
	// Ahora permite fijar el reloj en pruebas. Si es nil se usa time.Now.
	Ahora func() time.Time
}

// Servicio agrupa los casos de uso del paquete de trabajo "Historial e inventario".
type Servicio struct {
	ventas    FuenteVentas
	stock     FuenteStock
	productos FuenteProductos
	repo      Repositorio
	ahora     func() time.Time
}

func Nuevo(d Dependencias) *Servicio {
	ahora := d.Ahora
	if ahora == nil {
		ahora = time.Now
	}
	return &Servicio{ventas: d.Ventas, stock: d.Stock, productos: d.Productos, repo: d.Repo, ahora: ahora}
}
