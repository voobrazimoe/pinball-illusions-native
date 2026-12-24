"""Turn a flat 32-bit pMAX program or table module into NASM source that
rebuilds it byte for byte.

Usage: python3 asm32.py ILLUSION.386|T00n.BPC OUTDIR

Finds the code with dis32.py and hints/NAME.hints, writes OUTDIR/NAME.asm,
assembles it and compares the result with the original. An instruction NASM
encodes differently is written as bytes with the instruction in a comment.
The source comes from your own copy of the game and stays out of version control.
"""
import os
import re
import struct
import subprocess
import sys
import tempfile

import dis32

REGS = {8: ['al', 'cl', 'dl', 'bl', 'ah', 'ch', 'dh', 'bh'],
        16: ['ax', 'cx', 'dx', 'bx', 'sp', 'bp', 'si', 'di'],
        32: ['eax', 'ecx', 'edx', 'ebx', 'esp', 'ebp', 'esi', 'edi']}
OPS = {0x02: 'add', 0x0A: 'or', 0x12: 'adc', 0x1A: 'sbb', 0x22: 'and',
       0x2A: 'sub', 0x32: 'xor', 0x3A: 'cmp', 0x8A: 'mov'}
STRINGS = ('movs', 'stos', 'lods', 'scas', 'cmps', 'ins', 'outs')
PRELUDE = """; made by asm32.py from the player's own copy
cpu 686
bits 32
org 0

; register to register with the direction bit set, as the original has it:
; "rr or, bx, bp" is or bx, bp
""" + '\n'.join(
    ['%%define RN_%s %d' % (r, i) for w in REGS.values() for i, r in enumerate(w)]
    + ['%%define OP_%s 0x%02X' % (m, o) for o, m in OPS.items()]
    + ['%macro rr 3', '    db OP_%1 + 1, 0xC0 | (RN_%2 << 3) | RN_%3', '%endmacro',
       '%macro rr8 3', '    db OP_%1, 0xC0 | (RN_%2 << 3) | RN_%3', '%endmacro',
       '%macro rr16 3', '    db 0x66, OP_%1 + 1, 0xC0 | (RN_%2 << 3) | RN_%3',
       '%endmacro', ''])


def nasm(i, raw):
    """NASM texts to try for a non-branch instruction."""
    m, o = i.mnem, i.ops
    body = raw[1:] if raw[:1] == b'\x66' else raw
    if len(body) == 2 and body[1] >= 0xC0 and body[0] & ~1 in OPS:
        a, b = [x.strip() for x in o.split(',')]
        kind = 'rr8' if not body[0] & 1 else 'rr16' if raw[0] == 0x66 else 'rr'
        yield '%s %s, %s, %s' % (kind, m, a, b)
    last = m.split()[-1]
    if last.startswith(STRINGS) and len(last) in (4, 5, 6) and last[-1] in 'bwd':
        yield ('fs ' if raw[0] == 0x64 else 'gs ' if raw[0] == 0x65 else
               'cs ' if raw[0] == 0x2E else 'es ' if raw[0] == 0x26 else '') + m
        return
    o = o.replace(' ptr ', ' ')
    o = re.sub(r'\b([cdefgs]s):\[', r'[\1:', o)
    if m in ('lds', 'les', 'lss', 'lfs', 'lgs'):
        o = o.replace('ptr ', '')
    if m in ('call', 'jmp') and o.startswith('ptr '):
        yield '%s far %s' % (m, o[4:])
        return
    if m == 'lea':
        o = re.sub(r'\b(dword|word|byte) ', '', o)
    if m in ('rol', 'ror', 'rcl', 'rcr', 'shl', 'shr', 'sar', 'sal') and ',' not in o:
        o += ', 1'
    m = {'pushal': 'pusha', 'popal': 'popa', 'iretd': 'iret', 'sal': 'shl'}.get(m, m)
    yield (m + ' ' + o).strip()
    if m in ('xchg', 'test') and ',' in o:
        a, b = [x.strip() for x in o.split(',', 1)]
        yield '%s %s, %s' % (m, b, a)
    p = o.rsplit(', ', 1)
    if len(p) == 2 and re.match(r'-?(0x)?[0-9a-f]+$', p[1]):
        for size in ('dword', 'word', 'byte'):
            yield '%s %s, strict %s %s' % (m, p[0], size, p[1])
    for size in ('dword', 'byte'):
        yield (m + ' ' + re.sub(r'\[((?:\w\w:)?)', lambda x: '[%s %s' % (size, x.group(1)), o)).strip()
    if raw[:1] == b'\x67' or raw[1:2] == b'\x67':
        q = re.sub(r'0xffff([0-9a-f]{4})\b', r'0x\1', o)
        yield '%s %s' % (m, re.sub(r'\[((?:\w\w:)?)', r'[word \1', q))
        for r32, r16 in zip(REGS[32], REGS[16]):
            q = re.sub(r'(\[[^\]]*)\b%s\b' % r32, r'\1%s' % r16, q)
        yield '%s %s' % (m, q)
    if '[ds:' in o or '[ss:' in o:
        yield 'ds %s %s' % (m, o.replace('[ds:', '['))


