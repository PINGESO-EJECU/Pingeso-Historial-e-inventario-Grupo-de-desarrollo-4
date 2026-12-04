# Contrato de la API — Historial e inventario (Grupo 4)

**Versión del contrato:** 0.2.0 · **Estado:** implementado y probado; sus propias dependencias
(Ventas, Stock e Identidad) todavía se simulan (ver [§8](#8-limitaciones-actuales)).

Esta guía es para los grupos que **consumen** este servicio. La fuente de verdad es el OpenAPI;
si esta guía y el OpenAPI difieren, manda el OpenAPI (y avísennos).

| Archivo                                                       | Para qué                                                                                                       |
| ------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------- |
| [`contracts/openapi.yaml`](../contracts/openapi.yaml)         | Contrato OpenAPI 3.1, generado desde el código. Es el que se copia                                             |
| [`contracts/openapi-3.0.yaml`](../contracts/openapi-3.0.yaml) | El mismo contrato en OpenAPI 3.0.3, para `oapi-codegen` (Go)                                                   |
| [`docs/api.html`](api.html)                                   | Referencia navegable: se abre con doble clic, sin levantar el servicio (necesita internet para cargar estilos) |
| Este documento                                                | Convenciones, autenticación, ejemplos y reglas de compatibilidad                                               |

---

## 1. Cómo consumirlo

Siguiendo el flujo API-first del DAS (§2):

### 1.1 Copiar el contrato

Copien `contracts/openapi.yaml` a su repo como `contracts/externos/historial-inventario.yaml`.
Para Go, copien `contracts/openapi-3.0.yaml`.

### 1.2 Generar el cliente

**Frontend (TypeScript)**, con las versiones del DAS:

```bash
pnpm exec openapi-typescript contracts/externos/historial-inventario.yaml -o src/componentes/<componente>/historial-inventario.gen.ts
```

```ts
// <componente>.api.ts — único lugar con fetch (DAS §3)
import createClient from "openapi-fetch"
import type { paths } from "./historial-inventario.gen"

export function crearApiHistorial(baseUrl: string) {
  // credentials: "include" envía la cookie de sesión
  return createClient<paths>({ baseUrl, credentials: "include" })
}

export async function resumenNoviembre(api: ReturnType<typeof crearApiHistorial>) {
  const { data, error } = await api.GET("/api/historial-ventas/resumen", {
    params: { query: { desde: "2026-11-01", hasta: "2026-11-30" } },
  })
  if (error) throw new Error(error.detail) // RFC 9457
  return data.monto_emitido
}

export async function crearCorte(
  api: ReturnType<typeof crearApiHistorial>,
  clave: string,
) {
  const { data, response } = await api.POST("/api/cortes-inventario", {
    params: { header: { "Idempotency-Key": clave } },
    body: { nota: "Cierre semanal" },
  })
  return { id: data?.id, repetido: response.status === 200 }
}
```

**Backend (Go):**

```bash
go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2 -generate types,client \
  -package historial -o internal/externos/historial/cliente.gen.go contracts/externos/historial-inventario.yaml
```

Nuestro adaptador de Ventas (`apps/api/internal/externos/ventas/adaptador.go`) sirve de ejemplo
de cómo envolver el cliente generado: timeout, reenvío del JWT y traducción de errores.

### 1.3 Trabajar sin nuestro servicio (mock)

```bash
pnpm exec prism mock -p 4010 contracts/externos/historial-inventario.yaml
```

Prism responde con los ejemplos del contrato, valida parámetros (422) y exige token (401; con
Prism cualquier valor sirve). Los **cuerpos de error** que devuelve Prism son genéricos; la API
real devuelve mensajes en español como los de [§3.6](#36-errores-rfc-9457).

Si prefieren el servicio real con datos de demostración, sigan el [README](../README.md)
(`make mock` + `make run`, o `dev.ps1` en Windows).

### 1.4 Configuración en su servicio

| Variable                   | Valor local             | Notas                               |
| -------------------------- | ----------------------- | ----------------------------------- |
| `HISTORIAL_INVENTARIO_URL` | `http://localhost:5141` | Convención `<SERVICIO>_URL` del DAS |

En cada llamada: reenviar el JWT del usuario y el `X-Request-Id`, y usar un timeout explícito
(5 s recomendado; los listados que agregan muchas ventas pueden tardar más que un GET simple).

---

## 2. Autenticación y permisos

Todos los endpoints `/api/*` requieren el JWT emitido por el servicio de identidad (Grupo 6):

- **Navegador:** cookie `sesion` (HttpOnly). Con `fetch`, usar `credentials: "include"`.
- **Servicio a servicio:** `Authorization: Bearer <jwt>`, reenviando el token del usuario.

El token debe traer el claim `permisos` (arreglo de strings). Permisos que declara este servicio:

| Permiso                | Habilita                                                                                                                                                            |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `historial:consultar`  | Historial, resumen y detalle de ventas; filtros guardados de ventas                                                                                                 |
| `inventario:consultar` | Inventario restante, cortes y diferencias; filtros guardados de inventario                                                                                          |
| `inventario:operar`    | Crear cortes de inventario                                                                                                                                          |
| `reportes:operar`      | Generar, listar y descargar reportes. Para **generar**, además se exige `historial:consultar` (reportes de ventas) o `inventario:consultar` (reporte de inventario) |

Sin token o con un token inválido o expirado: **401**. Con token válido sin el permiso: **403**.

---

## 3. Convenciones

### 3.1 Formato

JSON, nombres en español y `snake_case`. Las respuestas no incluyen campos extra (`$schema`, etc.).

### 3.2 Fechas

- **Filtros por día** (`desde`, `hasta`): formato `AAAA-MM-DD`, días civiles **en hora de Chile**,
  **ambos inclusive**. Una venta del 1-nov a las 23:30 en Chile pertenece al 1-nov, aunque en UTC
  ya sea el 2-nov.
- Por defecto: `hasta` = hoy y `desde` = 29 días antes (30 días). Rango máximo: 366 días.
- **Instantes** (`fecha`, `creado_en`, `actualizado_en`): RFC 3339 con el desfase de Chile, por
  ejemplo `2026-11-01T23:30:00-03:00`.

### 3.3 Montos

Enteros en **pesos chilenos**, sin decimales. En ventas, el total incluye IVA.

### 3.4 Identificadores

UUID en texto. Un id con formato inválido responde 422; uno válido que no existe, 404.

### 3.5 Paginación

Parámetros `pagina` (desde 1, por defecto 1) y `tamano` (1 a 200, por defecto 50). Las respuestas
paginadas traen `items`, `pagina`, `tamano` y `total` (total de elementos que cumplen el filtro).

### 3.6 Errores (RFC 9457)

Todo error responde `Content-Type: application/problem+json`:

```json
{
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "hasta no puede ser anterior a desde",
  "errors": [{ "message": "hasta no puede ser anterior a desde", "location": "hasta" }]
}
```

Los errores de validación de tipos indican el parámetro en `location`:

```json
{
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "validation failed",
  "errors": [
    { "message": "expected number <= 200", "location": "query.tamano", "value": 500 }
  ]
}
```

| Código | Significa                                                                      | Qué hacer                                                                |
| ------ | ------------------------------------------------------------------------------ | ------------------------------------------------------------------------ |
| 401    | Sin sesión o token inválido                                                    | Volver a iniciar sesión                                                  |
| 403    | El usuario no tiene el permiso                                                 | Mostrar "sin acceso"; no reintentar                                      |
| 404    | El recurso no existe (o es un filtro de otro usuario)                          | —                                                                        |
| 409    | `Idempotency-Key` reutilizada con otra solicitud, o filtro con nombre repetido | Corregir la solicitud                                                    |
| 422    | Parámetro o cuerpo inválido; `detail` y `errors` explican                      | Corregir la solicitud                                                    |
| 502    | Ventas o Stock respondieron con error                                          | Reintentar más tarde (con la **misma** `Idempotency-Key` si era un POST) |
| 504    | Ventas o Stock no respondieron a tiempo                                        | Igual que 502                                                            |
| 500    | Error interno (el detalle queda en nuestros logs con el `X-Request-Id`)        | Reportarnos el `X-Request-Id`                                            |

### 3.7 Idempotencia (`Idempotency-Key`)

`POST /api/cortes-inventario` y `POST /api/reportes` aceptan la cabecera `Idempotency-Key`
(hasta 128 caracteres). Recomendamos un UUID nuevo **por intento lógico**, reutilizado en los
reintentos:

| Situación                                 | Respuesta                                              |
| ----------------------------------------- | ------------------------------------------------------ |
| Primera vez con esa clave                 | **201**: crea el recurso                               |
| Misma clave y misma solicitud (reintento) | **200**: devuelve el recurso ya creado, sin duplicarlo |
| Misma clave con otra solicitud            | **409**                                                |

La clave es por usuario. Sin la cabecera, cada POST crea un recurso nuevo.

### 3.8 Trazabilidad

Si envían `X-Request-Id` (letras, números, `.`, `_`, `-`; hasta 128), lo usamos en nuestros logs y
en las llamadas a Ventas y Stock. Si no, generamos uno. Siempre vuelve en la respuesta.

### 3.9 CORS

Solo se permite el origen configurado en `FRONTEND_URL`, con credenciales. Lo recomendado es que
el frontend llame a través de su `spa-server` (mismo origen), como indica el DAS §4.

---

## 4. Endpoints

La referencia completa de campos está en [`docs/api.html`](api.html). Aquí va lo necesario para
usarlos y un ejemplo real de cada respuesta.

### 4.1 Historial de ventas · `historial:consultar`

#### `GET /api/historial-ventas`

Ventas filtradas, de la más reciente a la más antigua.

| Parámetro                | Tipo                                                   | Descripción                      |
| ------------------------ | ------------------------------------------------------ | -------------------------------- |
| `desde`, `hasta`         | fecha                                                  | Ver [§3.2](#32-fechas)           |
| `estado`                 | `emitida` \| `anulada`                                 |                                  |
| `medio_pago`             | `efectivo` \| `debito` \| `credito` \| `transferencia` |                                  |
| `producto_id`            | uuid                                                   | Ventas que incluyen ese producto |
| `monto_min`, `monto_max` | entero                                                 | Total en pesos; 0 = sin límite   |
| `pagina`, `tamano`       | entero                                                 | Ver [§3.5](#35-paginación)       |

Ejemplo de `?desde=2026-11-01&hasta=2026-11-03` (se muestra uno de los 6 items):

```json
{
  "rango": { "desde": "2026-11-01", "hasta": "2026-11-03" },
  "items": [
    {
      "id": "0000000b-0000-4000-8000-000000000002",
      "fecha": "2026-11-01T23:30:00-03:00",
      "dia": "2026-11-01",
      "estado": "emitida",
      "medio_pago": "debito",
      "total": 8880,
      "unidades": 2,
      "vendedor_id": "0000000c-0000-4000-8000-000000000001",
      "detalle": [
        {
          "producto_id": "0000000a-0000-4000-8000-000000000002",
          "sku": "SKU-002",
          "nombre": "Aceite maravilla 1 L",
          "cantidad": 1,
          "precio_unitario": 2890,
          "subtotal": 2890
        },
        {
          "producto_id": "0000000a-0000-4000-8000-000000000005",
          "sku": "SKU-005",
          "nombre": "Café instantáneo 170 g",
          "cantidad": 1,
          "precio_unitario": 5990,
          "subtotal": 5990
        }
      ]
    }
  ],
  "pagina": 1,
  "tamano": 50,
  "total": 6
}
```

`rango` informa el rango efectivamente aplicado (útil cuando no se envían fechas).

#### `GET /api/historial-ventas/resumen`

Mismos filtros que el listado, sin paginación. Las **anuladas se informan aparte** y no suman a
`monto_emitido`, `ticket_promedio` ni `unidades_vendidas`. `por_dia` trae **un elemento por cada
día del rango**, incluso sin ventas (listo para graficar).

```json
{
  "rango": { "desde": "2026-11-01", "hasta": "2026-11-03" },
  "cantidad_emitidas": 5,
  "monto_emitido": 27530,
  "cantidad_anuladas": 1,
  "monto_anulado": 14900,
  "ticket_promedio": 5506,
  "unidades_vendidas": 14,
  "por_medio_pago": [
    { "medio_pago": "credito", "cantidad": 2, "monto": 7600 },
    { "medio_pago": "debito", "cantidad": 1, "monto": 8880 },
    { "medio_pago": "efectivo", "cantidad": 1, "monto": 2980 },
    { "medio_pago": "transferencia", "cantidad": 1, "monto": 8070 }
  ],
  "por_dia": [
    {
      "dia": "2026-11-01",
      "cantidad_emitidas": 2,
      "monto_emitido": 11860,
      "cantidad_anuladas": 0,
      "monto_anulado": 0
    },
    {
      "dia": "2026-11-02",
      "cantidad_emitidas": 1,
      "monto_emitido": 3000,
      "cantidad_anuladas": 1,
      "monto_anulado": 14900
    },
    {
      "dia": "2026-11-03",
      "cantidad_emitidas": 2,
      "monto_emitido": 12670,
      "cantidad_anuladas": 0,
      "monto_anulado": 0
    }
  ]
}
```

#### `GET /api/historial-ventas/{id}`

Una venta con el mismo formato que los `items` del listado. 404 si no existe.

### 4.2 Inventario restante · `inventario:consultar`

#### `GET /api/inventarios`

| Parámetro          | Tipo                                                   | Descripción                                          |
| ------------------ | ------------------------------------------------------ | ---------------------------------------------------- |
| `busqueda`         | texto                                                  | Contenido en SKU o nombre, sin distinguir mayúsculas |
| `solo_bajo_stock`  | booleano                                               | `cantidad <= stock_minimo` (incluye sin stock)       |
| `solo_sin_stock`   | booleano                                               | `cantidad <= 0`                                      |
| `orden`            | `nombre` \| `sku` \| `cantidad-asc` \| `cantidad-desc` | Por defecto `nombre`                                 |
| `pagina`, `tamano` | entero                                                 |                                                      |

`resumen` se calcula sobre **todos** los productos que cumplen el filtro, no solo la página.
Ejemplo de `?solo_bajo_stock=true` (se muestra uno de los 3 items):

```json
{
  "items": [
    {
      "producto_id": "0000000a-0000-4000-8000-000000000002",
      "sku": "SKU-002",
      "nombre": "Aceite maravilla 1 L",
      "cantidad": 5,
      "stock_minimo": 10,
      "bajo_stock": true,
      "sin_stock": false,
      "actualizado_en": "2026-11-03T09:00:00-03:00"
    }
  ],
  "resumen": {
    "total_productos": 3,
    "total_unidades": 17,
    "productos_sin_stock": 1,
    "productos_bajo_stock": 3
  },
  "pagina": 1,
  "tamano": 50,
  "total": 3
}
```

### 4.3 Cortes de inventario

Un corte es una foto del inventario restante guardada por este servicio, para comparar después
(por ejemplo, cierre de semana o de mes).

| Método y ruta                                 | Permiso                | Respuesta                                                                                                 |
| --------------------------------------------- | ---------------------- | --------------------------------------------------------------------------------------------------------- |
| `POST /api/cortes-inventario`                 | `inventario:operar`    | 201/200 con el corte (sin items). Cuerpo opcional `{"nota": "..."}` (hasta 500). Acepta `Idempotency-Key` |
| `GET /api/cortes-inventario`                  | `inventario:consultar` | Lista paginada, del más reciente al más antiguo, sin items                                                |
| `GET /api/cortes-inventario/{id}`             | `inventario:consultar` | El corte con `items`                                                                                      |
| `GET /api/cortes-inventario/{id}/diferencias` | `inventario:consultar` | Comparación con el inventario actual                                                                      |

```json
{
  "id": "3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77",
  "nota": "Cierre semana 45",
  "creado_por": "usuario-bodeguero",
  "creado_en": "2026-11-04T18:00:00-03:00",
  "resumen": {
    "total_productos": 236,
    "total_unidades": 334,
    "productos_sin_stock": 1,
    "productos_bajo_stock": 3
  }
}
```

`diferencias` trae **solo los productos que cambiaron**, con `estado` igual a `aumento`,
`disminucion`, `nuevo` (no estaba en el corte) o `eliminado` (ya no está en Stock):

```json
{
  "corte": {
    "id": "3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77",
    "nota": "Cierre semana 45",
    "creado_por": "usuario-bodeguero",
    "creado_en": "2026-11-04T18:00:00-03:00",
    "resumen": {
      "total_productos": 236,
      "total_unidades": 334,
      "productos_sin_stock": 1,
      "productos_bajo_stock": 3
    }
  },
  "items": [
    {
      "producto_id": "0000000a-0000-4000-8000-000000000001",
      "sku": "SKU-001",
      "nombre": "Arroz grado 1 kg",
      "cantidad_corte": 50,
      "cantidad_actual": 45,
      "diferencia": -5,
      "estado": "disminucion"
    },
    {
      "producto_id": "0000000a-0000-4000-8000-000000000003",
      "sku": "SKU-003",
      "nombre": "Leche entera 1 L",
      "cantidad_corte": 0,
      "cantidad_actual": 24,
      "diferencia": 24,
      "estado": "aumento"
    },
    {
      "producto_id": "0000000a-0000-4000-8000-000000000006",
      "sku": "SKU-006",
      "nombre": "Té negro 100 bolsitas",
      "cantidad_corte": 30,
      "cantidad_actual": 0,
      "diferencia": -30,
      "estado": "eliminado"
    },
    {
      "producto_id": "0000000a-0000-4000-8000-000000000007",
      "sku": "SKU-007",
      "nombre": "Yerba mate 1 kg",
      "cantidad_corte": 0,
      "cantidad_actual": 15,
      "diferencia": 15,
      "estado": "nuevo"
    }
  ],
  "variacion_unidades": 4
}
```

### 4.4 Reportes · `reportes:operar`

| Método y ruta                    | Respuesta                                           |
| -------------------------------- | --------------------------------------------------- |
| `POST /api/reportes`             | 201/200 con los metadatos. Acepta `Idempotency-Key` |
| `GET /api/reportes?tipo=`        | Lista paginada (todos los usuarios)                 |
| `GET /api/reportes/{id}`         | Metadatos                                           |
| `GET /api/reportes/{id}/archivo` | El archivo CSV (`url_descarga` ya trae esta ruta)   |

Cuerpo de `POST /api/reportes`:

```json
{
  "tipo": "detalle-ventas",
  "filtros_ventas": { "desde": "2026-11-01", "hasta": "2026-11-03", "estado": "emitida" }
}
```

Para `tipo: "inventario"` se usa `filtros_inventario` (`busqueda`, `solo_bajo_stock`,
`solo_sin_stock`, `orden`). Los filtros son opcionales.

| `tipo`             | Una fila por                        | Columnas                                                                                         |
| ------------------ | ----------------------------------- | ------------------------------------------------------------------------------------------------ |
| `historial-ventas` | venta                               | `venta_id;fecha;hora;estado;medio_pago;unidades;total`                                           |
| `detalle-ventas`   | línea de venta                      | `venta_id;fecha;hora;estado;medio_pago;producto_id;sku;nombre;cantidad;precio_unitario;subtotal` |
| `resumen-ventas`   | día del rango, más una fila `TOTAL` | `fecha;ventas_emitidas;monto_emitido;ventas_anuladas;monto_anulado`                              |
| `inventario`       | producto                            | `producto_id;sku;nombre;cantidad;stock_minimo;bajo_stock;sin_stock` (`si`/`no`)                  |

Formato del archivo: separador `;`, UTF-8 con BOM y fin de línea CRLF (Excel en español lo abre
directo), fechas y horas en hora de Chile, ventas en orden cronológico. Los textos que empiezan
con `=`, `+`, `-` o `@` se anteponen con `'` para evitar inyección de fórmulas.
La descarga responde `Content-Type: text/csv; charset=utf-8` y
`Content-Disposition: attachment; filename="..."`.

Respuesta de `POST` y `GET /api/reportes/{id}`:

```json
{
  "id": "3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77",
  "tipo": "detalle-ventas",
  "formato": "csv",
  "filtros": { "ventas": { "desde": "2026-11-01", "hasta": "2026-11-03" } },
  "filas": 8,
  "nombre_archivo": "detalle-ventas_2026-11-01_2026-11-03.csv",
  "tamano_bytes": 1203,
  "creado_por": "usuario-contador",
  "creado_en": "2026-11-04T18:05:00-03:00",
  "url_descarga": "/api/reportes/3f1c9a52-7b0e-4c1d-9a8e-2b6f4d1e0a77/archivo"
}
```

`filtros` muestra los filtros **efectivamente aplicados** (con el rango ya resuelto), para que el
reporte se pueda reproducir.

### 4.5 Filtros guardados · requiere sesión

Cada usuario guarda y ve **solo sus propios** filtros.

| Método y ruta                        | Respuesta                                                                                                    |
| ------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| `POST /api/filtros-guardados`        | 201 con el filtro. Crear uno `ventas` exige `historial:consultar`; uno `inventario`, `inventario:consultar`  |
| `GET /api/filtros-guardados?tipo=`   | `{"items": [...]}` del usuario actual                                                                        |
| `PATCH /api/filtros-guardados/{id}`  | 200 con el filtro. Cambia `nombre` o los filtros (`ventas` o `inventario`, según su tipo); el tipo no cambia |
| `DELETE /api/filtros-guardados/{id}` | 204. Un filtro de otro usuario responde 404                                                                  |

```json
{ "nombre": "Mis anuladas", "tipo": "ventas", "ventas": { "estado": "anulada" } }
```

El nombre (1 a 80 caracteres) es único por usuario y tipo **sin distinguir mayúsculas**: crear
"MIS ANULADAS" después de "Mis anuladas" responde 409, y lo mismo al renombrar con `PATCH`. Los campos de `ventas` e `inventario` son
los mismos que los parámetros de los listados.

### 4.6 Salud (sin autenticación)

| Ruta           | Responde 200 si…                         |
| -------------- | ---------------------------------------- |
| `GET /healthz` | El proceso está vivo                     |
| `GET /readyz`  | Además, PostgreSQL responde (si no, 503) |

---

## 5. Versionado y compatibilidad

- La versión sigue SemVer y está en `info.version` del OpenAPI. Los microcomponentes que consuman
  este servicio deben declarar qué versión del contrato usan (DAS §3).
- **Compatible** (sube MINOR, por ejemplo 0.2.0): agregar endpoints, agregar campos a las
  respuestas, agregar parámetros opcionales. Sus clientes deben **ignorar campos desconocidos**.
- **Incompatible**: quitar o renombrar campos, cambiar tipos, volver obligatorio un parámetro,
  cambiar el significado de un valor. No se hace en `/api/...`: se publica `/api/v2/...`, se avisa
  a los consumidores y `v1` se mantiene hasta que todos migren. Cuando el pipeline esté activo,
  oasdiff bloqueará los cambios incompatibles contra `main` (DAS §2).
- Cada release incluirá el `openapi.yaml` de esa versión.

### Historial de cambios

| Versión | Fecha      | Cambios                                                                                                                             |
| ------- | ---------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| 0.1.0   | 2026-11-25 | Primera versión: historial, resumen y detalle de ventas; inventario restante; cortes y diferencias; reportes CSV; filtros guardados |
| 0.2.0   | 2026-12-03 | Nuevo `PATCH /api/filtros-guardados/{id}` y campo `actualizado_en` en los filtros guardados (cambio compatible)                     |

---

## 6. Ejemplos de flujos

**Pantalla de historial con totales.** Pedir `GET /api/historial-ventas` y
`GET /api/historial-ventas/resumen` con los **mismos** filtros: el listado pagina, el resumen da
los totales de todo el filtro.

**Exportar a Excel.** Generar una `Idempotency-Key`, hacer `POST /api/reportes` (reintentando con
la misma clave si falla la red) y luego descargar `url_descarga`.

**Cierre de inventario.** `POST /api/cortes-inventario` al cierre; más tarde,
`GET /api/cortes-inventario/{id}/diferencias` para ver qué cambió desde entonces.

---

## 7. Qué datos expone este servicio y de quién son

Este servicio **no es dueño** de las ventas ni de las existencias: las obtiene en cada consulta de
Ventas (Grupo 9) y Stock (Grupo 8). Para **modificar** ventas o stock hay que llamar a esos
servicios. Este servicio es dueño solo de los cortes, reportes, filtros guardados y su auditoría.

## 8. Limitaciones actuales

- Ventas, Stock e Identidad aún se simulan con contratos propuestos por nosotros
  ([contratos-temporales.md](contratos-temporales.md)). Cuando lleguen los reales, los campos que
  vienen de ellos (por ejemplo `sku`, `nombre` o `estado` de una venta) podrían ajustarse; si eso
  cambia este contrato, se avisará y se subirá la versión.
- Los perfiles y permisos son una propuesta hasta que el Grupo 6 publique los roles.
- La URL fuera del entorno local la definirá cada grupo cliente al desplegar.
- El paquete de microcomponentes (`@<org>/historial-inventario-ui`) aún no está publicado.

## 9. Contacto

Grupo 4 — Historial e inventario. Para dudas o cambios en el contrato, abrir un issue en nuestro
repositorio indicando la versión del contrato que usan. Responsable del contrato: _(completar)_.
