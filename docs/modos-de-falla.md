# Modos de falla — Historial e inventario (Grupo 4)

Cada falla posible, qué la impide y cómo se verifica. Las verificaciones "e2e §N" corresponden
a las secciones de `apps/api/e2e/testdata/historial.golden.md`.

| # | Falla | Qué la impide | Cómo se verifica |
|---|---|---|---|
| 1 | Una venta hecha a las 23:30 en Chile (día siguiente en UTC) cae en el día equivocado | Los días se interpretan siempre en `America/Santiago` (`service.ZonaNegocio`, con `time/tzdata` embebido), sin depender del `TZ` de la máquina. Intervalo semiabierto `[00:00 desde, 00:00 hasta+1)` | e2e §1 y §4 (V0, V2, V3, V6, V7 en los bordes). `make test-tz` corre el e2e con `TZ=UTC` y `TZ=Pacific/Auckland` |
| 2 | Día sin medianoche por cambio de horario (Chile adelanta a las 24:00) | `time.Date` normaliza al primer instante válido del día; la aritmética de días se hace con fechas civiles en UTC | Revisión de `service/fechas.go` |
| 3 | Una venta anulada se suma al total vendido | El resumen separa `monto_emitido` y `monto_anulado`; las anuladas no suman a ticket ni a unidades | e2e §3 (V4 anulada, $14.900 fuera del total) |
| 4 | El historial muestra solo la primera página de Ventas | `traerVentas` recorre todas las páginas hasta `total` | e2e §4: 451 ventas, 3 llamadas a Ventas |
| 5 | Una venta aparece dos veces porque la página se desplazó mientras se paginaba | Deduplicación por `id` y descarte de ventas fuera del rango | Revisión de `service/historial.go` |
| 6 | Un rango enorme cuelga la request o agota la memoria | Rango máx. 366 días (422) y tope de 20.000 ventas / 50.000 productos por consulta (422 pidiendo acotar) | e2e §6 (rango de 400 días) |
| 7 | Ventas o Stock no responden y la request queda colgada | Timeout explícito por cliente (`EXTERNOS_TIMEOUT`, 5 s por defecto) → 504; error del otro servicio → 502 | e2e §12: Ventas con 3 s de retraso responde 504 en menos de 1,5 s (timeout de prueba 500 ms) |
| 8 | Un reintento crea dos cortes o dos reportes iguales | `Idempotency-Key` + restricción `UNIQUE (creado_por, clave_idempotencia)` + `INSERT … ON CONFLICT DO NOTHING` dentro de una transacción | e2e §8: 8 POST simultáneos → 1×201, 7×200, 1 fila. **Roto a propósito** (sin la restricción): 8 cortes, el e2e falla |
| 9 | La misma clave se reutiliza con otra solicitud y se devuelve un resultado que no corresponde | Se guarda el hash SHA-256 de la solicitud; si no coincide → 409 | e2e §8 (misma clave, otra nota → 409) |
| 10 | Un corte queda guardado a medias (cabecera sin items) | Cabecera, items (COPY) y auditoría en la misma transacción; si Stock falla, no se escribe nada | e2e §12: corte con Stock caído → 502 y la cantidad de cortes no cambia |
| 11 | Dos filtros con el mismo nombre ("Mis anuladas" / "mis ANULADAS") | Índice único `(usuario_id, tipo, lower(nombre))`; la violación se traduce a 409 | e2e §11: 2 creaciones simultáneas → 1×201, 1×409. **Roto a propósito** (índice no único): el e2e falla |
| 12 | Un usuario borra o ve filtros de otro | Toda consulta de filtros filtra por `usuario_id` del JWT; un filtro ajeno responde 404 (no revela que existe) | e2e §11 (otro usuario → 404) |
| 13 | Inyección de fórmulas al abrir el CSV en Excel (`=`, `+`, `-`, `@`) | Los textos que empiezan así se anteponen con `'` | e2e §10 (`'=SUMA(1;2) Promo`, `'-SKU-004`) |
| 14 | El CSV se ve con caracteres raros o en una sola columna en Excel en español | Separador `;`, BOM UTF-8 y CRLF | e2e §10 (BOM: sí) |
| 15 | Acceso sin sesión, con token falsificado, expirado o `alg: none` | JWT validado con el JWKS de identidad; solo EdDSA/RS256; `exp` y `sub` obligatorios | `TestTokensInvalidos` |
| 16 | Un rol accede a algo que no le corresponde | Cada operación declara su permiso (`Metadata["permiso"]`); los reportes y filtros exigen además el permiso del tipo de dato | `TestMatrizDeAcceso`. **Roto a propósito** (inventario sin permiso): el e2e falla |
| 17 | Se pierde la trazabilidad entre servicios | Se reenvían el JWT y el `X-Request-Id` en cada llamada a Ventas y Stock; el id vuelve en la respuesta y en los logs | e2e §5 |
| 18 | Un error expone SQL, rutas o trazas | Los errores no clasificados se registran en el log y se responden como `500 error interno` (RFC 9457) | e2e §12 |
| 19 | El servicio parte sin configuración y falla más tarde | `config.Cargar` valida todas las variables al arrancar y termina con la lista completa de faltantes | Arranque sin `.env` |
| 20 | `/readyz` responde 200 sin base de datos | `/readyz` hace `Ping` a PostgreSQL con timeout de 2 s | Detener PostgreSQL y consultar `/readyz` (503) |
| 21 | Los montos pierden precisión | Montos en pesos como enteros (`int64` / `bigint`), nunca `float` | Revisión de tipos |
| 22 | Un producto de Stock con `producto_id` inválido rompe el corte | Se valida al insertar; se responde 502 (dato inválido del otro servicio) y se hace rollback | Revisión de `store/cortes.go` |
