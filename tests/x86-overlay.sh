#!/usr/bin/env bash
# What an x86 node's image is made from, without building it: every file left out is there to leave out, nothing it has
# names what it hasn't got, GRUB can read its configuration, and it picks the slot it should (targets/x86/boot/grub.cfg).
#
#   tests/x86-overlay.sh
set -euo pipefail
export LC_ALL=C
repo=$(cd "$(dirname "$0")/.." && pwd)
x86=$repo/targets/x86
fail() { echo "FAIL: $*" >&2; exit 1; }

while read -r file; do
  [[ -z $file || $file == \#* ]] || [[ -f $repo/overlay/$file ]] || fail "leave-out names $file, which overlay/ hasn't got"
done < "$x86/leave-out"
# A file of the target's own that takes the place of one of overlay/'s, without being left out, is on purpose: say so here.
same=$(comm -12 <(cd "$repo/overlay" && find . -type f | sort) <(cd "$x86/overlay" && find . -type f | sort) | sed 's|^\./||' | paste -sd' ')
[[ $same == "etc/docker/daemon.json etc/modules-load.d/rauc.conf etc/rauc/system.conf etc/systemd/network/20-wired.network" ]] \
  || fail "both overlays have $same"
# A unit this target's image enables has to be in it.
units=$(sed -n '/systemctl enable/,/[^\\]$/p' "$x86/build-rootfs" | grep -o 'patai-[a-z-]*\(\.[a-z]*\)\?' | sort -u)
for unit in $units; do
  [[ $unit == *.* ]] || unit=$unit.service
  ! grep -qx "etc/systemd/system/$unit" "$x86/leave-out" || fail "$unit is left out and enabled"
  [[ -f $repo/overlay/etc/systemd/system/$unit || -f $x86/overlay/etc/systemd/system/$unit ]] || fail "no $unit"
done
echo "ok   the overlays fit"

python3 - "$repo" <<'PY'
import json, glob, os, shutil, subprocess, sys, tempfile
repo = sys.argv[1]
work = tempfile.mkdtemp()
shutil.copytree(f"{repo}/workloads", f"{work}/workloads")
subprocess.run([f"{repo}/targets/x86/retarget", f"{repo}/targets/x86/workloads", f"{work}/workloads"], check=True)
for path in glob.glob(f"{work}/workloads/*/manifest.json"):
    ref = json.load(open(path))["image"]["ref"]
    assert ref.startswith("ghcr.io/") and ref.endswith("-x86"), (path, ref)
    compose = open(os.path.join(os.path.dirname(path), "compose.yaml")).read()
    assert f"image: {ref}\n" in compose and compose.count("image: ") == compose.count("-x86\n"), path
shutil.rmtree(work)
print("ok   every service has an x86 image, and its recipe runs it")
PY

# GRUB itself, running the real configuration with the commands that would leave it replaced.
image=patai/grub-test
docker build -q -t "$image" - >/dev/null <<'DOCKER'
FROM ubuntu:26.04
RUN apt-get update -qq && apt-get install -y -qq --no-install-recommends grub-common grub-pc-bin >/dev/null
DOCKER
# A model of the pick in shell would only agree with itself, so this reads the file's own lines: GRUB's script language is
# close enough to sh from its first set to save_env. The environments are real ones. An empty first is what a power cut
# while it was written leaves.
pick() {
  docker run --rm -v "$x86/boot:/boot-src:ro" -v "$x86/overlay/usr/local/sbin/patai-grubenv:/patai-grubenv:ro" "$image" bash -euc '
    grub-script-check /boot-src/grub.cfg && grub-script-check /boot-src/grub-install.cfg
    prefix=/efi/grub; mkdir -p $prefix
    load_env() { [[ ! -e $2 ]] || eval "$(grub-editenv "$2" list 2>/dev/null | sed "s/=\(.*\)/=\"\1\"/")"; }
    save_env() { saved=nowhere; ! grep -qs "^# GRUB Env" "$2" || { grub-editenv "$2" set "A_TRY=$A_TRY" "B_TRY=$B_TRY"; saved=${2##*/}; }; }
    sed -n "/^set A_OK/,/^save_env/p" /boot-src/grub.cfg | sed "s/^function pick/pick()/; s/^\( *\)set /\1/; s/; then set /; then /g; s/; else set /; else /g; /^regexp/d" > /tmp/pick
    : > $prefix/grubenv
    if [[ -n "$1" ]]; then grub-editenv $prefix/grubenv create; grub-editenv $prefix/grubenv set "$@"; /patai-grubenv; fi
    '"$1"'
    ORDER=; . /tmp/pick; echo "$slot $A_TRY$B_TRY $saved"' - "${@:2}"
}
check() {
  local says=$1 want=$2 then=$3 got
  got=$(pick "$then" "${@:4}")
  [[ $got == "$want" ]] || fail "$says: $got, not $want"
  echo "ok   $says"
}
check "the first slot, and one try taken"     "A 10 grubenv" "" "ORDER=A B" A_OK=1 B_OK=1 A_TRY=0 B_TRY=0
check "an update's last try"                  "B 03 grubenv" "" "ORDER=B A" A_OK=1 B_OK=1 A_TRY=0 B_TRY=2
check "rolled back after three"               "A 13 grubenv" "" "ORDER=B A" A_OK=1 B_OK=1 A_TRY=0 B_TRY=3
check "a slot marked bad is passed over"      "A 20 grubenv" "" "ORDER=B A" A_OK=1 B_OK=0 A_TRY=1 B_TRY=0
check "with no tries left, it starts over"    "B 01 grubenv" "" "ORDER=B A" A_OK=1 B_OK=1 A_TRY=3 B_TRY=3
check "damaged, it goes by the copy"          "B 02 grubenv.kept" ": > /efi/grub/grubenv" "ORDER=B A" A_OK=1 B_OK=1 A_TRY=0 B_TRY=1
check "and Linux puts it back from that"      "B 02 grubenv" ": > /efi/grub/grubenv; /patai-grubenv 2>/dev/null" "ORDER=B A" A_OK=1 B_OK=1 A_TRY=0 B_TRY=1
check "both damaged, it starts A"             "A 10 nowhere" "" ""
check "and Linux makes both again"            "A 10 grubenv" "/patai-grubenv 2>/dev/null" ""
echo OK
