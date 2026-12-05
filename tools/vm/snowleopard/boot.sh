#!/bin/bash
# boot.sh [DVD]: boot the Mac OS X 10.6 guest headless under QEMU, with SSH
# on localhost:2222 and the QEMU monitor on monitor.sock. With DVD, the
# install disc is attached too. See docs/testing/virtual-machines.md.
#
# The folder, $VMDIR or ~/scriptview-vms, holds OSX-KVM (a clone of
# github.com/kholia/OSX-KVM), its OpenCore image as opencore.img (patched by
# opencore.py), sl-vars.fd (a copy of OSX-KVM/OVMF_VARS.fd), the guest's disk
# as sl-disk.dmg, and, while installing, tools.dmg, a disk with the package
# payloads and install.sh.
cd "${VMDIR:-$HOME/scriptview-vms}" || exit 1
# Apple's SMC key, which macOS checks for. OSX-KVM's boot script has it.
osk=$(grep -o 'osk="[^"]*"' OSX-KVM/OpenCore-Boot.sh | head -1)
args=(
  -accel tcg,thread=multi,tb-size=1024 -m 4096 -smp 1
  -cpu Penryn,vendor=GenuineIntel,+ssse3,+sse4.1,+sse4.2
  -machine q35
  -device "isa-applesmc,$osk"
  -drive if=pflash,format=raw,readonly=on,file=OSX-KVM/OVMF_CODE_4M.fd
  -drive if=pflash,format=raw,file=sl-vars.fd
  -smbios type=2
  -device ich9-ahci,id=sata
  -drive id=oc,if=none,snapshot=on,format=raw,file=opencore.img -device ide-hd,bus=sata.0,drive=oc
  -drive id=hd,if=none,format=raw,file=sl-disk.dmg -device ide-hd,bus=sata.1,drive=hd
  -netdev user,id=net0,hostfwd=tcp:127.0.0.1:2222-:22 -device e1000-82545em,netdev=net0
  -usb -device usb-kbd -device usb-tablet
  -vga std -display none
  -monitor unix:monitor.sock,server=on,wait=off
)
if [ -f tools.dmg ]; then
  args+=(-drive id=tools,if=none,format=raw,file=tools.dmg -device ide-hd,bus=sata.3,drive=tools)
fi
if [ -n "$1" ]; then
  args+=(-drive id=dvd,if=none,format=raw,readonly=on,file="$1" -device ide-cd,bus=sata.2,drive=dvd)
fi
rm -f monitor.sock
exec qemu-system-x86_64 "${args[@]}"
