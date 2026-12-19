#!/bin/bash
set -eu
mkdir -p evidence/focus
for pair in VM/constant:F VM/fixed128:F Count/borrow8:F Count/measured8:F Engine/fresh:N VM/nested17:N
do
 row=${pair%:*}
 ref=${pair#*:}
 name=evidence/focus/${row#*/}-$ref
 taskset -c 1,2 go run ./bench "$1" focus "$row" 100ms "$ref" >"$name.txt" 2>&1
 go run ./bench "$1" analyze <"$name.txt" >"$name.tsv"
done
