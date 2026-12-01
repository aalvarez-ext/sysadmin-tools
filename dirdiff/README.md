# dirdiff

Compara archivos o directorios con una interfaz web local lado a lado (estilo GitHub), en un solo
ejecutable de Go sin dependencias. Tema "Unidad 01" (neón sobre morado oscuro).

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
| `-edit` | Habilita escritura: aplicar bloques, copiar archivos, editor integrado y deshacer |
| `-no-open` | No abre el navegador |
| `-text -d -s` | Modo terminal; `-d` diff línea a línea, `-s` muestra iguales |

## Seguridad

- Cada sesión usa un token aleatorio en la URL; las peticiones sin él se rechazan.
- La cabecera Host se valida (solo IPs literales, localhost y el nombre del equipo).
- Va por HTTP sin cifrar: en redes compartidas usa `-local`.
- La edición (`-edit`) solo escribe dentro de los directorios comparados, rechaza `..` y enlaces
  simbólicos que salgan, y detecta si el archivo cambió en disco. Antes de escribir guarda un respaldo
  en `~/.dirdiff/backups/` (con botón Deshacer).

## Atajos

`j`/`k` archivo siguiente/anterior · `n`/`p` cambio siguiente/anterior · `Ctrl+S` guardar en el editor.
