#!/bin/bash
# Redirige el dashboard_url de las alertas de bic-servicios (dashboard eliminado el 26-11-2026)
# a Contenedores Podman. Se ejecuta como usuariopdm en deasapodmanuno:
#   ssh -t pdesa1 "sudo -iu usuariopdm bash /tmp/redirigir_servicios.sh"
set -u
export XDG_RUNTIME_DIR=/run/user/$(id -u)
D=/home/usuariopdm/monitoreo/grafana/provisioning/alerting
R=/home/usuariopdm/monitoreo/grafana/respaldo-alerting-servicios-$(date +%Y%m%d%H%M%S).tgz
VIEJO='/d/bic-servicios?var-instancia={{ $labels.instance }}&var-servicio={{ $labels.servicio }}'
NUEVO='/d/bic-podman?var-server={{ $labels.instance }}\&var-container={{ $labels.servicio }}'
cd "$D" || exit 1
ANTES=$(grep -c 'd/bic-servicios' *.yaml | awk -F: '{s+=$2} END{print s}')
echo "enlaces a bic-servicios antes: $ANTES (esperado 5)"
[ "$ANTES" -eq 0 ] && { echo "Nada que cambiar"; rm -f /tmp/redirigir_servicios.sh; exit 0; }
tar czf "$R" -C "$(dirname "$D")" alerting && echo "respaldo: $R"
restaurar() { echo "!! $1: restauro el respaldo"; tar xzf "$R" -C "$(dirname "$D")"; cd /home/usuariopdm/monitoreo && podman restart grafana >/dev/null; rm -f /tmp/redirigir_servicios.sh; exit 1; }
for f in $(grep -l 'd/bic-servicios' *.yaml); do
  sed -i "s#$(printf '%s' "$VIEJO" | sed 's/[][$.*^]/\\&/g')#$NUEVO#g" "$f"
  echo "editado $f"
done
DESPUES=$(grep -c 'd/bic-servicios' *.yaml | awk -F: '{s+=$2} END{print s}')
echo "enlaces a bic-servicios después: $DESPUES (esperado 0)"
[ "$DESPUES" -eq 0 ] || restaurar "quedaron enlaces sin cambiar"
if python3 -c 'import yaml' 2>/dev/null; then
  for f in *.yaml; do python3 -c 'import yaml,sys; yaml.safe_load(open(sys.argv[1]))' "$f" || restaurar "YAML inválido en $f"; done
  echo "YAML OK"
fi
cd /home/usuariopdm/monitoreo && podman restart grafana >/dev/null
for i in $(seq 30); do sleep 5; [ "$(curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:3000/api/health)" = 200 ] && break; done
[ "$(curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:3000/api/health)" = 200 ] || restaurar "Grafana no respondió"
sleep 10
ERR=$(podman logs --since 3m grafana 2>&1 | grep -iE 'level=error|lvl=eror' | grep -i provisioning | head -5)
[ -n "$ERR" ] && { echo "$ERR"; restaurar "errores de provisioning"; }
echo "OK: Grafana sano y alertas recargadas"
rm -f /tmp/redirigir_servicios.sh
