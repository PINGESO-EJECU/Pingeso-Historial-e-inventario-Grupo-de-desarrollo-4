-- name: InsertarAuditoria :exec
INSERT INTO auditoria (usuario_id, accion, entidad, entidad_id, detalle)
VALUES (sqlc.arg(usuario_id), sqlc.arg(accion), sqlc.arg(entidad), sqlc.arg(entidad_id), sqlc.arg(detalle));
