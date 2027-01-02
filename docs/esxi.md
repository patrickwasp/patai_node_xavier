# A node on ESXi 8

A node can be a virtual machine on ESXi 8 with an NVIDIA card passed through to it. The OVA has the settings below
already picked. They come from a machine that has run an RTX 3090 on ESXi 8.0.1 since March 2026, and the OVA was tested
on the same host and card (Measured, below). Other cards and ESXi 8 updates should work the same way, but haven't been tried.

## Settings that make the card work

| Where in ESXi | Setting | Value | Why |
| --- | --- | --- | --- |
| The host's BIOS | VT-d or AMD IOMMU, and Above 4G decoding | On | ESXi can't pass a card through without the first, or place a big one without the second |
| Host > Manage > Hardware > PCI devices | Passthrough, on the card | On | Hands the card from ESXi to a machine. The OVA can't do this one |
| VM options > Boot options > Firmware | | EFI | A BIOS machine can't place the card's memory window |
| Virtual hardware > Memory | Reserve all guest memory | On | The card writes straight to the machine's memory, so ESXi won't start it otherwise |
| Virtual hardware > Add other device > PCI device | The card | The graphics function only | Its audio function isn't needed |
| VM options > Advanced > Edit configuration | `pciPassthru.use64bitMMIO` | `TRUE` | Lets the card's window sit above 4 GB |
| The same | `pciPassthru.64bitMMIOSizeGB` | `256` | Room for the window: see below |

Memory and CPU hot add stay off. With a card passed through, ESXi has no snapshots of the running machine, no suspend
and no vMotion.

**Not needed:** `hypervisor.cpuid.v0 = "FALSE"` (NVIDIA's driver has run in virtual machines since version 465), a line
in `/etc/vmware/passthru.map`, and ESXi kernel options.

### The size of the window

`pciPassthru.64bitMMIOSizeGB` is a power of two bigger than the card's BAR1, which is the whole of its memory rounded up
when the host has Resizable BAR on. An RTX 3090 has 24 GB and asks for 32 GB. For one card:

| Card's memory | Size |
| --- | --- |
| Up to 48 GB | 128 |
| 64 to 96 GB | 256, the OVA's |
| More than that | 512 |

Too small, and the machine either doesn't start ("Module DevicePowerOn power on failed") or the driver says
`BAR1 is 0M`.

## The card in the OVA

A card passed through the usual way is named by its slot in one host, so an OVA can't carry it. This one uses Dynamic
DirectPath: a list of cards, from which ESXi takes a free one when the machine starts. It works on a host with no vCenter.

- `targets/x86/esxi/gpus.txt` is the list: cards with 6 GB or more that NVIDIA's open module runs, so RTX 20 and GTX 16
  or newer.
- ESXi 8.0.1 takes up to 198 cards in it. With 199 it says only "DevicePowerOn failed", and the machine's log "AH Failed
  to find a suitable device". Ids can't be wildcards.
- A card that isn't in the list: remove the PCI device from the machine and add the card the usual way.

## Importing it

1. Turn on passthrough for the card (the table above). ESXi may want a restart.
2. **Create / Register VM > Deploy a virtual machine from an OVF or OVA file.** Give it the `.ovf` and the `.vmdk`, both
   at once. VMware's own limit for a whole OVA in the browser is about 1 GB, and this one is bigger.
3. Pick the datastore and network, and leave the disk on Thin. Use the host's own SSD if it has room: on a NAS over iSCSI,
   unpacking a big container image held everything else up for minutes.
4. Start it. The node's name, address and claim code are on the machine's screen: claim it in a browser like any other
   (docs/console.md). It asks nothing at import, and an SSH key is added in the console.

It gets 4 CPUs, 16 GB of memory and a disk of up to 200 GB. Change them before the first start if the host needs it: a
node takes up a bigger disk only then.

## Measured

On ESXi 8.0.1 with an RTX 3090, 2027-01-02. "Before" is the machine these settings came from, on Ubuntu 22.04 with NVIDIA's
closed module, 580.159.03. The OVA was `build-image`'s: Ubuntu 26.04 with the open module, 580.196.11.

| | Before | The OVA |
| --- | --- | --- |
| PyTorch, 8192 x 8192 matrix product | 23.2 TFLOPS | 24.0 TFLOPS |
| Memory to the card | 23.4 GB/s | 24.0 GB/s |
| 20 GB held at once | Yes | Yes |
| llama.cpp, Qwen3 4B at 4 bits | Not run | 212 tokens/s, at 337 W |

Start to sign-in took 24 s. The card was still there after the machine was shut down and started again, with no Xid
errors.

**A patai node, without a card.** Version 2027.01.02-x11 on the same host, 2027-01-02, with the card taken out of the import
and 8 GB of memory, because the card was in use. ESXi took the OVA with no errors or warnings. It started by firmware from
ESXi's own disk controller with Secure Boot on, and had its name, address and claim code on the screen 34 s after power on,
with 181 GB for data. It was claimed, took an SSH key, shut down when ESXi asked, and came back in 33 s as the same node.
NVIDIA's 620.70.10 module is signed by Canonical and found no card, as it should. It hasn't run with a card yet.

## Building it

For a patai node, `targets/x86/build-disk <version>` makes `node.qcow2` (docs/x86.md, A virtual machine's disk), and

    targets/x86/esxi/build-ova <folder with node.qcow2> <version>

makes the `.ova`, and the `.ovf` and `.vmdk` in it.

### Plain Ubuntu, to try a host or a card

    targets/x86/esxi/build-image <work folder>                      Ubuntu, the driver, Docker and the container toolkit
    targets/x86/esxi/build-ova <work folder> <version> --ubuntu

It has no console, apps or A/B updates. With `--ubuntu`, **Additional settings** asks for a name, and an SSH key or a
password for the user `ubuntu`: without one of them nobody can sign in. They were given the way ESXi's page writes them
(`guestinfo.ovfEnv`), not by clicking through the page, and the password one wasn't tried.

It needs QEMU with KVM, OVMF, and about 8 GB of disk. Ubuntu's image comes from Ubuntu, checked against its list. The
system boots with Secure Boot on: Canonical signs the driver's module, so nothing has to be enrolled.

The image is built in QEMU for a machine with another disk controller, so its start-up files have to be told to hold
ESXi's (`vmw_pvscsi`), and `install` fails if they don't. `check-image` then starts the finished image with Secure Boot on,
from a SATA disk, because QEMU's firmware can't start from ESXi's controller.
