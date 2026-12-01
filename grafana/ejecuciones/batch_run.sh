#!/bin/bash
# =====================================================================
# batch_run.sh — Ejecuta un proceso batch y deja registro de la ejecución.
#
# No modifica el proceso: lo ejecuta tal cual y agrega alrededor
#   - un identificador de ejecución (run_id) que heredan los scripts hijos,
#   - eventos de inicio y fin en JSON (~/monitoreo/logs/ejecuciones.log),
#   - copia de la salida estándar y de error de la ejecución,
#   - rastro de errores por script y línea (vía BASH_ENV, sin editar scripts),
#   - bloqueo con flock (se libera solo si el proceso muere),
#   - límite de tiempo opcional,
#   - métricas para el directorio textfile de Alloy (opcional).
#
# Uso:
#   batch_run.sh [opciones] -- comando [argumentos...]
#
# Opciones:
#   -p, --proceso P     comercial | infocom | concursable | laboral | sii ...
#   -n, --nombre N      nombre del trabajo (por defecto, el nombre del comando)
#   -l, --lock ARCHIVO  no ejecuta si otra ejecución tiene el bloqueo
#   -t, --timeout SEG   corta la ejecución si dura más de SEG segundos
#   -x, --xtrace        traza línea a línea (set -x) de los scripts bash hijos
#
# Variables de entorno:
#   BATCH_HOME            raíz de los registros (por defecto ~/monitoreo)
#   BATCH_XTRACE=1        igual que --xtrace
#   BATCH_TEXTFILE_DIR    directorio textfile de Alloy (si no existe, no publica métricas)
#   BATCH_RETENCION_DIAS  días que se guardan salidas y rastros (por defecto 14)
#
# Código de salida: el mismo del comando (124 si se cortó por tiempo; 0 si se
# omitió porque otra ejecución tenía el bloqueo).
#
# Probado con bash 5.3. Usa solo funciones de bash 4.2+ (los servidores batch
# de Desa usan bash 4.4).
# =====================================================================

set -u

LIBDIR=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
BATCH_HOME=${BATCH_HOME:-$HOME/monitoreo}
RETENCION=${BATCH_RETENCION_DIAS:-14}

PROCESO="sin_proceso"
NOMBRE=""
LOCK=""
TIMEOUT=""
XTRACE=${BATCH_XTRACE:-0}

uso() { sed -n '2,/^# =====/p' "$0" | sed 's/^# \{0,1\}//'; exit 64; }

while [[ $# -gt 0 ]]; do
  case $1 in
    -p|--proceso) PROCESO=$2; shift 2 ;;
    -n|--nombre)  NOMBRE=$2; shift 2 ;;
    -l|--lock)    LOCK=$2; shift 2 ;;
    -t|--timeout) TIMEOUT=$2; shift 2 ;;
    -x|--xtrace)  XTRACE=1; shift ;;
    -h|--help)    uso ;;
    --)           shift; break ;;
    *)            break ;;
  esac
