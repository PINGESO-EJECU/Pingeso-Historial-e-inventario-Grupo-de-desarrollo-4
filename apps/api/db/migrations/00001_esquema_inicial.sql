-- Datos propios del servicio de Historial e inventario.
-- Las ventas y existencias NO se guardan aquí: son de los Grupos 9 y 8 y se piden por API.

-- +goose Up
CREATE TABLE cortes_inventario (
    id                   uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    nota                 text        NOT NULL DEFAULT '',
    creado_por           text        NOT NULL,
    creado_en            timestamptz NOT NULL DEFAULT now(),
    total_productos      integer     NOT NULL CHECK (total_productos >= 0),
    total_unidades       bigint      NOT NULL,
    productos_sin_stock  integer     NOT NULL CHECK (productos_sin_stock >= 0),
    productos_bajo_stock integer     NOT NULL CHECK (productos_bajo_stock >= 0),
    clave_idempotencia   text,
    hash_solicitud       text        NOT NULL,
    CONSTRAINT cortes_inventario_clave_unica UNIQUE (creado_por, clave_idempotencia)
);

CREATE INDEX cortes_inventario_creado_en_idx ON cortes_inventario (creado_en DESC, id DESC);

CREATE TABLE cortes_inventario_items (
    corte_id     uuid   NOT NULL REFERENCES cortes_inventario (id) ON DELETE CASCADE,
    producto_id  uuid   NOT NULL,
    sku          text   NOT NULL,
    nombre       text   NOT NULL,
    cantidad     bigint NOT NULL,
    stock_minimo bigint NOT NULL,
    PRIMARY KEY (corte_id, producto_id)
);

CREATE TABLE reportes (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tipo               text        NOT NULL
        CHECK (tipo IN ('historial-ventas', 'detalle-ventas', 'resumen-ventas', 'inventario')),
    formato            text        NOT NULL DEFAULT 'csv' CHECK (formato IN ('csv')),
    filtros            jsonb       NOT NULL DEFAULT '{}',
    filas              integer     NOT NULL CHECK (filas >= 0),
    nombre_archivo     text        NOT NULL,
    contenido          bytea       NOT NULL,
    creado_por         text        NOT NULL,
    creado_en          timestamptz NOT NULL DEFAULT now(),
    clave_idempotencia text,
    hash_solicitud     text        NOT NULL,
    CONSTRAINT reportes_clave_unica UNIQUE (creado_por, clave_idempotencia)
);

CREATE INDEX reportes_creado_en_idx ON reportes (creado_en DESC, id DESC);

CREATE TABLE filtros_guardados (
    id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    usuario_id text        NOT NULL,
    nombre     text        NOT NULL CHECK (length(nombre) BETWEEN 1 AND 80),
    tipo       text        NOT NULL CHECK (tipo IN ('ventas', 'inventario')),
    filtros    jsonb       NOT NULL,
    creado_en  timestamptz NOT NULL DEFAULT now()
);

-- Un usuario no puede tener dos filtros del mismo tipo con el mismo nombre (sin distinguir mayúsculas).
CREATE UNIQUE INDEX filtros_guardados_nombre_unico
    ON filtros_guardados (usuario_id, tipo, lower(nombre));

-- Auditoría: quién, qué y cuándo (DAS §8).
CREATE TABLE auditoria (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    usuario_id text        NOT NULL,
    accion     text        NOT NULL,
    entidad    text        NOT NULL,
    entidad_id uuid        NOT NULL,
    detalle    jsonb       NOT NULL DEFAULT '{}',
    creado_en  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX auditoria_entidad_idx ON auditoria (entidad, entidad_id);

-- +goose Down
DROP TABLE auditoria;
DROP TABLE filtros_guardados;
DROP TABLE reportes;
DROP TABLE cortes_inventario_items;
DROP TABLE cortes_inventario;
