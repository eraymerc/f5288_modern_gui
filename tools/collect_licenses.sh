#!/bin/sh
# Collect the license texts of every Go module linked into a binary
# (ethics rule 4.3: third-party licenses ship with the program).
#   tools/collect_licenses.sh <binary> <out.txt>
set -eu
bin=$1
out=$2
modcache=$(go env GOMODCACHE)
{
  echo "Third-party licenses for $(basename "$bin")"
  echo "Generated from 'go version -m' - one section per linked module."
  echo
  go version -m "$bin" | awk '$1=="dep"{print $2" "$3}' | while read -r mod ver; do
    # module cache path escaping: upper-case letters become !lower-case
    esc=$(printf '%s' "$mod" | sed 's/\([A-Z]\)/!\1/g' | tr 'A-Z' 'a-z')
    dir="$modcache/$esc@$ver"
    lic=$(ls "$dir"/LICENSE* "$dir"/LICENCE* "$dir"/COPYING* 2>/dev/null | head -n 1 || true)
    echo "================================================================"
    echo "$mod $ver"
    echo "================================================================"
    if [ -n "$lic" ]; then cat "$lic"; else echo "(license file not found in module cache: $dir)"; fi
    echo
  done
} > "$out"
echo "wrote $out"
