"""Translate the code of the original into Go, instruction by instruction, for
the internal/x86 machine.

Usage: python3 tools/x86go.py GAMEDIR OUTDIR [--trace]

GAMEDIR is the folder pmax.py made. The output is built from the player's own
copy and holds the program's logic in another language: it stays in build/ and
is never committed or released. It is the scaffold the hand-written port
replaces routine by routine, and a fast reference for tests.

ILLUSION.386 and the table modules become one package. Each routine becomes a
Go method holding all the code reachable from it by jumps. Registers, flags,
the stack and memory are those of the machine, so the translation behaves like
the original down to the flags; a ret that does not come back to its call site
is handled by x86.CPU.Resume. A table module is loaded wherever there is room,
so its methods add the module's address B to the pointers its .REL file lists.
"""
import os
import struct
import sys

import capstone
from capstone import x86

import dis32

HINTS = os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'hints')
DS = 0x10                 # what the loader writes into the selector fields
MODULES = ['T001', 'T002', 'T003', 'T004']

# Where the host takes over: marks, and marks that may jump to a target.
HOOKS = {0x298BC: None,   # the wait for the next frame
         0x298EE: None,   # the balls, flippers and lamps are drawn after it
         0x6E26: None,    # the intro's wait for the retrace
         0x3D372: None,   # the same while a table is faded
         0x25C6: None,    # in the menu's wait for the next frame
         0x9DC7: None,    # the music's part of a frame
         0x9BE5: 0x9BEA,  # the call that starts the table's CD track
         0x335: 0x33F,    # the call of the intro and menu; after the choice
         0x34F: None}     # a table was left

# Routines that internal/port has in Go. A translated one asks for it first.
PORTS = {0x32F39, 0x757D, 0x7182, 0x4CFB, 0xA323, 0x2B716, 0x1023E, 0x104A5, 0x10540, 0x12C20, 0x133BF, 0x144AD, 0x29A5A,
         0x2A4F8, 0x2A976, 0x2AA90, 0x2B1DC, 0x2B76E, 0x2BAD5, 0x2BB3E, 0x2BBC6,
         0x2C1DA, 0x2C7FC, 0x2CB69, 0x2CBCF, 0x2CD3C, 0x2D080, 0x2D916, 0x2E8CD, 0x2EAC9,
         0x2ECCE, 0x2ED20, 0x2EDD8, 0x2F2AF, 0x2FBBF, 0x2FD11, 0x2FE8E, 0x3007A,
         0xBA9B, 0xBAB6, 0x1010A, 0x1015E, 0x27259, 0x2758B, 0x275D7, 0x275E4, 0x27783,
         0x27A0E, 0x27CEC, 0x2F35C, 0x2F85C, 0x2FBA8, 0x2FEDB, 0x30368,
         0x1048B, 0x14C46, 0x14DD6, 0x156C4, 0x28E5D, 0x28E7B, 0x28EA6, 0x28F41, 0x29033,
         0x29889, 0x2EF7A, 0x30114, 0x301C9, 0x30784,
         0x29AB3, 0x29AF9, 0x29BE1, 0x29CE3, 0x29ED6, 0x29FFA, 0x2A113, 0x2A30E, 0x2A39A,
         0x2A421,
         0x9C6C, 0x9CA6, 0x9F2C, 0x9F88, 0x298EF, 0x27D0A, 0x28388, 0x283A3}

R32 = {'eax', 'ebx', 'ecx', 'edx', 'esi', 'edi', 'ebp', 'esp'}
SEG = {'cs', 'ds', 'es', 'fs', 'gs', 'ss'}
COND = {'je': 'c.ZF', 'jne': '!c.ZF', 'jb': 'c.CF', 'jae': '!c.CF',
        'ja': '!c.CF && !c.ZF', 'jbe': 'c.CF || c.ZF', 'js': 'c.SF',
        'jns': '!c.SF', 'jl': 'c.SF != c.OF', 'jge': 'c.SF == c.OF',
        'jle': 'c.ZF || c.SF != c.OF', 'jg': '!c.ZF && c.SF == c.OF',
        'jo': 'c.OF', 'jno': '!c.OF', 'jp': 'c.PF', 'jnp': '!c.PF',
        'jecxz': 'c.ECX == 0', 'jcxz': 'c.CX() == 0'}
