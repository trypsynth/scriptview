#!/usr/bin/env python3
"""opencore.py CONFIG [BOOTARGS]: patch OSX-KVM's OpenCore config.plist to
boot Mac OS X 10.6 under QEMU's TCG emulation.

Mount the EFI partition of opencore.img first (hdiutil attach -nomount, then
diskutil mount the first partition), and pass /Volumes/EFI/EFI/OC/config.plist.

- OpenPartitionDxe is turned on, so OpenCore sees the install DVD's HFS+.
- The kernel runs as x86_64.
- TCG's time-stamp counter runs at exactly 1 GHz, which 10.6's kernel takes
  for a CPU too slow to run on. Two patches lower the threshold, 0x3B9BD2D8,
  to 0x10000000: in rtclock's check, and in the commpage's kSlow flag.
- The boot arguments default to "-v keepsyms=1 cpus=1"; add -s for the
  single-user shell, which the install needs.
"""
import plistlib, sys

path = sys.argv[1]
bootargs = sys.argv[2] if len(sys.argv) > 2 else '-v keepsyms=1 cpus=1'
p = plistlib.load(open(path, 'rb'))

for d in p['UEFI']['Drivers']:
    if d.get('Path') == 'OpenPartitionDxe.efi':
        d['Enabled'] = True
        break
else:
    p['UEFI']['Drivers'].append({'Path': 'OpenPartitionDxe.efi', 'Enabled': True, 'Arguments': '', 'Comment': '', 'LoadEarly': False})

p['Kernel']['Scheme']['KernelArch'] = 'x86_64'
patches = [x for x in p['Kernel'].get('Patch', []) if '10.6 TSC' not in x.get('Comment', '')]
for comment, find, replace in [
    ('10.6 TSC: rtclock threshold 1 GHz -> 268 MHz', '4881ffd8d29b3b0f46', '4881ff000000100f46'),
    ('10.6 TSC: commpage kSlow threshold 1 GHz -> 268 MHz', '48813ad8d29b3b0f46c1', '48813a000000100f46c1'),
]:
    patches.append({'Arch': 'x86_64', 'Base': '', 'Comment': comment, 'Count': 1, 'Enabled': True,
                    'Find': bytes.fromhex(find), 'Identifier': 'kernel', 'Limit': 0, 'Mask': b'',
                    'MaxKernel': '10.99.99', 'MinKernel': '10.0.0', 'Replace': bytes.fromhex(replace),
                    'ReplaceMask': b'', 'Skip': 0})
p['Kernel']['Patch'] = patches

p['NVRAM']['Add']['7C436110-AB2A-4BBB-A880-FE41995C9F82']['boot-args'] = bootargs
p['Misc']['Boot']['ShowPicker'] = False
p['Misc']['Boot']['Timeout'] = 0
plistlib.dump(p, open(path, 'wb'))
