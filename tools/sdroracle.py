#!/usr/bin/env python3
"""Run the player of the original SB16.SDR and print its state per tick.

usage: sdroracle.py GAMEDIR TABLE TICKS SEED

Only the module loader and the player's tick run, in unicorn; the mixer and
the hardware do not. A line per tick, for internal/sound's test:
  C function slot order        what was asked for before the tick
  T order row speed jingle ended  P V S per voice: period, volume, step
"""
import random
import struct
import sys

from unicorn import UC_ARCH_X86, UC_HOOK_CODE, UC_MODE_32, Uc
from unicorn.x86_const import *

BASE, SERVICE, STACK, HEAP, GDT = 0x10000, 0x8000, 0x9000, 0x100000, 0x1000
R = {n: globals()['UC_X86_REG_' + n] for n in
     'EAX EBX ECX EDX ESI EDI EBP ESP EIP EFLAGS CS DS ES FS GS SS GDTR'.split()}


class Driver:
    def __init__(self, code):
        self.uc = uc = Uc(UC_ARCH_X86, UC_MODE_32)
        uc.mem_map(0, 0x1000000)
        uc.mem_write(BASE, code)
        self.heap, self.next, self.bases = HEAP, 0x40, {}
        uc.reg_write(R['GDTR'], (0, GDT, 0xFFF, 0))
        self.descriptor(0x08, BASE, True)
        self.descriptor(0x10, BASE)
        self.descriptor(0x18, 0)
        self.descriptor(0x20, 0, True)
        for r, s in (('CS', 0x08), ('DS', 0x10), ('ES', 0x10), ('SS', 0x18), ('FS', 0x18), ('GS', 0x18)):
            uc.reg_write(R[r], s)
        # the services the driver calls through [3318h]:[331Ah]
        for i in range(0, 0x40, 6):
            uc.mem_write(SERVICE + i, struct.pack('<IH', SERVICE + 0x100 + i, 0x20))
        uc.mem_write(SERVICE + 0x100, b'\xCB' * 0x40)
        uc.mem_write(BASE + 0x3318, struct.pack('<HI', 0x18, SERVICE))
        uc.mem_write(BASE + 0x3828, struct.pack('<HHHH', 44100, 882, 3528, 0))
        uc.hook_add(UC_HOOK_CODE, self.service, None, SERVICE + 0x100, SERVICE + 0x140)
        for a in (0xF2C, 0x211C, 0xFFF0):
            uc.hook_add(UC_HOOK_CODE, lambda uc, *_: uc.emu_stop(), None, BASE + a, BASE + a)
        self.w(0x3838, struct.pack('<H', self.alloc(0x1000)))

    def descriptor(self, sel, base, code=False):
        limit, kind = 0xFFFFF, 0x9A if code else 0x92
        self.uc.mem_write(GDT + sel, struct.pack('<HHBBBB', limit & 0xFFFF, base & 0xFFFF, base >> 16 & 255,
                                                 kind, 0xC0 | limit >> 16, base >> 24))
        self.bases[sel] = base

    def alloc(self, n):
        s, self.next = self.next, self.next + 8
        self.descriptor(s, self.heap)
        self.heap = self.heap + n + 0xFFF & ~0xFFF
        return s

    def service(self, uc, addr, size, _):
        f = addr - SERVICE - 0x100
        g = lambda r: uc.reg_read(R[r])
        uc.reg_write(R['EFLAGS'], g('EFLAGS') & ~1)
        if f == 0x00:
            uc.reg_write(R['EBX'], self.alloc(g('EBX')))
        elif f == 0x24:
            self.pos = 0
            uc.reg_write(R['EBX'], 5)
        elif f == 0x2A:
            d = self.file[self.pos:self.pos + g('ECX')]
            uc.mem_write(self.bases[g('DS')] + g('EDI'), d)
            self.pos += len(d)
        elif f == 0x36:
            self.pos = g('EDX')

    def r(self, a, n):
        return bytes(self.uc.mem_read(BASE + a, n))

    def w(self, a, d):
        self.uc.mem_write(BASE + a, d)

    def run(self, start, stop=0xFFF0, **regs):
        self.uc.mem_write(STACK, struct.pack('<IH', 0xFFF0, 0x08))
        self.uc.reg_write(R['ESP'], STACK)
        for k, v in regs.items():
            self.uc.reg_write(R[k], v)
        self.uc.emu_start(start, 0xFFFFFFFF)
        if self.uc.reg_read(R['EIP']) != stop:
            sys.exit('the driver stopped at %Xh' % self.uc.reg_read(R['EIP']))

    def load(self, slot, data):
        self.file = data
        self.w(0x3323, struct.pack('<I', slot * 0x275))
        self.run(0x21E4, EDX=0)

    def order(self, function, slot, order):
        # both end in the driver's common exit, 0F2Ch
        self.run({8: 0x14CF, 10: 0x1576}[function], 0xF2C, EBX=order, ECX=slot)


def main():
    game, table, ticks, seed = sys.argv[1], int(sys.argv[2]), int(sys.argv[3]), int(sys.argv[4])
    d = Driver(open(game + '/SB16.SDR', 'rb').read())
    lengths = []
    for slot, name in enumerate(('MUSIC.MOD', 'MUSIC2.MOD')):
        try:
            data = open('%s/DATA/S%03d/%s' % (game, table, name), 'rb').read()
        except FileNotFoundError:
            break
        d.load(slot, data)
        lengths.append(data[950])
    d.w(0x331F, b'\xFF')
    d.w(0x276F, b'\xFF\xFF')
    rnd = random.Random(seed)
    out = []
    for t in range(ticks):
        if t == 0 or rnd.random() < 1 / 400:
            f = 8 if t == 0 else rnd.choice((8, 10, 10))
            slot = rnd.randrange(len(lengths))
            order = rnd.randrange(lengths[slot])
            d.order(f, slot, order)
            out.append('C %d %d %d' % (f, slot, order))
        d.run(0x20E6, 0x211C)
        song, row = struct.unpack('<I', d.r(0x2773, 4))[0], struct.unpack('<H', d.r(0x2771, 2))[0]
        line = 'T %d %d %d %d %d' % (song & 0xFFFF, row // 16, d.r(0x31EB, 1)[0], d.r(0x3320, 1)[0] & 1, d.r(0x3322, 1)[0] & 1)
        d.w(0x3322, b'\0')
        for v in range(4):
            a = 0x31F6 + v * 0x3B
            step = struct.unpack('<HH', d.r(a + 0x16, 4))
            line += ' %d %d %d' % (struct.unpack('<H', d.r(a + 0x26, 2))[0], struct.unpack('<H', d.r(a + 0xC, 2))[0], step[0] << 16 | step[1])
        out.append(line)
    print('\n'.join(out))


main()
