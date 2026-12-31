# historial-inventario — Grupo 4

Paquete de trabajo **Historial e inventario** de la LPS: historial de ventas con filtros,
resumen, inventario restante, cortes de inventario, reportes CSV y filtros guardados.

Depende de **Stock (Grupo 8)** y **Registro de venta (Grupo 9)**, usa **Productos (Grupo 3)**
para completar `sku`/`nombre` del inventario y valida la sesión con el JWKS de **identidad (Grupo 6)**. Mientras esos servicios no existan se usan contratos
temporales (`contracts/externos/`) y un mock local. Ver
[docs/contratos-temporales.md](docs/contratos-temporales.md).

> Alcance actual: backend funcional, contenedores y pipeline de calidad y seguridad (ver
> [docs/pipeline.md](docs/pipeline.md)). El frontend (microcomponentes) queda para una etapa
> siguiente.
>
> Avance, pendientes y bloqueantes: [docs/linea-de-tiempo.md](docs/linea-de-tiempo.md).
> Notas de cada release: [docs/notas-de-version.md](docs/notas-de-version.md). Evidencia por
> criterio de la pauta: [docs/pipeline.md](docs/pipeline.md#evidencia-para-el-hito-2).

## Stack (versiones del DAS)

Go 1.26.12 · Huma v2.34.1 · pgx v5.10.0 · sqlc v1.29.0 · goose v3.24.1 · golang-jwt v5.3.1 ·
keyfunc v3.9.1 · oapi-codegen v2.8.2 · testcontainers-go v0.43.0 · PostgreSQL 17.

## Qué datos son nuestros

Cada dato tiene un solo dueño (DAS §2). Las **ventas** y las **existencias** se piden por API y
nunca se copian a nuestra base. Nuestra base guarda solo lo que crea este servicio:

| Tabla                                          | Contenido                                                            |
| ---------------------------------------------- | -------------------------------------------------------------------- |
| `cortes_inventario`, `cortes_inventario_items` | Fotos del inventario restante en un instante (para comparar después) |
| `reportes`                                     | Reportes CSV generados, con sus filtros efectivos                    |
| `filtros_guardados`                            | Filtros con nombre de cada usuario                                   |
| `auditoria`                                    | Quién, qué y cuándo de cada operación que cambia datos               |

## Endpoints

**¿Van a consumir este servicio?** Lean [docs/contrato-api.md](docs/contrato-api.md): cómo generar
el cliente, autenticación, convenciones, ejemplos y reglas de compatibilidad. La referencia
navegable está en [docs/api.html](docs/api.html) (se abre sin levantar el servicio).

Contrato (versión 0.2.0): [`contracts/openapi.yaml`](contracts/openapi.yaml) (3.1) y
`openapi-3.0.yaml`. Con el servicio corriendo en `API_ENV=dev`, también en
`http://localhost:5141/api/docs`.

| Método y ruta                                                                 | Permiso                                      | Descripción                                                                                                       |
| ----------------------------------------------------------------------------- | -------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `GET /api/historial-ventas`                                                   | `historial:consultar`                        | Historial filtrado y paginado (`desde`, `hasta`, `estado`, `medio_pago`, `producto_id`, `monto_min`, `monto_max`) |
| `GET /api/historial-ventas/resumen`                                           | `historial:consultar`                        | Totales por día y por medio de pago; las anuladas se informan aparte                                              |
| `GET /api/historial-ventas/{id}`                                              | `historial:consultar`                        | Detalle de una venta                                                                                              |
| `GET /api/inventarios`                                                        | `inventario:consultar`                       | Inventario restante (`busqueda`, `solo_bajo_stock`, `solo_sin_stock`, `orden`) con resumen                        |
| `POST /api/cortes-inventario`                                                 | `inventario:operar`                          | Guarda un corte. Acepta `Idempotency-Key`                                                                         |
| `GET /api/cortes-inventario[/{id}]`                                           | `inventario:consultar`                       | Lista cortes / corte con sus items                                                                                |
| `GET /api/cortes-inventario/{id}/diferencias`                                 | `inventario:consultar`                       | Compara el corte con el inventario actual                                                                         |
| `POST /api/reportes`                                                          | `reportes:operar` + permiso del tipo de dato | Genera un CSV (`historial-ventas`, `detalle-ventas`, `resumen-ventas`, `inventario`). Acepta `Idempotency-Key`    |
| `GET /api/reportes[/{id}]`                                                    | `reportes:operar`                            | Lista / metadatos                                                                                                 |
| `GET /api/reportes/{id}/archivo`                                              | `reportes:operar`                            | Descarga el CSV (`;`, UTF-8 con BOM)                                                                              |
| `POST/GET /api/filtros-guardados`, `PATCH/DELETE /api/filtros-guardados/{id}` | sesión                                       | Filtros del usuario actual                                                                                        |
| `GET /healthz`, `GET /readyz`                                                 | —                                            | Vivo / listo (con PostgreSQL)                                                                                     |

Las fechas de los filtros son días civiles en hora de Chile (`America/Santiago`), sin importar
el `TZ` del servidor. Los errores siguen RFC 9457 (`application/problem+json`).

## Ejecutar con Docker Compose

```bash
cp .env.example .env              # reemplazar replace-with-password
sh scripts/fijar-digests.sh       # una vez: fija postgres por digest
docker compose up -d --build      # postgres -> migrate -> backend (+ mock con COMPOSE_PROFILES=dev)
```

API en `http://localhost:5141` (docs en `/api/docs`) y mock en `http://localhost:5149`. Con
`API_ENV=dev` se obtiene un token en `http://localhost:5149/dev/token?perfil=administrador`.

## Ejecutar en local

> **Windows 10:** seguir [docs/guia-windows.md](docs/guia-windows.md) (usa `dev.ps1` en vez de `make`).

Requisitos: Go (cualquier versión ≥ 1.21: descarga sola la 1.26.12 por el `toolchain` de
`go.mod`), PostgreSQL 16 o 17 y `make`. sqlc solo se necesita para regenerar queries y requiere
un compilador C (gcc).

1. Crear la base (o usar Docker: `docker run -d --name historial-db -p 5432:5432 -e POSTGRES_USER=historial -e POSTGRES_PASSWORD=historial -e POSTGRES_DB=historial postgres:17.11`):

   ```bash
   psql -U postgres -c "CREATE ROLE historial LOGIN PASSWORD 'historial';" -c "CREATE DATABASE historial OWNER historial;"
   ```

2. Configurar y migrar:

   ```bash
   cp .env.example .env   # y reemplazar replace-with-password
   cd apps/api
   make migrate
   ```

3. En una terminal, el mock de Ventas, Stock e Identidad (puerto 5149):

   ```bash
   make mock
   ```

4. En otra terminal, la API (puerto 5141):

   ```bash
   make run
   ```

5. Probar con un token de desarrollo (perfiles: `administrador`, `contador`, `bodeguero`,
   `vendedor`, `sin-permisos`):

   ```bash
   TOKEN=$(curl -s "localhost:5149/dev/token?perfil=administrador" | sed -E 's/.*"token":"([^"]+)".*/\1/')
   curl -s -H "Authorization: Bearer $TOKEN" "localhost:5141/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-30"
   ```

   En el navegador basta con abrir `http://localhost:5149/dev/token?perfil=administrador`: deja
   la cookie `sesion`, que también se envía a `localhost:5141`, y después abrir `/api/docs`.

El mock trae 12 productos y 300 ventas entre el 1 de octubre y el 20 de noviembre de 2026.

## Pruebas

E2E es el mecanismo principal (DAS §9): levanta el **binario real** con una base PostgreSQL nueva
por prueba y los servicios externos simulados, y compara un informe determinista con
`apps/api/e2e/testdata/historial.golden.md`.

```bash
cd apps/api
TEST_DATABASE_URL="postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable" make test-e2e
```

Sin `TEST_DATABASE_URL` se usa Testcontainers (`postgres:17.11`, requiere Docker).

| Comando                                                | Qué hace                                                                |
| ------------------------------------------------------ | ----------------------------------------------------------------------- |
| `make test-e2e`                                        | Escenario golden + matriz de acceso por rol + tokens inválidos          |
| `make test-tz`                                         | Lo mismo con `TZ=America/Santiago`, `UTC` y `Pacific/Auckland`          |
| `make cover`                                           | e2e con binario `-cover`; deja `coverage.out` en la raíz para SonarQube |
| `go test ./e2e/ -run TestHistorialEInventario -update` | Regenera el golden (revisar el diff antes de commitear)                 |

Las fallas cubiertas y cómo se verifica cada una están en
[docs/modos-de-falla.md](docs/modos-de-falla.md).

## Calidad y seguridad

- **Pipeline:** GitHub Actions ([`.github/workflows/ci.yml`](.github/workflows/ci.yml)), en cada PR y en cada push a `main`.
- **Análisis de código y cobertura:** [SonarQube Cloud](https://sonarcloud.io/project/overview?id=proyecto-ingenieria-software-grupo4-2026_pingeso-historial).
- **Jobs, secretos y comandos locales:** [docs/pipeline.md](docs/pipeline.md).

## Código generado

| Comando                                  | Genera                                                         | Desde                            |
| ---------------------------------------- | -------------------------------------------------------------- | -------------------------------- |
| `make sqlc`                              | `internal/repository/` (no editar)                             | `db/queries/*.sql` + migraciones |
| `make externos`                          | `internal/externos/*/cliente.gen.go`                           | `contracts/externos/*.yaml`      |
| `make contrato` (o `.\dev.ps1 contrato`) | `contracts/openapi.yaml`, `openapi-3.0.yaml` y `docs/api.html` | Structs de `internal/api/`       |

## Estructura

```
apps/api/
├── cmd/api/                 # main: config, señales, `api openapi`
├── cmd/migrate/             # aplica las migraciones (imagen migrate): up, status, down
├── cmd/mock-externos/       # mock local de Ventas, Stock e Identidad (no se despliega)
├── internal/api/            # handlers Huma + structs del contrato + middlewares
├── internal/service/        # reglas de negocio (sin HTTP ni SQL)
├── internal/store/          # acceso a PostgreSQL
├── internal/repository/     # generado por sqlc
├── internal/externos/       # clientes generados + adaptadores a los puertos del service
├── internal/auth/           # validación JWT con JWKS
├── internal/config/         # variables de entorno
├── internal/mockexternos/   # datos y servidor simulados (dev y e2e)
├── db/migrations/           # goose
├── db/queries/              # SQL para sqlc
└── e2e/                     # e2e + testdata/*.golden.md
contracts/                   # openapi.yaml propio + externos/ temporales
docs/                        # modos de falla, contratos temporales, línea de tiempo
```
