# Contratos temporales y supuestos (para acordar con otros grupos)

Mientras los grupos de los que dependemos no publiquen su `contracts/openapi.yaml`, trabajamos
contra contratos propuestos por nosotros en `contracts/externos/`. Este documento resume **qué
necesitamos de cada grupo** para llevarlo a la reunión de integración.

Cuando llegue el contrato real:

1. Copiar el `openapi.yaml` del proveedor a `contracts/externos/<servicio>.yaml`.
   Si viene en OpenAPI 3.1 (Huma), usar la versión 3.0 que Huma sirve en `/api/openapi-3.0.yaml`
   (oapi-codegen v2.8.2 trabaja mejor con 3.0).
2. `cd apps/api && make externos` para regenerar el cliente.
3. Ajustar solo el adaptador (`internal/externos/<servicio>/adaptador.go`). La lógica de negocio
   (`internal/service`) no cambia porque depende de interfaces propias (`FuenteVentas`, `FuenteStock`).
4. Correr `make test-e2e` y actualizar `internal/mockexternos` si cambió la forma de los datos.

## Grupo 9 — Registro de venta (`contracts/externos/ventas.yaml`)

| Necesitamos                                 | Detalle                                                                                                                                                                      |
| ------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `GET /api/ventas?desde&hasta&pagina&tamano` | Intervalo semiabierto `[desde, hasta)` en RFC 3339, orden por fecha ascendente, `total` de ventas del intervalo, `tamano` hasta 200                                          |
| `GET /api/ventas/{id}`                      | 404 si no existe                                                                                                                                                             |
| Campos de venta                             | `id`, `fecha`, `estado` (`emitida`/`anulada`), `medio_pago`, `total` (pesos, `int64`), `vendedor_id`, `detalle[]`                                                            |
| Campos de línea                             | `producto_id`, `sku`, `nombre`, `cantidad`, `precio_unitario`, `subtotal` (copiados al momento de la venta, para que el historial no cambie si después se edita el producto) |
| Autenticación                               | Aceptar el JWT del usuario en `Authorization: Bearer` (lo reenviamos)                                                                                                        |

**Contrato real recibido (17-dic), pendiente de integrar en el Hito 3.** Diferencias con el
temporal:

- `GET /api/ventas` no filtra por fecha y pagina con `limite` (máximo 100) y `desplazamiento`;
  responde un arreglo sin `total`.
- Los estados son `confirmada` y `rechazada` (no hay `anulada`; las ventas se borran con `DELETE`).
- Las líneas vienen en `detalles` y no traen `sku`.
- Exige `ventas:consultar` y valida su audiencia en el JWT que reenviamos.

**Pregunta abierta:** la anulación es del Grupo 1. ¿El Grupo 1 actualiza el `estado` en Ventas
vía su API (lo que suponemos), o debemos consultar también al servicio de Boletas?

## Grupo 8 — Stock (`contracts/externos/stock.yaml`)

| Necesitamos                          | Detalle                                                                                            |
| ------------------------------------ | -------------------------------------------------------------------------------------------------- |
| `GET /api/existencias?pagina&tamano` | Existencia actual de cada producto, orden estable (por `producto_id`), `total`, `tamano` hasta 200 |
| Campos                               | `producto_id`, `sku`, `nombre`, `cantidad`, `stock_minimo`, `actualizado_en`                       |

**Contrato real integrado.** El cliente se genera desde `contracts/externos/stock.yaml`
(OpenAPI oficial de Stock):

- `GET /api/v1/existencias` con `limite` (1..100) y `desplazamiento`; responde `datos` y `total`.
- Cada existencia trae `producto_id`, `cantidad`, `version` y `actualizado_en`.
- `sku` y `nombre` se completan desde **Productos (Grupo 3)** con `GET /api/productos`
  (configurable con `PRODUCTOS_URL`).
- `stock_minimo` no está en el contrato actual de Stock: queda en `0` hasta que Stock lo exponga
  (su rama `feat/ubicaciones-minimo-saldo-negativo` lo agrega).
- Solo lista productos con al menos un movimiento.
- Exige audiencia `stock` y el permiso `stock:consultar` en el JWT que reenviamos.

## Grupo 6 — Base técnica / identidad (`contracts/externos/identidad.yaml`)

| Necesitamos | Detalle                                                                                 |
| ----------- | --------------------------------------------------------------------------------------- |
| JWKS        | URL pública (`AUTH_JWKS_URL`) con llaves EdDSA (Ed25519) o RS256 y `kid`                |
| Claims      | `sub`, `nombre`, `permisos` (arreglo de strings), `exp`                                 |
| Cookie      | Nombre de la cookie de sesión (suponemos `sesion`; configurable con `AUTH_COOKIE_NAME`) |
| Roles       | Que los roles reales otorguen estos permisos                                            |

Permisos que declara este servicio:

| Permiso                | Permite                                                                                                                         |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------- |
| `historial:consultar`  | Historial, resumen y detalle de ventas; filtros guardados de ventas; reportes de ventas (junto con `reportes:operar`)           |
| `inventario:consultar` | Inventario restante, cortes y diferencias; filtros guardados de inventario; reporte de inventario (junto con `reportes:operar`) |
| `inventario:operar`    | Crear cortes de inventario                                                                                                      |
| `reportes:operar`      | Generar, listar y descargar reportes                                                                                            |

Perfiles supuestos para pruebas (`internal/mockexternos/perfiles.go`):

| Perfil        | Permisos                                                         |
| ------------- | ---------------------------------------------------------------- |
| administrador | todos                                                            |
| contador      | `historial:consultar`, `inventario:consultar`, `reportes:operar` |
| bodeguero     | `inventario:consultar`, `inventario:operar`                      |
| vendedor      | `historial:consultar`                                            |

## Coordinación con el Grupo 7 (IVA y exportación a Excel)

Nuestros reportes se exportan en CSV (separador `;`, UTF-8 con BOM), que Excel abre directamente.
La exportación a `.xlsx` es del Grupo 7. Si necesitan nuestros datos, pueden consumir
`GET /api/historial-ventas` o `POST /api/reportes`.