done
[[ $# -ge 1 ]] || uso
[[ -n $NOMBRE ]] || NOMBRE=$(basename "$1" .sh)

# --- utilidades ------------------------------------------------------

# Cadena JSON con escapes básicos.
json() {
  local s=$1
  s=${s//\\/\\\\}; s=${s//\"/\\\"}
  s=${s//$'\t'/\\t}; s=${s//$'\n'/\\n}; s=${s//$'\r'/\\r}
  printf '"%s"' "$s"
}

# Oculta claves en argumentos y comandos (-Pclave, PSW=..., PASSWORD=...).
ocultar() {
  sed -E 's/(^|[[:space:]])-P[^[:space:]]+/\1-P*****/g; s/(([A-Za-z_]*(PASS|PSW|PWD|CLAVE)[A-Za-z_]*)=)[^[:space:]]+/\1*****/Ig' <<<"$1"
}

ahora_iso() { date '+%Y-%m-%dT%H:%M:%S%z'; }
ahora_ns()  { date '+%s%N'; }

# --- identificador y archivos de la ejecución -------------------------

RUN_ID=$(cat /proc/sys/kernel/random/uuid 2>/dev/null || date '+%s%N')
DIA=$(date '+%Y%m%d')
DIR_RUN="$BATCH_HOME/ejecuciones/$DIA"
DIR_LOG="$BATCH_HOME/logs"
DIR_EST="$BATCH_HOME/estado"
mkdir -p "$DIR_RUN" "$DIR_LOG" "$DIR_EST"
chmod 750 "$BATCH_HOME/ejecuciones" "$DIR_RUN" 2>/dev/null

EVENTOS="$DIR_LOG/ejecuciones.log"
OUT="$DIR_RUN/$RUN_ID.out"
TRACE="$DIR_RUN/$RUN_ID.trace"
SALIDAS="$DIR_RUN/$RUN_ID.salidas"
XTRACE_FILE="$DIR_RUN/$RUN_ID.xtrace"

USUARIO_SO=$(id -un)
OPERADOR=${SUDO_USER:-$(logname 2>/dev/null || echo "$USUARIO_SO")}
HOST=$(hostname -s)
ARGS_TXT=$(ocultar "$*")

# Contexto que heredan los scripts hijos (los que son bash cargan batch_trace.sh).
export BATCH_PARENT_RUN_ID=${BATCH_RUN_ID:-}
export BATCH_RUN_ID=$RUN_ID BATCH_PROCESO=$PROCESO BATCH_NOMBRE=$NOMBRE
export BATCH_TRACE_FILE=$TRACE BATCH_SALIDAS_FILE=$SALIDAS
if [[ $XTRACE == 1 ]]; then export BATCH_XTRACE=1 BATCH_XTRACE_FILE=$XTRACE_FILE; else unset BATCH_XTRACE BATCH_XTRACE_FILE; fi
if [[ -n ${BASH_ENV:-} && ${BASH_ENV:-} != "$LIBDIR/batch_trace.sh" ]]; then export BATCH_PREV_BASH_ENV=$BASH_ENV; fi
export BASH_ENV="$LIBDIR/batch_trace.sh"

evento() {  # evento <tipo> [campos JSON adicionales, ya formateados]
  local extra=${2:-}
  printf '{"ts":%s,"evento":%s,"run_id":%s,"parent_run_id":%s,"proceso":%s,"nombre":%s,"host":%s,"usuario":%s,"operador":%s,"comando":%s%s}\n' \
    "$(json "$(ahora_iso)")" "$(json "$1")" "$(json "$RUN_ID")" "$(json "$BATCH_PARENT_RUN_ID")" \
    "$(json "$PROCESO")" "$(json "$NOMBRE")" "$(json "$HOST")" "$(json "$USUARIO_SO")" "$(json "$OPERADOR")" \
    "$(json "$ARGS_TXT")" "$extra" >> "$EVENTOS"
}

# --- métricas (textfile de Alloy) ------------------------------------

publicar_metricas() {  # publicar_metricas <estado> <codigo> <duracion_s>
  local dir=${BATCH_TEXTFILE_DIR:-}
  [[ -n $dir && -d $dir && -w $dir ]] || return 0
  local est="$DIR_EST/$PROCESO.$NOMBRE.state" prom="$dir/batch_job_${USUARIO_SO}_${PROCESO}_${NOMBRE}.prom"
  (
    flock -w 10 9 || exit 0
    local ok=0 error=0 timeout=0 omitido=0 ultimo_ok=0
    # shellcheck source=/dev/null
    [[ -r $est ]] && . "$est"
    case $1 in ok) ok=$((ok+1)); ultimo_ok=$(date +%s) ;; error) error=$((error+1)) ;;
               timeout) timeout=$((timeout+1)) ;; omitido_lock) omitido=$((omitido+1)) ;; esac
    printf 'ok=%d\nerror=%d\ntimeout=%d\nomitido=%d\nultimo_ok=%d\n' "$ok" "$error" "$timeout" "$omitido" "$ultimo_ok" > "$est"
    local L="usuario=\"$USUARIO_SO\",proceso=\"$PROCESO\",nombre=\"$NOMBRE\""
    {
      echo "# HELP batch_job_runs_total Ejecuciones registradas por batch_run.sh, por resultado"
      echo "# TYPE batch_job_runs_total counter"
      echo "batch_job_runs_total{$L,estado=\"ok\"} $ok"
      echo "batch_job_runs_total{$L,estado=\"error\"} $error"
      echo "batch_job_runs_total{$L,estado=\"timeout\"} $timeout"
      echo "batch_job_runs_total{$L,estado=\"omitido_lock\"} $omitido"
      echo "# HELP batch_job_last_run_timestamp_seconds Fin de la última ejecución"
      echo "# TYPE batch_job_last_run_timestamp_seconds gauge"
      echo "batch_job_last_run_timestamp_seconds{$L} $(date +%s)"
      echo "# HELP batch_job_last_success_timestamp_seconds Fin de la última ejecución correcta (0 = nunca)"
      echo "# TYPE batch_job_last_success_timestamp_seconds gauge"
      echo "batch_job_last_success_timestamp_seconds{$L} $ultimo_ok"
      echo "# HELP batch_job_last_exit_code Código de salida de la última ejecución"
      echo "# TYPE batch_job_last_exit_code gauge"
      echo "batch_job_last_exit_code{$L} $2"
      echo "# HELP batch_job_last_duration_seconds Duración de la última ejecución"
      echo "# TYPE batch_job_last_duration_seconds gauge"
      echo "batch_job_last_duration_seconds{$L} $3"
    } > "$prom.tmp" && mv -f "$prom.tmp" "$prom"
  ) 9>>"$est.lock"
}

