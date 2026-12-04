<#
.SYNOPSIS
  Tareas de desarrollo en Windows (equivalente al Makefile de apps/api).

.DESCRIPTION
  Compatible con Windows PowerShell 5.1 (Windows 10) y PowerShell 7.
  Uso (desde la carpeta del proyecto):

    powershell -ExecutionPolicy Bypass -File .\dev.ps1 <tarea> [opciones]

  Tareas:
    verificar   Revisa que Go, PostgreSQL y los puertos esten disponibles
    bd          Crea el usuario y la base "historial" en PostgreSQL local (pide la clave de postgres)
    migrar      Aplica las migraciones goose sobre DATABASE_URL (.env)
    mock        Levanta el mock de Ventas, Stock e Identidad en http://localhost:5149
    api         Levanta la API en http://localhost:5141 (docs: /api/docs)
    probar      Prueba de humo contra la API y el mock ya levantados
    test        Pruebas e2e (requiere -BaseDatosPruebas o Docker Desktop para Testcontainers)
    contrato    Regenera contracts/openapi.yaml, openapi-3.0.yaml y docs/api.html

  Opciones:
    -Perfil            Perfil del token para "probar" (por defecto administrador)
    -PostgresUsuario   Superusuario para "bd" (por defecto postgres)
    -BaseDatosPruebas  URL de PostgreSQL con permiso para crear bases, para "test"
#>
param(
    [Parameter(Position = 0)]
    [ValidateSet('ayuda', 'verificar', 'bd', 'migrar', 'mock', 'api', 'probar', 'test', 'contrato')]
    [string]$Tarea = 'ayuda',
    [string]$Perfil = 'administrador',
    [string]$PostgresUsuario = 'postgres',
    [string]$BaseDatosPruebas = ''
)

$ErrorActionPreference = 'Stop'
$Raiz = $PSScriptRoot
$Api = Join-Path $Raiz 'apps\api'
$Goose = 'github.com/pressly/goose/v3/cmd/goose@v3.24.1'
$UrlApi = 'http://localhost:5141'
$UrlMock = 'http://localhost:5149'

function Cargar-Env {
    $archivo = Join-Path $Raiz '.env'
    if (-not (Test-Path $archivo)) {
        throw 'No existe .env. Copie .env.example a .env y reemplace replace-with-password.'
    }
    foreach ($linea in Get-Content $archivo) {
        $l = $linea.Trim()
        if ($l -eq '' -or $l.StartsWith('#')) { continue }
        $i = $l.IndexOf('=')
        if ($i -lt 1) { continue }
        [Environment]::SetEnvironmentVariable($l.Substring(0, $i).Trim(), $l.Substring($i + 1).Trim(), 'Process')
    }
}

function Asegurar-Go {
    if (Get-Command go -ErrorAction SilentlyContinue) { return }
    # Go instalado pero la terminal se abrio antes de la instalacion: usar la ruta por defecto.
    foreach ($dir in @("$env:ProgramFiles\Go\bin", "$env:LOCALAPPDATA\Programs\Go\bin")) {
        if (Test-Path (Join-Path $dir 'go.exe')) {
            $env:Path = "$dir;$env:Path"
            Write-Host "Aviso: se agrego $dir al PATH de esta ventana. Reinicie la terminal o el editor para que quede permanente." -ForegroundColor Yellow
            return
        }
    }
    throw 'No se encontro Go. Instale go1.26.11.windows-amd64.msi desde https://go.dev/dl/ y luego cierre y vuelva a abrir la terminal (o Visual Studio / VS Code completo).'
}

function Ejecutar([string]$exe, [string[]]$argumentos) {
    if ($exe -eq 'go') { Asegurar-Go }
    & $exe @argumentos
    if ($LASTEXITCODE -ne 0) { throw "$exe termino con codigo $LASTEXITCODE" }
}

function Buscar-Psql {
    $cmd = Get-Command psql -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    $candidatos = Get-ChildItem 'C:\Program Files\PostgreSQL\*\bin\psql.exe' -ErrorAction SilentlyContinue |
        Sort-Object FullName -Descending
    if ($candidatos) { return $candidatos[0].FullName }
    return $null
}

function Puerto-Ocupado([int]$puerto) {
    $c = New-Object System.Net.Sockets.TcpClient
    try {
        $iar = $c.BeginConnect('127.0.0.1', $puerto, $null, $null)
        return ($iar.AsyncWaitHandle.WaitOne(300) -and $c.Connected)
    } catch { return $false } finally { $c.Close() }
}

