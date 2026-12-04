package e2e

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"historial-inventario/apps/api/internal/externos/stock"
	"historial-inventario/apps/api/internal/mockexternos"
)

var actualizar = flag.Bool("update", false, "reescribe los archivos golden")

type paginaVentas struct {
	Rango struct{ Desde, Hasta string } `json:"rango"`
	Items []struct {
		ID        string `json:"id"`
		Dia       string `json:"dia"`
		Estado    string `json:"estado"`
		MedioPago string `json:"medio_pago"`
		Total     int64  `json:"total"`
		Unidades  int64  `json:"unidades"`
	} `json:"items"`
	Total int `json:"total"`
}

func (p paginaVentas) etiquetas() string {
	var e []string
	for _, v := range p.Items {
		e = append(e, etiqueta(v.ID))
	}
	return fmt.Sprintf("[%s] (total %d)", strings.Join(e, ", "), p.Total)
}

type resumen struct {
	Rango            struct{ Desde, Hasta string } `json:"rango"`
	CantidadEmitidas int                           `json:"cantidad_emitidas"`
	MontoEmitido     int64                         `json:"monto_emitido"`
	CantidadAnuladas int                           `json:"cantidad_anuladas"`
	MontoAnulado     int64                         `json:"monto_anulado"`
	TicketPromedio   int64                         `json:"ticket_promedio"`
	UnidadesVendidas int64                         `json:"unidades_vendidas"`
	PorMedioPago     []struct {
		MedioPago string `json:"medio_pago"`
		Cantidad  int    `json:"cantidad"`
		Monto     int64  `json:"monto"`
	} `json:"por_medio_pago"`
	PorDia []struct {
		Dia              string `json:"dia"`
		CantidadEmitidas int    `json:"cantidad_emitidas"`
		MontoEmitido     int64  `json:"monto_emitido"`
		CantidadAnuladas int    `json:"cantidad_anuladas"`
		MontoAnulado     int64  `json:"monto_anulado"`
	} `json:"por_dia"`
}

type inventario struct {
	Items []struct {
		Nombre      string `json:"nombre"`
		Cantidad    int64  `json:"cantidad"`
		StockMinimo int64  `json:"stock_minimo"`
		BajoStock   bool   `json:"bajo_stock"`
		SinStock    bool   `json:"sin_stock"`
	} `json:"items"`
	Resumen struct {
		TotalProductos     int   `json:"total_productos"`
		TotalUnidades      int64 `json:"total_unidades"`
		ProductosSinStock  int   `json:"productos_sin_stock"`
		ProductosBajoStock int   `json:"productos_bajo_stock"`
	} `json:"resumen"`
	Total int `json:"total"`
}

func (inv inventario) lineas(r *Reporte) {
	for _, it := range inv.Items {
		r.Linea("| %s | %d | %d | %v | %v |", it.Nombre, it.Cantidad, it.StockMinimo, it.BajoStock, it.SinStock)
	}
}

type corte struct {
	ID      string `json:"id"`
	Resumen struct {
		TotalProductos int   `json:"total_productos"`
		TotalUnidades  int64 `json:"total_unidades"`
	} `json:"resumen"`
	Items []struct{} `json:"items"`
}

func siNo(b bool) string {
	if b {
		return "sí"
	}
	return "no"
}

