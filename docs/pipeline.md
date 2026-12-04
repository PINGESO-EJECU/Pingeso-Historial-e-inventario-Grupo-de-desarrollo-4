# Pipeline, contenedores y seguridad (DAS §4, §6, §7)

Todo lo que el DAS marca como obligatorio lo verifica el pipeline. Este documento dice qué
archivo hace qué, qué hay que pedir o configurar fuera del repo y cómo reproducir los
controles en local antes de abrir el PR.

## Archivos

| Archivo                            | Para qué                                                                                  |
| ---------------------------------- | ----------------------------------------------------------------------------------------- |
| `.github/workflows/ci.yml`         | Jobs `calidad`, `seguridad`, `imagen`, `zonas-horarias` y `publicar`                      |
| `.github/dependabot.yml`           | PR de actualización de Go, npm, Actions y Docker                                          |
| `apps/api/Dockerfile`              | Imagen `api` (multi-stage, distroless, usuario no root, HEALTHCHECK)                      |
| `apps/api/Dockerfile.migrate`      | Imagen `migrate` (`cmd/migrate` + migraciones, distroless)                                |
| `apps/api/Dockerfile.mock`         | Mock de Ventas, Stock e Identidad. Solo desarrollo, no se publica                         |
| `docker-compose.yaml`              | postgres → migrate → backend; perfil `dev` agrega el mock                                 |
| `lefthook.yml`                     | Hooks pre-commit (formato, lint, gofmt, Gitleaks) y pre-push (tests)                      |
| `sonar-project.properties`         | Fuentes, exclusiones y ruta de cobertura para SonarQube                                   |
| `.trivyignore.yaml`                | Excepciones de Trivy (vacío; cada una con CVE, motivo y fecha)                            |
| `.gitleaksignore`                  | Falsos positivos de Gitleaks, uno por huella (commit:archivo:regla:línea) y con su motivo |
| `package.json`, `.npmrc`, `.nvmrc` | Herramientas del repo con versión exacta (lefthook, oxlint, prettier)                     |
| `.env.example`                     | Todas las variables, con valores `replace-with-*`                                         |
| `scripts/fijar-digests.sh`         | Fija por digest `postgres` (Hito 0)                                                       |

## Qué hay que configurar fuera del repo

1. **SonarQube** (lo crea el jefe de proyecto): proyecto con la clave de
   `sonar-project.properties`, y los secrets `SONAR_TOKEN` y `SONAR_HOST_URL` del repo. Definir
   "New Code" antes del primer análisis.
2. **Gitleaks**: al ser un repo de organización, `gitleaks-action` pide el secret
   `GITLEAKS_LICENSE`. Sin él, el job `seguridad` falla.
3. **Protección de `main`**: PR obligatorio, 1 aprobación y checks requeridos `calidad`,
   `seguridad`, `imagen` y, recomendado, `zonas-horarias`.
4. **Paquetes**: la publicación usa `GITHUB_TOKEN` con permiso `packages: write` (ya declarado en
   el job `publicar`).

## Primera vez en una máquina

```bash
pnpm install
pnpm exec lefthook install        # .npmrc tiene ignore-scripts=true: sin esto no hay hooks
cp .env.example .env              # y reemplazar replace-with-*
sh scripts/fijar-digests.sh       # una sola vez, con Docker: fija postgres por digest
docker compose up -d --build      # API en http://localhost:5141, mock en :5149
```

