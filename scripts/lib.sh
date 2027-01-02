# Shared settings for scripts/. Source it; don't run it.
repo=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

l4t_version=35.6.2
cti_release=V001
cti_version=AGX-${l4t_version}-${cti_release}
board_config=cti/xavier/rogue/base   # CTI profile for a commercial AGX Xavier on Rogue
cti_source=cti-l4t-src-${cti_version,,}.tgz   # CTI's kernel source, which docker/kernel builds (docs/kernel.md)
kernel_build=1   # one more for each change to what docker/kernel builds, so an image tag always means one kernel

# The kind of node to build for, a folder in targets/ (docs/x86.md). The Xavier's files keep their plain names.
target=${PATAI_TARGET:-xavier}
target_file=$repo/targets/$target/target.json
[[ -f $target_file ]] || { echo "PATAI_TARGET: there's no $target_file." >&2; exit 2; }
target_value() { python3 -I -c 'import json, sys; print(json.load(open(sys.argv[1]))[sys.argv[2]])' "$target_file" "$1"; }
compatible=$(target_value compatible)
channel_file=$(target_value channel_file)
suffix=
[[ $target == xavier ]] || suffix=-$target

github_repo=patrickwasp/patai_node_xavier
registry=ghcr.io/$github_repo
image="$registry:l4t-${l4t_version}-cti-${cti_release,,}-kernel${kernel_build}"
image_latest="$registry:latest"
image_host="$registry:host"
ubuntu_base=cache/ubuntu/ubuntu-base-20.04.5-base-arm64.tar.gz   # in vendor/MANIFEST
# The CUDA runtime the GPU services share (workloads/cuda-base), as scripts/publish-workloads pushes it.
cuda_base=ghcr.io/patrickwasp/patai-cuda-base:11.4
[[ $target == xavier ]] || cuda_base=ghcr.io/patrickwasp/patai-cuda-base:13.5$suffix
# A service's image: the one its recipe names, which is the Xavier's, or the same with another node's name on its tag.
image_ref() {
  echo "$(python3 -I -c 'import json, sys; print(json.load(open(sys.argv[1]))["image"]["ref"])' \
    "$repo/workloads/$1/manifest.json")$suffix"
}


# Recovery-mode USB ID of a Jetson AGX Xavier (APX).
recovery_usb_id=0955:7019

# Run a command in the flashing image with the host's /dev (USB re-enumerates during a
# flash, and flash.sh uses loop devices), host networking and the repo at /repo.
l4t_run() {
  local tty=()
  [[ -t 0 && -t 1 ]] && tty=(-t)
  docker run --rm -i "${tty[@]}" --privileged --network host \
    -v /dev:/dev -v "$repo:/repo" "$image" "$@"
}

in_recovery() { lsusb -d "$recovery_usb_id" >/dev/null 2>&1; }

# Where a version's images are left, and the bundle's name there and on a file server.
products=$(realpath -m "${PATAI_OUT:-$repo/out}${suffix:+/$target}")
product_dir() { echo "$products/$1"; }
bundle_name() { echo "patai-$1$suffix.raucb"; }

# RAUC built for a platform (arm64 for the rootfs, amd64 to sign bundles, or with a base image for a node that has it). The repo's
# .dockerignore keeps the rest of vendor/ out of the normal build context, so this sends its own.
rauc_version=$(sed -n 's/^ARG RAUC=//p' "$repo/docker/rauc.Dockerfile")
rauc_image() { echo "patai/rauc:$rauc_version-$1${2:+-$2}"; }
build_rauc() {
  tar -C "$repo" -cf - docker/rauc.Dockerfile "vendor/rauc/rauc-$rauc_version.tar.xz" \
    | docker build -q --platform "linux/$1" ${2:+--build-arg BASE="$2"} -t "$(rauc_image "$1" ${2:+node})" -f docker/rauc.Dockerfile -
}


# Tailscale for the unit, from its tagged source, as RAUC is (docker/tailscale.Dockerfile).
tailscale_version=$(sed -n 's/^ARG TAILSCALE=//p' "$repo/docker/tailscale.Dockerfile")
tailscale_image="patai/tailscale:$tailscale_version-$(target_value arch)"
build_tailscale() {
  tar -C "$repo" -cf - docker/tailscale.Dockerfile "vendor/tailscale/tailscale-$tailscale_version.tar.gz" \
    | docker build -q --build-arg TARGET_ARCH="$(target_value arch)" -t "$tailscale_image" -f docker/tailscale.Dockerfile -
}

# The console for the node. As with RAUC, this sends its own build context: of targets/, only what the console reads, or any
# change there would build it again.
console_image=patai/console:build
build_console() {
  tar -C "$repo" --exclude=console/web/node_modules --exclude=console/web/.svelte-kit --exclude=console/web/build \
    --exclude='console/internal/web/dist/*' -cf - docker/console.Dockerfile console workloads apps \
    $(cd "$repo" && echo targets/*/target.json) \
    | docker build -q --build-arg TARGET_ARCH="$(target_value arch)" -t "$console_image" -f docker/console.Dockerfile -
}

# Words of the builder's names, of 4 letters or more, for check-rootfs to look for.
builder_names() {
  { id -un; getent passwd "$(id -un)" | cut -d: -f5; git -C "$repo" config user.name || true; } \
    | tr -c 'A-Za-z\n' ' ' | tr ' ' '\n' | awk 'length >= 4' | sort -fu \
    | grep -v -i -x -e root -e user -e ubuntu -e admin -e docker -e builder -e runner -e coder | tr '\n' ' ' || true
}
