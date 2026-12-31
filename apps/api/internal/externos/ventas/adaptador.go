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

// ListarVentas pagina con limite/desplazamiento. El servicio de Ventas no filtra por fecha,
// así que el rango se aplica en service.traerVentas; los parámetros desde/hasta se conservan
// en la interfaz para no acoplar la lógica de negocio al proveedor.
func (a *Adaptador) ListarVentas(ctx context.Context, _, _ time.Time, pagina, tamano int) (service.PaginaExterna[service.Venta], error) {
	limite := int32(tamano)
	desplazamiento := int32(pagina-1) * limite
	res, err := a.c.ListarVentasWithResponse(ctx, &ListarVentasParams{
		Limite: &limite, Desplazamiento: &desplazamiento,
	})
	if err != nil {
		return service.PaginaExterna[service.Venta]{}, service.ErrExterno(nombreServicio, externos.EsTimeout(err), err)
	}
	if res.JSON200 == nil {
		return service.PaginaExterna[service.Venta]{}, service.ErrExterno(nombreServicio, false,
			fmt.Errorf("listar ventas: estado %d", res.StatusCode()))
	}
	ventas := *res.JSON200
	items := make([]service.Venta, len(ventas))
	for i, v := range ventas {
		items[i] = aVenta(v)
	}
	return service.PaginaExterna[service.Venta]{Items: items, Total: len(items)}, nil
}

func (a *Adaptador) ObtenerVenta(ctx context.Context, id string) (service.Venta, error) {
	uid, err := uuid.Parse(id)
	if err != nil {
		return service.Venta{}, service.ErrNoEncontrado("venta no encontrada")
	}
	res, err := a.c.ConsultarVentaWithResponse(ctx, uid)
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
	var detalle []service.LineaVenta
	if v.Detalles != nil {
		detalle = make([]service.LineaVenta, len(*v.Detalles))
		for i, l := range *v.Detalles {
			detalle[i] = service.LineaVenta{
				ProductoID: l.ProductoId.String(), Nombre: l.Nombre,
				Cantidad: int64(l.Cantidad), PrecioUnitario: l.PrecioUnitario, Subtotal: l.Subtotal,
			}
		}
	}
	estado := v.Estado
	switch v.Estado {
	case "confirmada":
		estado = service.EstadoEmitida
	case "rechazada":
		estado = service.EstadoAnulada
	}
	return service.Venta{
		ID:         v.Id.String(),
		Fecha:      v.Fecha,
		Estado:     estado,
		MedioPago:  v.MedioPago,
		Total:      v.Total,
		VendedorID: v.VendedorId.String(),
		Detalle:    detalle,
	}
}
