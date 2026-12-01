#!/bin/bash
# Prueba local de batch_run.sh con procesos simulados. No toca servidores.
# Uso: ./prueba.sh [directorio_de_trabajo]   (por defecto, uno temporal)
set -u
AQUI=$(cd "$(dirname "$0")" && pwd)
RUN="$AQUI/../batch_run.sh"
export BATCH_HOME=${1:-$(mktemp -d)}
export BATCH_TEXTFILE_DIR="$BATCH_HOME/textfile"
export PATH="$AQUI/bin:$PATH"
mkdir -p "$BATCH_TEXTFILE_DIR"
cd "$AQUI" || exit 1

titulo() { printf '\n\033[1m== %s ==\033[0m\n' "$1"; }

titulo "1. Ejecución correcta"
"$RUN" -p comercial -n car_cd2 -- ./car_cd2_demo.sh envio_ok.txt; echo "código: $?"

titulo "2. Falla un script hijo (archivo inexistente)"
"$RUN" -p comercial -n car_cd2 -- ./car_cd2_demo.sh envio_inexistente.txt; echo "código: $?"

titulo "3. Error de SQL con código 0 (como isql)"
"$RUN" -p comercial -n car_cd2 -- ./car_cd2_demo.sh envio_sqlerr.txt; echo "código: $?"

titulo "4. Límite de tiempo"
"$RUN" -p infocom -n proceso_largo -t 1 -- ./largo_demo.sh; echo "código: $?"

titulo "5. Bloqueo: dos ejecuciones a la vez"
"$RUN" -p infocom -n proceso_largo -l "$BATCH_HOME/largo.lock" -- ./largo_demo.sh > /dev/null &
sleep 0.5
"$RUN" -p infocom -n proceso_largo -l "$BATCH_HOME/largo.lock" -- ./largo_demo.sh; echo "código de la segunda: $?"
wait

titulo "6. Modo depuración (xtrace) con clave oculta"
"$RUN" -p comercial -n car_cd2 -x -- ./car_cd2_demo.sh envio_ok.txt > /dev/null; echo "código: $?"

titulo "Eventos de fin (lo que vería Grafana)"
python3 - "$BATCH_HOME/logs/ejecuciones.log" <<'PY'
import json, sys
for linea in open(sys.argv[1]):
    e = json.loads(linea)
    if e["evento"] == "inicio":
        continue
    print(f'{e["nombre"]:<14} {e["estado"]:<13} cod={e.get("codigo", "-")!s:<4} {e.get("duracion_s", "-")!s:>7}s  '
          f'origen={e.get("error_origen") or "-"}')
    if e.get("cadena"):
        print(f'{"":<14} cadena={e["cadena"]}')
    if e.get("error_sql"):
        print(f'{"":<14} sql={e["error_sql"]}')
PY

titulo "Rastro de la ejecución 2"
RUN2=$(python3 -c 'import json,sys; ev=[json.loads(l) for l in open(sys.argv[1])]; print([e for e in ev if e["evento"]=="fin"][1]["rastro"])' "$BATCH_HOME/logs/ejecuciones.log")
cat "$RUN2"

titulo "Extracto del xtrace de la ejecución 6"
grep -h -E 'isql|cp ' "$BATCH_HOME"/ejecuciones/*/*.xtrace | head -5

titulo "Métricas para Alloy"
grep -h -v '^#' "$BATCH_TEXTFILE_DIR"/*.prom

echo
echo "Archivos en: $BATCH_HOME"
