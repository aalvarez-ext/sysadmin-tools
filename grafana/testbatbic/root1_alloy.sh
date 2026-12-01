#!/bin/bash
# testbatbic, paso root 1: descubrimiento de infocomtest (solo lectura) + Alloy base + permisos de lectura.
# Se ejecuta con: sudo bash /tmp/btest-monitoreo/root1_alloy.sh   (no toca scripts, crontabs ni datos de los procesos)
set -u
S=/tmp/btest-monitoreo; V=1.22.0; TS=$(date +%Y%m%d%H%M%S)
exec > >(tee "$S/root1.log") 2>&1
cd "$S" || exit 1

echo "== 1. Descubrimiento infocomtest (solo lectura, sin claves)"
{
  id infocomtest; echo "--- crontab"; crontab -l -u infocomtest
  echo "--- procesos"; ps -u infocomtest -o pid,lstart,args
  for p in $(pgrep -u infocomtest); do echo "$p cwd=$(readlink /proc/$p/cwd) $(tr '\0' ' ' </proc/$p/cmdline)"; done
  echo "--- home"; ls -la /home/infocomtest; ls -la /u01/infocomtest
  for d in /home/infocomtest/mol_supcam /home/infocomtest/mol_shell /home/infocomtest/mol_python; do echo "--- $d"; ls -la "$d" 2>&1 | head -120; done
  echo "--- mol_datos"; ls -la /u01/infocomtest/mol_datos /u01/infocomtest/mol_datos/mol_carga 2>&1
  for d in /u01/infocomtest/mol_datos/mol_carga/*/; do echo "--- $d"; ls -la "$d" | head -8; done
  echo "--- mol_log"; L=/u01/infocomtest/mol_datos/mol_apl/mol_log; ls -ld $L; ls -lt $L | head -25; ls $L | wc -l
  ls $L | sed -E 's/[0-9_]{6,}.*//' | sort | uniq -c | sort -rn | head -40
  echo "--- supcam.sh (sin líneas con claves)"; grep -v -i -E "pass|psw|pwd|clave" /home/infocomtest/mol_supcam/supcam.sh
  echo "--- nombres de variables de entorno"; grep -h -o -E "^(export )?[A-Za-z_][A-Za-z0-9_]*=" /home/infocomtest/.bash_profile /home/infocomtest/*.env 2>/dev/null | sort -u
  grep -h -E "DSQUERY|SYBASE\.sh|ORACLE_SID" /home/infocomtest/.bash_profile; ls -la /home/infocomtest/*.env
  echo "--- umask"; su - infocomtest -c umask 2>&1 | tail -1
} > "$S/descubrimiento_infocomtest.txt" 2>&1
chmod 644 "$S/descubrimiento_infocomtest.txt"; echo "listo: $(wc -l < "$S/descubrimiento_infocomtest.txt") líneas"

echo "== 2. Alloy $V"
if ! rpm -q alloy >/dev/null; then
  curl -fsSLO "https://github.com/grafana/alloy/releases/download/v$V/alloy-$V-1.amd64.rpm" &&
  curl -fsSLO "https://github.com/grafana/alloy/releases/download/v$V/SHA256SUMS" || { echo "ABORTO: descarga"; exit 1; }
  grep " alloy-$V-1.amd64.rpm\$" SHA256SUMS | sha256sum -c - || { echo "ABORTO: SHA256 no coincide"; exit 1; }
  dnf install -y --nogpgcheck "./alloy-$V-1.amd64.rpm" || { echo "ABORTO: dnf"; exit 1; }
fi
rpm -q alloy
usermod -aG systemd-journal alloy

echo "== 3. Directorio textfile y permisos (ACL, solo lectura/atravesar)"
install -d -o root -g alloy -m 775 /var/lib/alloy/textfile
setfacl -m u:bicqa:x,u:infocomtest:x /var/lib/alloy
setfacl -m u:bicqa:rwx,u:infocomtest:rwx /var/lib/alloy/textfile
# Alloy solo atraviesa estos directorios
for d in /home/bicqa /u01/bicqa /u01/bicqa/bic_apl /u01/bicqa/bic_supcam /u01/bicqa/bic_supcam/protestos \
         /u01/bicqa/bic_supcam/aclaraciones /u01/bicqa/bic_supcam/dicom /u01/bicqa/bic_ftp; do
  [ -d "$d" ] && setfacl -m u:alloy:x "$d"
done
# Directorios de logs: listar + lectura por defecto de los archivos nuevos (umask 027 de bicqa)
for d in /u01/bicqa/bic_apl/bic_log /u01/bicqa/bic_ftp/respaldo /u01/bicqa/bic_ftp/respaldo/dicom; do
  [ -d "$d" ] || continue
  setfacl -m u:alloy:rx "$d"; setfacl -d -m u:alloy:r "$d"
  find "$d" -maxdepth 1 -type f -mmin -1440 -exec setfacl -m u:alloy:r {} +
done
setfacl -m u:alloy:r /u01/bicqa/bic_supcam/nohup.out /u01/bicqa/bic_supcam/protestos/nohup.out \
                     /u01/bicqa/bic_supcam/aclaraciones/nohup.out /u01/bicqa/bic_supcam/dicom/nohup.out 2>/dev/null
getfacl -p /u01/bicqa/bic_apl/bic_log | grep alloy

echo "== 4. Configuración"
[ -f /etc/alloy/config.alloy.rpm-default ] || cp -p /etc/alloy/config.alloy /etc/alloy/config.alloy.rpm-default
cp -p /etc/alloy/config.alloy "/etc/alloy/config.alloy.bak-$TS"
install -o root -g root -m 644 "$S/config.alloy" /etc/alloy/config.alloy
if ! /usr/bin/alloy validate /etc/alloy/config.alloy; then
  echo "ABORTO: configuración inválida, se restaura"; cp -p "/etc/alloy/config.alloy.bak-$TS" /etc/alloy/config.alloy; exit 1
fi
systemctl enable alloy >/dev/null 2>&1; systemctl restart alloy; sleep 20
systemctl is-active alloy && journalctl -u alloy --since "-1min" --no-pager | grep -i -E "level=(error|warn)" | tail -15
echo "LISTO root1"
