#!/bin/bash
# Diagnóstico SOLO LECTURA de logs de microservicios (ejecutar como root). No modifica nada.
echo "### Alloy: bloque de descubrimiento de contenedores"
grep -nE 'discovery.docker|host *=|loki.source.docker|refresh_interval' /etc/alloy/config.alloy
U=usuariopdm; UID_U=$(id -u $U)
run() { (cd /tmp && sudo -u $U XDG_RUNTIME_DIR=/run/user/$UID_U bash -c "cd /tmp; $1"); }
echo; echo "### Contenedores ($U)"; run 'podman ps --format "{{.Names}}" | wc -l'
echo; echo "### Driver de logs, líneas en stdout (4 h), montajes y archivos .log recientes (primeros 6 contenedores de apps)"
for c in $(run 'podman ps --format "{{.Names}}"' | grep -vE 'podman-exporter|lectura' | head -6); do
  drv=$(run "podman inspect $c --format '{{.HostConfig.LogConfig.Type}}'")
  n=$(run "timeout 20 podman logs --since 4h $c 2>&1 | wc -l")
  mnt=$(run "podman inspect $c --format '{{range .Mounts}}{{.Source}}->{{.Destination}} {{end}}'" | cut -c1-200)
  logs=$(run "timeout 25 podman exec $c sh -c 'find / -xdev -name \"*.log\" -mmin -1440 -size +0 2>/dev/null | head -5'" | tr '\n' ' ')
  echo "- $c | driver=$drv | stdout_4h=$n | montajes: ${mnt:-ninguno} | .log recientes: ${logs:-ninguno}"
done
echo; echo "### Últimas 3 líneas de stdout de un servicio"
c=$(run 'podman ps --format "{{.Names}}"' | grep -E '^backend-' | head -1); echo "($c)"; run "podman logs --tail 3 $c 2>&1 | cut -c1-220"
echo "FIN DIAGNOSTICO"
