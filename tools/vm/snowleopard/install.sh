#!/bin/sh
# install.sh T TOOLS: install Mac OS X 10.6's packages onto the volume at T,
# from their payloads in TOOLS, then turn on sshd with a key for root. Run it
# as root in the install DVD's single-user shell. TOOLS holds BaseSystem.cpio,
# Essentials.cpio, BSD.cpio, and AdditionalEssentials.cpio (each package's
# Payload, from pkgutil --expand, gunzipped), authorized_keys, and
# overrides.plist, which enables com.openssh.sshd.
T=$1; TOOLS=$2
cd "$T" || exit 1
for p in BaseSystem Essentials BSD AdditionalEssentials; do
	echo "== $p"; date
	pax -r -pe -f "$TOOLS/$p.cpio" || echo "pax failed: $p"
done
mkdir -p private/var/root/.ssh
cp "$TOOLS/authorized_keys" private/var/root/.ssh/authorized_keys
chown -R 0:0 private/var/root/.ssh
chmod 700 private/var/root/.ssh; chmod 600 private/var/root/.ssh/authorized_keys
mkdir -p private/var/db/launchd.db/com.apple.launchd
cp "$TOOLS/overrides.plist" private/var/db/launchd.db/com.apple.launchd/overrides.plist
chown -R 0:0 private/var/db/launchd.db
touch private/var/db/.AppleSetupDone
echo "== kextcache"; date
kextcache -m "$T/System/Library/Caches/com.apple.kext.caches/Startup/Extensions.mkext" "$T/System/Library/Extensions" || echo "kextcache failed"
echo "== done"; date