# ---------- Cliente HTTP (mismo comportamiento en PowerShell 5.1 y 7) ----------

Add-Type -AssemblyName System.Net.Http
$script:cliente = New-Object System.Net.Http.HttpClient
$script:cliente.Timeout = [TimeSpan]::FromSeconds(30)

function Pedir {
    param([string]$Metodo, [string]$Url, [string]$Token = '', [string]$Cuerpo = '', [hashtable]$Encabezados = @{})
    $req = New-Object System.Net.Http.HttpRequestMessage ([System.Net.Http.HttpMethod]::new($Metodo)), $Url
    if ($Token) {
        $req.Headers.Authorization = New-Object System.Net.Http.Headers.AuthenticationHeaderValue 'Bearer', $Token
    }
    foreach ($k in $Encabezados.Keys) { [void]$req.Headers.TryAddWithoutValidation($k, [string]$Encabezados[$k]) }
    if ($Cuerpo) {
        $req.Content = New-Object System.Net.Http.StringContent $Cuerpo, ([System.Text.Encoding]::UTF8), 'application/json'
    }
    $res = $script:cliente.SendAsync($req).GetAwaiter().GetResult()
    $bytes = $res.Content.ReadAsByteArrayAsync().GetAwaiter().GetResult()
    $texto = [System.Text.Encoding]::UTF8.GetString($bytes)
    $json = $null
    $tipo = $res.Content.Headers.ContentType
    if ($tipo -and $tipo.MediaType -like '*json') { $json = $texto | ConvertFrom-Json }
    return [pscustomobject]@{ Estado = [int]$res.StatusCode; Texto = $texto; Json = $json; Bytes = $bytes; Respuesta = $res }
}

$script:fallas = 0
function Comprobar([string]$nombre, [bool]$ok, [string]$detalle = '') {
    if ($ok) {
        Write-Host "  [OK]    $nombre  $detalle" -ForegroundColor Green
    } else {
        Write-Host "  [FALLO] $nombre  $detalle" -ForegroundColor Red
        $script:fallas++
    }
}

# ---------- Tareas ----------

function Tarea-Verificar {
    Write-Host 'Go:' -NoNewline
    $go = Get-Command go -ErrorAction SilentlyContinue
    if ($go) { Write-Host " $(& go version)" } else { Write-Host ' NO ENCONTRADO (instale Go desde https://go.dev/dl/)' -ForegroundColor Red }
    $psql = Buscar-Psql
    if ($psql) { Write-Host "psql: $psql" } else { Write-Host 'psql: no encontrado (instale PostgreSQL o use Docker)' -ForegroundColor Yellow }
    Write-Host ('PostgreSQL en 5432: ' + $(if (Puerto-Ocupado 5432) { 'escuchando' } else { 'NO responde' }))
    Write-Host ('Mock en 5149:       ' + $(if (Puerto-Ocupado 5149) { 'escuchando' } else { 'libre' }))
    Write-Host ('API en 5141:        ' + $(if (Puerto-Ocupado 5141) { 'escuchando' } else { 'libre' }))
    $docker = Get-Command docker -ErrorAction SilentlyContinue
    Write-Host ('Docker:             ' + $(if ($docker) { 'instalado (Testcontainers disponible si Docker Desktop esta corriendo)' } else { 'no instalado (use -BaseDatosPruebas para las e2e)' }))
    Write-Host ('.env:               ' + $(if (Test-Path (Join-Path $Raiz '.env')) { 'existe' } else { 'FALTA: copie .env.example a .env' }))
}

function Tarea-Bd {
    $psql = Buscar-Psql
    if (-not $psql) { throw 'No se encontro psql.exe. Cree el usuario y la base con pgAdmin (ver README).' }
    Write-Host "Usando $psql (se pedira la clave del usuario $PostgresUsuario)"
    Ejecutar $psql @('-h', 'localhost', '-U', $PostgresUsuario, '-d', 'postgres',
        '-c', "CREATE ROLE historial LOGIN PASSWORD 'historial';",
        '-c', 'CREATE DATABASE historial OWNER historial;')
    Write-Host 'Listo. En .env use: DATABASE_URL=postgres://historial:historial@localhost:5432/historial?sslmode=disable'
}