// TestHistorialEInventario recorre el paquete de trabajo completo y compara el informe con
// testdata/historial.golden.md. Regenerar: go test ./e2e/ -run TestHistorialEInventario -update
func TestHistorialEInventario(t *testing.T) {
	e := levantar(t, datosEscenario())
	ctx := context.Background()
	r := &Reporte{}
	r.Linea("# E2E: historial e inventario")

	// 1. Bordes de día en hora de Chile ---------------------------------------------------
	r.Seccion("1. Historial 2026-11-01..2026-11-03 (bordes de medianoche en hora de Chile)")
	var p paginaVentas
	res := e.Pedir("vendedor", "GET", "/api/historial-ventas?desde=2026-11-01&hasta=2026-11-03", nil)
	res.JSON(&p)
	r.Linea("- estado HTTP: %d", res.Estado)
	r.Linea("- ventas (más reciente primero): %s", p.etiquetas())
	r.Linea("")
	r.Linea("| venta | día (Chile) | estado | medio | total | unidades |")
	r.Linea("|---|---|---|---|---|---|")
	for _, v := range p.Items {
		r.Linea("| %s | %s | %s | %s | %d | %d |", etiqueta(v.ID), v.Dia, v.Estado, v.MedioPago, v.Total, v.Unidades)
	}

	// 2. Filtros combinados ---------------------------------------------------------------
	r.Seccion("2. Filtros combinados")
	base := "/api/historial-ventas?desde=2026-11-01&hasta=2026-11-03"
	for _, c := range []struct{ nombre, query string }{
		{"estado=anulada", "&estado=anulada"},
		{"medio_pago=credito y monto_min=4000", "&medio_pago=credito&monto_min=4000"},
		{"producto_id=arroz", "&producto_id=" + pArroz.String()},
		{"monto_max=3000", "&monto_max=3000"},
		{"página 2 de tamaño 4", "&pagina=2&tamano=4"},
	} {
		var pf paginaVentas
		e.Pedir("vendedor", "GET", base+c.query, nil).JSON(&pf)
		r.Linea("- %s: %s", c.nombre, pf.etiquetas())
	}

	// 3. Resumen ----------------------------------------------------------------------------
	r.Seccion("3. Resumen 2026-11-01..2026-11-03")
	var rs resumen
	e.Pedir("contador", "GET", "/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-03", nil).JSON(&rs)
	r.Linea("- emitidas: %d por $%d (ticket promedio $%d, %d unidades)", rs.CantidadEmitidas, rs.MontoEmitido, rs.TicketPromedio, rs.UnidadesVendidas)
	r.Linea("- anuladas: %d por $%d (no suman al monto emitido)", rs.CantidadAnuladas, rs.MontoAnulado)
	for _, m := range rs.PorMedioPago {
		r.Linea("- %s: %d ventas, $%d", m.MedioPago, m.Cantidad, m.Monto)
	}
	r.Linea("")
	r.Linea("| día | emitidas | monto | anuladas | monto anulado |")
	r.Linea("|---|---|---|---|---|")
	for _, d := range rs.PorDia {
		r.Linea("| %s | %d | %d | %d | %d |", d.Dia, d.CantidadEmitidas, d.MontoEmitido, d.CantidadAnuladas, d.MontoAnulado)
	}

	// 4. Paginación contra Ventas ----------------------------------------------------------
	r.Seccion("4. Octubre completo: más de 200 ventas obliga a paginar contra Ventas")
	antes := e.Mock.Llamadas(mockexternos.ServicioVentas)
	var oct resumen
	e.Pedir("contador", "GET", "/api/historial-ventas/resumen?desde=2026-10-01&hasta=2026-10-31", nil).JSON(&oct)
	r.Linea("- llamadas a Ventas: %d", e.Mock.Llamadas(mockexternos.ServicioVentas)-antes)
	r.Linea("- emitidas: %d por $%d; anuladas: %d por $%d; días en el resumen: %d",
		oct.CantidadEmitidas, oct.MontoEmitido, oct.CantidadAnuladas, oct.MontoAnulado, len(oct.PorDia))
	r.Linea("- incluye V0 (31-oct 23:59:59 en Chile, 1-nov en UTC): %s",
		siNo(oct.PorDia[len(oct.PorDia)-1].CantidadEmitidas == 1))

	// 5. Detalle y propagación -------------------------------------------------------------
	r.Seccion("5. Detalle de venta y propagación de JWT y X-Request-Id")
	var det struct {
		Dia      string `json:"dia"`
		Unidades int64  `json:"unidades"`
		Detalle  []struct {
			Nombre string `json:"nombre"`
		} `json:"detalle"`
	}
	res = e.Pedir("vendedor", "GET", "/api/historial-ventas/"+mockexternos.IDDemo(0xB, 2).String(), nil,
		conEncabezado("X-Request-Id", "e2e-trazabilidad-1"))
	res.JSON(&det)
	r.Linea("- V2: estado %d, día %s, %d unidades, %d líneas", res.Estado, det.Dia, det.Unidades, len(det.Detalle))
	h := e.Mock.UltimosEncabezados(mockexternos.ServicioVentas)
	r.Linea("- Ventas recibió el mismo X-Request-Id: %s", siNo(h.Get("X-Request-Id") == "e2e-trazabilidad-1"))
	r.Linea("- Ventas recibió el JWT del usuario: %s", siNo(h.Get("Authorization") == "Bearer "+e.token["vendedor"]))
	r.Linea("- la respuesta devuelve el X-Request-Id: %s", siNo(res.Encabezado.Get("X-Request-Id") == "e2e-trazabilidad-1"))
	res = e.Pedir("vendedor", "GET", "/api/historial-ventas/"+mockexternos.IDDemo(0xB, 999).String(), nil)
	r.Linea("- venta inexistente: %d %q", res.Estado, res.Detalle())

	// 6. Validaciones ------------------------------------------------------------------------
	r.Seccion("6. Validaciones (RFC 9457)")
	for _, c := range []struct{ nombre, ruta string }{
		{"hasta anterior a desde", "/api/historial-ventas?desde=2026-11-10&hasta=2026-11-01"},
		{"rango de 400 días", "/api/historial-ventas?desde=2025-10-01&hasta=2026-11-04"},
		{"tamaño 500", "/api/historial-ventas?tamano=500"},
		{"estado desconocido", "/api/historial-ventas?estado=pendiente"},
		{"producto_id no UUID", "/api/historial-ventas?producto_id=123"},
		{"fecha inválida", "/api/historial-ventas?desde=2026-02-30"},
	} {
		res := e.Pedir("vendedor", "GET", c.ruta, nil)
		r.Linea("- %s: %d %s", c.nombre, res.Estado, res.Encabezado.Get("Content-Type"))
	}

	// 7. Inventario restante --------------------------------------------------------------
	r.Seccion("7. Inventario restante (236 productos: dos páginas contra Stock)")
	var inv inventario
	e.Pedir("bodeguero", "GET", "/api/inventarios?tamano=3&orden=cantidad-desc", nil).JSON(&inv)
	r.Linea("- total: %d productos, %d unidades, %d sin stock, %d bajo stock",
		inv.Resumen.TotalProductos, inv.Resumen.TotalUnidades, inv.Resumen.ProductosSinStock, inv.Resumen.ProductosBajoStock)
	r.Linea("- top 3 por cantidad:")
	r.Linea("")
	r.Linea("| producto | cantidad | mínimo | bajo stock | sin stock |")
	r.Linea("|---|---|---|---|---|")
	inv.lineas(r)
	inv = inventario{}
	e.Pedir("bodeguero", "GET", "/api/inventarios?solo_bajo_stock=true", nil).JSON(&inv)
	r.Linea("")
	r.Linea("- solo bajo stock (%d):", inv.Total)
	r.Linea("")
	r.Linea("| producto | cantidad | mínimo | bajo stock | sin stock |")
	r.Linea("|---|---|---|---|---|")
	inv.lineas(r)
	inv = inventario{}
	e.Pedir("bodeguero", "GET", "/api/inventarios?busqueda=CAF", nil).JSON(&inv)
	r.Linea("")
	r.Linea("- búsqueda \"CAF\" (sin distinguir mayúsculas): %d resultado(s), %s", inv.Total, inv.Items[0].Nombre)

	// 8. Corte concurrente con la misma Idempotency-Key ---------------------------------
	r.Seccion("8. Ocho cortes simultáneos con la misma Idempotency-Key")
	const n = 8
	estados := make([]int, n)
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			res := e.Pedir("bodeguero", "POST", "/api/cortes-inventario", map[string]string{"nota": "Cierre semana 45"},
				conEncabezado("Idempotency-Key", "corte-semana-45"))
			var c corte
			res.JSON(&c)
			estados[i], ids[i] = res.Estado, c.ID
		})
	}
	wg.Wait()
	r.Linea("- respuestas 201: %d, respuestas 200: %d", contar(estados, 201), contar(estados, 200))
	r.Linea("- ids distintos devueltos: %d", len(slices.Compact(slices.Sorted(slices.Values(ids)))))
	var cortes, items int
	_ = e.DB.QueryRow(ctx, "SELECT count(*) FROM cortes_inventario").Scan(&cortes)
	_ = e.DB.QueryRow(ctx, "SELECT count(*) FROM cortes_inventario_items").Scan(&items)
	r.Linea("- filas en la base: %d corte(s), %d items", cortes, items)
	res = e.Pedir("bodeguero", "POST", "/api/cortes-inventario", map[string]string{"nota": "Otra nota"},
		conEncabezado("Idempotency-Key", "corte-semana-45"))
	r.Linea("- misma clave con otra nota: %d %q", res.Estado, res.Detalle())
	idCorte := ids[0]
	var c corte
	e.Pedir("contador", "GET", "/api/cortes-inventario/"+idCorte, nil).JSON(&c)
	r.Linea("- corte guardado: %d productos, %d unidades, %d items", c.Resumen.TotalProductos, c.Resumen.TotalUnidades, len(c.Items))

	// 9. Diferencias contra el corte ------------------------------------------------------
	r.Seccion("9. Diferencias entre el corte y el inventario actual")
	e.Mock.FijarCantidad(pArroz.String(), 45)
	e.Mock.FijarCantidad(pLeche.String(), 24)
	e.Mock.QuitarProducto(pTe.String())
	e.Mock.AgregarExistencia(stock.Existencia{
		ProductoId: pYerba, Sku: "SKU-007", Nombre: "Yerba mate 1 kg", Cantidad: 15, StockMinimo: 3,
		ActualizadoEn: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC),
	})
	var dif struct {
		Items []struct {
			Nombre         string `json:"nombre"`
			CantidadCorte  int64  `json:"cantidad_corte"`
			CantidadActual int64  `json:"cantidad_actual"`
			Diferencia     int64  `json:"diferencia"`
			Estado         string `json:"estado"`
		} `json:"items"`
		VariacionUnidades int64 `json:"variacion_unidades"`
	}
	e.Pedir("contador", "GET", "/api/cortes-inventario/"+idCorte+"/diferencias", nil).JSON(&dif)
	r.Linea("| producto | en el corte | actual | diferencia | estado |")
	r.Linea("|---|---|---|---|---|")
	for _, d := range dif.Items {
		r.Linea("| %s | %d | %d | %+d | %s |", d.Nombre, d.CantidadCorte, d.CantidadActual, d.Diferencia, d.Estado)
	}
	r.Linea("")
	r.Linea("- variación total: %+d unidades", dif.VariacionUnidades)

	// 10. Reportes CSV ----------------------------------------------------------------------
	r.Seccion("10. Reportes CSV")
	sol := map[string]any{"tipo": "detalle-ventas", "filtros_ventas": map[string]string{"desde": "2026-11-01", "hasta": "2026-11-03"}}
	res = e.Pedir("contador", "POST", "/api/reportes", sol, conEncabezado("Idempotency-Key", "reporte-1"))
	var rep struct {
		ID            string `json:"id"`
		Filas         int    `json:"filas"`
		NombreArchivo string `json:"nombre_archivo"`
		URLDescarga   string `json:"url_descarga"`
	}
	res.JSON(&rep)
	res2 := e.Pedir("contador", "POST", "/api/reportes", sol, conEncabezado("Idempotency-Key", "reporte-1"))
	var rep2 struct{ ID string }
	res2.JSON(&rep2)
	r.Linea("- detalle-ventas: %d, %d filas, archivo %s", res.Estado, rep.Filas, rep.NombreArchivo)
	r.Linea("- reintento con la misma clave: %d, mismo reporte: %s", res2.Estado, siNo(rep.ID == rep2.ID))
	arch := e.Pedir("contador", "GET", rep.URLDescarga, nil)
	r.Linea("- descarga: %d, %s, BOM UTF-8: %s", arch.Estado, arch.Encabezado.Get("Content-Type"),
		siNo(strings.HasPrefix(string(arch.Cuerpo), "\xEF\xBB\xBF")))
	r.Linea("")
	r.Linea("```csv")
	r.Linea("%s", strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(string(arch.Cuerpo), "\xEF\xBB\xBF"), "\r\n", "\n")))
	r.Linea("```")
	res = e.Pedir("contador", "POST", "/api/reportes", map[string]any{
		"tipo": "inventario", "filtros_inventario": map[string]any{"solo_bajo_stock": true},
	})
	res.JSON(&rep)
	arch = e.Pedir("contador", "GET", rep.URLDescarga, nil)
	r.Linea("")
	r.Linea("- inventario bajo stock: %d, %d filas", res.Estado, rep.Filas)
	r.Linea("")
	r.Linea("```csv")
	r.Linea("%s", strings.TrimSpace(strings.ReplaceAll(strings.TrimPrefix(string(arch.Cuerpo), "\xEF\xBB\xBF"), "\r\n", "\n")))
	r.Linea("```")
	var lista struct{ Total int }
	e.Pedir("contador", "GET", "/api/reportes?tipo=detalle-ventas", nil).JSON(&lista)
	r.Linea("")
	r.Linea("- reportes detalle-ventas guardados: %d", lista.Total)

	// 11. Filtros guardados concurrentes -----------------------------------------------
	r.Seccion("11. Filtros guardados")
	var est [2]int
	for i, nombre := range []string{"Mis anuladas", "mis ANULADAS"} {
		wg.Go(func() {
			est[i] = e.Pedir("contador", "POST", "/api/filtros-guardados", map[string]any{
				"nombre": nombre, "tipo": "ventas", "ventas": map[string]string{"estado": "anulada"},
			}).Estado
		})
	}
	wg.Wait()
	r.Linea("- dos creaciones simultáneas del mismo nombre: %d creada, %d en conflicto", contar(est[:], 201), contar(est[:], 409))
	var fs struct {
		Items []struct {
			ID     string `json:"id"`
			Nombre string `json:"nombre"`
		} `json:"items"`
	}
	e.Pedir("contador", "GET", "/api/filtros-guardados", nil).JSON(&fs)
	r.Linea("- filtros del contador: %d", len(fs.Items))
	idFiltro := fs.Items[0].ID
	var modificado struct {
		Nombre        string            `json:"nombre"`
		Ventas        map[string]string `json:"ventas"`
		ActualizadoEn string            `json:"actualizado_en"`
	}
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{
		"nombre": "  Anuladas en efectivo ", "ventas": map[string]string{"estado": "anulada", "medio_pago": "efectivo"},
	})
	res.JSON(&modificado)
	r.Linea("- el dueño lo modifica: %d, nombre %q, medio_pago %q, con actualizado_en: %s",
		res.Estado, modificado.Nombre, modificado.Ventas["medio_pago"], siNo(modificado.ActualizadoEn != ""))
	var nombreEnBase string
	var actualizadoEnBase bool
	_ = e.DB.QueryRow(ctx, "SELECT nombre, actualizado_en IS NOT NULL FROM filtros_guardados WHERE id = $1",
		idFiltro).Scan(&nombreEnBase, &actualizadoEnBase)
	r.Linea("- en PostgreSQL: nombre %q, actualizado_en registrado: %s", nombreEnBase, siNo(actualizadoEnBase))
	e.Pedir("contador", "POST", "/api/filtros-guardados", map[string]any{
		"nombre": "Contado", "tipo": "ventas", "ventas": map[string]string{"medio_pago": "efectivo"},
	})
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{"nombre": "CONTADO"})
	r.Linea("- renombrarlo con el nombre de otro filtro suyo: %d %q", res.Estado, res.Detalle())
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{
		"inventario": map[string]bool{"solo_sin_stock": true},
	})
	r.Linea("- enviar filtros de inventario a un filtro de ventas: %d %q", res.Estado, res.Detalle())
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{})
	r.Linea("- modificar sin enviar campos: %d %q", res.Estado, res.Detalle())
	r.Linea("- otro usuario intenta modificarlo: %d",
		e.Pedir("vendedor", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{"nombre": "ajeno"}).Estado)
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{"nombre": "   "})
	r.Linea("- renombrarlo solo con espacios: %d %q", res.Estado, res.Detalle())
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{
		"ventas": map[string]string{}, "inventario": map[string]string{},
	})
	r.Linea("- enviar ventas e inventario a la vez: %d %q", res.Estado, res.Detalle())
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+idFiltro, map[string]any{
		"ventas": map[string]int{"monto_min": 5000, "monto_max": 1000},
	})
	r.Linea("- filtros de ventas inválidos (monto_max < monto_min): %d %q", res.Estado, res.Detalle())
	var filtroInv struct {
		ID string `json:"id"`
	}
	e.Pedir("contador", "POST", "/api/filtros-guardados", map[string]any{
		"nombre": "Sin stock", "tipo": "inventario", "inventario": map[string]bool{"solo_sin_stock": true},
	}).JSON(&filtroInv)
	var modInv struct {
		Inventario map[string]any `json:"inventario"`
	}
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+filtroInv.ID, map[string]any{
		"inventario": map[string]any{"solo_bajo_stock": true, "orden": "cantidad-asc"},
	})
	res.JSON(&modInv)
	r.Linea("- modificar un filtro de inventario: %d, orden %v, solo_bajo_stock %v",
		res.Estado, modInv.Inventario["orden"], modInv.Inventario["solo_bajo_stock"])
	res = e.Pedir("contador", "PATCH", "/api/filtros-guardados/"+filtroInv.ID, map[string]any{
		"ventas": map[string]string{"estado": "anulada"},
	})
	r.Linea("- enviar filtros de ventas a un filtro de inventario: %d %q", res.Estado, res.Detalle())
	r.Linea("- otro usuario intenta eliminarlo: %d", e.Pedir("vendedor", "DELETE", "/api/filtros-guardados/"+fs.Items[0].ID, nil).Estado)
	r.Linea("- el dueño lo elimina: %d", e.Pedir("contador", "DELETE", "/api/filtros-guardados/"+fs.Items[0].ID, nil).Estado)
	res = e.Pedir("vendedor", "POST", "/api/filtros-guardados", map[string]any{"nombre": "x", "tipo": "ventas"})
	r.Linea("- filtro de ventas sin el campo ventas: %d %q", res.Estado, res.Detalle())

	// 12. Servicios externos con problemas ------------------------------------------------
	r.Seccion("12. Servicios externos lentos o caídos")
	e.Mock.FijarRetraso(mockexternos.ServicioVentas, 3*time.Second)
	inicio := time.Now()
	res = e.Pedir("contador", "GET", "/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-03", nil)
	r.Linea("- Ventas no responde: %d %q, cortado antes de 1,5 s: %s", res.Estado, res.Detalle(), siNo(time.Since(inicio) < 1500*time.Millisecond))
	e.Mock.FijarRetraso(mockexternos.ServicioVentas, 0)
	e.Mock.FijarFallo(mockexternos.ServicioStock, http.StatusInternalServerError)
	res = e.Pedir("bodeguero", "GET", "/api/inventarios", nil)
	r.Linea("- Stock responde 500: %d %q", res.Estado, res.Detalle())
	res = e.Pedir("bodeguero", "POST", "/api/cortes-inventario", map[string]string{"nota": "con stock caído"})
	_ = e.DB.QueryRow(ctx, "SELECT count(*) FROM cortes_inventario").Scan(&cortes)
	r.Linea("- corte con Stock caído: %d, cortes en la base: %d (no se guardó nada a medias)", res.Estado, cortes)
	e.Mock.FijarFallo(mockexternos.ServicioStock, 0)
	r.Linea("- sin trazas internas en los errores: %s", siNo(!strings.Contains(string(res.Cuerpo), "dial") && !strings.Contains(string(res.Cuerpo), "SQL")))

	// 13. Auditoría --------------------------------------------------------------------------
	r.Seccion("13. Auditoría")
	filas, err := e.DB.Query(ctx, "SELECT entidad, accion, usuario_id, count(*) FROM auditoria GROUP BY 1, 2, 3 ORDER BY 1, 2, 3")
	if err != nil {
		t.Fatal(err)
	}
	r.Linea("| entidad | acción | usuario | registros |")
	r.Linea("|---|---|---|---|")
	for filas.Next() {
		var ent, acc, usr string
		var cant int
		if err := filas.Scan(&ent, &acc, &usr, &cant); err != nil {
			t.Fatal(err)
		}
		r.Linea("| %s | %s | %s | %d |", ent, acc, usr, cant)
	}
	filas.Close()

	compararGolden(t, "historial.golden.md", r.String())
}

func contar(xs []int, v int) int {
	n := 0
	for _, x := range xs {
		if x == v {
			n++
		}
	}
	return n
}

func compararGolden(t *testing.T, nombre, obtenido string) {
	t.Helper()
	ruta := filepath.Join("testdata", nombre)
	if *actualizar {
		if err := os.WriteFile(ruta, []byte(obtenido), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	esperado, err := os.ReadFile(ruta)
	if err != nil {
		t.Fatalf("leer golden (genérelo con -update): %v", err)
	}
	// Tolera CRLF si git en Windows convirtió los finales de línea del golden.
	if strings.ReplaceAll(string(esperado), "\r\n", "\n") != obtenido {
		t.Errorf("el informe no coincide con %s.\n--- obtenido ---\n%s", ruta, obtenido)
	}
}
