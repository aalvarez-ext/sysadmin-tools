#!/bin/bash
# Diagnóstico 3 (SOLO LECTURA): qué archivos LEE Beyla (incluye los que ya tenía abiertos). Como root:
#   sudo bash /tmp/diag3_beyla_nodo.sh
set -u
H=$(hostname); OUT=/tmp/diag3_beyla_$H.txt
exec > >(tee "$OUT") 2>&1
ALLOY=$(pgrep -u alloy -x alloy | head -1); BEYLA=$(pgrep -P "$ALLOY" | head -1)
echo "=== $H $(date '+%F %T') beyla=$BEYLA"
T=/tmp/diag3_strace.$$
timeout -s INT 15 strace -f -qq -tt -y -e trace=read,pread64,readlinkat,getdents64,openat -p "$BEYLA" -o "$T" >/dev/null 2>&1
echo; echo "=== Llamadas por tipo de archivo en 15 s (PID reemplazado por N)"
PY=$(command -v python3 || echo /usr/libexec/platform-python)
"$PY" - "$T" <<'PYEOF'
import re, sys, collections
c = collections.Counter()
for l in open(sys.argv[1], errors="replace"):
    m = re.match(r"\d+ +[\d:.]+ (\w+)\(", l)
    if not m: continue
    p = re.search(r"(/proc/[^\">,\s]*|/sys/[^\">,\s]*|anon_inode:[^>]*|socket:|pipe:)", l)
    path = p.group(1) if p else "(otro)"
    path = re.sub(r"/proc/\d+/", "/proc/N/", path); path = re.sub(r"/(fd|task)/\d+", r"/\1/N", path)
    c[(m.group(1), path)] += 1
for (call, path), n in c.most_common(20): print("%7d  %-11s %s" % (n, call, path))
PYEOF
echo; echo "=== PIDs cuyo net/tcp o fd lee Beyla (lecturas, pid, programa)"
grep -E 'net/tcp|/fd' "$T" | grep -oE '/proc/[0-9]+/' | grep -oE '[0-9]+' | sort | uniq -c | sort -rn | head -12 | while read -r n p; do
  printf "%7s  pid=%-8s %-12s %s\n" "$n" "$p" "$(ps -o comm= -p "$p" 2>/dev/null || echo '(terminó)')" "$(ps -o args= -p "$p" 2>/dev/null | cut -c1-80)"; done
echo; echo "=== Ritmo: llamadas por segundo (para ver si es continuo o a ráfagas)"
grep -E 'net/tcp' "$T" | awk '{print substr($2,1,8)}' | uniq -c | awk '{print $2" "$1}' | tr '\n' ';'; echo
grep -cE 'net/tcp' "$T" | sed 's/^/lecturas net\/tcp: /'
echo "total líneas: $(wc -l < "$T")"
rm -f "$T" /tmp/diag3_beyla_nodo.sh; chmod 644 "$OUT"
echo "FIN: informe en $OUT"
