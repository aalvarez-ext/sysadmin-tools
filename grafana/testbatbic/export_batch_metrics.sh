#!/bin/bash
# =====================================================================
# Recolector de métricas de procesos batch para Grafana Alloy (textfile)
#
# - Corre como el usuario dueño de los procesos (bicdesa, moldesa, ...),
#   desde su crontab, cada minuto.
# - Solo LEE: no modifica scripts, datos, bloqueos ni colas.
# - Lo que vigila se define en batch_monitor.conf (mismo directorio).
# - Escribe /var/lib/alloy/textfile/batch_<usuario>.prom de forma atómica.
# - Todo lo esperado se publica siempre (0 si falta), como en Producción.
# =====================================================================
set -u

BASE="$(cd "$(dirname "$0")" && pwd)"
CONF="$BASE/batch_monitor.conf"
OUT_DIR="/var/lib/alloy/textfile"
USR="$(id -un)"
OUT="$OUT_DIR/batch_${USR}.prom"
TMP="$OUT.tmp.$$"
START=$(date +%s)

DAEMONS=(); LOCKS=(); INPUTS=(); CRONLOGS=(); SCRIPTS=(); QUEUES=(); LOGS_INCREMENTALES=()
# shellcheck source=/dev/null
. "$CONF"

trap 'rm -f "$TMP"' EXIT

esc() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }
age_of() { local m; m=$(stat -c %Y "$1" 2>/dev/null) || return 1; echo $(( START - m )); }

