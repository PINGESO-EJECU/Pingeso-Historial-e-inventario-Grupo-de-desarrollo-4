# E2E: historial e inventario

## 1. Historial 2026-11-01..2026-11-03 (bordes de medianoche en hora de Chile)

- estado HTTP: 200
- ventas (más reciente primero): [V6, V5, V4, V3, V2, V1] (total 6)

| venta | día (Chile) | estado | medio | total | unidades |
|---|---|---|---|---|---|
| V6 | 2026-11-03 | emitida | credito | 4600 | 4 |
| V5 | 2026-11-03 | emitida | transferencia | 8070 | 3 |
| V4 | 2026-11-02 | anulada | efectivo | 14900 | 10 |
| V3 | 2026-11-02 | emitida | credito | 3000 | 3 |
| V2 | 2026-11-01 | emitida | debito | 8880 | 2 |
| V1 | 2026-11-01 | emitida | efectivo | 2980 | 2 |

## 2. Filtros combinados

- estado=anulada: [V4] (total 1)
- medio_pago=credito y monto_min=4000: [V6] (total 1)
- producto_id=arroz: [V5, V4, V1] (total 3)
- monto_max=3000: [V3, V1] (total 2)
- página 2 de tamaño 4: [V2, V1] (total 6)

## 3. Resumen 2026-11-01..2026-11-03

- emitidas: 5 por $27530 (ticket promedio $5506, 14 unidades)
- anuladas: 1 por $14900 (no suman al monto emitido)
- credito: 2 ventas, $7600
- debito: 1 ventas, $8880
- efectivo: 1 ventas, $2980
- transferencia: 1 ventas, $8070

| día | emitidas | monto | anuladas | monto anulado |
|---|---|---|---|---|
| 2026-11-01 | 2 | 11860 | 0 | 0 |
| 2026-11-02 | 1 | 3000 | 1 | 14900 |
| 2026-11-03 | 2 | 12670 | 0 | 0 |

## 4. Octubre completo: más de 200 ventas obliga a paginar contra Ventas

- llamadas a Ventas: 3
- emitidas: 442 por $532490; anuladas: 9 por $9000; días en el resumen: 31
- incluye V0 (31-oct 23:59:59 en Chile, 1-nov en UTC): sí

## 5. Detalle de venta y propagación de JWT y X-Request-Id

- V2: estado 200, día 2026-11-01, 2 unidades, 2 líneas
- Ventas recibió el mismo X-Request-Id: sí
- Ventas recibió el JWT del usuario: sí
- la respuesta devuelve el X-Request-Id: sí
- venta inexistente: 404 "venta no encontrada"

## 6. Validaciones (RFC 9457)

- hasta anterior a desde: 422 application/problem+json
- rango de 400 días: 422 application/problem+json
- tamaño 500: 422 application/problem+json
- estado desconocido: 422 application/problem+json
- producto_id no UUID: 422 application/problem+json
- fecha inválida: 422 application/problem+json

## 7. Inventario restante (236 productos: dos páginas contra Stock)

- total: 236 productos, 334 unidades, 1 sin stock, 3 bajo stock
- top 3 por cantidad:

| producto | cantidad | mínimo | bajo stock | sin stock |
|---|---|---|---|---|
| Arroz grado 1 kg | 50 | 10 | false | false |
| Té negro 100 bolsitas | 30 | 5 | false | false |
| Café instantáneo 170 g | 12 | 12 | true | false |

- solo bajo stock (3):

| producto | cantidad | mínimo | bajo stock | sin stock |
|---|---|---|---|---|
| Aceite maravilla 1 L | 5 | 10 | true | false |
| Café instantáneo 170 g | 12 | 12 | true | false |
| Leche entera 1 L | 0 | 12 | true | true |

- búsqueda "CAF" (sin distinguir mayúsculas): 1 resultado(s), Café instantáneo 170 g

## 8. Ocho cortes simultáneos con la misma Idempotency-Key

- respuestas 201: 1, respuestas 200: 7
- ids distintos devueltos: 1
- filas en la base: 1 corte(s), 236 items
- misma clave con otra nota: 409 "la Idempotency-Key ya se usó con una solicitud distinta"
- corte guardado: 236 productos, 334 unidades, 236 items

## 9. Diferencias entre el corte y el inventario actual

| producto | en el corte | actual | diferencia | estado |
|---|---|---|---|---|
| Arroz grado 1 kg | 50 | 45 | -5 | disminucion |
| Leche entera 1 L | 0 | 24 | +24 | aumento |
| Té negro 100 bolsitas | 30 | 0 | -30 | eliminado |
| Yerba mate 1 kg | 0 | 15 | +15 | nuevo |

- variación total: +4 unidades

## 10. Reportes CSV

