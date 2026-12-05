# Virtual machines

`osadecompile` is the reference for AppleScript, and it prints some scripts differently on different versions of macOS. Virtual machines run the versions that the Mac doesn't. Each one is set up, used to capture output, and deleted: a VM takes 25 GB or more, and the captured output is all the tests need.

## macOS 12 to 26

On Apple silicon, `tools/corpus/versions.py` runs each version in a VM with tart, from Cirrus Labs' base images, `ghcr.io/cirruslabs/macos-<name>-base`. For each version, it clones the image, starts it with the corpus shared read-only, runs `osacapture` in it, writes the results to `versions/<version>` in the corpus folder, and deletes the VM and the image. `osacapture` does the same on the Mac it runs on, for macOS 27. With `--genterms`, it runs `genterms` in each VM instead, for the [terms](../applescript/terminology.md) of each version.

```
brew install cirruslabs/cli/tart
GOOS=darwin GOARCH=arm64 go build -o ~/scriptview-corpus/osacapture ./tools/corpus/osacapture
python3 tools/corpus/versions.py ~/scriptview-corpus sonoma
```

macOS 12 is the oldest version that runs in a VM on Apple silicon, and needs steps that `versions.py` doesn't take. Its image uses tart's old disk layout, which tart 2.31 and later can't clone: clone it with tart 2.30.6. It has no guest agent, so `tart exec` doesn't reach it, and it can't mount shared folders. Copy the corpus in with `scp` (user `admin`, password `admin`), run `osacapture` there, and copy the results back.

The results are in [Testing AppleScript](applescript.md#versions-of-macos).

## Mac OS X 10.6

Mac OS X 10.6, Snow Leopard, is the oldest version that the steps here install. It runs under QEMU, which emulates an Intel Mac on Apple silicon, headless, with a shell over SSH. It was built in December 2026 to see whether an older `osadecompile` is a better reference for classic scripts. It isn't, for most of them:

- On a sample of 100 classic scripts from AppleScript 1.1 and later, it printed the same as macOS 27 for all but 2, one of them in the format of a date.
- It opened 14 of a sample of 59 AppleScript 1.0 scripts, which macOS 27 doesn't open at all, and failed on the rest with "RefID doesn't match".

So the Mac's own `osadecompile` is the reference for classic scripts, and the VM was deleted. It would be worth building again for AppleScript 1.0 scripts, or to check how an old version printed something. Under emulation, it boots in about 3 minutes. The build takes about an hour, and about 28 GB of disk.

### Building it

The scripts are in `tools/vm/snowleopard`, and work in `~/scriptview-vms`, or the folder that `VMDIR` names.

1. Install QEMU and get OpenCore, the boot loader, from OSX-KVM:

   ```
   brew install qemu
   mkdir ~/scriptview-vms && cd ~/scriptview-vms
   git clone --depth 1 https://github.com/kholia/OSX-KVM.git
   qemu-img convert -O raw OSX-KVM/OpenCore/OpenCore.qcow2 opencore.img
   cp OSX-KVM/OVMF_VARS.fd sl-vars.fd
   ```

2. Download the retail DVD, the archive.org item `mac-os-x-10.6-snow-leopard-retail`, as `snowleopard.iso`.

3. Patch OpenCore's settings. `opencore.py` turns on OpenPartitionDxe, without which OpenCore doesn't see the DVD, and patches the kernel. QEMU's emulated time-stamp counter runs at exactly 1 GHz, and 10.6's kernel takes a CPU that slow for one it can't run on, and hangs. The patches lower the threshold from 1 GHz to 268 MHz in two places, `rtclock` and the commpage. The `-s` boot argument starts the single-user shell, which the install needs.

   ```
   D=$(hdiutil attach -nomount opencore.img | awk 'NR==1{print $1}')
   diskutil mount ${D}s1
   python3 ~/scriptview/tools/vm/snowleopard/opencore.py /Volumes/EFI/EFI/OC/config.plist "-v -s keepsyms=1 cpus=1"
   diskutil eject $D
   ```

4. Make the guest's disk, and a second disk with what the install needs. The DVD's installer doesn't run headless, so the install takes the packages' payloads apart on the Mac, and unpacks them in the guest. Make an RSA key, `id_vm`, for the guest's SSH, and put its public half on the second disk as `authorized_keys`, with `install.sh` and `overrides.plist`, which turns on `com.openssh.sshd`.

   ```
   hdiutil create -size 20g -fs HFS+J -layout GPTSPUD -volname "Snow Leopard" -type UDIF -o sl-disk
   hdiutil create -size 10g -fs HFS+ -volname TOOLS -layout NONE -type UDIF tools.dmg
   hdiutil attach -nobrowse -mountpoint /tmp/sltools tools.dmg
   hdiutil attach -readonly -nobrowse -mountpoint /tmp/sldvd snowleopard.iso
   for p in BaseSystem Essentials BSD AdditionalEssentials; do
     pkgutil --expand /tmp/sldvd/System/Installation/Packages/$p.pkg /tmp/slexp/$p
     gunzip -c /tmp/slexp/$p/Payload > /tmp/sltools/$p.cpio
   done
   ssh-keygen -t rsa -b 2048 -N "" -f id_vm
   cp id_vm.pub /tmp/sltools/authorized_keys
   cp ~/scriptview/tools/vm/snowleopard/install.sh /tmp/sltools/
   hdiutil detach /tmp/sltools; hdiutil detach /tmp/sldvd
   ```

   Detach the DVD on the Mac before booting: QEMU can't open it while it's attached.

5. Boot from the DVD, into its single-user shell. The shell has no way in but the keyboard: 10.6's kernel doesn't write its console to the serial port, so don't add `serial=3`, which sends the shell there, where nothing reads it. `type.py` types through QEMU's monitor, and `mon.py "screendump $PWD/screen.ppm"` saves the screen to read. Press `2` at OpenCore's picker, if it shows, for the DVD. Then mount the two disks and install. `fstyp` tells which disk is which; here `disk1` was the guest's disk and `disk0` the second disk:

   ```
   ~/scriptview/tools/vm/snowleopard/boot.sh snowleopard.iso &
   T=~/scriptview/tools/vm/snowleopard
   $T/type.py "mount_hfs /dev/disk1s2 /Volumes && mkdir -p /Volumes/.tools && mount_hfs /dev/disk0 /Volumes/.tools"
   $T/type.py "sh /Volumes/.tools/install.sh /Volumes /Volumes/.tools > /Volumes/.tools/install.log 2>&1; echo INSTALL-FINISHED"
   ```

   When it finishes, shut the guest down, with `sync; umount /Volumes/.tools; umount /Volumes; halt`, and `mon.py quit`.

6. On the Mac, attach `sl-disk.dmg`, copy `boot.efi` from the DVD to the guest's `System/Library/CoreServices`, and bless it there, `bless --folder … --file …/boot.efi`. Delete `tools.dmg`. Run `opencore.py` again, without `-s`.

7. Boot, and wait for SSH:

   ```
   ~/scriptview/tools/vm/snowleopard/boot.sh &
   ~/scriptview/tools/vm/snowleopard/vssh "sw_vers; which osadecompile"
   ```

   To decompile scripts, send them with `tar` over `vssh`, and run `osadecompile` on each, with a time limit such as `perl -e 'alarm 20; exec @ARGV'`. Its messages about the WindowServer, which a headless guest doesn't have, can be ignored.
