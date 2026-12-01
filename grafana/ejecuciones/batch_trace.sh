# =====================================================================
# batch_trace.sh — Rastro de errores para scripts bash ejecutados bajo
# batch_run.sh. No se ejecuta directamente: batch_run.sh lo exporta en
# BASH_ENV y bash lo carga al iniciar cada script hijo (#!/bin/bash).
#
# Por cada script registra, en el rastro de la ejecución (logfmt):
#   - evento=error_comando: script, línea, comando y código de cada comando
#     que falla fuera de un if/while/&&/|| (trap ERR),
#   - evento=fin_script: script y código de salida (trap EXIT).
# Los scripts que terminan con código distinto de 0 se anotan además en el
# archivo de salidas, que batch_run.sh usa para indicar el origen del error.
#
# Con BATCH_XTRACE=1 activa set -x hacia un archivo aparte, con script,
# línea y segundos desde el inicio del script, y claves ocultas.
#
# Límites:
#   - No aplica a scripts #!/bin/sh, ksh o SQR: bash en modo sh no lee BASH_ENV.
#   - Si un script define su propio trap ERR o EXIT, ese reemplaza a este.
# =====================================================================

# Respeta un BASH_ENV que existiera antes.
if [[ -n ${BATCH_PREV_BASH_ENV:-} && -r ${BATCH_PREV_BASH_ENV:-} ]]; then
  # shellcheck source=/dev/null
  . "$BATCH_PREV_BASH_ENV"
fi

# Solo dentro de una ejecución registrada.
if [[ -n ${BATCH_RUN_ID:-} && -n ${BATCH_TRACE_FILE:-} ]]; then

  __bt_ocultar='s/(^|[[:space:]])-P[^[:space:]]+/\1-P*****/g; s/(([A-Za-z_]*(PASS|PSW|PWD|CLAVE)[A-Za-z_]*)=)[^[:space:]]+/\1*****/Ig'
  __bt_script=${0##*/}
  __bt_ultimo_linea=""
  __bt_ultimo_cmd=""

  __bt_q() {  # valor logfmt entre comillas
    local s=$1
    s=${s//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\n'/ }; s=${s//$'\t'/ }
    printf '"%s"' "$s"
  }

  __bt_ts() { printf '%(%Y-%m-%dT%H:%M:%S)T' -1; }

  __bt_on_err() {
    local rc=$? linea=$1 cmd
    cmd=$(sed -E "$__bt_ocultar" <<<"$BASH_COMMAND")
    __bt_ultimo_linea=$linea
    __bt_ultimo_cmd=$cmd
    printf 'ts=%s run_id=%s evento=error_comando script=%s linea=%s codigo=%s pid=%s comando=%s\n' \
      "$(__bt_ts)" "$BATCH_RUN_ID" "$__bt_script" "$linea" "$rc" "$$" "$(__bt_q "$cmd")" >> "$BATCH_TRACE_FILE"
    return "$rc"
  }

  __bt_on_exit() {
    local rc=$?
    trap - ERR   # que este manejador no genere errores propios
    printf 'ts=%s run_id=%s evento=fin_script script=%s codigo=%s pid=%s segundos=%s\n' \
      "$(__bt_ts)" "$BATCH_RUN_ID" "$__bt_script" "$rc" "$$" "$SECONDS" >> "$BATCH_TRACE_FILE"
    if [[ $rc != 0 && -n ${BATCH_SALIDAS_FILE:-} ]]; then
      printf '%s\t%s\t%s\t%s\n' "$__bt_script" "$rc" "${__bt_ultimo_linea:-?}" "${__bt_ultimo_cmd:-?}" >> "$BATCH_SALIDAS_FILE"
    fi
  }

  set -E
  trap '__bt_on_err $LINENO' ERR
  trap '__bt_on_exit' EXIT

  printf 'ts=%s run_id=%s evento=inicio_script script=%s pid=%s ppid=%s\n' \
    "$(__bt_ts)" "$BATCH_RUN_ID" "$__bt_script" "$$" "$PPID" >> "$BATCH_TRACE_FILE"

  if [[ ${BATCH_XTRACE:-0} == 1 && -n ${BATCH_XTRACE_FILE:-} ]]; then
    exec {__bt_xfd}> >(sed -u -E "$__bt_ocultar" >> "$BATCH_XTRACE_FILE")
    BASH_XTRACEFD=$__bt_xfd
    PS4='+ ${BASH_SOURCE##*/}:${LINENO} [${SECONDS}s] '
    set -x
  fi
fi
