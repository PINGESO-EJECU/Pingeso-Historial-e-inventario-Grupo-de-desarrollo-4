package stock

import (
	"context"
	"fmt"
	"net/http"

	"historial-inventario/apps/api/internal/externos"
	"historial-inventario/apps/api/internal/service"
)

const nombreServicio = "stock"

// Adaptador implementa service.FuenteStock con el cliente generado.
type Adaptador struct {
	c *ClientWithResponses
}

var _ service.FuenteStock = (*Adaptador)(nil)

func NuevoAdaptador(baseURL string, hc *http.Client) (*Adaptador, error) {
	c, err := NewClientWithResponses(baseURL, WithHTTPClient(hc), WithRequestEditorFn(externos.Propagar))
	if err != nil {
		return nil, fmt.Errorf("cliente de stock: %w", err)
	}
	return &Adaptador{c: c}, nil
}

func (a *Adaptador) ListarExistencias(ctx context.Context, pagina, tamano int) (service.PaginaExterna[service.Existencia], error) {
	limite := int64(tamano)
	desplazamiento := int64(pagina-1) * limite
	res, err := a.c.ListarExistenciasWithResponse(ctx, &ListarExistenciasParams{
		Limite:         &limite,
		Desplazamiento: &desplazamiento,
	})
	if err != nil {
		return service.PaginaExterna[service.Existencia]{}, service.ErrExterno(nombreServicio, externos.EsTimeout(err), err)
	}
	if res.JSON200 == nil {
		return service.PaginaExterna[service.Existencia]{}, service.ErrExterno(nombreServicio, false,
			fmt.Errorf("listar existencias: estado %d", res.StatusCode()))
	}
	var datos []Existencia
	if res.JSON200.Datos != nil {
		datos = *res.JSON200.Datos
	}
	items := make([]service.Existencia, len(datos))
	for i, e := range datos {
		items[i] = service.Existencia{
			ProductoID:    e.ProductoId.String(),
			Cantidad:      e.Cantidad,
			ActualizadoEn: e.ActualizadoEn,
		}
	}
	return service.PaginaExterna[service.Existencia]{Items: items, Total: int(res.JSON200.Total)}, nil
}