Instalar también [Gitleaks](https://github.com/gitleaks/gitleaks) v8.30.1 para el hook.

## Reproducir el pipeline en local

| Control              | Comando                                                                                                                                               |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| Lint, formato, build | `pnpm verify`                                                                                                                                         |
| Código generado      | `pnpm codegen && git diff --exit-code`                                                                                                                |
| e2e y cobertura      | `pnpm test:e2e:api` (deja `coverage.out`)                                                                                                             |
| Zonas horarias       | `make -C apps/api test-tz`                                                                                                                            |
| Vulnerabilidades Go  | `cd apps/api && go run golang.org/x/vuln/cmd/govulncheck@v1.9.0 ./...`                                                                                |
| Trivy (repo)         | `trivy fs --scanners vuln,misconfig,secret --severity HIGH,CRITICAL --ignore-unfixed .`                                                               |
| Trivy (imagen)       | `docker build -t api:local -f apps/api/Dockerfile . && trivy image --severity HIGH,CRITICAL --ignore-unfixed api:local`                               |
| SonarQube            | `sed -i 's#^historial-inventario/apps/api/#apps/api/#' coverage.out && sonar-scanner -Dsonar.host.url="$SONAR_HOST_URL" -Dsonar.token="$SONAR_TOKEN"` |

Usar siempre Trivy v0.76.1, nunca `latest`.

## Decisiones que conviene conocer

- **Go 1.26.11 en vez de 1.26.5.** Con la versión de la tabla del DAS, `govulncheck` reporta 19
  vulnerabilidades alcanzables: 17 de la biblioteca estándar (`net/http`, `crypto/tls`), corregidas
  entre 1.26.6 y 1.26.11, y 2 de `golang.org/x/text` v0.37.0 (corregidas en v0.41.0). Se subió el
  `toolchain` de `go.mod`, la imagen `golang` de los tres Dockerfiles y `golang.org/x/text`.
  Requiere la aprobación del jefe de proyecto y actualizar la tabla del DAS §3.
- **Imagen `migrate` sin `go install` ni alpine.** El DAS §4 pide instalar goose con
  `go install …@v3.24.1` sobre `alpine:3.23.7`. En el primer escaneo de imágenes, Trivy reportó
  7 HIGH en los paquetes de alpine (busybox, openssl) y 28 HIGH/CRITICAL en el binario de goose,
  que se compila con las dependencias del `go.mod` de goose (pgx 5.7.1, x/crypto 0.31, gRPC 1.62
  y drivers de otras bases). SonarQube marcó la misma línea (`docker:S8545`). Ahora
  `cmd/migrate` usa goose v3.24.1 como librería, se compila con el `go.sum` del servicio y la
  imagen es distroless, igual que la API. Los e2e migran cada base con ese mismo binario.
  Requiere la aprobación del jefe de proyecto (cambia el texto del DAS §4).
- **Trivy y govulncheck no reportan lo mismo.** govulncheck solo marca vulnerabilidades en código
  que el servicio realmente invoca; Trivy marca toda versión vulnerable que aparezca en `go.mod`,
  aunque sea una dependencia indirecta de las pruebas (Testcontainers). Por eso
  `golang.org/x/crypto` está en v0.55.0 (CVE-2026-56854 se corrige recién ahí, sobre la v0.54.0
  del DAS), `klauspost/compress` en v1.18.7 y `moby/go-archive` en v0.3.0.
- **Cobertura de código nuevo.** En un PR, SonarQube mide solo las líneas que cambian respecto de
  `main`. El gate por defecto de SonarQube Cloud ("Sonar way") exige 80 %, más que el 60 % del
  DAS. Por eso todo subcomando o rama nueva necesita su e2e (por ejemplo, `e2e/salud_test.go`
  ejecuta `historial healthcheck`).
- **Healthcheck sin shell.** La imagen es distroless, así que no hay `curl`. El binario trae el
  subcomando `historial healthcheck`, que consulta `/healthz`, y el `HEALTHCHECK` del Dockerfile
  lo invoca. Dockle (`--exit-level warn`) exige que exista un healthcheck.
- **Rutas de cobertura.** `go tool covdata textfmt` escribe rutas con el módulo
  (`historial-inventario/apps/api/...`). El CI las reescribe a `apps/api/...` para que SonarQube
  las asocie con los archivos; sin eso la cobertura sale 0 %.
- **Mock fuera de la cobertura.** `cmd/mock-externos` e `internal/mockexternos` se analizan, pero
  no se les exige cobertura porque no se despliegan.
- **Prettier no toca lo generado.** `.prettierignore` excluye `contracts/`, `internal/repository/`,
  los `*.gen.go` y el golden del e2e (se compara byte a byte).
- **Frontend pendiente.** El CI construye y escanea `web:ci` solo si existe
  `apps/web/Dockerfile`. Al agregar `apps/web`: `pnpm-workspace.yaml` con el catalog,
  `typecheck`/`test` en `lefthook.yml`, rutas del lcov y exclusiones en
  `sonar-project.properties`, y `prettier-plugin-tailwindcss` en la raíz.
- **Publicación.** `publicar` corre en cada push a `main`, reconstruye con las mismas bases
  fijadas por digest, sube a `ghcr.io/<org>/historial-inventario-{api,migrate}:<sha7>`, genera el
  SBOM CycloneDX y firma con Cosign (keyless). No bloquea el merge.

## Evidencia para el Hito 2

- Proyecto SonarQube con Quality Gate en verde (0 bugs y 0 vulnerabilidades nuevas, hotspots
  revisados, duplicación < 3 %, cobertura ≥ 60 % en código nuevo).
- Trivy sin hallazgos HIGH/CRITICAL con corrección, en repo e imágenes.
- Pipeline en verde con `calidad`, `seguridad` e `imagen` exigidos en `main`.
- Enlace al pipeline y al proyecto SonarQube en el README.
