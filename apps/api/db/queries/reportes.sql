-- name: InsertarReporte :one
-- Si (creado_por, clave_idempotencia) ya existe no inserta y no devuelve filas.
INSERT INTO reportes (
    tipo, formato, filtros, filas, nombre_archivo, contenido,
    creado_por, clave_idempotencia, hash_solicitud
) VALUES (
    sqlc.arg(tipo), sqlc.arg(formato), sqlc.arg(filtros), sqlc.arg(filas), sqlc.arg(nombre_archivo),
    sqlc.arg(contenido), sqlc.arg(creado_por), sqlc.narg(clave_idempotencia), sqlc.arg(hash_solicitud)
)
ON CONFLICT ON CONSTRAINT reportes_clave_unica DO NOTHING
RETURNING id, tipo, formato, filtros, filas, nombre_archivo, length(contenido)::bigint AS tamano_bytes,
          creado_por, creado_en, hash_solicitud;

-- name: ObtenerReportePorClave :one
SELECT id, tipo, formato, filtros, filas, nombre_archivo, length(contenido)::bigint AS tamano_bytes,
       creado_por, creado_en, hash_solicitud
FROM reportes
WHERE creado_por = sqlc.arg(creado_por) AND clave_idempotencia = sqlc.arg(clave_idempotencia);

-- name: ObtenerReporte :one
SELECT id, tipo, formato, filtros, filas, nombre_archivo, length(contenido)::bigint AS tamano_bytes,
       creado_por, creado_en, hash_solicitud
FROM reportes
WHERE id = $1;

-- name: ObtenerContenidoReporte :one
SELECT nombre_archivo, contenido FROM reportes WHERE id = $1;

-- name: ListarReportes :many
SELECT id, tipo, formato, filtros, filas, nombre_archivo, length(contenido)::bigint AS tamano_bytes,
       creado_por, creado_en, hash_solicitud
FROM reportes
WHERE (sqlc.narg(tipo)::text IS NULL OR tipo = sqlc.narg(tipo)::text)
ORDER BY creado_en DESC, id DESC
LIMIT sqlc.arg(limite) OFFSET sqlc.arg(desplazamiento);

-- name: ContarReportes :one
SELECT count(*) FROM reportes
WHERE (sqlc.narg(tipo)::text IS NULL OR tipo = sqlc.narg(tipo)::text);
