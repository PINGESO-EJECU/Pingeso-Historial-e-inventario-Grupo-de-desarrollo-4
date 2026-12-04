#!/bin/sh
# Fija por digest las imágenes que el DAS deja "para el Hito 0" (postgres; la imagen migrate
# ya no usa alpine, es distroless como la API).
# Requiere Docker con buildx. Es idempotente: si ya tienen digest, no cambia nada.
set -eu
cd "$(dirname "$0")/.."
for ref in postgres:17.11; do
  digest=$(docker buildx imagetools inspect "$ref" --format '{{json .Manifest.Digest}}' | tr -d '"')
  case "$digest" in
    sha256:????????????????????????????????????????????????????????????????) ;;
    *) echo "no se pudo resolver el digest de $ref" >&2; exit 1 ;;
  esac
  for archivo in docker-compose.yaml; do
    sed -i -E "s#(${ref})([[:space:]]|\$)#\1@${digest}\2#" "$archivo"
  done
  echo "$ref -> $digest"
done
