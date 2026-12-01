#!/bin/bash
# Simula cd_bcp.sh: copia el archivo a la zona de carga.
ENVIO=$1
DESTINO=${TMPDIR:-/tmp}/carga_$$.dsk
cp "$(dirname "$0")/datos/$ENVIO" "$DESTINO"
if [ $? -ne 0 ]; then
  echo "No se pudo copiar el envío $ENVIO"
  exit 1
fi
echo "Subidos $(wc -l < "$DESTINO") registros"
rm -f "$DESTINO"
