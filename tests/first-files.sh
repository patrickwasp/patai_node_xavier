#!/usr/bin/env bash
# What a node keeps from its first start (patai-identity, patai-console-prepare), on the Xavier's Ubuntu: a second start
# changes none of it, and neither does what a power cut leaves behind.
#
#   tests/first-files.sh
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
docker run --rm -i --privileged --tmpfs /persist -v "$repo/overlay/usr/local/sbin:/sbin-here:ro" ubuntu:20.04 bash -euo pipefail <<'IN'
fail() { echo "FAIL: $*" >&2; exit 1; }
useradd -r patai-api; useradd admin; mkdir -p /etc/ssh /persist/provision
umount /etc/hosts /etc/hostname
# Like ssh-keygen -A, it makes what's missing or empty.
cat > /usr/local/bin/ssh-keygen <<'KEYS'
#!/bin/bash
for key in rsa ed25519; do [[ -s /etc/ssh/ssh_host_${key}_key ]] || echo "$RANDOM$RANDOM" | tee /etc/ssh/ssh_host_${key}_key > /etc/ssh/ssh_host_${key}_key.pub; done
KEYS
printf '#!/bin/sh\n' | tee /usr/local/bin/hostname > /dev/null
chmod +x /usr/local/bin/*
echo 0123456789abcdef0123456789abcdef > /etc/machine-id
start() { /sbin-here/patai-identity 2>/dev/null; /sbin-here/patai-console-prepare; }
held() { find /persist -type f -exec md5sum {} + | sort -k2; }
provision=/persist/provision console=/persist/console identity=/persist/identity
echo AAAAA-BBBBB > $provision/claim-code; echo cert > $provision/console-cert.pem; echo key > $provision/console-key.pem

start; first=$(held); name=$(< /etc/hostname)
[[ $(stat -c '%U %a' $console/claim-code $console/tls.key | sort -u) == "patai-api 600" && -z $(ls $provision) ]] || fail "what provisioning left wasn't taken in"
start; [[ $(held) == "$first" ]] || fail "a second start changed something"
echo "ok   a second start changes nothing"

: > $identity/ssh_host_ed25519_key; : > /etc/ssh/ssh_host_ed25519_key; start
[[ ! $(find $identity -empty) && $(< /etc/hostname) == "$name" ]] || fail "an empty key stayed, or the name changed"
echo "ok   keys a power cut left empty are made again"

mv $console/claim-code $provision/; : > $console/.claim-code.tmp; start
[[ $(< $console/claim-code) == AAAAA-BBBBB && $(ls -A $console) != *tmp* ]] || fail "a cut before the move lost the claim code"
echo NEW > $provision/claim-code; start
[[ $(< $console/claim-code) == AAAAA-BBBBB && -z $(ls $provision) ]] || fail "a code took the place of one already there"
echo "ok   the claim code is kept through a power cut, and never replaced"
echo OK
IN
