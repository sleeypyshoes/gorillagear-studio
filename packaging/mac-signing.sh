#!/bin/bash
# Makes what signs Studio for the Mac. Run it on your own computer (a Mac's Terminal, or Git Bash on Windows). Steps: docs/signing.md
#
#   bash mac-signing.sh           first: makes a key, and the request file to give to Apple
#   bash mac-signing.sh finish    after Apple's three files are in the folder: copies the one thing GitHub needs
#
# Everything stays in a folder called "Studio signing" in your home folder. Nothing is sent anywhere.
set -euo pipefail
umask 077
export MSYS_NO_PATHCONV=1       # or Git Bash takes "/CN=" for a folder
mkdir -p "$HOME/Studio signing"
cd "$HOME/Studio signing"

if [ "${1:-}" != finish ]; then
  if [ -e signing.key ]; then echo "There is a key here already, so nothing was changed: $PWD"; exit 1; fi
  openssl genrsa -out signing.key 2048 2>/dev/null
  openssl req -new -key signing.key -subj "/CN=GORILLAGEAR Studio" -out request.certSigningRequest
  echo "Made. Give Apple this file, twice: $PWD/request.certSigningRequest"
  echo "Never send anyone signing.key."
  exit
fi

application='' installer=''
for file in *.cer; do
  [ -e "$file" ] || { echo "Apple's two .cer files aren't in $PWD yet"; exit 1; }
  name=$(openssl x509 -inform DER -in "$file" -noout -subject)
  if [ "$(openssl x509 -inform DER -in "$file" -noout -pubkey)" != "$(openssl rsa -in signing.key -pubout 2>/dev/null)" ]; then
    echo "$file wasn't made from the request in this folder"; exit 1
  fi
  case $name in
    *"Developer ID Application"*) application=$file ;;
    *"Developer ID Installer"*) installer=$file ;;
  esac
done
[ -n "$application" ] || { echo "The Developer ID Application certificate isn't in $PWD"; exit 1; }
[ -n "$installer" ] || { echo "The Developer ID Installer certificate isn't in $PWD"; exit 1; }
keys=(AuthKey_*.p8)
[ -e "${keys[0]}" ] && [ ${#keys[@]} = 1 ] || { echo "One AuthKey_....p8 file is needed in $PWD"; exit 1; }
id=${keys[0]#AuthKey_}
id=${id%.p8}
read -r -p "Paste the Issuer ID, then press Enter: " issuer
issuer=$(tr -d '[:space:]' <<< "$issuer")
[[ $issuer =~ ^[0-9a-fA-F-]{36}$ ]] || { echo "That isn't an Issuer ID. It looks like 12345678-abcd-abcd-abcd-123456789012"; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
one() { openssl base64 -A -in "$1"; }
openssl x509 -inform DER -in "$application" -out "$work/application.pem"
openssl x509 -inform DER -in "$installer" -out "$work/installer.pem"
password=$(openssl rand -hex 16)
# A Mac can't read the newer kind that OpenSSL 3 makes by itself
PASSWORD=$password openssl pkcs12 -export -inkey signing.key -in "$work/application.pem" -certfile "$work/installer.pem" \
  -keypbe PBE-SHA1-3DES -certpbe PBE-SHA1-3DES -macalg sha1 -passout env:PASSWORD -out "$work/both.p12"
printf '{"p12":"%s","password":"%s","key":"%s","key_id":"%s","issuer":"%s"}' \
  "$(one "$work/both.p12")" "$password" "$(one "${keys[0]}")" "$id" "$issuer" > "$work/all"
if command -v pbcopy >/dev/null; then one "$work/all" | pbcopy; else one "$work/all" | clip.exe; fi
echo "Copied. Paste it into GitHub as the secret MAC_SIGNING, then copy something else."
