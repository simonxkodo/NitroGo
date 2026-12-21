#!/bin/bash
# Builds NitroGo for real iPhones, signs it for the App Store and uploads it
# to App Store Connect, where it appears in TestFlight after processing.
#
# Runs on a Mac (the Mobile workflow, "testflight" input). Needs:
#   IOS_DIST_CERTIFICATE           "Apple Distribution" certificate, .p12, base64
#   IOS_DIST_CERTIFICATE_PASSWORD  its password
#   IOS_PROFILE                    App Store provisioning profile for
#                                  com.kodobeat.nitrogo, .mobileprovision, base64
#   NOTARY_KEY, NOTARY_KEY_ID, NOTARY_ISSUER_ID
#                                  the App Store Connect API key also used to
#                                  notarize the Mac app
#   NITROGO_VERSION, NITROGO_BUILD version (0.3.0) and build number (grows)
# With UPLOAD=0 it stops once the .ipa is built and signed: Apple's checks
# and the upload need the app to exist in App Store Connect.
set -euo pipefail

BUNDLE_ID=com.kodobeat.nitrogo
APP=bin/NitroGo.app
OUT=bin/NitroGo.ipa
T=${RUNNER_TEMP:-$(mktemp -d)}

for v in IOS_DIST_CERTIFICATE IOS_DIST_CERTIFICATE_PASSWORD IOS_PROFILE NOTARY_KEY NOTARY_KEY_ID NOTARY_ISSUER_ID NITROGO_VERSION NITROGO_BUILD; do
  if [ -z "${!v:-}" ]; then
    echo "::error::$v is not set (see the comment at the top of scripts/ios-testflight.sh)"
    exit 1
  fi
done

# --- certificate, in a temporary keychain ---
KEYCHAIN=$T/ios-signing.keychain-db
KEYCHAIN_PASSWORD=$(openssl rand -hex 24)
security create-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
security set-keychain-settings -lut 3600 "$KEYCHAIN"
security unlock-keychain -p "$KEYCHAIN_PASSWORD" "$KEYCHAIN"
printf '%s' "$IOS_DIST_CERTIFICATE" | base64 --decode > "$T/dist.p12"
security import "$T/dist.p12" -k "$KEYCHAIN" -P "$IOS_DIST_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
rm -f "$T/dist.p12"
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$KEYCHAIN_PASSWORD" "$KEYCHAIN" >/dev/null
security list-keychains -d user -s "$KEYCHAIN" $(security list-keychains -d user | tr -d '"')
# Apple Distribution certificates are issued by the WWDR G3 intermediate,
# which the runner may lack: without it the identity is not valid.
curl -fsSL -o "$T/wwdr.cer" https://www.apple.com/certificateauthority/AppleWWDRCAG3.cer
security import "$T/wwdr.cer" -k "$KEYCHAIN" >/dev/null 2>&1 || true
echo "Identities:"
security find-identity -p codesigning "$KEYCHAIN" || true
# The SHA-1 of the identity: unambiguous even with several certificates.
# ("|| true": with pipefail a grep finding nothing would end the script
# before the error message below.)
IDENTITY=$(security find-identity -v -p codesigning "$KEYCHAIN" | grep -E '"(Apple|iPhone) Distribution: ' | head -1 | awk '{print $2}' || true)
if [ -z "$IDENTITY" ]; then
  echo "::error::IOS_DIST_CERTIFICATE is not an 'Apple Distribution' certificate. Found:"
  security find-identity -v -p codesigning "$KEYCHAIN"
  exit 1
fi
echo "Signing as: $(security find-identity -v -p codesigning "$KEYCHAIN" | grep "$IDENTITY" | cut -d'"' -f2)"

