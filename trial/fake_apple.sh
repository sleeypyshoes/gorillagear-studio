#!/bin/bash
# stands in for Apple: signs the request as both kinds of certificate
set -euo pipefail
bash packaging/mac-signing.sh
d="$HOME/Studio signing"; t=$(mktemp -d)
openssl genrsa -out $t/ca.key 2048 2>/dev/null
openssl req -x509 -new -key $t/ca.key -subj "/CN=Fake Apple" -days 9 -out $t/ca.pem
for k in Application Installer; do
  use=codeSigning; [ $k = Installer ] && use=1.2.840.113635.100.4.13
  printf "keyUsage=critical,digitalSignature\nextendedKeyUsage=critical,$use\n" > $t/ext
  openssl req -new -key "$d/signing.key" -subj "/CN=Developer ID $k: A Person (ABCDE12345)" -out $t/r.csr
  openssl x509 -req -in $t/r.csr -CA $t/ca.pem -CAkey $t/ca.key -CAcreateserial -days 9 -extfile $t/ext -outform DER -out "$d/developerID_$k.cer" 2>/dev/null
done
openssl ecparam -name prime256v1 -genkey -noout | openssl pkcs8 -topk8 -nocrypt -out "$d/AuthKey_ABC123DEFG.p8"
cp $t/ca.pem trial/ca.pem
echo 12345678-abcd-abcd-abcd-123456789012 | bash packaging/mac-signing.sh finish
