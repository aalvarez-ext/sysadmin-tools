# dirdiff

Compara archivos o directorios con una interfaz web local lado a lado (estilo GitHub), en un solo
ejecutable de Go sin dependencias. Tema oscuro neón (con variante clara) e iconos de ayuda `?` en cada sección.

```bash
make build                    # o: make dist  (linux, windows, macOS)
./dirdiff A B                 # abre la interfaz ya comparando A y B
./dirdiff                     # elige las rutas desde la interfaz
./dirdiff -text -d A B        # modo texto con diff línea a línea
```

## Opciones

| Opción | Qué hace |
|---|---|
| `-x '*.log'` | Excluye patrones glob (repetible) |
| `-local` | Escucha solo en 127.0.0.1 (por defecto escucha en todas las interfaces, accesible por la IP de la máquina) |
| `-listen IP` / `-port N` | Dirección y puerto |
| `-sudo` | En rutas remotas (SSH) lee con `sudo`, para archivos `root:root`; pide la contraseña **en la terminal** (una vez por servidor) |
| `-edit` | Habilita escritura: aplicar bloques, copiar archivos, editor integrado y deshacer |
| `-no-open` | No abre el navegador |
| `-text -d -s` | Modo terminal; `-d` diff línea a línea, `-s` muestra iguales |

## Al arrancar

La terminal imprime la URL y un resumen de la configuración activa, con el motivo de cada ajuste:
acceso (red o `-local`), edición (solo lectura salvo `-edit`), SSH, sudo, rutas comparadas y exclusiones.
`dirdiff -h` muestra ejemplos y todas las opciones (las opciones van antes de las rutas).

## Comparar por SSH

Cualquier lado puede ser un servidor, con sintaxis scp: `[usuario@]host:/ruta` (local↔remoto o remoto↔remoto).

```bash
./dirdiff -x certif-ssl usuario@srv1:/etc/httpd usuario@srv2:/etc/httpd
./dirdiff -sudo srv1:/etc/httpd ~/Documents/httpd-copia
```

- Usa el `ssh` del sistema, así que respeta `~/.ssh/config`, llaves, `ssh-agent` y `ProxyJump`.
  Funciona sin contraseña interactiva (`BatchMode`): hace falta llave o agente, y haber aceptado
  la huella del servidor una vez con `ssh host`.
- Requiere en el servidor `find` y `sha256sum` de GNU (cualquier Linux actual). No instala nada.
- Es eficiente: lista todo en una sola pasada, comprime la conexión (ControlMaster) y solo calcula
  hash de los archivos que existen en ambos lados con el mismo tamaño.
- Los archivos que tu usuario no puede leer salen como **error**; con `-sudo` se leen como root.
- Para rutas con `:` que no son remotas, usa `./dir:con:dos-puntos`.
- La edición (`-edit`) no está disponible con rutas remotas (por ahora solo lectura).

## Seguridad

- Cada sesión usa un token aleatorio en la URL; las peticiones sin él se rechazan.
- La cabecera Host se valida (solo IPs literales, localhost y el nombre del equipo).
- Con SSH, quien tenga la URL puede leer de **cualquier servidor al que tus llaves den acceso**;
  usa `-local` salvo que necesites compartirlo.
- La contraseña de `-sudo` solo se pide en la terminal, vive en memoria y viaja por SSH a `sudo -S`.
- Va por HTTP sin cifrar: en redes compartidas usa `-local`.
- La edición (`-edit`) solo escribe dentro de los directorios comparados, rechaza `..` y enlaces
  simbólicos que salgan, y detecta si el archivo cambió en disco. Antes de escribir guarda un respaldo
  en `~/.dirdiff/backups/` (con botón Deshacer).

## Editor integrado

`Editar A/B` (con `-edit`) abre un editor con números de línea, resaltado de la línea actual y barra de estado
(línea/columna, total de líneas, LF/CRLF). Marca en la columna de números las líneas que cambiaste
(ámbar modificada, verde añadida, rojo borrado). Mantiene el historial de deshacer del navegador.

| Atajo | Acción |
|---|---|
| `Ctrl+S` | Guardar y seguir editando (`Ctrl+Shift+S`: guardar y cerrar) |
| `Ctrl+G` | Ir a una línea |
| `Ctrl+/` | Comentar/descomentar las líneas seleccionadas con `#` |
| `Tab` / `Shift+Tab` | Sangrar / quitar sangría (detecta tabs o 4 espacios) |
| `Enter` | Conserva la sangría de la línea anterior |
| `Esc` | Cerrar (pregunta si hay cambios sin guardar) |

Si cambias de archivo con cambios sin guardar, pregunta antes de descartarlos.

## Atajos

`j`/`k` archivo siguiente/anterior · `n`/`p` cambio siguiente/anterior · `Ctrl+S` guardar en el editor.
