#!/bin/bash
# Diagnóstico 2 (SOLO LECTURA): qué procesos revisa Beyla en /proc y con qué frecuencia. Como root:
#   sudo bash /tmp/diag2_beyla_nodo.sh
set -u
H=$(hostname); OUT=/tmp/diag2_beyla_$H.txt
exec > >(tee "$OUT") 2>&1
ALLOY=$(pgrep -u alloy -x alloy | head -1); BEYLA=$(pgrep -P "$ALLOY" | head -1)
echo "=== $H $(date '+%F %T') beyla=$BEYLA"
T=/tmp/diag2_strace.$$
timeout -s INT 15 strace -f -qq -e trace=openat,pidfd_open -p "$BEYLA" -o "$T" >/dev/null 2>&1
echo; echo "=== PIDs que Beyla abrió en /proc durante 15 s (aperturas, pid, usuario, programa, args)"
grep -oE '"/proc/[0-9]+/' "$T" | grep -oE '[0-9]+' | sort | uniq -c | sort -rn | head -15 | while read -r n p; do
  printf "%6s  pid=%-8s %-10s %-18s %s\n" "$n" "$p" "$(ps -o user= -p "$p" 2>/dev/null)" "$(ps -o comm= -p "$p" 2>/dev/null || echo '(terminó)')" "$(ps -o args= -p "$p" 2>/dev/null | cut -c1-90)"
done
echo; echo "=== Archivos de /proc más abiertos (tipo de lectura)"
grep -oE '"/proc/[0-9]+/[^"]*"' "$T" | sed -E 's#/proc/[0-9]+/#/proc/PID/#; s#/fd/[0-9]+#/fd/N#' | sort | uniq -c | sort -rn | head -10
echo; echo "=== pidfd_open: PIDs vigilados"
grep -oE 'pidfd_open\([0-9]+' "$T" | grep -oE '[0-9]+$' | sort | uniq -c | sort -rn | head -10 | while read -r n p; do
  printf "%6s  pid=%-8s %s\n" "$n" "$p" "$(ps -o comm= -p "$p" 2>/dev/null || echo '(terminó)')"; done
echo "total openat=$(grep -c openat "$T") pidfd_open=$(grep -c pidfd_open "$T")"
rm -f "$T" /tmp/diag2_beyla_nodo.sh; chmod 644 "$OUT"
echo "FIN: informe en $OUT"