SHIFTS = {'shl': 'Shl', 'sal': 'Shl', 'shr': 'Shr', 'sar': 'Sar', 'rol': 'Rol',
          'ror': 'Ror', 'rcl': 'Rcl', 'rcr': 'Rcr'}
SIMPLE = {'clc': 'c.CF = false', 'stc': 'c.CF = true', 'cmc': 'c.CF = !c.CF',
          'cld': 'c.DF = false', 'std': 'c.DF = true', 'cli': 'c.IF = false',
          'sti': 'c.IF = true', 'pushal': 'c.Pushad()', 'popal': 'c.Popad()',
          'pushfd': 'c.Push(c.Flags())', 'popfd': 'c.SetFlags(c.Pop())',
          'daa': 'c.Daa()', 'das': 'c.Das()', 'nop': None,
          'cwde': 'c.EAX = uint32(int32(int16(c.AX())))',
          'cbw': 'c.SetAX(uint16(int16(int8(c.AL()))))',
          'cdq': 'c.EDX = uint32(int32(c.EAX) >> 31)',
          'cwd': 'c.SetDX(uint16(int16(c.AX()) >> 15))',
          'lahf': 'c.SetAH(uint8(c.Flags()))'}
SIZES = {'b': 1, 'w': 2, 'd': 4}
STRINGS = ('movs', 'stos', 'lods', 'scas', 'cmps', 'outs')
T = {1: 'uint8', 2: 'uint16', 4: 'uint32'}

_md = capstone.Cs(capstone.CS_ARCH_X86, capstone.CS_MODE_32)
_md.detail = True


class Unsupported(Exception):
    pass