- detalle-ventas: 201, 8 filas, archivo detalle-ventas_2026-11-01_2026-11-03.csv
- reintento con la misma clave: 200, mismo reporte: sí
- descarga: 200, text/csv; charset=utf-8, BOM UTF-8: sí

```csv
venta_id;fecha;hora;estado;medio_pago;producto_id;sku;nombre;cantidad;precio_unitario;subtotal
0000000b-0000-4000-8000-000000000001;2026-11-01;00:30:00;emitida;efectivo;0000000a-0000-4000-8000-000000000001;SKU-001;Arroz grado 1 kg;2;1490;2980
0000000b-0000-4000-8000-000000000002;2026-11-01;23:30:00;emitida;debito;0000000a-0000-4000-8000-000000000002;SKU-002;Aceite maravilla 1 L;1;2890;2890
0000000b-0000-4000-8000-000000000002;2026-11-01;23:30:00;emitida;debito;0000000a-0000-4000-8000-000000000005;SKU-005;Café instantáneo 170 g;1;5990;5990
0000000b-0000-4000-8000-000000000003;2026-11-02;00:00:00;emitida;credito;0000000a-0000-4000-8000-000000000004;'-SKU-004;"'=SUMA(1;2) Promo";3;1000;3000
0000000b-0000-4000-8000-000000000004;2026-11-02;12:00:00;anulada;efectivo;0000000a-0000-4000-8000-000000000001;SKU-001;Arroz grado 1 kg;10;1490;14900
0000000b-0000-4000-8000-000000000005;2026-11-03;17:00:00;emitida;transferencia;0000000a-0000-4000-8000-000000000006;SKU-006;Té negro 100 bolsitas;2;3290;6580
0000000b-0000-4000-8000-000000000005;2026-11-03;17:00:00;emitida;transferencia;0000000a-0000-4000-8000-000000000001;SKU-001;Arroz grado 1 kg;1;1490;1490
0000000b-0000-4000-8000-000000000006;2026-11-03;23:59:59;emitida;credito;0000000a-0000-4000-8000-000000000003;SKU-003;Leche entera 1 L;4;1150;4600
```

- inventario bajo stock: 201, 2 filas

```csv
producto_id;sku;nombre;cantidad;stock_minimo;bajo_stock;sin_stock
0000000a-0000-4000-8000-000000000002;SKU-002;Aceite maravilla 1 L;5;10;si;no
0000000a-0000-4000-8000-000000000005;SKU-005;Café instantáneo 170 g;12;12;si;no
```

- reportes detalle-ventas guardados: 1

## 11. Filtros guardados

- dos creaciones simultáneas del mismo nombre: 1 creada, 1 en conflicto
- filtros del contador: 1
- el dueño lo modifica: 200, nombre "Anuladas en efectivo", medio_pago "efectivo", con actualizado_en: sí
- en PostgreSQL: nombre "Anuladas en efectivo", actualizado_en registrado: sí
- renombrarlo con el nombre de otro filtro suyo: 409 "ya existe un filtro de ese tipo con ese nombre"
- enviar filtros de inventario a un filtro de ventas: 422 "el filtro es de tipo ventas: no acepta el campo inventario"
- modificar sin enviar campos: 422 "indique al menos uno de: nombre, ventas o inventario"
- otro usuario intenta modificarlo: 404
- renombrarlo solo con espacios: 422 "nombre debe tener entre 1 y 80 caracteres"
- enviar ventas e inventario a la vez: 422 "un filtro tiene un solo tipo: envíe ventas o inventario, no ambos"
- filtros de ventas inválidos (monto_max < monto_min): 422 "monto_max no puede ser menor que monto_min"
- modificar un filtro de inventario: 200, orden cantidad-asc, solo_bajo_stock true
- enviar filtros de ventas a un filtro de inventario: 422 "el filtro es de tipo inventario: no acepta el campo ventas"
- otro usuario intenta eliminarlo: 404
- el dueño lo elimina: 204
- filtro de ventas sin el campo ventas: 422 "un filtro de tipo ventas requiere el campo ventas"

## 12. Servicios externos lentos o caídos

- Ventas no responde: 504 "el servicio de ventas no respondió a tiempo", cortado antes de 1,5 s: sí
- Stock responde 500: 502 "el servicio de stock no está disponible"
- corte con Stock caído: 502, cortes en la base: 1 (no se guardó nada a medias)
- sin trazas internas en los errores: sí

## 13. Auditoría

| entidad | acción | usuario | registros |
|---|---|---|---|
| corte_inventario | crear | usuario-bodeguero | 1 |
| filtro_guardado | actualizar | usuario-contador | 2 |
| filtro_guardado | crear | usuario-contador | 3 |
| filtro_guardado | eliminar | usuario-contador | 1 |
| reporte | generar | usuario-contador | 2 |
