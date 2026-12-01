#!/usr/bin/env python3
# Agrega una consulta testigo cronometrada (select 'OK') por instancia a export_ase_metrics.sh. Idempotente.
import sys
p = sys.argv[1]; s = open(p).read()
if "sap_ase_canary_seconds" in s: print("CAMBIOS: ninguno"); sys.exit(0)
ancla = '  RAW_OUT=$(isql -U "$ASE_USER" -P "$ASE_PASS" -S "$INST" -w 1000 -b << \'EOSQL\' 2>"$ERR_FILE" || true\n'
if s.count(ancla) != 1: sys.exit("ABORTO: no encuentro la llamada isql esperada")
testigo = r'''  # Consulta testigo (monitoreo 24-11-2026): tiempo de respuesta de un select liviano
  T0=$(date +%s%N)
  CANARIO=$(printf "set nocount on\nselect 'OK'\ngo\n" | timeout 15 isql -U "$ASE_USER" -P "$ASE_PASS" -S "$INST" -w 200 -b 2>/dev/null || true)
  T1=$(date +%s%N)
  if echo "$CANARIO" | grep -q "OK"; then
    echo "sap_ase_canary_seconds{ase_instance=\"${INST}\"} $(awk -v a="$T0" -v b="$T1" 'BEGIN{printf "%.4f", (b-a)/1e9}')" >> "$TMP_FILE"
  fi

'''
s = s.replace(ancla, testigo + ancla); open(p, "w").write(s); print("CAMBIOS: consulta testigo")
