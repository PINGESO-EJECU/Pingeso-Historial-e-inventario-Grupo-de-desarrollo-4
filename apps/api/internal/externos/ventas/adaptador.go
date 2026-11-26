package ventas

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"historial-inventario/apps/api/internal/externos"
	"historial-inventario/apps/api/internal/service"
)

const nombreServicio = "ventas"

// Adaptador implementa service.FuenteVentas con el cliente generado.
type Adaptador struct {
	c *ClientWithResponses
}

var _ service.FuenteVentas = (*Adaptador)(nil)

func NuevoAdaptador(baseURL string, hc *http.Client) (*Adaptador, error) {
	c, err := NewClientWithResponses(baseURL, WithHTTPClient(hc), WithRequestEditorFn(externos.Propagar))
	if err != nil {
		return nil, fmt.Errorf("cliente de ventas: %w", err)
	}
	return &Adaptador{c: c}, nil
}

func (a *Adaptador) ListarVentas(ctx context.Context, desde, hasta time.Time, pagina, tamano int) (service.PaginaExterna[service.Venta], error) {
	p, t := int32(pagina), int32(tamano)
	res, err := a.c.ListarVentasWithResponse(ctx, &ListarVentasParams{
		Desde: desde.UTC(), Hasta: hasta.UTC(), Pagina: &p, Tamano: &t,
	})
	if err != nil {
		return service.PaginaExterna[service.Venta]{}, service.ErrExterno(nombreServicio, externos.EsTimeout(err), err)
	}
	if res.JSON200 == nil {
		return service.PaginaExterna[service.Venta]{}, service.ErrExterno(nombreServicio, false,
			fmt.Errorf("listar ventas: estado %d", res.StatusCode()))
	}
	items := make([]service.Venta, len(res.JSON200.Items))
	for i, v := range res.JSON200.Items {
		items[i] = aVenta(v)
	}
	return service.PaginaExterna[service.Venta]{Items: items, Total: int(res.JSON200.Total)}, nil
}

func (a *Adaptador) ObtenerVenta(ctx context.Context, id string) (service.Venta, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return service.Venta{}, service.ErrNoEncontrado("venta no encontrada")
	}
	res, err := a.c.ObtenerVentaWithResponse(ctx, uid)
	if err != nil {
		return service.Venta{}, service.ErrExterno(nombreServicio, externos.EsTimeout(err), err)
	}
	if res.StatusCode() == http.StatusNotFound {
		return service.Venta{}, service.ErrNoEncontrado("venta no encontrada")
	}
	if res.JSON200 == nil {
		return service.Venta{}, service.ErrExterno(nombreServicio, false,
			fmt.Errorf("obtener venta: estado %d", res.StatusCode()))
	}
	return aVenta(*res.JSON200), nil
}

func aVenta(v Venta) service.Venta {
	detalle := make([]service.LineaVenta, len(v.Detalle))
	for i, l := range v.Detalle {
		detalle[i] = service.LineaVenta{
			ProductoID: l.ProductoId.String(), SKU: l.Sku, Nombre: l.Nombre,
			Cantidad: l.Cantidad, PrecioUnitario: l.PrecioUnitario, Subtotal: l.Subtotal,
		}
	}
	return service.Venta{
		ID:         v.Id.String(),
		Fecha:      v.Fecha,
		Estado:     string(v.Estado),
		MedioPago:  string(v.MedioPago),
		Total:      v.Total,
		VendedorID: v.VendedorId.String(),
		Detalle:    detalle,
	}
}
