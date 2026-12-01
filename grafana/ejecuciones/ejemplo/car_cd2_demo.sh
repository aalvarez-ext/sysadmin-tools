#!/bin/bash
# Simula car_cd2.sh opción FBV: formatear, subir y validar un envío.
ENVIO=$1
DIR=$(dirname "$0")
echo "$(date '+%F %T') Inicio carga envío $ENVIO"
"$DIR/formatear_demo.sh" "$ENVIO" || { echo "Error al formatear"; exit 2; }
"$DIR/cd_bcp_demo.sh" "$ENVIO"    || { echo "Error al subir"; exit 3; }
"$DIR/validaprot_demo.sh" "$ENVIO" || { echo "Error al validar"; exit 4; }
echo "$(date '+%F %T') Fin carga envío $ENVIO"