{
echo "# HELP batch_daemon_up Demonio batch en ejecucion (1) o detenido (0)"
echo "# TYPE batch_daemon_up gauge"
echo "# HELP batch_daemon_processes Procesos que coinciden con el demonio"
echo "# TYPE batch_daemon_processes gauge"
echo "# HELP batch_daemon_heartbeat_age_seconds Segundos desde la ultima escritura del archivo de latido del demonio"
echo "# TYPE batch_daemon_heartbeat_age_seconds gauge"
for d in "${DAEMONS[@]}"; do
  IFS=';' read -r nombre proceso patron latido <<<"$d"
  n=$(pgrep -u "$USR" -c -f "$patron" 2>/dev/null); n=${n:-0}
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",demonio=\"$(esc "$nombre")\""
  echo "batch_daemon_up{$L} $([ "$n" -gt 0 ] && echo 1 || echo 0)"
  echo "batch_daemon_processes{$L} $n"
  if [ -n "${latido:-}" ] && a=$(age_of "$latido"); then echo "batch_daemon_heartbeat_age_seconds{$L} $a"; fi
done

echo "# HELP batch_lock_present Archivo de bloqueo presente (1) o ausente (0)"
echo "# TYPE batch_lock_present gauge"
echo "# HELP batch_lock_age_seconds Antiguedad del archivo de bloqueo presente"
echo "# TYPE batch_lock_age_seconds gauge"
for l in "${LOCKS[@]}"; do
  IFS=';' read -r nombre proceso ruta <<<"$l"
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",bloqueo=\"$(esc "$nombre")\",ruta=\"$(esc "$ruta")\""
  if a=$(age_of "$ruta"); then
    echo "batch_lock_present{$L} 1"; echo "batch_lock_age_seconds{$L} $a"
  else
    echo "batch_lock_present{$L} 0"
  fi
done

echo "# HELP batch_input_dir_present Directorio de entrada existe (1) o no (0)"
echo "# TYPE batch_input_dir_present gauge"
echo "# HELP batch_input_files Archivos esperando en el directorio de entrada"
echo "# TYPE batch_input_files gauge"
echo "# HELP batch_input_oldest_age_seconds Antiguedad del archivo mas antiguo en espera (0 si no hay)"
echo "# TYPE batch_input_oldest_age_seconds gauge"
for i in "${INPUTS[@]}"; do
  IFS=';' read -r nombre proceso dir <<<"$i"
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",entrada=\"$(esc "$nombre")\",ruta=\"$(esc "$dir")\""
  if [ -d "$dir" ]; then
    echo "batch_input_dir_present{$L} 1"
    lista=$(find "$dir" -maxdepth 1 -type f ! -name '.*' ! -name '*.dir' -printf '%T@\n' 2>/dev/null | sort -n)
    n=$(printf '%s' "$lista" | grep -c . ); oldest=0
    [ "$n" -gt 0 ] && oldest=$(( START - $(printf '%s\n' "$lista" | head -1 | cut -d. -f1) ))
    echo "batch_input_files{$L} $n"; echo "batch_input_oldest_age_seconds{$L} $oldest"
  else
    echo "batch_input_dir_present{$L} 0"
  fi
done

echo "# HELP batch_cron_last_run_age_seconds Segundos desde la ultima ejecucion de un script de cron (por la escritura de su log)"
echo "# TYPE batch_cron_last_run_age_seconds gauge"
for c in "${CRONLOGS[@]}"; do
  IFS=';' read -r script proceso log <<<"$c"
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",script=\"$(esc "$script")\""
  if a=$(age_of "$log"); then echo "batch_cron_last_run_age_seconds{$L} $a"; fi
done

echo "# HELP batch_script_present Script del inventario instalado (1) o faltante (0)"
echo "# TYPE batch_script_present gauge"
for s in "${SCRIPTS[@]}"; do
  IFS=';' read -r proceso ruta <<<"$s"
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",script=\"$(esc "$(basename "$ruta")")\",ruta=\"$(esc "$ruta")\""
  echo "batch_script_present{$L} $([ -f "$ruta" ] && echo 1 || echo 0)"
done

# Colas de tareas en Sybase (solo SELECT). Credenciales: las variables del archivo
# de entorno indicado en la configuración; la clave va por stdin (no aparece en ps).
echo "# HELP batch_queue_up La consulta de la cola respondio (1) o fallo / sin credenciales (0)"
echo "# TYPE batch_queue_up gauge"
echo "# HELP batch_queue_tasks Tareas en la cola por estado (Fld_CodEstado)"
echo "# TYPE batch_queue_tasks gauge"
echo "# HELP batch_queue_pending_due Tareas en estado 0 cuya hora ya llego (deberian estar ejecutandose)"
echo "# TYPE batch_queue_pending_due gauge"
echo "# HELP batch_queue_oldest_pending_age_seconds Antiguedad de la tarea pendiente mas antigua con fecha conocida"
echo "# TYPE batch_queue_oldest_pending_age_seconds gauge"
for q in "${QUEUES[@]}"; do
  IFS=';' read -r cola proceso tabla colfecha envfile varuser varpass <<<"$q"
  L="usuario=\"$USR\",proceso=\"$(esc "$proceso")\",cola=\"$(esc "$cola")\",tabla=\"$(esc "$tabla")\""
  fecha_ok="1=1"; [ -n "$colfecha" ] && fecha_ok="$colfecha <= getdate()"
  sql="set nocount on
select 'EST|' + convert(varchar(5), Fld_CodEstado) + '|' + convert(varchar(12), count(*)) from $tabla group by Fld_CodEstado
select 'DUE|' + convert(varchar(12), count(*)) from $tabla where Fld_CodEstado = 0 and $fecha_ok"
  [ -n "$colfecha" ] && sql="$sql
select 'OLD|' + convert(varchar(12), isnull(datediff(ss, min($colfecha), getdate()), 0)) from $tabla where Fld_CodEstado = 0 and $colfecha <= getdate() and $colfecha > '19010101'"
  sql="$sql
go"
  res=""
  if [ -r "$envfile" ]; then
    res=$( ( set +u; . "$envfile" >/dev/null 2>&1
             u="${!varuser:-}"; p="${!varpass:-}"
             [ -n "$u" ] && [ -n "$p" ] && command -v isql >/dev/null || exit 1
             printf '%s\n%s\n' "$p" "$sql" | timeout 30 isql -U"$u" -S"${DSQUERY:-}" -w 300 -b 2>&1 ) )
  fi
  if printf '%s' "$res" | grep -q 'DUE|' && ! printf '%s' "$res" | grep -qE '^Msg [0-9]+'; then
    echo "batch_queue_up{$L} 1"
    printf '%s\n' "$res" | tr -d ' \t' | grep -E '^EST\|' | while IFS='|' read -r _ est n; do
      echo "batch_queue_tasks{$L,estado=\"$est\"} $n"; done
    echo "batch_queue_pending_due{$L} $(printf '%s\n' "$res" | tr -d ' \t' | grep -E '^DUE\|' | cut -d'|' -f2)"
    old=$(printf '%s\n' "$res" | tr -d ' \t' | grep -E '^OLD\|' | cut -d'|' -f2)
    [ -n "$old" ] && echo "batch_queue_oldest_pending_age_seconds{$L} $old"
  else
    echo "batch_queue_up{$L} 0"
  fi
done

# Logs que su dueño recorta con mv (execproc.log): se copian solo las líneas nuevas
# a ~/monitoreo/logs/<nombre>.log, que es lo que lee Alloy (sin duplicados).
if [ "${#LOGS_INCREMENTALES[@]}" -gt 0 ]; then
  echo "# HELP batch_log_source_readable El log de origen se pudo leer (1) o no (0)"
  echo "# TYPE batch_log_source_readable gauge"
  echo "# HELP batch_log_lines_copied Lineas nuevas copiadas en la ultima ejecucion"
  echo "# TYPE batch_log_lines_copied gauge"
  echo "# HELP batch_tasks_completed_total Tareas terminadas (lineas 'Actualizando tarea') desde que se instalo el monitoreo"
  echo "# TYPE batch_tasks_completed_total counter"
  for x in "${LOGS_INCREMENTALES[@]}"; do
    IFS=';' read -r nombre proceso origen <<<"$x"
    USER="$USR" timeout 30 python3 "$BASE/copiar_log_incremental.py" "$nombre" "$origen" "$proceso" 2>/dev/null
  done
fi

echo "# HELP batch_collector_last_run_timestamp_seconds Hora de la ultima ejecucion del recolector"
echo "# TYPE batch_collector_last_run_timestamp_seconds gauge"
echo "batch_collector_last_run_timestamp_seconds{usuario=\"$USR\"} $START"
echo "# HELP batch_collector_duration_seconds Duracion de la ultima ejecucion del recolector"
echo "# TYPE batch_collector_duration_seconds gauge"
echo "batch_collector_duration_seconds{usuario=\"$USR\"} $(( $(date +%s) - START ))"
} > "$TMP"

chmod 644 "$TMP" && mv -f "$TMP" "$OUT"