# --- provisioning profile ---
PROFILE=$T/NitroGo.mobileprovision
printf '%s' "$IOS_PROFILE" | base64 --decode > "$PROFILE"
security cms -D -i "$PROFILE" > "$T/profile.plist"
pb() { /usr/libexec/PlistBuddy -c "Print :$1" "$T/profile.plist" 2>/dev/null; }
APP_ID=$(pb Entitlements:application-identifier)
TEAM=$(pb Entitlements:com.apple.developer.team-identifier)
echo "Profile: $(pb Name), $APP_ID, expires $(pb ExpirationDate)"
if [ "$APP_ID" != "$TEAM.$BUNDLE_ID" ]; then
  echo "::error::The profile is for $APP_ID, not $BUNDLE_ID."
  exit 1
fi
if pb ProvisionedDevices >/dev/null || [ "$(pb ProvisionsAllDevices)" = "true" ]; then
  echo "::error::The profile is a Development/Ad Hoc profile: TestFlight needs an 'App Store Connect' distribution profile."
  exit 1
fi

# Entitlements: only those the app needs, with the values from the profile.
ENT=$T/entitlements.plist
cat > "$ENT" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>application-identifier</key><string>$APP_ID</string>
  <key>com.apple.developer.team-identifier</key><string>$TEAM</string>
  <key>get-task-allow</key><false/>
  <key>beta-reports-active</key><true/>
</dict></plist>
EOF
# Multicast (finding devices by broadcast): only once Apple has granted it,
# and it is then in the profile.
if [ "$(pb Entitlements:com.apple.developer.networking.multicast)" = "true" ]; then
  /usr/libexec/PlistBuddy -c "Add :com.apple.developer.networking.multicast bool true" "$ENT"
  echo "Multicast entitlement: yes"
else
  echo "::notice::No multicast entitlement in the profile. Discovery worked without it in our tests, but Apple officially requires it for broadcast."
fi

# --- build, sign ---
wails3 task ios:package IOS_PLATFORM=device \
  CODESIGN_IDENTITY="$IDENTITY" PROVISIONING_PROFILE="$PROFILE" ENTITLEMENTS_FILE="$ENT" \
  NITROGO_VERSION="$NITROGO_VERSION" NITROGO_BUILD="$NITROGO_BUILD"
codesign --verify --strict --verbose=2 "$APP"
codesign -d --entitlements - "$APP"
plutil -p "$APP/Info.plist" | grep -E "CFBundleIdentifier|CFBundleShortVersionString|CFBundleVersion|DTXcode\"|DTSDKName|UIDeviceFamily" || true
test -f "$APP/PrivacyInfo.xcprivacy"
test -f "$APP/embedded.mobileprovision"

# --- .ipa ---
rm -rf bin/Payload "$OUT"
mkdir -p bin/Payload
ditto "$APP" bin/Payload/NitroGo.app
(cd bin && zip -qry NitroGo.ipa Payload)
rm -rf bin/Payload
ls -la "$OUT"

# --- upload ---
# altool looks for the key in ~/.appstoreconnect/private_keys.
mkdir -p ~/.appstoreconnect/private_keys
KEY=~/.appstoreconnect/private_keys/AuthKey_$NOTARY_KEY_ID.p8
printf '%s' "$NOTARY_KEY" | base64 --decode > "$KEY"
trap 'rm -f "$KEY"; security delete-keychain "$KEYCHAIN" 2>/dev/null || true' EXIT
auth=(--apiKey "$NOTARY_KEY_ID" --apiIssuer "$NOTARY_ISSUER_ID")

if [ "${UPLOAD:-1}" = "0" ]; then
  echo "UPLOAD=0: built and signed, not sent to Apple."
  exit 0
fi
echo "Validating..."
xcrun altool --validate-app -f "$OUT" -t ios "${auth[@]}"
echo "Uploading $NITROGO_VERSION ($NITROGO_BUILD)..."
xcrun altool --upload-app -f "$OUT" -t ios "${auth[@]}"
echo "Uploaded. App Store Connect processes it in 5-30 minutes; then it is in TestFlight."
