# Línea de tiempo — Historial e inventario (Grupo 4)

Cómo avanzó el servicio y qué se hizo con lo que reportaron el pipeline y los escáneres.
Las corridas del pipeline están en la pestaña **Actions** del repositorio:

- Corrida 1 (29-nov): <https://github.com/PINGESO-EJECU/Pingeso-Historial-e-inventario-Grupo-de-desarrollo-4/actions/runs/46325218959>
- Corrida 2 (03-dic): <https://github.com/PINGESO-EJECU/Pingeso-Historial-e-inventario-Grupo-de-desarrollo-4/actions/runs/47235369881>
- Corrida 3 (03-dic): <https://github.com/PINGESO-EJECU/Pingeso-Historial-e-inventario-Grupo-de-desarrollo-4/actions/runs/47251028128>
- Corrida 4 (03-dic): <https://github.com/PINGESO-EJECU/Pingeso-Historial-e-inventario-Grupo-de-desarrollo-4/actions/runs/47253043495>

## Hechos

| Fecha           | Qué pasó                                                                                                                                                                                                                                                                     | Qué hicimos con la información                                                                                                                                                                                                                                                               |
| --------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 22-nov          | Repositorio creado                                                                                                                                                                                                                                                           | —                                                                                                                                                                                                                                                                                            |
| 25-nov          | Backend con historial, inventario, cortes, reportes y filtros guardados; contrato OpenAPI; mock de Ventas, Stock e Identidad; e2e contra PostgreSQL con golden                                                                                                               | Contratos temporales (`contracts/externos/`) mientras los Grupos 6, 8 y 9 no publican los suyos                                                                                                                                                                                              |
| 29-nov          | PR #1: pipeline (CI), Docker y controles de seguridad. **Corrida 1:** `seguridad` falla en Gitleaks y `calidad` falla en el scan de SonarQube                                                                                                                                | Gitleaks indicó que un repo de organización necesita licencia; SonarQube, que faltaba el token. Las pruebas en tres zonas horarias pasaron                                                                                                                                                   |
| 29-nov a 03-dic | Se carga el secret `GITLEAKS_LICENSE`                                                                                                                                                                                                                                        | —                                                                                                                                                                                                                                                                                            |
| 03-dic          | Se configura SonarQube Cloud (organización, clave del proyecto y secrets). **Corrida 2:** Gitleaks pasa y el scan de SonarQube pasa                                                                                                                                          | Quedan dos fallas nuevas: el **Quality Gate** y **govulncheck**                                                                                                                                                                                                                              |
| 03-dic          | govulncheck reporta 19 vulnerabilidades alcanzables en Go 1.26.5 y `golang.org/x/text` v0.37.0                                                                                                                                                                               | Se sube Go a 1.26.11 y `x/text` a v0.41.0. Localmente, govulncheck pasa a "No vulnerabilities found"                                                                                                                                                                                         |
| 03-dic          | Análisis del Quality Gate: el código nuevo del PR (subcomando `healthcheck`) tenía ~5 % de cobertura, bajo el 60 % del DAS y el 80 % del gate por defecto                                                                                                                    | Nuevo e2e `salud_test.go` y pruebas de la nueva operación. Cobertura del código nuevo medida localmente: 88,9 %                                                                                                                                                                              |
| 03-dic          | Gitleaks sobre **todo** el historial (no solo el PR) encuentra 3 hallazgos en los e2e                                                                                                                                                                                        | Se revisaron uno a uno: un token de prueba con `alg: none` y dos valores de `Idempotency-Key`. Son falsos positivos y quedan registrados por huella en `.gitleaksignore`, con su motivo                                                                                                      |
| 03-dic          | Revisión del CRUD: había Create, Read y Delete, pero ninguna operación de Update                                                                                                                                                                                             | Nuevo `PATCH /api/filtros-guardados/{id}` con migración `00002`, auditoría y e2e (incluye 404, 409 y 422). Contrato 0.2.0; oasdiff confirma que el cambio es compatible                                                                                                                      |
| 03-dic          | **Corrida 3:** Gitleaks, govulncheck y Hadolint pasan. Fallan `calidad` y las zonas horarias porque el commit no incluyó los archivos nuevos (la migración `00002` entre ellos). Trivy llega a correr por primera vez y falla                                                | Se suben los archivos que faltaban. Trivy marca `golang.org/x/crypto` v0.51.0 (CRITICAL/HIGH), `klauspost/compress` v1.18.5 y `moby/go-archive` v0.2.0 (HIGH); govulncheck no los veía porque no son alcanzables desde el código. Se preparan v0.54.0 (la versión del DAS), v1.18.7 y v0.3.0 |
| 03-dic          | **Corrida 4:** con los archivos completos, el build, los e2e y las tres zonas horarias pasan. Trivy reporta 12 HIGH en `go.mod` (no se habían subido las versiones nuevas) y uno más, CVE-2026-56854, que exige `golang.org/x/crypto` 0.55.0. El Quality Gate sigue fallando | Se suben `golang.org/x/crypto` a v0.55.0 (sobre la v0.54.0 del DAS: requiere aprobación), `klauspost/compress` a v1.18.7 y `moby/go-archive` a v0.3.0. Se revisan en SonarQube Cloud las condiciones del gate que fallan                                                                     |

## En curso

- Volver a correr el pipeline del PR #1 con estos cambios y confirmar `calidad`, `seguridad` e
  `imagen` en verde.
- Primer escaneo de imágenes con Trivy y Dockle: el job `imagen` todavía no ha corrido, porque
  depende de que pasen `calidad` y `seguridad`.

## Bloqueantes

| Bloqueante                                                                | Depende de       |
| ------------------------------------------------------------------------- | ---------------- |
| Aprobar el cambio de Go 1.26.5 → 1.26.11 y actualizar la tabla del DAS §3 | Jefe de proyecto |
| Confirmar si se usa el proyecto SonarQube Cloud del grupo o uno del curso | Jefe de proyecto |
| Contratos reales de Identidad (roles y claims), Ventas y Stock            | Grupos 6, 9 y 8  |

## Siguientes pasos

1. Merge del PR #1 y protección de `main` con los checks requeridos.
2. Reemplazar los contratos temporales por los publicados por los Grupos 6, 8 y 9 y regenerar
   los clientes (`make externos`).
3. Frontend: microcomponentes en `apps/web` y su imagen (el pipeline ya la construye y escanea
   cuando exista `apps/web/Dockerfile`).
