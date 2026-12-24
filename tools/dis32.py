"""Find the code of a flat 32-bit pMAX program or table module.

Import it: load(path) returns an Image, scan(image, hints) fills
image.insns. Code is found by control flow from the entry points, then from
code addresses that instructions store or that jump tables hold. A guessed
address counts only if everything reachable from it decodes cleanly.
"""
import collections
import os
import struct

import capstone
from capstone import x86

Ins = collections.namedtuple('Ins', 'size mnem ops imm target mem')

# What the compiler of this program emits. Text read as code falls outside.
RARE = {'arpl', 'bound', 'insb', 'insd', 'insw', 'outsd', 'aaa',
        'aas', 'aad', 'into', 'int3', 'int1', 'salc', 'hlt',
        'enter', 'leave', 'lcall', 'ljmp', 'iret', 'sahf',
        'jo', 'jno', 'jp', 'jnp', 'loope', 'lock', 'icebp',
        'popaw', 'pushaw', 'cmc', 'wait', 'lfs', 'lgs', 'lss'}


class Image:
    def __init__(self, path):
        d = open(path, 'rb').read()
        self.path, self.data = path, d
        self.name = os.path.splitext(os.path.basename(path))[0]
        if path.upper().endswith('.386'):
            size = struct.unpack_from('<I', d, 4)[0]
            self.header, self.img = d[:0x24], d[0x24:0x24 + size]
            self.tail = d[0x24 + size:]
            self.selectors = {struct.unpack_from('<I', self.tail, 5 * i)[0]
                              for i in range(len(self.tail) // 5)}
            self.pointers = None
            self.entries = [struct.unpack_from('<I', d, 20)[0] or 0x2A3]
        else:
            self.header, self.img, self.tail = b'', d, b''
            self.selectors = set()
            r = open(path[:-4] + '.REL', 'rb').read()
            self.pointers = set(struct.unpack('<%dI' % (len(r) // 4), r[:len(r) // 4 * 4]))
            self.entries = []
        self.insns = {}
        self.owner = {}
        self.labels = set()
        self.starts = set()     # labels that something other than a jump names
        self.tables = {}        # code addresses by the address of their table
        self.refused = {}
        self.nocode = []


FAR = 0x100000    # no table or variable lies above this

_md = capstone.Cs(capstone.CS_ARCH_X86, capstone.CS_MODE_32)
_md.detail = True


def decode(image, a, cache={}):
    key = (image.path, a)
    if key in cache:
        return cache[key]
    r = None
    for i in _md.disasm(image.img[a:a + 16], a, 1):
        imm = target = mem = None
        flow = (i.group(x86.X86_GRP_JUMP) or i.group(x86.X86_GRP_CALL)
                or i.mnemonic in ('loop', 'loope', 'jecxz', 'jcxz'))
        for o in i.operands:
            if o.type == x86.X86_OP_IMM:
                if flow:
                    target = o.imm & 0xFFFFFFFF
                elif i.imm_size == 4:
                    imm = o.imm & 0xFFFFFFFF
            elif o.type == x86.X86_OP_MEM and i.disp_size == 4:
                mem = (o.mem.disp & 0xFFFFFFFF, o.mem.base, o.mem.index, o.mem.scale)
        r = Ins(i.size, i.mnemonic, i.op_str, imm, target, mem)
    cache[key] = r
    return r


def ends(m):
    return m in ('jmp', 'ljmp', 'hlt') or m.startswith('ret') or m.startswith('iret')


def exits(image, a, i):
    """int 93h with AX=0 (pMAX) or int 21h AH=4Ch: the program ends."""
    if i.mnem != 'int':
        return False
    b = image.img
    return ((b[a + 1] == 0x93 and b[a - 4:a] == b'\x66\xb8\0\0')
            or (b[a + 1] == 0x21 and b[a - 2:a] == b'\xb4\x4c'))


def flow(image, start, strict):
    """Everything reachable from start that is not known yet, or None (with
    the reason in image.refused) when strict and something looks wrong."""
    new, own, work, labels = {}, {}, [start], {start}

    def refuse(why):
        image.refused[start] = why
        return None

    while work:
        a = work.pop()
        while a not in new and a not in image.insns:
            if a >= len(image.img) or a in own or a in image.owner:
                if strict:
                    return refuse('overlap at %X' % a)
                break
            i = decode(image, a)
            if i is None:
                if strict:
                    return refuse('no instruction at %X' % a)
                break
            span = range(a, a + i.size)
            if strict:
                if i.mnem.split()[-1] in RARE or image.img[a:a + 2] == b'\0\0':
                    return refuse('%s at %X' % (i.mnem, a))
                if i.mnem in ('call', 'jmp') and i.target is None and not (
                        i.mem or '-' not in i.ops):
                    return refuse('odd %s at %X' % (i.mnem, a))
                if i.mem and FAR < i.mem[0] < 0xFFFF0000:
                    return refuse('odd address at %X' % a)
                if i.target is not None and i.target >= len(image.img):
                    return refuse('target of %X' % a)
                if any(k in own or k in image.owner for k in span):
                    return refuse('overlap at %X' % a)
            new[a] = i
            for k in span:
                own[k] = a
            if i.target is not None and i.target < len(image.img):
                work.append(i.target)
                labels.add(i.target)
            if ends(i.mnem) or exits(image, a, i):
                break
            a += i.size
    return new, own, labels


def add(image, start, strict=True):
    if strict and any(a <= start < b for a, b in image.nocode):
        return False
    if start in image.insns:
        image.labels.add(start)
        image.starts.add(start)
        return False
    r = flow(image, start, strict)
    if r is None:
        return False
    image.starts.add(start)
    image.insns.update(r[0])
    image.owner.update(r[1])
    image.labels |= r[2]
    return True


def table_at(image, a):
    """Code addresses in the dword table at a, up to the first that is not one."""
    out = []
    while a + 4 <= len(image.img) and a not in image.owner:
        v = struct.unpack_from('<I', image.img, a)[0]
        if not 0x40 <= v < len(image.img):
            break
        if v not in image.insns and flow(image, v, True) is None:
            break
        out.append(v)
        a += 4
    return out


def offsets_at(image, t, stride=2):
    """Code addresses in the table at t: every stride bytes a word that
    counts from t itself. The table ends where the first routine starts."""
    out, a, end = [], t, len(image.img)
    while a + 2 <= end and a not in image.owner:
        v = t + struct.unpack_from('<h', image.img, a)[0]
        if not 0 <= v < len(image.img) or (
                v not in image.insns and flow(image, v, True) is None):
            break
        out.append(v)
        if v > t:
            end = min(end, v)
        a += stride
    return out


def offset_tables(image):
    """Tables of the 68000's jmp table(pc,dn.w): lea r,[x+table], call or jmp r."""
    got = []
    order = sorted(image.insns)
    for a, b in zip(order, order[1:]):
        i, j = image.insns[a], image.insns[b]
        if i.mnem == 'lea' and j.mnem in ('call', 'jmp') and i.mem and i.mem[1] \
                and not i.mem[2] and i.ops.split(',')[0] == j.ops \
                and i.mem[0] < len(image.img):
            t = image.tables.get(i.mem[0]) or offsets_at(image, i.mem[0])
            image.tables[i.mem[0]] = t
            got += [v for v in t if add(image, v)]
    return got


def scan(image, hints=(), guess=True):
    for a in list(image.entries) + list(hints):
        add(image, a, False)
    done = set()
    while guess:
        grew = False
        for a, i in sorted(image.insns.items()):
            if a in done:
                continue
            done.add(a)
            if i.mnem in ('jmp', 'call') and i.mem and i.mem[2]:
                t = table_at(image, i.mem[0])
                if t:
                    image.tables[i.mem[0]] = t
                for v in t:
                    grew |= add(image, v)
            if i.imm is not None and 0x40 <= i.imm < len(image.img) \
                    and i.mnem in ('mov', 'push'):
                grew |= add(image, i.imm)
        if not grew:
            break
    return image


def pointers(image):
    """Code addresses among the dwords of the data (all of them in a table
    module, where the .REL file lists the pointers). Returns those added."""
    got = []
    if image.pointers is not None:
        where = sorted(image.pointers)
    else:
        where = [k for a, b in gaps(image) for k in range(a, b - 3)]
    for k in where:
        if k + 4 > len(image.img):
            continue
        v = struct.unpack_from('<I', image.img, k)[0]
        if not 0x40 <= v < len(image.img) or v in image.owner:
            continue
        r = flow(image, v, True)
        if r and (len(r[0]) > 2 or image.img[v] == 0xC3) and add(image, v):
            got.append(v)
    return got


def cells(image):
    """Code in the gaps that starts by loading or storing one of the 68000
    register cells (dwords at 0..3Ch)."""
    got = []
    for a, b in gaps(image):
        k = a
        while k < b - 6:
            s = image.img[k:k + 10]
            c = None
            if s[0] in (0x8B, 0x89) and s[1] & 0xC7 == 5 or s[:2] == b'\xc7\x05':
                c = struct.unpack_from('<I', s, 2)[0]
            elif s[0] in (0xA1, 0xA3):
                c = struct.unpack_from('<I', s, 1)[0]
            if c is not None and c < 0x40 and c % 4 == 0 and add(image, k):
                got.append(k)
                while k in image.owner:
                    k += 1
                continue
            k += 1
    return got


def sweep(image):
    """Routines nobody points at directly: code that starts right after the
    end of other code and decodes cleanly. Returns the addresses added."""
    got = []
    for a, b in gaps(image):
        while a < b:
            if a - 1 in image.owner or (image.pointers is None
                                         and image.img[a - 1:a] == b'\xc3'):
                r = flow(image, a, True)
                if r and (len(r[0]) > 2 or image.img[a] == 0xC3
                          or b - 1 in r[1]) and add(image, a):
                    got.append(a)
                    while a in image.owner:
                        a += 1
                    continue
            a += 1
    return got


def gaps(image):
    out, a, n = [], 0, len(image.img)
    while a < n:
        if a in image.owner:
            a += 1
            continue
        b = a
        while b < n and b not in image.owner:
            b += 1
        out.append((a, b))
        a = b
    return out


def read_hints(path):
    """entry ADDR; data FROM TO; table ADDR STRIDE (see offsets_at);
    name ADDR label ; comment; var ADDR label ; comment"""
    h = dict(entry=[], data=[], table=[], name={}, var={})
    for line in open(path) if os.path.exists(path) else []:
        body, _, comment = line.split('#')[0].partition(';')
        p = body.split()
        if not p:
            continue
        if p[0] == 'entry':
            h['entry'].append(int(p[1], 16))
        elif p[0] == 'data':
            h['data'].append((int(p[1], 16), int(p[2], 16)))
        elif p[0] == 'table':
            h['table'].append((int(p[1], 16), int(p[2])))
        elif p[0] in ('name', 'var'):
            h[p[0]][int(p[1], 16)] = (p[2], comment.strip())
        else:
            raise SystemExit('%s: %s' % (path, line))
    return h


def find(image, hints):
    """All the code: the hints first, then every guess until none is left.
    Returns how many routines each kind of guess found."""
    image.nocode = list(hints['data'])
    entries = hints['entry'] + sorted(hints['name'])
    for t, stride in hints['table']:
        image.tables[t] = offsets_at(image, t, stride)
        image.nocode.append((t, t + stride * len(image.tables[t])))
        entries += image.tables[t]
    scan(image, entries)
    count = {}
    while True:
        for guess in (offset_tables, sweep, cells, pointers):
            got = guess(image)
            if got:
                count[guess.__name__] = count.get(guess.__name__, []) + got
                break
        else:
            return count
        scan(image, entries)
