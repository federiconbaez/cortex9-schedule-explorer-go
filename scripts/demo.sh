#!/usr/bin/env bash
# Demo de aceptación: schedx contra los 8 bugs sembrados, replay por semilla y comparación con go test -race.
set -euo pipefail
schedx="$(realpath "${1:?uso: demo.sh BIN}")"
cd "$(dirname "$0")/.."
bugs=(lockorder philosophers checkthenact doubleclose wgadd leak initorder lostupdate)
found=0; replayed=0; race=0
printf '%-13s %-20s %7s %-9s %s\n' bug "schedx (≤1000)" semilla replay "-race x50"
for b in "${bugs[@]}"; do
  pkg="./examples/bugs/$b"
  set +e
  json="$("$schedx" test -json -tags bugs "$pkg")"; code=$?
  set -e
  kind="$(jq -r '.findings[0].kind // "-"' <<<"$json")"
  seed="$(jq -r '.findings[0].seed // "-"' <<<"$json")"
  trace="$(jq -r '.findings[0].trace // ""' <<<"$json")"
  rep="no"
  if [ "$code" = 1 ]; then
    found=$((found + 1))
    again="$("$schedx" test -json -tags bugs -runs 1 -seed "$seed" "$pkg" || true)"
    if [ "$(jq -r '.findings[0].trace // ""' <<<"$again")" = "$trace" ]; then rep="sí"; replayed=$((replayed + 1)); fi
  fi
  # -race: 50 corridas; un deadlock real cuelga el test hasta el timeout, eso también cuenta como encontrado.
  if go test -race -tags bugs -count=50 -timeout 20s "$pkg" >/dev/null 2>&1; then r="no"; else r="sí"; race=$((race + 1)); fi
  printf '%-13s %-20s %7s %-9s %s\n' "$b" "$kind" "$seed" "$rep" "$r"
done
echo
for pkg in ./examples/fixed/bank ./examples/fixed/pipeline; do "$schedx" test -runs 1000 "$pkg"; done
echo
echo "schedx: $found/8 encontrados, $replayed/8 reproducidos por semilla; go test -race -count=50: $race/8"
[ "$found" = 8 ] && [ "$replayed" = 8 ] && [ "$race" -lt 8 ]
