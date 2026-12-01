#!/bin/bash
# Simula el formateo del archivo del emisor.
echo "Formateando $1"
grep -c . /etc/hostname > /dev/null
