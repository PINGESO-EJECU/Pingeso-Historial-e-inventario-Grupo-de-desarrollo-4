# Notas de versión

Cada release incluye el `openapi.yaml` de esa versión, los SBOM de las imágenes y estas notas
(DAS §8). Las imágenes `api` y `migrate` se publican en GHCR desde el pipeline de `main`,
etiquetadas con el SHA corto del commit y firmadas con Cosign.

## v0.2.0 — Hito 2: lógica real y persistencia

Contrato API **0.2.0** (`contracts/openapi.yaml`), 16 operaciones.

### Incluye

- **Historial de ventas:** listado con filtros (fechas en hora de Chile, estado, medio de pago,
  producto y montos), resumen por día y por medio de pago, y detalle de una venta.
- **Inventario restante** con búsqueda, alertas de bajo stock y sin stock, y resumen.
- **Cortes de inventario:** se guardan en PostgreSQL con `Idempotency-Key` y se comparan con el
  inventario actual.
- **Reportes CSV** (historial, detalle, resumen e inventario) guardados en PostgreSQL, con
  `Idempotency-Key`.
- **Filtros guardados:** CRUD completo por usuario (crear, listar, modificar con `PATCH` y
  eliminar).
- **Persistencia:** base propia con migraciones goose (`00001_esquema_inicial`,
  `00002_filtros_actualizado_en`) aplicadas por la imagen `migrate`.
- **Auditoría:** cada operación que cambia datos (crear corte, generar reporte, crear, modificar y
  eliminar filtro) queda en la tabla `auditoria` dentro de la misma transacción.
- **Seguridad:** JWT validado contra `AUTH_JWKS_URL`, permiso por endpoint, matriz de roles
  probada en `e2e/acceso_test.go` y errores RFC 9457 sin detalles internos.
- **Pruebas:** e2e con el binario real contra PostgreSQL real, golden en `e2e/testdata/`, tres
  zonas horarias y casos concurrentes ([modos-de-falla.md](modos-de-falla.md)).
- **Pipeline:** calidad, seguridad (Gitleaks, govulncheck, Hadolint, Trivy), imágenes (Trivy y
  Dockle), SonarQube con Quality Gate, SBOM CycloneDX y firma Cosign
  ([linea-de-tiempo.md](linea-de-tiempo.md)).

### Limitaciones

- Ventas (Grupo 9), Stock (Grupo 8) e Identidad (Grupo 6) siguen simulados por el mock local con
  los contratos de `contracts/externos/`. La conexión con sus APIs reales queda para el Hito 3.
- Los perfiles de prueba (`administrador`, `contador`, `bodeguero`, `vendedor`, `sin-permisos`)
  son supuestos hasta integrar los roles reales de Identidad.

### Cambios respecto del DAS (pendientes de aprobación)

- Go 1.26.12 y `golang.org/x/crypto` v0.55.0, por hallazgos de govulncheck y Trivy.
- Imagen `migrate` con `cmd/migrate` sobre distroless, por hallazgos de Trivy en alpine.

### Cómo se publica

1. Con el pipeline de `main` en verde, crear el tag y la release `v0.2.0` sobre ese commit
   (GitHub → Releases → **Draft a new release**, o `gh release create v0.2.0 --target main`).
2. Copiar esta sección como descripción.
3. Adjuntar `contracts/openapi.yaml` y los SBOM (`sbom-api.cdx.json` y `sbom-migrate.cdx.json`),
   que se descargan del artifact `sbom-<sha>` de la corrida del job `publicar`.
