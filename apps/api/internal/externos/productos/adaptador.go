package productos

import (
	"context"
	"fmt"
	"net/http"

	"historial-inventario/apps/api/internal/externos"
	"historial-inventario/apps/api/internal/service"
)

const nombreServicio = "productos"

// Adaptador implementa service.FuenteProductos con el cliente generado.
type Adaptador struct {
	c *ClientWithResponses
}

var _ service.FuenteProductos = (*Adaptador)(nil)

func NuevoAdaptador(baseURL string, hc *http.Client) (*Adaptador, error) {
	c, err := NewClientWithResponses(baseURL, WithHTTPClient(hc), WithRequestEditorFn(externos.Propagar))
	if err != nil {
		return nil, fmt.Errorf("cliente de productos: %w", err)
	}
	return &Adaptador{c: c}, nil
}

func (a *Adaptador) ListarProductos(ctx context.Context) ([]service.Producto, error) {
	res, err := a.c.ListarProductosWithResponse(ctx, nil)
	if err != nil {
		return nil, service.ErrExterno(nombreServicio, externos.EsTimeout(err), err)
	}
	if res.JSON200 == nil {
		return nil, service.ErrExterno(nombreServicio, false,
			fmt.Errorf("listar productos: estado %d", res.StatusCode()))
	}
	productos := make([]service.Producto, 0, len(res.JSON200.Productos))
	for _, p := range res.JSON200.Productos {
		if p.Id == nil {
			continue
		}
		sku := ""
		if p.Sku != nil {
			sku = *p.Sku
		}
		productos = append(productos, service.Producto{
			ID: p.Id.String(), SKU: sku, Nombre: p.Nombre,
		})
	}
	return productos, nil
}
