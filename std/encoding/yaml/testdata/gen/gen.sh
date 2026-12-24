#!/bin/sh
# Regenerates ../golden.txt with gopkg.in/yaml.v3 (go.sum pins it).
cd "$(dirname "$0")" && go run .
