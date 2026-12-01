# ssh-panel (`s-go`)

Panel de control SSH para sysadmin, en Go (solo biblioteca estándar). Usa `fzf` como interfaz y
lee los servidores de `~/.ssh/config` (sigue `Include`). Tema "Unidad 01".

```bash
make install      # compila y copia s-go a ~/.local/bin
# en ~/.bash_sysadmin:  s() { s-go "$@"; }
```

| Comando | Qué hace |
|---|---|
| `s [filtro]` | Panel interactivo: una fila por IP (las sesiones de la misma IP se agrupan y se elige al conectar), ordenado DESA → TEST → PROD, con estado en vivo |
| `s add [alias [usuario@host[:puerto]]]` | Agrega el host a `~/.ssh/config` y configura acceso sin contraseña |
| `s copy-id <host>` | Instala la clave pública en un host existente y verifica |
| `s rm <host>` | Quita un host de la config (con respaldo) |
| `s check` | Diagnóstico de todos: respuesta, latencia, acceso sin contraseña |
| `s info <host>` | Telemetría remota: SO, uptime, carga, memoria, disco, sesiones |
| `s run [-e PROD\|TEST\|DESA] "cmd" [host…]` | Comando en varios servidores en paralelo (pide confirmar si hay PROD) |

Atajos del panel: `Enter` conectar · `Tab` marcar · `^X` ejecutar en marcados · `^N` nuevo · `^D` borrar ·
`^K` clave sin contraseña · `^F` sftp · `^L` telemetría · `^R` refrescar · `^Y` copiar IP.

Datos locales: historial en `~/.local/state/s-panel/`, caché en `~/.cache/s-panel/`. El entorno se deduce
de los nombres del host (`prod`, `test`, `desa`/`dev`). Requiere `fzf` y OpenSSH.
