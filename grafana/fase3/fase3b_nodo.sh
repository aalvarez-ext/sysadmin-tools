#!/bin/bash
# Fase 3b en un nodo Podman (como root): sudo bash /tmp/fase3b_nodo.sh [--beyla]
set -u
C=/etc/alloy/config.alloy; BEYLA=${1:-}
PY=$(command -v python3 || echo /usr/libexec/platform-python)
B=$C.bak-fase3b-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo $B"
CAPS_ANTES=$(getcap /usr/bin/alloy)
restaurar() { echo "!! $1: restauro el respaldo"; cp -p "$B" "$C"; [ -z "$CAPS_ANTES" ] && setcap -r /usr/bin/alloy 2>/dev/null; systemctl restart alloy; rm -f /tmp/parche_fase3b.py /tmp/fase3b_nodo.sh; exit 1; }
"$PY" /tmp/parche_fase3b.py "$C" $BEYLA || restaurar "falló la edición"
if [ "$BEYLA" = "--beyla" ]; then
  setcap 'cap_bpf,cap_net_admin,cap_net_raw,cap_perfmon,cap_dac_override,cap_dac_read_search,cap_sys_ptrace,cap_checkpoint_restore+ip' /usr/bin/alloy || restaurar "setcap falló"
  echo "   capacidades: $(getcap /usr/bin/alloy)"
fi
alloy fmt "$C" >/dev/null || restaurar "sintaxis inválida"
alloy validate "$C" >/tmp/alloy_validate.out 2>&1 || { tail -5 /tmp/alloy_validate.out; restaurar "alloy validate falló"; }
systemctl restart alloy; sleep 40
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || { journalctl -u alloy --since "-1 min" --no-pager | tail -8; restaurar "Alloy no quedó listo"; }
echo "OK $(hostname): Alloy activo y listo"
[ "$BEYLA" = "--beyla" ] && { curl -s localhost:12345/api/v0/web/components/beyla.ebpf.apps | grep -oE '"health":\{"state":"[a-z]+","message":"[^"]{0,160}' | head -1; }
journalctl -u alloy --since "-50 sec" -p err --no-pager | grep -v '^-- ' | tail -4
rm -f /tmp/parche_fase3b.py /tmp/fase3b_nodo.sh /tmp/alloy_validate.out