class Unit:
    """One program: ILLUSION.386 (type Prog) or a table module."""

    def __init__(self, path, trace):
        im = self.im = dis32.Image(path)
        dis32.find(im, dis32.read_hints(os.path.join(HINTS, os.path.basename(path) + '.hints')))
        self.module = im.pointers is not None
        self.type = im.name.capitalize() if self.module else 'Prog'
        self.trace = trace
        img = bytearray(im.img)
        for a in im.selectors:
            struct.pack_into('<H', img, a, DS)
        self.dec = {a: next(_md.disasm(bytes(img[a:a + i.size]), a, 1))
                    for a, i in im.insns.items()}
        self.entries = {a for a in im.starts if a in self.dec}
        for t in im.tables.values():
            self.entries.update(a for a in t if a in self.dec)
        for i in self.dec.values():
            if i.mnemonic == 'call' and i.operands[0].type == x86.X86_OP_IMM:
                self.entries.add(i.operands[0].imm & 0xFFFFFFFF)
        self.hooks = {} if self.module else HOOKS

    # control flow ----------------------------------------------------
    def succ(self, a):
        """(next address or None, jump targets)."""
        i = self.dec[a]
        m, nxt = i.mnemonic, a + i.size
        to = [i.operands[0].imm & 0xFFFFFFFF] if (
            m == 'jmp' or m in COND or m.startswith('loop')) and \
            i.operands[0].type == x86.X86_OP_IMM else []
        if self.hooks.get(a):
            to.append(self.hooks[a])
        if dis32.ends(m) or dis32.exits(self.im, a, self.im.insns[a]):
            return None, to
        return nxt, to

    def body(self, entry):
        seen, work, targets = set(), [entry], set()
        while work:
            a = work.pop()
            while a is not None and a not in seen:
                if a not in self.dec:
                    raise Unsupported('no instruction at %X' % a)
                seen.add(a)
                a, to = self.succ(a)
                targets.update(to)
                work += to
        return sorted(seen), targets

    # operands --------------------------------------------------------
    def number(self, i, v, offset, size):
        """A 32-bit constant at offset in the instruction, relocated if listed."""
        if self.module and size == 4 and offset and i.address + offset in self.im.pointers:
            return 'p.B+0x%X' % v
        return '0x%X' % v

    def ea(self, i, op):
        m = op.mem
        parts = []
        if i.addr_size == 2:
            parts = ['c.%s()' % i.reg_name(r).upper() for r in (m.base, m.index) if r]
            if m.disp or not parts:
                parts.append('0x%X' % (m.disp & 0xFFFF))
            return 'uint32(%s)' % '+'.join(parts)
        if m.base:
            parts.append('c.' + i.reg_name(m.base).upper())
        if m.index:
            r = 'c.' + i.reg_name(m.index).upper()
            parts.append(r if m.scale == 1 else r + '*%d' % m.scale)
        disp = m.disp & 0xFFFFFFFF
        if disp >= 0x80000000 and parts:
            return '+'.join(parts) + '-0x%X' % (2 ** 32 - disp)
        if disp or not parts:
            parts.append(self.number(i, disp, i.disp_offset, i.disp_size))
        return '+'.join(parts)

    def seg(self, i, op):
        if op.mem.segment:
            s = i.reg_name(op.mem.segment)
        else:
            s = 'ss' if op.mem.base and i.reg_name(op.mem.base) in ('ebp', 'esp', 'bp') else 'ds'
        return 'c.%sB' % s.upper()

    def addr(self, i, op):
        return self.seg(i, op) + '+' + self.ea(i, op)

    def get(self, i, op, size=None):
        size = size or op.size
        if op.type == x86.X86_OP_REG:
            r = i.reg_name(op.reg)
            if r in R32 or r in SEG:
                return 'c.' + r.upper()
            return 'c.%s()' % r.upper()
        if op.type == x86.X86_OP_IMM:
            return self.number(i, op.imm & (1 << 8 * size) - 1, i.imm_offset, i.imm_size)
        return 'c.R%d(%s)' % (8 * size, self.addr(i, op))

    def set(self, i, op, v):
        if op.type == x86.X86_OP_REG:
            r = i.reg_name(op.reg)
            if r in R32:
                return 'c.%s = %s' % (r.upper(), v)
            return 'c.Set%s(%s)' % (r.upper(), v)
        return 'c.W%d(%s, %s)' % (8 * op.size, self.addr(i, op), v)

    # instructions ----------------------------------------------------
    def emit(self, a, o):
        i = self.dec[a]
        m, ops = i.mnemonic, i.operands
        here = ('p.B+0x%X' if self.module else '0x%X') % a
        nxt = ('p.B+0x%X' if self.module else '0x%X') % (a + i.size)
        small = i.prefix[2] == 0x66
        if a in self.hooks:
            to = self.hooks[a]
            o('if c.Hook(%s) {\ngoto l%X\n}' % (here, to) if to else 'c.Hook(%s)' % here)
        if self.trace:
            o('if c.Trace != nil {\nc.Trace(%s)\n}' % here)

        if m in SIMPLE:
            if SIMPLE[m]:
                o(SIMPLE[m])
        elif m == 'mov':
            d, s = ops
            v = self.get(i, s, d.size if s.type == x86.X86_OP_IMM else None)
            dr = i.reg_name(d.reg) if d.type == x86.X86_OP_REG else None
            sr = i.reg_name(s.reg) if s.type == x86.X86_OP_REG else None
            if dr in SEG and s.size == 4:
                v = 'uint16(%s)' % v
            if sr in SEG and d.size == 4:
                v = 'uint32(%s)' % v
            if dr is None or dr != sr:
                o(self.set(i, d, v))
        elif m in ('add', 'adc', 'sub', 'sbb', 'cmp'):
            v = 'x86.%s(c, %s, %s, %s)' % (
                'Add' if m[0] == 'a' else 'Sub', self.get(i, ops[0]),
                self.get(i, ops[1], ops[0].size), 'c.CF' if m in ('adc', 'sbb') else 'false')
            o(v if m == 'cmp' else self.set(i, ops[0], v))
        elif m in ('and', 'or', 'xor', 'test'):
            v = 'x86.Logic(c, %s %s (%s))' % (
                self.get(i, ops[0]), {'or': '|', 'xor': '^'}.get(m, '&'),
                self.get(i, ops[1], ops[0].size))
            o(v if m == 'test' else self.set(i, ops[0], v))
        elif m in ('inc', 'dec', 'neg'):
            o(self.set(i, ops[0], 'x86.%s(c, %s)' % (m.capitalize(), self.get(i, ops[0]))))
        elif m == 'not':
            o(self.set(i, ops[0], '^' + self.get(i, ops[0])))
        elif m in SHIFTS:
            n = self.get(i, ops[1], 1) if len(ops) > 1 else '1'
            o(self.set(i, ops[0], 'x86.%s(c, %s, %s)' % (SHIFTS[m], self.get(i, ops[0]), n)))
        elif m in ('bt', 'bts', 'btr'):
            self.bits(i, m, ops, o)
        elif m == 'push':
            v = self.get(i, ops[0], 2 if small else 4)
            if ops[0].type == x86.X86_OP_REG and i.reg_name(ops[0].reg) in SEG:
                v = v if small else 'uint32(%s)' % v
            o('c.Push%s(%s)' % ('16' if small else '', v))
        elif m == 'pop':
            v = 'c.Pop%s()' % ('16' if small else '')
            if ops[0].type == x86.X86_OP_REG and i.reg_name(ops[0].reg) in SEG and not small:
                v = 'uint16(%s)' % v
            o(self.set(i, ops[0], v))
        elif m == 'lea':
            v = self.ea(i, ops[1])
            o(self.set(i, ops[0], v if ops[0].size == 4 else 'uint16(%s)' % v))
        elif m in ('lds', 'les', 'lfs', 'lgs'):
            n = 2 if small else 4
            o('{\na := %s\n%s\nc.Set%s(c.R16(a + %d))\n}' % (
                self.addr(i, ops[1]), self.set(i, ops[0], 'c.R%d(a)' % (8 * n)), m[1:].upper(), n))
        elif m == 'xchg':
            o('{\nt := %s\n%s\n%s\n}' % (self.get(i, ops[0]), self.set(
                i, ops[0], self.get(i, ops[1])), self.set(i, ops[1], 't')))
        elif m in ('movsx', 'movzx'):
            v, n, d = self.get(i, ops[1]), ops[1].size, T[ops[0].size]
            if m == 'movsx':
                v = '%s(%s(%s))' % (T[ops[0].size][1:], T[n][1:], v)
            o(self.set(i, ops[0], '%s(%s)' % (d, v)))
        elif m.startswith('set') and 'j' + m[3:] in COND:
            o('if %s {\n%s\n} else {\n%s\n}' % (COND['j' + m[3:]], self.set(i, ops[0], '1'),
                                              self.set(i, ops[0], '0')))
        elif m == 'xlatb':
            o('c.SetAL(c.R8(%s + c.EBX + uint32(c.AL())))' % self.prefix_seg(i))
        elif m in ('mul', 'div', 'idiv') or m == 'imul' and len(ops) == 1:
            o('x86.%s(c, %s)' % (m.capitalize(), self.get(i, ops[0])))
        elif m == 'imul':
            o(self.set(i, ops[0], 'x86.Imul2(c, %s, %s)' % (
                self.get(i, ops[-2]), self.get(i, ops[-1], ops[0].size))))
        elif m in ('aam', 'aad'):
            o('c.%s(%d)' % (m.capitalize(), ops[0].imm if ops else 10))
        elif m.split()[-1][:4] in STRINGS:
            self.string(i, m, o)
        elif m == 'in':
            n, port = ops[0].size, self.port(i, ops[1])
            if n != 1:
                raise Unsupported('in with a word')
            o('c.SetAL(c.In(%s))' % port)
        elif m == 'out':
            port = self.port(i, ops[0])
            o('c.Out(%s, c.AL())' % port if ops[1].size == 1 else
              'c.OutN(%s, %d, c.EAX)' % (port, ops[1].size))
        elif m == 'int':
            o('c.Int(0x%X)' % (ops[0].imm & 0xFF))
            if self.succ(a)[0] is None:
                o('panic("x86: the program went on after its end")')
        elif m == 'call':
            far = self.im.img[a:a + i.size].lstrip(b'\x2e\x66')[1] >> 3 & 7 == 3 \
                and ops[0].type == x86.X86_OP_MEM
            if far:
                o('{\nt := %s\nc.Push(uint32(c.CS))\nc.Push(%s)\nc.CallFar(t)\n}' % (
                    self.addr(i, ops[0]), nxt))
            elif ops[0].type == x86.X86_OP_IMM:
                o('c.Push(%s)\np.f%X()' % (nxt, ops[0].imm & 0xFFFFFFFF))
            else:
                o('{\nt := %s\nc.Push(%s)\nc.Call(t)\n}' % (self.get(i, ops[0]), nxt))
            o('if c.Ret != %s && c.Resume(%s) {\nreturn\n}' % (nxt, nxt))
        elif m == 'jmp':
            if ops[0].type == x86.X86_OP_IMM:
                o('goto l%X' % (ops[0].imm & 0xFFFFFFFF))
            elif ops[0].type == x86.X86_OP_MEM and ops[0].size != 4:
                o('c.CallFar(%s)\nreturn' % self.addr(i, ops[0]))
            else:
                o('c.Call(%s)\nreturn' % self.get(i, ops[0]))
        elif m in COND:
            o('if %s {\ngoto l%X\n}' % (COND[m], ops[0].imm & 0xFFFFFFFF))
        elif m in ('loop', 'loope', 'loopne'):
            if i.addr_size != 4:
                raise Unsupported('loop on cx')
            o('c.ECX--\nif c.ECX != 0%s {\ngoto l%X\n}' % (
                {'loop': '', 'loope': ' && c.ZF', 'loopne': ' && !c.ZF'}[m],
                ops[0].imm & 0xFFFFFFFF))
        elif m == 'ret':
            o('c.Ret = c.Pop()%s\nreturn' % ('\nc.ESP += %d' % ops[0].imm if ops else ''))
        elif m == 'retf' and not ops:
            o('c.RetFar()\nreturn')
        elif m == 'iretd':
            o('c.RetFar()\nc.SetFlags(c.Pop())\nreturn')
        else:
            raise Unsupported('%s %s' % (m, i.op_str))

    def port(self, i, op):
        return '0x%X' % (op.imm & 0xFF) if op.type == x86.X86_OP_IMM else 'c.DX()'

    def prefix_seg(self, i):
        return {0x2E: 'c.CSB', 0x26: 'c.ESB', 0x64: 'c.FSB', 0x65: 'c.GSB',
                0x36: 'c.SSB'}.get(i.prefix[1], 'c.DSB')

    def bits(self, i, m, ops, o):
        n = self.get(i, ops[1], ops[0].size if ops[1].type != x86.X86_OP_IMM else 1)
        if ops[0].type == x86.X86_OP_MEM and ops[1].type != x86.X86_OP_IMM:
            # a bit string: the number may point past the operand
            w = 8 * ops[0].size
            o('{\nn := int32(int%d(%s))\na := %s + uint32(n>>%d*%d)' % (
                w, n, self.addr(i, ops[0]), 4 if w == 16 else 5, ops[0].size))
            v = 'x86.%s(c, c.R%d(a), uint32(n))' % (m.capitalize(), w)
            o(v if m == 'bt' else 'c.W%d(a, %s)' % (w, v))
            o('}')
            return
        v = 'x86.%s(c, %s, uint32(%s))' % (m.capitalize(), self.get(i, ops[0]), n)
        o(v if m == 'bt' else self.set(i, ops[0], v))

    def string(self, i, m, o):
        if i.addr_size != 4:
            raise Unsupported('string with a 16-bit address')
        rep, op = m.split() if ' ' in m else ('', m)
        n = SIZES[op[4]]
        call = 'c.%s(%d%s)' % (op[:4].capitalize(), n, '' if op[:4] in (
            'stos', 'scas') else ', ' + self.prefix_seg(i))
        if rep:
            stop = ''
            if op[:4] in ('scas', 'cmps'):
                stop = '\nif %sc.ZF {\nbreak\n}' % ('' if rep == 'repne' else '!')
            call = 'for c.ECX != 0 {\n%s\nc.ECX--%s\n}' % (call, stop)
        o(call)

    # output ----------------------------------------------------------
    def routine(self, entry):
        addrs, targets = self.body(entry)
        code = []         # (address or None, text)
        if entry != addrs[0]:
            targets.add(entry)
            code.append((None, 'goto l%X' % entry))
        due = None        # where the previous instruction goes on
        for a in addrs:
            if due is not None and due != a:
                targets.add(due)
                code.append((None, 'goto l%X' % due))
            lines = []
            try:
                self.emit(a, lines.append)
            except Unsupported as e:
                raise Unsupported('%s at %X' % (e, a))
            code.append((a, '\n'.join(lines)))
            due = self.succ(a)[0]
        if due is not None:
            targets.add(due)
            code.append((None, 'goto l%X' % due))
        out = ['func (p *%s) f%X() {\nc := p.C' % (self.type, entry)]
        if not self.module and entry in PORTS:
            out.append('if c.Ported(0x%X) {\nreturn\n}' % entry)
        for a, text in code:
            if a in targets:
                out.append('l%X:' % a)
            out.append(text)
        return '\n'.join(out) + '\n}\n', len(addrs)

    def generate(self, out):
        lines = ['// Code generated by tools/x86go.py from the player\'s own copy. '
                 'DO NOT COMMIT.\n', 'package gen\n', 'import "pinballillusions/internal/x86"\n',
                 '// %s is %s.' % (self.type, os.path.basename(self.im.path)),
                 'type %s struct {\nC *x86.CPU\n%s}\n' % (
                     self.type, 'B uint32 // address of the module in the data segment\n'
                     if self.module else '')]
        reg, bodies, total = [], [], 0
        for e in sorted(self.entries):
            try:
                text, n = self.routine(e)
            except Unsupported as err:
                print('%s: %X left out: %s' % (self.im.name, e, err))
                text, n = ('func (p *%s) f%X() { panic("x86: %X was not translated: %s") }\n'
                           % (self.type, e, e, err)), 0
            bodies.append(text)
            total += n
            reg.append('c.Funcs[%s0x%X] = p.f%X' % ('b+' if self.module else '', e, e))
        lines += ['// Bind%s registers the routines with c.' % self.type,
                  'func Bind%s(c *x86.CPU%s) {\np := &%s{C: c%s}' % (
                      self.type, ', b uint32' if self.module else '', self.type,
                      ', B: b' if self.module else '')] + reg + ['}\n'] + bodies
        with open(os.path.join(out, self.type.lower() + '.go'), 'w') as f:
            f.write('\n'.join(lines))
        print('%s: %d routines, %d instructions, %d with repeats' % (
            self.im.name, len(self.entries), len(self.dec), total))


def main():
    args = [a for a in sys.argv[1:] if a != '--trace']
    if len(args) != 2:
        raise SystemExit(__doc__)
    game, out = args
    os.makedirs(out, exist_ok=True)
    for path in [os.path.join(game, 'ILLUSION.386')] + [
            os.path.join(game, 'SOURCE', t + '.BPC') for t in MODULES]:
        Unit(path, '--trace' in sys.argv).generate(out)
    with open(os.path.join(out, 'modules.go'), 'w') as f:
        f.write('package gen\n\nimport "pinballillusions/internal/x86"\n\n'
                '// Modules binds a table module, by table, at its address.\n'
                'var Modules = []func(*x86.CPU, uint32){%s}\n' % ', '.join(
                    'Bind' + t for t in MODULES))


if __name__ == '__main__':
    main()
