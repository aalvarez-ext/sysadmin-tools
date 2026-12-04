# sysadmin-tools

Herramientas y configuración personal para el trabajo de sysadmin.

| Carpeta | Contenido |
|---|---|
| [`dirdiff/`](dirdiff/) | Comparador de directorios/archivos con interfaz web lado a lado y edición (Go) |
| [`terminal/`](terminal/) | Kit de terminal: `instalar.sh`, guía PDF, dotfiles (bash, tmux, kitty, alacritty) y esquema de colores de Windows Terminal |
| [`ssh-panel/`](ssh-panel/) | Panel de control SSH (`s-go`): servidores agrupados por IP, telemetría, acceso sin contraseña, ejecución multi-servidor (Go) |
| [`wsbench/`](wsbench/) | Tiempos de respuesta de servicios HTTP/SOAP (wsinfocomsybase): interfaz web con gráficos en vivo, monitoreo, análisis del log del contenedor por SSH, historial y CSV (Go) |
| [`grafana/`](grafana/) | Scripts de monitoreo y alertas de Grafana (Python/Bash) |

## Terminal

```bash
bash terminal/instalar.sh          # lnav, eza, zoxide, btop, ncdu, mc, yq, ansible
cp terminal/dotfiles/tmux.conf ~/.tmux.conf
mkdir -p ~/.config/kitty && cp terminal/dotfiles/kitty.conf ~/.config/kitty/
```

Windows Terminal: copia el objeto de `terminal/windows-terminal/unidad-01.json` (`schemes` y
`profiles.defaults`) dentro de tu `settings.json`. Fuente: JetBrainsMono NFM.

Paleta (usada también por dirdiff): fondo `#1a1025`, texto `#d7cbe8`, verde `#8dff3a`, púrpura `#a35cff`,
cian `#3ee8c4`, ámbar `#ffb000`, rojo `#ff4f6d`.

## Reglas del repo

- Nunca subir claves, tokens, `.ssh/` ni certificados. Los scripts de Grafana leen el token de la
  configuración local, no del repo.
- Repo privado: contiene nombres de hosts e IPs internas en algunos scripts.
