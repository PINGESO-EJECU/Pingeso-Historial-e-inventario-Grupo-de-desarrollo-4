# Probar el backend en Windows 10

Windows no trae `make`, así que en lugar del Makefile se usa `dev.ps1` (en la raíz del
proyecto). Funciona con Windows PowerShell 5.1, que viene con Windows 10, y con PowerShell 7.

## 1. Instalar (una sola vez)

| Programa                  | Dónde                                                            | Notas                                                                                 |
| ------------------------- | ---------------------------------------------------------------- | ------------------------------------------------------------------------------------- |
| Go 1.26.11                | https://go.dev/dl/ → `go1.26.11.windows-amd64.msi`               | Abrir una PowerShell **nueva** después de instalar y comprobar con `go version`       |
| PostgreSQL 17             | https://www.postgresql.org/download/windows/ (instalador de EDB) | Anotar la clave del usuario `postgres` y dejar el puerto 5432. pgAdmin viene incluido |
| Docker Desktop (opcional) | https://www.docker.com/products/docker-desktop/                  | Solo si se prefiere PostgreSQL en contenedor o correr las e2e con Testcontainers      |

No hace falta instalar gcc ni sqlc: el código generado ya viene incluido.

## 2. Preparar el proyecto

1. Descomprimir el zip, por ejemplo en `C:\proyectos\historial-inventario`. Conviene una carpeta
   fuera de OneDrive.
2. Abrir PowerShell en esa carpeta (en el Explorador: Shift + clic derecho → "Abrir la ventana
   de PowerShell aquí").
3. Permitir scripts **solo en esa ventana** (no cambia la configuración del equipo):

   ```powershell
   Set-ExecutionPolicy -Scope Process Bypass
   ```

   Repetirlo en cada ventana nueva de PowerShell que se abra.

4. Revisar el entorno:

   ```powershell
   .\dev.ps1 verificar
   ```

## 3. Base de datos

**Opción A: PostgreSQL instalado.** Pide la clave de `postgres` y crea el usuario y la base
`historial` (clave `historial`):

```powershell
.\dev.ps1 bd
```

Si prefieren pgAdmin: crear un _Login/Group Role_ `historial` con clave `historial` y permiso de
login, y una base `historial` cuyo dueño sea `historial`.

**Opción B: Docker.**

```powershell
docker run -d --name historial-db -p 5432:5432 -e POSTGRES_USER=historial -e POSTGRES_PASSWORD=historial -e POSTGRES_DB=historial postgres:17.11
```

## 4. Configurar y migrar

```powershell
Copy-Item .env.example .env
notepad .env
```

En `.env`, cambiar `replace-with-password` por `historial` y guardar. Luego:

```powershell
.\dev.ps1 migrar
```

La primera vez Go descarga dependencias y puede tardar unos minutos. Debe terminar con
`successfully migrated database to version: 1`.

## 5. Levantar los servicios

Hacen falta **dos ventanas** de PowerShell (recordar el `Set-ExecutionPolicy` en cada una).

Ventana 1, el mock de Ventas, Stock e Identidad (puerto 5149):

```powershell
.\dev.ps1 mock
```

Ventana 2, la API (puerto 5141):

```powershell
.\dev.ps1 api
```

Cada una queda corriendo; se detienen con Ctrl+C.

## 6. Probar

### Prueba automática de humo

En una tercera ventana:

```powershell
.\dev.ps1 probar
```

Recorre todos los endpoints (resumen, filtros, detalle, validaciones, inventario, cortes con
`Idempotency-Key`, reportes, filtros guardados, 401 y 403) y muestra `[OK]` o `[FALLO]` en cada
uno. También descarga un CSV de ejemplo en la carpeta del proyecto para abrirlo con Excel.
Para probar con otro perfil: `.\dev.ps1 probar -Perfil contador`.

### En el navegador

1. Abrir http://localhost:5149/dev/token?perfil=administrador. Deja la cookie de sesión.
   Perfiles disponibles: `administrador`, `contador`, `bodeguero`, `vendedor`, `sin-permisos`.
2. Abrir http://localhost:5141/api/docs para ver y ejecutar cada endpoint ("Try it"). La página
   de documentación carga sus estilos desde internet.

Los datos demo tienen ventas entre el 1 de octubre y el 20 de noviembre de 2026. Por ejemplo,
http://localhost:5141/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-20

### Con curl

En Windows PowerShell 5.1, `curl` es un alias de `Invoke-WebRequest`; hay que escribir `curl.exe`:

```powershell
$token = (Invoke-RestMethod "http://localhost:5149/dev/token?perfil=administrador").token
curl.exe -s -H "Authorization: Bearer $token" "http://localhost:5141/api/inventarios?solo_bajo_stock=true"
```

## 7. Pruebas e2e

Levantan el binario real con una base nueva por prueba y comparan el resultado con el golden.
No necesitan el mock ni la API corriendo.

Con PostgreSQL instalado (usar la clave de `postgres`; si tiene caracteres especiales como `@`
o `#`, escribirlos codificados, por ejemplo `%40` o `%23`):

```powershell
.\dev.ps1 test -BaseDatosPruebas "postgres://postgres:TU_CLAVE@localhost:5432/postgres?sslmode=disable"
```

Con Docker Desktop corriendo basta con `.\dev.ps1 test` (usa Testcontainers).

Deben terminar con `ok  historial-inventario/apps/api/e2e`.

## Problemas comunes

| Síntoma                                                      | Solución                                                                                                                 |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------ |
| "la ejecución de scripts está deshabilitada en este sistema" | `Set-ExecutionPolicy -Scope Process Bypass` en esa ventana                                                               |
| `go` no se reconoce                                          | Cerrar y abrir PowerShell tras instalar Go                                                                               |
| `password authentication failed for user "historial"`        | Revisar `DATABASE_URL` en `.env` y que exista el usuario (paso 3)                                                        |
| `connection refused` en el puerto 5432                       | PostgreSQL no está corriendo: Servicios de Windows → `postgresql-x64-17` → Iniciar                                       |
| `bind: Only one usage of each socket address`                | El puerto 5141 o 5149 está ocupado: cerrar la otra ventana o ver quién lo usa con `Get-NetTCPConnection -LocalPort 5141` |
| `.\dev.ps1 probar` dice que el mock o la API no responden    | Levantar las ventanas del paso 5                                                                                         |
| Tildes raras en la consola                                   | Es solo la consola: `[Console]::OutputEncoding = [Text.Encoding]::UTF8`                                                  |
| La primera ejecución tarda mucho                             | Go descarga y compila dependencias; el antivirus revisa el ejecutable. Las siguientes son rápidas                        |

## Diferencias con Linux/macOS

- `make cover` (cobertura para SonarQube) no aplica en Windows: el binario de prueba se detiene
  sin cierre ordenado y no alcanza a escribir la cobertura. Se generará en CI (Linux).
- `make test-tz` no aplica: Go en Windows ignora la variable `TZ`. La lógica de fechas no depende
  de la zona de la máquina, así que las e2e dan lo mismo en cualquier PC.
- Regenerar las queries con sqlc requiere Linux, WSL o Docker. Solo hace falta si se cambian
  `db/queries` o las migraciones.
