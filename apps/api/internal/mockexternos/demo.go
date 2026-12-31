package mockexternos

import (
	"fmt"
	"time"

	"github.com/google/uuid"

	"historial-inventario/apps/api/internal/externos/stock"
	"historial-inventario/apps/api/internal/externos/ventas"
)

// IDDemo genera UUIDs deterministas legibles: IDDemo(0xA, 3) = 0000000a-0000-4000-8000-000000000003.
func IDDemo(prefijo, n int) uuid.UUID {
	return uuid.MustParse(fmt.Sprintf("%08x-0000-4000-8000-%012x", prefijo, n))
}

type productoDemo struct {
	nombre   string
	precio   int64
	cantidad int64
	minimo   int64
}

var catalogoDemo = []productoDemo{
	{"Arroz grado 1 kg", 1490, 120, 20},
	{"Aceite maravilla 1 L", 2890, 45, 15},
	{"Azúcar granulada 1 kg", 1290, 8, 10},
	{"Fideos spaghetti 400 g", 990, 200, 30},
	{"Leche entera 1 L", 1150, 0, 24},
	{"Pan de molde integral", 2490, 18, 6},
	{"Café instantáneo 170 g", 5990, 22, 5},
	{"Té negro 100 bolsitas", 3290, 35, 5},
	{"Detergente líquido 3 L", 8990, 4, 5},
	{"Papel higiénico 4 rollos", 2590, 60, 12},
	{"Bebida cola 1,5 L", 1890, 90, 24},
	{"Galletas de soda 3 un", 1390, 75, 10},
}

// DatosDemo genera datos de demostración deterministas: 12 productos y 300 ventas entre el
// 1 de octubre y el 20 de noviembre de 2026 (una cada ~4 horas).
func DatosDemo() Datos {
	var d Datos
	actualizado := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC)
	for i, p := range catalogoDemo {
		id := IDDemo(0xA, i+1)
		d.Productos = append(d.Productos, Producto{
			ID: id.String(), SKU: fmt.Sprintf("SKU-%03d", i+1), Nombre: p.nombre,
		})
		d.Existencias = append(d.Existencias, stock.Existencia{
			ProductoId: id, Cantidad: p.cantidad, ActualizadoEn: actualizado,
		})
	}
	medios := []string{"efectivo", "debito", "credito", "transferencia"}
	semilla := uint64(20261101)
	sig := func(n uint64) uint64 { // generador congruencial: mismo resultado en cada ejecución
		semilla = semilla*6364136223846793005 + 1442695040888963407
		return (semilla >> 33) % n
	}
	inicio := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC) // 09:00 en Santiago
	for i := range 300 {
		fecha := inicio.Add(time.Duration(i)*4*time.Hour + time.Duration(sig(180))*time.Minute)
		v := ventas.Venta{
			Id: IDDemo(0xB, i+1), Fecha: fecha, Estado: "confirmada",
			MedioPago: medios[sig(uint64(len(medios)))], VendedorId: IDDemo(0xC, int(sig(3))+1),
			Version: "1",
		}
		if i%13 == 7 {
			v.Estado = "rechazada"
		}
		var detalles []ventas.Detalle
		for range sig(3) + 1 {
			idx := int(sig(uint64(len(catalogoDemo))))
			p := catalogoDemo[idx]
			cant := int32(sig(4) + 1)
			detalles = append(detalles, ventas.Detalle{
				ProductoId: IDDemo(0xA, idx+1), Nombre: p.nombre,
				Cantidad: cant, CostoUnitario: p.precio * 6 / 10,
				PrecioUnitario: p.precio, Subtotal: int64(cant) * p.precio,
			})
			v.Total += int64(cant) * p.precio
		}
		v.Detalles = &detalles
		d.Ventas = append(d.Ventas, v)
	}
	return d
}
