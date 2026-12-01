#!/bin/bash
# Carga el grupo servidores_batch y la regla de disco con /u01 en el provisioning de Grafana.
# Se ejecuta como usuariopdm en deasapodmanuno. Respalda el archivo antes de tocarlo.
set -euo pipefail
cd /home/usuariopdm/monitoreo/grafana/provisioning/alerting
F=alert_rules.yaml
if grep -q 'name: servidores_batch' "$F"; then echo "servidores_batch ya estaba cargado: no se cambia nada"; exit 0; fi
ultima=$(awk '/^[A-Za-z]/{k=$0} END{print k}' "$F")
[ "$ultima" = "groups:" ] || { echo "ABORTO: la última sección de $F es '$ultima', no 'groups:'"; exit 1; }
B="$F.bak-batch-$(date +%Y%m%d%H%M%S)"; cp -p "$F" "$B"; echo "respaldo: $B"
sed -i 's#mountpoint=~"/|/home"#mountpoint=~"/|/home|/var|/var/log|/u01", fstype!~"tmpfs|overlay"#g' "$F"
printf '\n' >> "$F"; cat /tmp/alertas_servidores_batch.yaml >> "$F"
echo "líneas con /u01: $(grep -c 'u01' "$F") (esperado 1) | grupos servidores_batch: $(grep -c 'name: servidores_batch' "$F") (esperado 1)"
if python3 -c 'import yaml' 2>/dev/null; then python3 -c 'import yaml,sys; d=yaml.safe_load(open(sys.argv[1])); print("YAML OK:", [g["name"] for g in d["groups"]])' "$F" || { echo "YAML inválido: restauro el respaldo"; cp -p "$B" "$F"; exit 1; }; fi
export XDG_RUNTIME_DIR=/run/user/$(id -u)
cd /home/usuariopdm/monitoreo && podman restart grafana && sleep 20 && podman ps --filter name=grafana --format '{{.Names}} {{.Status}}'
echo "LISTO"