# --- limpieza diaria de ejecuciones antiguas ---------------------------

marca="$BATCH_HOME/ejecuciones/.limpieza-$DIA"
if [[ ! -e $marca ]]; then
  touch "$marca"
  find "$BATCH_HOME/ejecuciones" -mindepth 1 -maxdepth 1 \( -type d -o -name '.limpieza-*' \) -mtime +"$RETENCION" -exec rm -rf {} + 2>/dev/null
fi

# --- bloqueo -----------------------------------------------------------

if [[ -n $LOCK ]]; then
  exec {LOCKFD}>>"$LOCK"
  if ! flock -n "$LOCKFD"; then
    evento omitido_lock ",\"estado\":\"omitido_lock\",\"lock\":$(json "$LOCK")"
    publicar_metricas omitido_lock 0 0
    exit 0
  fi
fi

# --- ejecución ---------------------------------------------------------

: > "$TRACE"; : > "$SALIDAS"
evento inicio ",\"pid\":$$,\"salida\":$(json "$OUT")"
T0=$(ahora_ns)

if [[ -n $TIMEOUT ]]; then
  timeout -k 30 "$TIMEOUT" "$@" 2>&1 | tee -a "$OUT"
else
  "$@" 2>&1 | tee -a "$OUT"
fi
RC=${PIPESTATUS[0]}

T1=$(ahora_ns)
DUR=$(awk -v a="$T0" -v b="$T1" 'BEGIN { printf "%.3f", (b - a) / 1e9 }')

# --- resultado -----------------------------------------------------------

ESTADO=ok; MOTIVO=""
if [[ -n $TIMEOUT && ( $RC == 124 || $RC == 137 ) ]]; then
  ESTADO=timeout; MOTIVO="superó ${TIMEOUT} s"
elif [[ $RC != 0 ]]; then
  ESTADO=error; MOTIVO="código de salida $RC"
fi

# isql devuelve 0 aunque falle una sentencia: se revisa la salida.
PATRON_SQL=${BATCH_PATRON_ERROR_SQL:-'Msg [0-9]+, Level (1[6-9]|2[0-9])|CT-LIBRARY error|\(SQR [0-9]+\)'}
ERROR_SQL=$(grep -m1 -E "$PATRON_SQL" "$OUT" 2>/dev/null)
if [[ -n $ERROR_SQL && $ESTADO == ok ]]; then
  ESTADO=error; MOTIVO="error de base de datos en la salida"
fi

# Origen probable: primer script que terminó con código distinto de 0.
ORIGEN=""; CADENA=""
if [[ -s $SALIDAS ]]; then
  IFS=$'\t' read -r s_script s_codigo s_linea s_comando < "$SALIDAS"
  ORIGEN="$s_script:$s_linea: $s_comando (código $s_codigo)"
  CADENA=$(awk -F'\t' '{ printf "%s%s(%s)", (NR > 1 ? " <- " : ""), $1, $2 }' "$SALIDAS")
fi

EXTRA=",\"estado\":$(json "$ESTADO"),\"codigo\":$RC,\"duracion_s\":$DUR,\"motivo\":$(json "$MOTIVO")"
EXTRA+=",\"error_origen\":$(json "$(ocultar "$ORIGEN")"),\"cadena\":$(json "$CADENA")"
EXTRA+=",\"error_sql\":$(json "$ERROR_SQL"),\"salida\":$(json "$OUT"),\"rastro\":$(json "$TRACE")"
[[ $XTRACE == 1 ]] && EXTRA+=",\"xtrace\":$(json "$XTRACE_FILE")"
evento fin "$EXTRA"

publicar_metricas "$ESTADO" "$RC" "$DUR"
exit "$RC"
