#!/bin/bash
# Notarizes a .zip, .dmg or .pkg with Apple and staples the ticket to the
# given path. Used by the macos job of .github/workflows/build.yml.
#
#   scripts/macos-notarize.sh <file to submit> <path to staple>
#
# Needs NOTARY_KEY (App Store Connect API key, .p8, base64), NOTARY_KEY_ID
# and NOTARY_ISSUER_ID in the environment.
set -euo pipefail

submit="$1"
staple="$2"
key="$RUNNER_TEMP/notary_key.p8"
printf '%s' "$NOTARY_KEY" | base64 --decode > "$key"
trap 'rm -f "$key"' EXIT

result="$RUNNER_TEMP/notary-$(basename "$submit").json"
xcrun notarytool submit "$submit" --key "$key" --key-id "$NOTARY_KEY_ID" \
  --issuer "$NOTARY_ISSUER_ID" --wait --timeout 30m --output-format json | tee "$result"
status=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["status"])' "$result")
if [ "$status" != "Accepted" ]; then
  id=$(python3 -c 'import json,sys;print(json.load(open(sys.argv[1]))["id"])' "$result")
  echo "::error::Notarization of $(basename "$submit"): $status"
  xcrun notarytool log "$id" --key "$key" --key-id "$NOTARY_KEY_ID" --issuer "$NOTARY_ISSUER_ID" || true
  exit 1
fi
# Attach the ticket, so that the app opens even offline.
xcrun stapler staple "$staple"
xcrun stapler validate "$staple"