function Tarea-Migrar {
    Cargar-Env
    Push-Location $Api
    try { Ejecutar 'go' @('run', $Goose, '-dir', 'db/migrations', 'postgres', $env:DATABASE_URL, 'up') }
    finally { Pop-Location }
}

function Tarea-Mock {
    Push-Location $Api
    try { Ejecutar 'go' @('run', './cmd/mock-externos') } finally { Pop-Location }
}

function Tarea-Api {
    Cargar-Env
    Push-Location $Api
    try { Ejecutar 'go' @('run', './cmd/api') } finally { Pop-Location }
}

function Tarea-Contrato {
    Push-Location $Api
    try {
        Ejecutar 'go' @('run', './cmd/api', 'openapi', (Join-Path $Raiz 'contracts\openapi.yaml'))
        Ejecutar 'go' @('run', './cmd/api', 'openapi-3.0', (Join-Path $Raiz 'contracts\openapi-3.0.yaml'))
        Ejecutar 'go' @('run', './cmd/api', 'openapi-html', (Join-Path $Raiz 'docs\api.html'))
    } finally { Pop-Location }
    Write-Host 'Contrato regenerado en contracts\ y docs\api.html'
}

function Tarea-Test {
    if ($BaseDatosPruebas) { $env:TEST_DATABASE_URL = $BaseDatosPruebas }
    if (-not $env:TEST_DATABASE_URL) {
        Write-Host 'Sin -BaseDatosPruebas: se usara Testcontainers (requiere Docker Desktop corriendo).' -ForegroundColor Yellow
    }
    Push-Location $Api
    try { Ejecutar 'go' @('test', '-count=1', '-v', './e2e/...') } finally { Pop-Location }
}

