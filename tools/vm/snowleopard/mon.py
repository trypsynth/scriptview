#!/usr/bin/env python3
"""mon.py CMD...: send commands to the QEMU monitor and print the replies.

For example, to save the guest's screen: mon.py "screendump $PWD/screen.ppm",
then sips -s format png screen.ppm --out screen.png.
"""
import os, socket, sys, time

s = socket.socket(socket.AF_UNIX)
s.connect(os.path.join(os.environ.get('VMDIR', os.path.expanduser('~/scriptview-vms')), 'monitor.sock'))
s.settimeout(1)


def drain():
    out = b''
    try:
        while True:
            out += s.recv(65536)
    except socket.timeout:
        return out.decode('latin-1')


drain()
for c in sys.argv[1:]:
    s.sendall(c.encode() + b'\n')
    time.sleep(0.5)
    print(drain())
