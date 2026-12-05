#!/usr/bin/env python3
"""type.py TEXT...: type each TEXT into the guest's keyboard, then Return,
through the QEMU monitor's sendkey. The guest's single-user shell has no
other way in: 10.6's kernel doesn't write its console to the serial port."""
import os, socket, sys, time

names = {' ': 'spc', '\n': 'ret', '-': 'minus', '=': 'equal', '/': 'slash', '.': 'dot', ',': 'comma',
         ';': 'semicolon', "'": 'apostrophe', '`': 'grave_accent', '\\': 'backslash', '[': 'bracket_left',
         ']': 'bracket_right', '\t': 'tab'}
shifted = {'!': '1', '@': '2', '#': '3', '$': '4', '%': '5', '^': '6', '&': '7', '*': '8', '(': '9', ')': '0',
           '_': 'minus', '+': 'equal', '{': 'bracket_left', '}': 'bracket_right', '|': 'backslash', ':': 'semicolon',
           '"': 'apostrophe', '~': 'grave_accent', '<': 'comma', '>': 'dot', '?': 'slash'}


def key(c):
    if c in shifted:
        return 'shift-' + names.get(shifted[c], shifted[c])
    if c.isupper():
        return 'shift-' + c.lower()
    return names.get(c, c)


s = socket.socket(socket.AF_UNIX)
s.connect(os.path.join(os.environ.get('VMDIR', os.path.expanduser('~/scriptview-vms')), 'monitor.sock'))
for text in sys.argv[1:]:
    for c in text + '\n':
        s.sendall(('sendkey ' + key(c) + '\n').encode())
        time.sleep(0.03)
time.sleep(0.5)
