package service

import (
	"cmp"
	"context"
	"slices"
	"strings"
)

// maxExistenciasPorConsulta acota cuántos productos se traen del servicio de Stock.
const maxExistenciasPorConsulta = 50000

// tamanoPaginaStock es el máximo que acepta GET /api/v1/existencias (limite <= 100).
const tamanoPaginaStock = 100

var OrdenesInventario = []string{"nombre", "sku", "cantidad-asc", "cantidad-desc"}

// FiltroInventario filtra el inventario restante. Se persiste como JSON en filtros guardados.
type FiltroInventario struct {
	Busqueda      string `json:"busqueda,omitempty"`
	SoloBajoStock bool   `json:"solo_bajo_stock,omitempty"`
	SoloSinStock  bool   `json:"solo_sin_stock,omitempty"`
	Orden         string `json:"orden,omitempty"`
}

func (f FiltroInventario) validar() error {
	if f.Orden != "" && !slices.Contains(OrdenesInventario, f.Orden) {
		return ErrValidacion("orden", "orden debe ser uno de: "+strings.Join(OrdenesInventario, ", "))
	}
	if len(f.Busqueda) > 100 {
		return ErrValidacion("busqueda", "busqueda admite hasta 100 caracteres")
	}
	return nil
}

func (f FiltroInventario) cumple(e Existencia) bool {
	if f.SoloSinStock && !e.SinStock() {
		return false
	}
	if f.SoloBajoStock && !e.BajoStock() {
		return false
	}
	if b := strings.ToLower(strings.TrimSpace(f.Busqueda)); b != "" {
		return strings.Contains(strings.ToLower(e.SKU), b) || strings.Contains(strings.ToLower(e.Nombre), b)
	}
	return true
}

func (f FiltroInventario) comparar(a, b Existencia) int {
	porNombre := func() int {
		return cmp.Or(
			strings.Compare(strings.ToLower(a.Nombre), strings.ToLower(b.Nombre)),
			strings.Compare(a.SKU, b.SKU),
			strings.Compare(a.ProductoID, b.ProductoID),
		)
	}
	switch f.Orden {
	case "sku":
		return cmp.Or(strings.Compare(a.SKU, b.SKU), strings.Compare(a.ProductoID, b.ProductoID))
	case "cantidad-asc":
		return cmp.Or(cmp.Compare(a.Cantidad, b.Cantidad), porNombre())
	case "cantidad-desc":
		return cmp.Or(cmp.Compare(b.Cantidad, a.Cantidad), porNombre())
	default:
		return porNombre()
	}
}

// ResumenInventario se calcula sobre el conjunto filtrado (el mismo que se exporta).
type ResumenInventario struct {
	TotalProductos     int
	TotalUnidades      int64
	ProductosSinStock  int
	ProductosBajoStock int
}

func resumirInventario(items []Existencia) ResumenInventario {
	r := ResumenInventario{TotalProductos: len(items)}
	for _, e := range items {
		r.TotalUnidades += e.Cantidad
		if e.SinStock() {
			r.ProductosSinStock++
		}
		if e.BajoStock() {
			r.ProductosBajoStock++
		}
	}
	return r
}

type PaginaInventario struct {
	Items   []Existencia
	Total   int
	Resumen ResumenInventario
}

func (s *Servicio) inventarioFiltrado(ctx context.Context, f FiltroInventario) ([]Existencia, error) {
	if err := f.validar(); err != nil {
		return nil, err
	}
	todas, err := s.traerExistencias(ctx)
	if err != nil {
		return nil, err
	}
	filtradas := make([]Existencia, 0, len(todas))
	for _, e := range todas {
		if f.cumple(e) {
			filtradas = append(filtradas, e)
		}
	}
	slices.SortFunc(filtradas, f.comparar)
	return filtradas, nil
}

func (s *Servicio) ListarInventario(ctx context.Context, f FiltroInventario, p Paginacion) (PaginaInventario, error) {
	items, err := s.inventarioFiltrado(ctx, f)
	if err != nil {
		return PaginaInventario{}, err
	}
	return PaginaInventario{
		Items:   paginar(items, p),
		Total:   len(items),
		Resumen: resumirInventario(items),
	}, nil
}

// traerExistencias recorre todas las páginas del servicio de Stock, sin duplicados,
// y completa sku/nombre con el catálogo de Productos cuando está configurado.
func (s *Servicio) traerExistencias(ctx context.Context) ([]Existencia, error) {
	vistos := make(map[string]struct{})
	var items []Existencia
	maxPaginas := maxExistenciasPorConsulta/tamanoPaginaStock + 1
	for pagina := 1; pagina <= maxPaginas; pagina++ {
		p, err := s.stock.ListarExistencias(ctx, pagina, tamanoPaginaStock)
		if err != nil {
			return nil, err
		}
		if p.Total > maxExistenciasPorConsulta {
			return nil, ErrValidacion("", "el servicio de stock informa más de 50000 productos")
		}
		for _, e := range p.Items {
			if _, dup := vistos[e.ProductoID]; dup {
				continue
			}
			vistos[e.ProductoID] = struct{}{}
			items = append(items, e)
		}
		if len(p.Items) < tamanoPaginaStock || pagina*tamanoPaginaStock >= p.Total {
			break
		}
	}
	if s.productos != nil {
		catalogo, err := s.productos.ListarProductos(ctx)
		if err != nil {
			return nil, err
		}
		porID := make(map[string]Producto, len(catalogo))
		for _, prod := range catalogo {
			porID[prod.ID] = prod
		}
		for i := range items {
			if prod, ok := porID[items[i].ProductoID]; ok {
				items[i].SKU = prod.SKU
				items[i].Nombre = prod.Nombre
			}
		}
	}
	return items, nil
}
