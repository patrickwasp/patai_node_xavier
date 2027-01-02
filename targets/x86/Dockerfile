# What builds an x86 node's images (targets/x86/build-product): Ubuntu 26.04, the release they hold, with GNU's coreutils,
# which the scripts are written for.
FROM ubuntu:26.04@sha256:a8417def3fc37c2d8cf513fe69ef871d415a45a27847779fae461c5047710edd
RUN apt-get update \
 && apt-get install -y --no-install-recommends --allow-remove-essential coreutils-from-gnu coreutils-from-uutils- \
 && apt-get install -y --no-install-recommends mmdebstrap ubuntu-keyring ca-certificates e2fsprogs dosfstools mtools fdisk \
      util-linux grub-common grub2-common grub-pc-bin zstd python3 file udev qemu-utils