function Tarea-Probar {
    Write-Host "Prueba de humo contra $UrlApi (perfil $Perfil)`n"
    if (-not (Puerto-Ocupado 5149)) { throw 'El mock no responde en 5149. Ejecute en otra ventana: .\dev.ps1 mock' }
    if (-not (Puerto-Ocupado 5141)) { throw 'La API no responde en 5141. Ejecute en otra ventana: .\dev.ps1 api' }

    Write-Host 'Salud'
    $r = Pedir GET "$UrlApi/healthz"
    Comprobar '/healthz' ($r.Estado -eq 200)
    $r = Pedir GET "$UrlApi/readyz"
    Comprobar '/readyz (PostgreSQL)' ($r.Estado -eq 200) "estado $($r.Estado)"

    $token = (Pedir GET "$UrlMock/dev/token?perfil=$Perfil").Json.token
    $tokenVendedor = (Pedir GET "$UrlMock/dev/token?perfil=vendedor").Json.token

    Write-Host "`nHistorial de ventas (datos demo: 1-oct a 20-nov de 2026)"
    $r = Pedir GET "$UrlApi/api/historial-ventas/resumen?desde=2026-11-01&hasta=2026-11-30" $token
    Comprobar 'resumen de noviembre' ($r.Estado -eq 200) "emitidas $($r.Json.cantidad_emitidas) por `$$($r.Json.monto_emitido); anuladas $($r.Json.cantidad_anuladas); $($r.Json.por_dia.Count) dias"
    $r = Pedir GET "$UrlApi/api/historial-ventas?desde=2026-10-01&hasta=2026-11-30&estado=anulada&tamano=5" $token
    Comprobar 'filtro estado=anulada' ($r.Estado -eq 200 -and $r.Json.total -gt 0) "total $($r.Json.total)"
    if ($r.Json.items.Count -gt 0) {
        $id = $r.Json.items[0].id
        $d = Pedir GET "$UrlApi/api/historial-ventas/$id" $token
        Comprobar 'detalle de venta' ($d.Estado -eq 200 -and $d.Json.estado -eq 'anulada') "dia $($d.Json.dia), $($d.Json.detalle.Count) lineas"
    }
    $r = Pedir GET "$UrlApi/api/historial-ventas?desde=2026-11-10&hasta=2026-11-01" $token
    Comprobar 'hasta < desde da 422' ($r.Estado -eq 422) $r.Json.detail

    Write-Host "`nInventario restante"
    $r = Pedir GET "$UrlApi/api/inventarios?solo_bajo_stock=true" $token
    $nombres = ($r.Json.items | ForEach-Object { "$($_.nombre) ($($_.cantidad)/$($_.stock_minimo))" }) -join ', '
    Comprobar 'solo bajo stock' ($r.Estado -eq 200) $nombres

    Write-Host "`nCortes de inventario (Idempotency-Key)"
    $clave = [guid]::NewGuid().ToString()
    $c1 = Pedir POST "$UrlApi/api/cortes-inventario" $token '{"nota":"Prueba local"}' @{ 'Idempotency-Key' = $clave }
    $c2 = Pedir POST "$UrlApi/api/cortes-inventario" $token '{"nota":"Prueba local"}' @{ 'Idempotency-Key' = $clave }
    $c3 = Pedir POST "$UrlApi/api/cortes-inventario" $token '{"nota":"Otra nota"}' @{ 'Idempotency-Key' = $clave }
    Comprobar 'primer intento crea (201)' ($c1.Estado -eq 201) "$($c1.Json.resumen.total_productos) productos"
    Comprobar 'reintento devuelve el mismo (200)' ($c2.Estado -eq 200 -and $c2.Json.id -eq $c1.Json.id)
    Comprobar 'misma clave, otra nota (409)' ($c3.Estado -eq 409) $c3.Json.detail
    if ($c1.Estado -eq 201) {
        $d = Pedir GET "$UrlApi/api/cortes-inventario/$($c1.Json.id)/diferencias" $token
        Comprobar 'diferencias contra el stock actual' ($d.Estado -eq 200) "$($d.Json.items.Count) cambios"
    }

    Write-Host "`nReportes CSV"
    $sol = '{"tipo":"detalle-ventas","filtros_ventas":{"desde":"2026-11-01","hasta":"2026-11-07"}}'
    $r = Pedir POST "$UrlApi/api/reportes" $token $sol
    Comprobar 'generar detalle-ventas' ($r.Estado -eq 201) "$($r.Json.filas) filas"
    if ($r.Estado -eq 201) {
        $a = Pedir GET "$UrlApi$($r.Json.url_descarga)" $token
        $destino = Join-Path $Raiz $r.Json.nombre_archivo
        [System.IO.File]::WriteAllBytes($destino, $a.Bytes)
        Comprobar 'descargar CSV' ($a.Estado -eq 200) "guardado en $destino (abralo con Excel)"
    }

    Write-Host "`nFiltros guardados"
    $nombre = 'Anuladas ' + (Get-Random -Maximum 99999)
    $cuerpo = '{"nombre":"' + $nombre + '","tipo":"ventas","ventas":{"estado":"anulada"}}'
    $f1 = Pedir POST "$UrlApi/api/filtros-guardados" $token $cuerpo
    $cuerpoMayus = '{"nombre":"' + $nombre.ToUpper() + '","tipo":"ventas","ventas":{"estado":"anulada"}}'
    $f2 = Pedir POST "$UrlApi/api/filtros-guardados" $token $cuerpoMayus
    Comprobar 'crear filtro (201)' ($f1.Estado -eq 201)
    Comprobar 'mismo nombre en mayusculas (409)' ($f2.Estado -eq 409)
    if ($f1.Estado -eq 201) {
        $del = Pedir DELETE "$UrlApi/api/filtros-guardados/$($f1.Json.id)" $token
        Comprobar 'eliminar filtro (204)' ($del.Estado -eq 204)
    }

    Write-Host "`nSeguridad"
    $r = Pedir GET "$UrlApi/api/inventarios"
    Comprobar 'sin token (401)' ($r.Estado -eq 401)
    $r = Pedir GET "$UrlApi/api/inventarios" $tokenVendedor
    Comprobar 'vendedor sin inventario:consultar (403)' ($r.Estado -eq 403) $r.Json.detail

    Write-Host ''
    if ($script:fallas -eq 0) {
        Write-Host 'Todo OK.' -ForegroundColor Green
    } else {
        Write-Host "$($script:fallas) comprobacion(es) fallaron." -ForegroundColor Red
        exit 1
    }
}

switch ($Tarea) {
    'verificar' { Tarea-Verificar }
    'bd' { Tarea-Bd }
    'migrar' { Tarea-Migrar }
    'mock' { Tarea-Mock }
    'api' { Tarea-Api }
    'probar' { Tarea-Probar }
    'test' { Tarea-Test }
    'contrato' { Tarea-Contrato }
    default { Get-Help $MyInvocation.MyCommand.Path -Detailed }
}
