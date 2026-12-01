#!/bin/bash
# Diagnóstico de CPU de Beyla (SOLO LECTURA, no cambia configuración). Como root:
#   sudo bash /tmp/diag_beyla_nodo.sh
# Deja el informe en /tmp/diag_beyla_<host>.txt (legible por todos para copiarlo con scp).
set -u
H=$(hostname); OUT=/tmp/diag_beyla_$H.txt
exec > >(tee "$OUT") 2>&1
ALLOY=$(pgrep -u alloy -x alloy | head -1)
BEYLA=$(pgrep -P "$ALLOY" | head -1)
echo "=== $H $(date '+%F %T')  kernel $(uname -r)  nproc $(nproc)"
[ -z "$BEYLA" ] && { echo "ERROR: no encontré el proceso Beyla (hijo de alloy $ALLOY)"; exit 1; }
echo "alloy=$ALLOY beyla=$BEYLA exe=$(readlink /proc/$BEYLA/exe) hilos=$(ls /proc/$BEYLA/task | wc -l) fds=$(ls /proc/$BEYLA/fd | wc -l)"

echo; echo "=== 1. CPU por hilo en 20 s (ticks de 1/100 s: user / kernel)"
declare -A U0 S0
for t in /proc/$BEYLA/task/*; do read -r -a a < "$t/stat"; U0[${t##*/}]=${a[13]}; S0[${t##*/}]=${a[14]}; done
sleep 20
for t in /proc/$BEYLA/task/*; do
  id=${t##*/}; read -r -a a < "$t/stat"
  du=$(( a[13] - ${U0[$id]:-${a[13]}} )); ds=$(( a[14] - ${S0[$id]:-${a[14]}} ))
  [ $((du+ds)) -gt 0 ] && echo "$((du+ds)) tid=$id comm=$(cat $t/comm) user=$du kernel=$ds"
done | sort -rn | head -15

echo; echo "=== 2. Pilas de kernel más frecuentes (200 muestras en ~10 s, hilos fuera de espera)"
for i in $(seq 200); do
  for t in /proc/$BEYLA/task/*; do
    st=$(awk '{print $3}' "$t/stat" 2>/dev/null); [ "$st" = "R" ] || [ "$st" = "D" ] || continue
    head -6 "$t/stack" 2>/dev/null | awk '{print $2}' | sed 's/+0x.*//' | paste -sd'<'
  done
  sleep 0.05
done | sort | uniq -c | sort -rn | head -20

echo; echo "=== 3. Llamadas al sistema durante 20 s (strace -c)"
if command -v strace >/dev/null; then
  timeout -s INT 20 strace -c -f -p "$BEYLA" -o /tmp/diag_strace.$$ >/dev/null 2>&1
  head -25 /tmp/diag_strace.$$; rm -f /tmp/diag_strace.$$
else echo "(strace no instalado)"; fi

echo; echo "=== 3b. Perfil perf 15 s (funciones con más CPU, kernel y usuario)"
if command -v perf >/dev/null; then
  perf record -q -F 99 -g -p "$BEYLA" -o /tmp/diag_perf.$$ -- sleep 15 >/dev/null 2>&1
  perf report -q -i /tmp/diag_perf.$$ --stdio --no-children --sort dso,sym -g none 2>/dev/null | grep -v '^$' | head -30
  echo "--- llamadores de la función principal:"
  perf report -q -i /tmp/diag_perf.$$ --stdio --no-children --sort sym -g caller,0.5,callee --percent-limit 5 2>/dev/null | grep -v '^$' | head -40
  rm -f /tmp/diag_perf.$$
else echo "(perf no instalado)"; fi

echo; echo "=== 4. Programas y mapas eBPF de Beyla"
if command -v bpftool >/dev/null; then
  echo "programas de Beyla: $(bpftool prog show 2>/dev/null | grep -c "($BEYLA)")"
  echo "mapas de Beyla: $(bpftool map show 2>/dev/null | grep -c "($BEYLA)")"
  echo "programas por tipo:"; bpftool prog show 2>/dev/null | grep -B3 "($BEYLA)" | grep -oE "^[0-9]+: [a-z_]+" | awk '{print $2}' | sort | uniq -c | sort -rn
else echo "(bpftool no instalado)"; fi
echo "kprobes activos: $(grep -c . /sys/kernel/tracing/kprobe_events 2>/dev/null || grep -c . /sys/kernel/debug/tracing/kprobe_events 2>/dev/null)"
echo "uprobes activos: $(grep -c . /sys/kernel/tracing/uprobe_events 2>/dev/null || grep -c . /sys/kernel/debug/tracing/uprobe_events 2>/dev/null)"

echo; echo "=== 5. Contexto del nodo"
echo "procesos=$(ps -e --no-headers | wc -l) hilos=$(ps -eL --no-headers | wc -l) netns=$(lsns -t net -n 2>/dev/null | wc -l)"
echo "tcp: $(ss -s | grep -E '^TCP:')"
echo "conexiones nfs: $(ss -tn state established '( sport = :2049 )' | tail -n +2 | wc -l)"
echo "errores Beyla (última hora):"; journalctl -u alloy --since "-1 h" --no-pager 2>/dev/null | grep -i beyla | grep -iE "warn|error" | tail -5
chmod 644 "$OUT"; rm -f /tmp/diag_beyla_nodo.sh
echo; echo "FIN: informe en $OUT"
