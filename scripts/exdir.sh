# exdir NAME: the directory of the example the scripts know as NAME
# (sourced by goc_check.sh, sanitize.sh, quantify.sh and linux/selfhost.sh).
exdir() {
  case $1 in
    wasi | module) echo "examples/19-webassembly/$1" ;;
    wasm) echo examples/19-webassembly/module ;;
    *) for _d in examples/[0-9][0-9]-"$1"; do echo "$_d"; done ;;
  esac
}
