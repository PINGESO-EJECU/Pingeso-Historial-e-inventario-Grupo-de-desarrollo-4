package e2e

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"historial-inventario/apps/api/internal/externos/stock"
	"historial-inventario/apps/api/internal/externos/ventas"
	"historial-inventario/apps/api/internal/mockexternos"
)

// Productos con nombre propio en el escenario.
var (
	pArroz  = mockexternos.IDDemo(0xA, 1)
	pAceite = mockexternos.IDDemo(0xA, 2)
	pLeche  = mockexternos.IDDemo(0xA, 3)
	pPromo  = mockexternos.IDDemo(0xA, 4) // nombre que intenta inyectar una fórmula en la planilla
	pCafe   = mockexternos.IDDemo(0xA, 5)
	pTe     = mockexternos.IDDemo(0xA, 6)
	pYerba  = mockexternos.IDDemo(0xA, 7) // aparece después del corte
)

const productosRelleno = 230 // fuerza más de una página (100) contra Stock

// etiquetas traduce UUIDs a nombres legibles para el reporte golden.
var etiquetas = map[string]string{}

func etiqueta(id string) string {
	if e, ok := etiquetas[id]; ok {
		return e
	}
	return "?" + id
}

// linea crea un Detalle del contrato real de Ventas. El sku no viene en el contrato;
// se conserva el parámetro para no reescribir todas las llamadas del escenario.
func linea(p uuid.UUID, _ string, nombre string, cant, precio int64) ventas.Detalle {
	return ventas.Detalle{
		ProductoId: p, Nombre: nombre,
		Cantidad: int32(cant), PrecioUnitario: precio, Subtotal: cant * precio,
	}
}

// datosEscenario: noviembre de 2026 (Chile en UTC-3) con ventas justo en los bordes del día.
func datosEscenario() mockexternos.Datos {
	existe := func(id uuid.UUID, cant int64) stock.Existencia {
		return stock.Existencia{
			ProductoId: id, Cantidad: cant,
			ActualizadoEn: time.Date(2026, 11, 3, 12, 0, 0, 0, time.UTC),
		}
	}
	producto := func(id uuid.UUID, sku, nombre string) mockexternos.Producto {
		return mockexternos.Producto{ID: id.String(), SKU: sku, Nombre: nombre}
	}
	d := mockexternos.Datos{
		Existencias: []stock.Existencia{
			existe(pArroz, 50),
			existe(pAceite, 5),
			existe(pLeche, 0),
			existe(pPromo, 7),
			existe(pCafe, 12),
			existe(pTe, 30),
		},
		Productos: []mockexternos.Producto{
			producto(pArroz, "SKU-001", "Arroz grado 1 kg"),
			producto(pAceite, "SKU-002", "Aceite maravilla 1 L"),
			producto(pLeche, "SKU-003", "Leche entera 1 L"),
			producto(pPromo, "-SKU-004", "=SUMA(1;2) Promo"),
			producto(pCafe, "SKU-005", "Café instantáneo 170 g"),
			producto(pTe, "SKU-006", "Té negro 100 bolsitas"),
			// pYerba se agrega a Stock recién en el paso 9; su producto ya existe.
			producto(pYerba, "SKU-007", "Yerba mate 1 kg"),
		},
	}
	for i := range productosRelleno {
		id := mockexternos.IDDemo(0xF, i+1)
		d.Existencias = append(d.Existencias, existe(id, 1))
		d.Productos = append(d.Productos, producto(id, fmt.Sprintf("REL-%03d", i+1), fmt.Sprintf("Relleno %03d", i+1)))
	}

	venta := func(n int, fecha, estado, medio string, lineas ...ventas.Detalle) ventas.Venta {
		f, err := time.Parse(time.RFC3339, fecha)
		if err != nil {
			panic(err)
		}
		v := ventas.Venta{
			Id: mockexternos.IDDemo(0xB, n), Fecha: f, Estado: estado, MedioPago: medio,
			VendedorId: mockexternos.IDDemo(0xC, 1), Detalles: &lineas, Version: "1",
		}
		for _, l := range lineas {
			v.Total += l.Subtotal
		}
		etiquetas[v.Id.String()] = fmt.Sprintf("V%d", n)
		return v
	}
	d.Ventas = []ventas.Venta{
		// 31-oct 23:59:59 en Chile: fuera del rango que parte el 1-nov
		venta(0, "2026-11-01T02:59:59Z", "confirmada", "efectivo", linea(pArroz, "SKU-001", "Arroz grado 1 kg", 1, 1490)),
		venta(1, "2026-11-01T03:30:00Z", "confirmada", "efectivo", linea(pArroz, "SKU-001", "Arroz grado 1 kg", 2, 1490)),
		// 1-nov 23:30 en Chile, pero ya es 2-nov en UTC
		venta(2, "2026-11-02T02:30:00Z", "confirmada", "debito",
			linea(pAceite, "SKU-002", "Aceite maravilla 1 L", 1, 2890), linea(pCafe, "SKU-005", "Café instantáneo 170 g", 1, 5990)),
		// exactamente medianoche del 2-nov en Chile
		venta(3, "2026-11-02T03:00:00Z", "confirmada", "credito", linea(pPromo, "-SKU-004", "=SUMA(1;2) Promo", 3, 1000)),
		venta(4, "2026-11-02T15:00:00Z", "rechazada", "efectivo", linea(pArroz, "SKU-001", "Arroz grado 1 kg", 10, 1490)),
		venta(5, "2026-11-03T20:00:00Z", "confirmada", "transferencia",
			linea(pTe, "SKU-006", "Té negro 100 bolsitas", 2, 3290), linea(pArroz, "SKU-001", "Arroz grado 1 kg", 1, 1490)),
		// 3-nov 23:59:59 en Chile
		venta(6, "2026-11-04T02:59:59Z", "confirmada", "credito", linea(pLeche, "SKU-003", "Leche entera 1 L", 4, 1150)),
		// medianoche del 4-nov en Chile: fuera del rango que termina el 3-nov
		venta(7, "2026-11-04T03:00:00Z", "confirmada", "debito", linea(pAceite, "SKU-002", "Aceite maravilla 1 L", 2, 2890)),
	}
	// 450 ventas en octubre: el rango de octubre exige paginar contra Ventas (páginas de 100).
	medios := []string{"efectivo", "debito", "credito", "transferencia"}
	inicio := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	for i := range 450 {
		lineas := []ventas.Detalle{linea(pTe, "SKU-006", "Té negro 100 bolsitas", 1, int64(1000+(i%5)*100))}
		v := ventas.Venta{
			Id: mockexternos.IDDemo(0xD, i+1), Fecha: inicio.Add(time.Duration(i) * 80 * time.Minute),
			Estado: "confirmada", MedioPago: medios[i%4], VendedorId: mockexternos.IDDemo(0xC, 2),
			Detalles: &lineas, Version: "1",
		}
		if i%50 == 0 {
			v.Estado = "rechazada"
		}
		v.Total = lineas[0].Subtotal
		d.Ventas = append(d.Ventas, v)
	}
	return d
}