def assemble(lines):
    """Bytes of each line; None where NASM refuses it."""
    lines = list(lines)
    with tempfile.TemporaryDirectory() as t:
        src, lst = os.path.join(t, 'a.asm'), os.path.join(t, 'a.lst')
        skip = set()
        while True:
            pre = PRELUDE + '\n'
            head = pre.count('\n')
            open(src, 'w').write(pre + '\n'.join(
                'nop' if k in skip else l for k, l in enumerate(lines)) + '\n')
            r = subprocess.run(['nasm', '-Ox', '-w-all', '-f', 'bin', src, '-o',
                                os.path.join(t, 'a.bin'), '-l', lst],
                               capture_output=True, text=True)
            if r.returncode == 0:
                break
            bad = {int(x) - 1 - head for x in re.findall(r'^[^:]+:(\d+): error', r.stderr, re.M)}
            if not bad - skip:
                raise SystemExit(r.stderr[:1500])
            skip |= bad
        out, macro = {}, re.compile(r'^\s*(\d+)\s+([0-9A-F]{8})\s+([0-9A-F\[\]()-]+)')
        for l in open(lst):
            x = macro.match(l[:40])
            if x:
                n = int(x.group(1)) - 1 - head
                hx = re.sub(r'[^0-9A-F]', '', x.group(3))
                out[n] = out.get(n, b'') + bytes.fromhex(hx)
        return [None if k in skip else out.get(k) for k in range(len(lines))]


def encodings(image, addrs):
    """NASM text for each non-branch instruction that has one."""
    todo = {}
    for a in addrs:
        raw = image.img[a:a + image.insns[a].size]
        todo.setdefault(raw, list(dict.fromkeys(nasm(image.insns[a], raw))))
    # The rr macros spell out their bytes; the final comparison covers them.
    done, k = {r: t[0] for r, t in todo.items() if t[0].startswith('rr')}, 0
    while True:
        batch = [(r, t[k]) for r, t in todo.items() if r not in done and len(t) > k]
        if not batch:
            return done
        for (r, t), got in zip(batch, assemble(t for _, t in batch)):
            if got == r:
                done[r] = t
        k += 1


def branch(i, raw, label):
    m = i.mnem
    if m == 'call':
        return 'call ' + label if raw[0] == 0xE8 else None
    if m.startswith('loop') or m in ('jecxz', 'jcxz'):
        return '%s %s' % (m, label) if len(raw) == 2 else None
    if raw[0] == 0xEB or raw[0] & 0xF0 == 0x70:
        return '%s short %s' % (m, label)
    if raw[0] == 0xE9 or raw[0] == 0x0F:
        return '%s near %s' % (m, label)
    return None


def source(image, hints):
    names = dict(hints['name'])
    names.update({a: v for a, v in hints['var'].items() if a not in image.insns})

    def label(a):
        return names[a][0] if a in names else 'L_%05X' % a

    flat = [a for a, i in image.insns.items() if i.target is None]
    text = encodings(image, flat)
    lines, raw_count, a, n = [PRELUDE], 0, 0, len(image.img)
    labels = {x for x in image.labels if x in image.insns} | set(names)
    inside = sorted(x for x in image.labels if x not in image.insns and x < n)
    for x in inside:
        lines.append('L_%05X equ 0x%X' % (x, x))
    while a < n:
        if a in labels:
            if a in names and names[a][1]:
                lines.append('; ' + names[a][1])
            lines.append(label(a) + ':')
        i = image.insns.get(a)
        if i:
            raw = image.img[a:a + i.size]
            if i.target is None:
                t = text.get(raw)
            else:
                t = branch(i, raw, label(i.target)) if i.target < n else None
            if t is None:
                raw_count += 1
                t = 'db %s ; %s %s' % (','.join('0x%02X' % b for b in raw), i.mnem, i.ops)
            lines.append('    %-48s; %05X' % (t, a))
            a += i.size
            continue
        b = a + 1
        while b < n and b not in image.insns and b not in labels and b - a < 16:
            b += 1
        lines.append('    db ' + ','.join('0x%02X' % x for x in image.img[a:b]))
        a = b
    return '\n'.join(lines) + '\n', raw_count


def main(path, outdir):
    image = dis32.Image(path)
    hints = dis32.read_hints(os.path.join(os.path.dirname(os.path.abspath(__file__)), '..',
                                          'hints', os.path.basename(path) + '.hints'))
    dis32.find(image, hints)
    src, raw = source(image, hints)
    os.makedirs(outdir, exist_ok=True)
    base = os.path.join(outdir, image.name)
    open(base + '.asm', 'w').write(src)
    subprocess.run(['nasm', '-Ox', '-w-all', '-f', 'bin', base + '.asm', '-o', base + '.img'], check=True)
    out = image.header + open(base + '.img', 'rb').read() + image.tail
    same = out == image.data
    print('%s: %d instructions, %d bytes of code, %d written as bytes, identical: %s' % (
        os.path.basename(path), len(image.insns), len(image.owner), raw, same))
    if not same:
        k = next(k for k in range(len(out)) if k >= len(image.data) or out[k] != image.data[k])
        print('  first difference at %X' % (k - len(image.header)))
    return same


if __name__ == '__main__':
    sys.exit(0 if main(sys.argv[1], sys.argv[2]) else 1)
