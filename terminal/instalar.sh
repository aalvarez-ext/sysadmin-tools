#!/usr/bin/env bash
# Instala las herramientas que faltan para el kit de terminal (todo desde los repos de Ubuntu).
#   bash ~/Documents/Servidores/terminal/instalar.sh
set -euo pipefail

paquetes=(
  lnav     # visor de logs con colores y filtros
  eza      # ls con colores, íconos, git y árbol
  zoxide   # z <parte-del-nombre> salta a carpetas frecuentes
  btop     # monitor de CPU/RAM/disco/red
  ncdu     # qué ocupa espacio en disco
  mc       # explorador de archivos de dos paneles
  yq       # jq para YAML
  ansible  # ejecutar tareas en muchos servidores
)

sudo apt update
sudo apt install -y "${paquetes[@]}"

echo
echo "Listo. Abre una pestaña nueva de kitty (o ejecuta: source ~/.bashrc)."
