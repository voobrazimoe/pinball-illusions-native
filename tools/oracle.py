"""Run the original ILLUSION.386 headless in an x86 emulator.

Usage: python3 oracle.py GAMEDIR TABLE FRAMES [--keys SPEC] [--args TEXT]
                         [--record HEX] [--shots LIST]
                         [--dump OUT] [--mem FRAME:FILE] [--out DIR] [--log]

GAMEDIR is the folder pmax.py made, TABLE is 1 to 4, or 0 for the intro and
the table menu. The program runs on
unicorn in 32-bit protected mode with the few pMAX services it uses: memory
blocks and selectors (int 92h), selectors and interrupt vectors (int 93h),
files of the archive (int 94h).

One frame is one turn of the wait at the end of the frame routine (298BCh).
There the oracle calls the two callbacks that the sound driver's timer runs
once per video frame. No other time passes, so a run is deterministic. The
sound driver itself is an empty routine whose calls can be logged.

--keys SPEC   comma list of FRAME:SCANCODE:1|0 (press or release), given to
              the game's own keyboard interrupt handler
--args TEXT   the command line; " /O" shows the options before the intro
--record HEX  the saved options: balls, angle, scrolling, multiball, tilt,
              resolution, a byte each
--shots LIST  comma list of frames to save as DIR/shot_FRAME.png
--dump OUT    after every frame append a JSON line with the register cells
              and the CRC-32 of the memory, the video memory and the palette
--mem F:FILE  save the memory at frame F
--log         print the pMAX and sound driver calls

Its output holds the game's own data and stays in build/.
"""
import argparse
import json
import os
import struct
import sys
import zlib

from unicorn import (UC_ARCH_X86, UC_HOOK_CODE, UC_HOOK_INSN, UC_HOOK_INTR,
                     UC_HOOK_MEM_INVALID, UC_HOOK_MEM_READ, UC_HOOK_MEM_WRITE, UC_MODE_32, Uc, UcError)
from unicorn.x86_const import *  # noqa: F403

from vga import SVGA, Vga

SIZE = 0x4000000
GDT, GDT_COUNT = 0x10000, 0x800
LOWMEM = 0x20000          # the real-mode transfer buffer (int 93h AH=13h)
BASE = 0x200000           # the program's image; CS and DS start here
STACK = 0x1F0000
HEAP = 0x400000
CS, DS, FLAT, STACK_SEL, LOW_SEL, VIDEO_SEL = 0x08, 0x10, 0x18, 0x20, 0x28, 0x30

AFTER_SETUP = 0x335       # call of the intro
RETRACE = 0x6E26          # the intro's wait for the retrace
FADE_FRAME = 0x3D372      # the same while a table is faded
MENU_WAIT = 0x25C6        # in the menu's wait for the frame callback
MENU_FRAMES = 0x1548
MENU_KEYS = 0x340A        # the menu's keyboard interrupt
MENU_DONE = 0x33F         # AL = table chosen in the menu, 0 to 3
FRAME_WAIT = 0x298BC


def red_book(track):
    s = 150 + (0 if track == 1 else 20000 + (track - 2) * 6000)
    return s % 75 | s // 75 % 60 << 8 | s // 4500 << 16


class Stop(Exception):
    pass


class Machine:
    def __init__(self, game, table, keys=(), log=False, args='', record=b''):
        self.game, self.table, self.log, self.args = game, table, log, args
        self.record = record
        self.typed = []                       # keys for int 16h
        self.keys = sorted(keys)
        self.frame = 0
        self.heap = HEAP
        self.selectors = {}
        self.free = []                        # freed blocks below the heap's end
        self.sizes = {}
        self.vectors = {}
        self.callbacks = {}
        self.scancode = 0
        self.time = self.started = 0          # 1/4200 s
        self.toggle = self.timer = 0
        self.ports = []
        self.on_frame = lambda m: None
        self.error = None
        self.vga = Vga()
        d = open(self.path('ILLUSION.386'), 'rb').read()
        size = struct.unpack_from('<I', d, 4)[0]
        img = bytearray(d[0x24:0x24 + size])
        for i in range((len(d) - 0x24 - size) // 5):
            at, _ = struct.unpack_from('<IB', d, 0x24 + size + 5 * i)
            struct.pack_into('<H', img, at, DS)
        u = self.uc = Uc(UC_ARCH_X86, UC_MODE_32)
        u.mem_map(0, SIZE)
        u.mem_write(BASE, bytes(img))
        self.describe(CS, BASE, 0x9A)
        self.describe(DS, BASE, 0x92)
        self.describe(FLAT, 0, 0x92)
        self.describe(STACK_SEL, 0, 0x92)
        self.describe(LOW_SEL, LOWMEM, 0x92)
        for k, a in enumerate((0xA0000, 0xB0000, 0xB8000)):
            self.describe(VIDEO_SEL + 8 * k, a, 0x92)
        u.reg_write(UC_X86_REG_GDTR, (0, GDT, GDT_COUNT * 8 - 1, 0))
        for r, s in ((UC_X86_REG_CS, CS), (UC_X86_REG_DS, DS), (UC_X86_REG_ES, DS),
                     (UC_X86_REG_SS, STACK_SEL)):
            u.reg_write(r, s)
        u.reg_write(UC_X86_REG_ESP, STACK)
        u.mem_write(0x463, struct.pack('<H', 0x3D4))  # BIOS: a color card with an
        u.mem_write(0x485, struct.pack('<H', 8))      # 8 lines high font
        u.hook_add(UC_HOOK_INTR, self.guard(self.on_int))
        u.hook_add(UC_HOOK_INSN, self.on_in, None, 1, 0, UC_X86_INS_IN)
        u.hook_add(UC_HOOK_INSN, self.on_out, None, 1, 0, UC_X86_INS_OUT)
        u.hook_add(UC_HOOK_MEM_WRITE, self.on_vga_write, None, 0xA0000, 0xAFFFF)
        u.hook_add(UC_HOOK_MEM_READ, self.on_vga_read, None, 0xA0000, 0xAFFFF)
        u.hook_add(UC_HOOK_MEM_INVALID, self.on_invalid)
        for at, f in ((AFTER_SETUP, self.skip_intro), (FRAME_WAIT, self.end_frame),
                      (RETRACE, self.next_frame), (FADE_FRAME, self.next_frame), (MENU_WAIT, self.menu_frame)):
            u.hook_add(UC_HOOK_CODE, self.guard(f), None, BASE + at, BASE + at)

    def path(self, name):
        name = name.replace('\\', '/').upper()
        return os.path.join(self.game, *name.split('/'))

    # an exception in a unicorn callback is lost unless it is kept
    def guard(self, f):
        def g(*a):
            try:
                return f(*a)
            except Exception as e:
                self.error = e
                self.uc.emu_stop()
        return g

    def say(self, *a):
        if self.log:
            print('%6d' % self.frame, *a)

    # registers and memory ----------------------------------------------
    def r(self, name):
        return self.uc.reg_read(globals()['UC_X86_REG_' + name])

    def w(self, name, v):
        self.uc.reg_write(globals()['UC_X86_REG_' + name], v & 0xFFFFFFFF)

    def carry(self, on):
        f = self.r('EFLAGS')
        self.w('EFLAGS', f | 1 if on else f & ~1)

    def mem(self, a, n):
        return bytes(self.uc.mem_read(BASE + a, n))

    def u32(self, a):
        return struct.unpack('<I', self.mem(a, 4))[0]

    def text(self, seg, off):
        a = (self.base(seg) + off) & 0xFFFFFFFF
        s = bytes(self.uc.mem_read(a, 128))
        return s.split(b'\0')[0].decode('latin1')

    # selectors and memory blocks ---------------------------------------
    def describe(self, sel, base, access, limit=0xFFFFF, flags=0xC0):
        self.selectors[sel & ~7] = (base & 0xFFFFFFFF, access)
        self.uc.mem_write(GDT + (sel & ~7), struct.pack(
            '<HHBBBB', limit & 0xFFFF, base & 0xFFFF, base >> 16 & 0xFF, access,
            flags | limit >> 16 & 0xF, base >> 24 & 0xFF))

    def base(self, sel):
        return self.selectors[sel & 0xFFF8][0]

    def new_selector(self, base, access=0x92):
        s = next(s for s in range(0x48, GDT_COUNT * 8, 8) if s not in self.selectors)
        self.describe(s, base, access)
        return s

    def alloc(self, n):
        n = n + 0xFFF & ~0xFFF or 0x1000
        for i, (a, size) in enumerate(self.free):
            if size >= n:
                self.free[i:i + 1] = [(a + n, size - n)] if size > n else []
                break
        else:
            a = self.heap
            self.heap += n
            if self.heap > SIZE:
                raise Stop('out of memory')
        self.sizes[a] = n
        self.uc.mem_write(a, bytes(n))
        return a

    def release(self, a):
        n = self.sizes.pop(a, 0)
        if not n:
            return
        blocks = []
        for b, size in sorted(self.free + [(a, n)]):
            if blocks and sum(blocks[-1]) == b:
                blocks[-1] = (blocks[-1][0], blocks[-1][1] + size)
            else:
                blocks.append((b, size))
        self.free = blocks

    def drop(self, sel):
        if sel & ~7 >= 0x48:
            self.selectors.pop(sel & ~7, None)

    # pMAX --------------------------------------------------------------
    def on_int(self, uc, no, _):
        ah, al = self.r('AH'), self.r('AL')
        if no == 0x21 and ah == 9:
            raise Stop('the program says: ' + self.text(self.r('DS'), self.r('EDX')).split('$')[0])
        elif no in (0x21, 0x93) and (ah == 0x4C if no == 0x21 else ah == 0):
            raise Stop('the program ended, code %d' % al)
        elif no == 0x10:
            if ah == 0x0F:
                self.w('AL', self.vga.mode)
            elif ah == 0x1B:                  # the mode's colors and lines
                if self.vga.mode in SVGA:
                    a = self.base(self.r('ES')) + self.r('DI')
                    self.uc.mem_write(a + 0x27, struct.pack('<HxB', 256, SVGA[self.vga.mode]))
            else:
                self.vga.bios_mode(self.r('AX'))
        elif no == 0x16 and ah == 0:          # wait for a key
            if self.typed:
                self.w('AX', self.typed.pop(0))
            else:
                self.w('EIP', self.r('EIP') - 2)
                self.next_frame(self.uc)
        elif no == 0x2F:
            self.mscdex()
        elif no in (0x92, 0x93, 0x94):
            self.carry(False)
            f = getattr(self, 'int%02x_%02x' % (no, ah), None)
            if f is None:
                raise Stop('int %02X AH=%02X at %X' % (no, ah, self.r('EIP')))
            f()
        else:
            raise Stop('int %02X AX=%04X at %X' % (no, self.r('AX'), self.r('EIP')))

    # the CD: a data track and 50 audio tracks of 80 seconds; time stands still
    def mscdex(self):
        if self.r('AX') == 0x1500:            # how many drives, the first one
            self.w('BX', 1)
            self.w('CX', 3)
            return
        command, at = self.uc.mem_read(LOWMEM + 2, 1)[0], LOWMEM + struct.unpack(
            '<H', self.uc.mem_read(LOWMEM + 0x0E, 2))[0]
        self.uc.mem_write(LOWMEM + 3, struct.pack('<H', 0x100))
        if command != 3:
            return
        code, track = self.uc.mem_read(at, 2)
        if code == 0x0A:                      # the tracks and the disc's end
            self.uc.mem_write(at + 1, struct.pack('<BBI', 1, 51, red_book(52)))
        elif code == 0x0B:                    # where a track starts
            self.uc.mem_write(at + 2, struct.pack('<IB', red_book(track), 0x40 if track == 1 else 0))

    def int92_08(self):       # attributes of the next blocks
        pass

    int93_09 = int92_08

    def int92_02(self):       # free a block by its linear address
        self.release(self.r('EBX'))

    def int92_05(self):       # free a block with its selector
        sel = self.r('BX')
        if sel & ~7 in self.selectors:
            self.release(self.base(sel))
            self.drop(sel)

    def int93_0d(self):       # free a selector
        self.drop(self.r('BX'))

    def int92_04(self):       # block with a selector
        n = self.r('EBX')
        a = self.alloc(n)
        s = self.new_selector(a)
        self.say('block %X for %s: selector %X, %X' % (
            n, self.text(self.r('DS'), self.r('ESI')), s, a))
        self.w('AX', s)

    int92_07 = int92_0a = int92_04

    def int92_06(self):       # block, linear address
        self.w('EAX', self.alloc(self.r('EBX')))

    int92_01 = int92_09 = int92_06

    def int92_0b(self):       # free memory
        self.w('EAX', SIZE - self.heap)
        for x in ('EBX', 'ECX', 'EDX'):
            self.w(x, 0)

    def int93_03(self):       # get an interrupt vector
        s, o = self.vectors.get(self.r('BL'), (CS, 0))
        self.w('ES', s)
        self.w('EDX', o)

    def int93_04(self):       # set an interrupt vector
        self.vectors[self.r('BL')] = (self.r('ES'), self.r('EDX'))

    def int93_05(self):       # selectors of video memory: A0000, B0000, B8000
        self.w('AX', VIDEO_SEL)

    def int93_06(self):
        self.w('AX', VIDEO_SEL + 8)

    def int93_07(self):
        self.w('AX', VIDEO_SEL + 16)

    def int93_08(self):       # another selector on a selector's memory
        base, access = self.selectors[self.r('BX') & 0xFFF8]
        self.w('AX', self.new_selector(base, self.r('DX') & 0xFF or access))

    def int93_0b(self):       # base of a selector
        self.w('EAX', self.base(self.r('BX')))

    def int93_0c(self):       # selector of all memory
        self.w('AX', FLAT)

    def int93_11(self):       # command line
        self.uc.mem_write(LOWMEM + 0x1000, self.args.encode() + b'\r\0')
        self.w('AX', LOW_SEL)
        self.w('EDX', 0x1000)

    def int93_13(self):       # real-mode buffer
        self.w('AX', LOW_SEL)
        self.w('BX', LOWMEM >> 4)

    def int93_14(self):       # access rights of a selector
        sel = self.r('BX')
        self.describe(sel, self.base(sel), self.r('CX') & 0xFF, flags=0x80 | self.r('CX') >> 8 & 0x40)

    def int93_15(self):       # country
        self.w('AX', 0x5553)

    def int94_01(self):       # load a file of the archive
        name = self.text(self.r('DS'), self.r('EDX'))
        if not os.path.exists(self.path(name)):
            self.say('no file', name)
            self.carry(True)
            return
        d = open(self.path(name), 'rb').read()
        a = self.alloc(len(d))
        self.uc.mem_write(a, d)
        s = self.new_selector(a)
        self.say('file %s: %X bytes, selector %X, %X' % (name, len(d), s, a))
        if name.upper().endswith('.SDR'):
            self.uc.mem_write(a, b'\xcb')                 # retf
            self.uc.hook_add(UC_HOOK_CODE, self.guard(self.sound), None, a, a)
        self.w('AX', s)
        self.w('EDX', len(d))

    def int94_05(self):       # sound setup: the driver's file name
        a = self.base(self.r('DS')) + self.r('EDX')
        self.uc.mem_write(a, b'NOSOUND.SDR\0')

    def int94_07(self):       # read the options record
        self.uc.mem_write(self.base(self.r('DS')) + self.r('EDX'), self.record)
        self.say('options record at %X' % self.r('EDX'))

    int94_06 = int94_08 = int92_08

    # the sound driver --------------------------------------------------
    def sound(self, uc, a, size, _):
        f = self.r('EAX')
        self.say('sound %X ebx %X ecx %X edx %X esi %X' % tuple(
            self.r(x) for x in ('EAX', 'EBX', 'ECX', 'EDX', 'ESI')))
        if f in (0x0E, 0x0F):
            self.callbacks[f] = (self.r('ES'), self.r('EDX'))
        elif f == 1:
            self.started = self.time
        elif f == 0x0B:
            self.callbacks.clear()
        elif f == 0x0D:                       # ticks of 1/50 s since the start
            self.w('EAX', (self.time - self.started) // 84)
        self.carry(False)

    # time --------------------------------------------------------------
    def skip_intro(self, uc, a, size, _):
        if not self.table:
            return
        self.w('AL', self.table - 1)
        self.w('EIP', MENU_DONE)

    def far_call(self, targets):
        """Make the program call these far routines in turn, then go on."""
        esp = self.r('ESP')
        back = [(self.r('CS'), self.r('EIP'))] + targets[::-1]
        for s, o in back[:-1]:
            esp -= 8
            self.uc.mem_write(esp, struct.pack('<II', o, s))
        self.w('ESP', esp)
        self.w('EIP', back[-1][1])

    def end_frame(self, uc, a, size, _):
        if self.mem(0xBAD1, 1) != b'\xff':
            self.next_frame(uc)

    def menu_frame(self, uc, a, size, _):
        if self.u32(MENU_FRAMES) == self.r('EAX'):
            self.next_frame(uc)

    def next_frame(self, uc, *_):
        self.on_frame(self)
        self.time += 4200 // self.vga.refresh()
        self.frame += 1
        if self.frame > self.last:
            uc.emu_stop()
            return
        todo = [self.callbacks[k] for k in (0x0E, 0x0F) if k in self.callbacks]
        while self.keys and self.keys[0][0] <= self.frame:
            self.press(*self.keys.pop(0)[1:])
        if todo:
            self.far_call(todo)

    def press(self, code, down):
        """What the game's keyboard interrupt (A076h) does with a scancode."""
        self.scancode = code & 0x7F | (0 if down else 0x80)
        if self.vga.mode == 3:
            if down:
                self.typed.append((code & 0x7F) << 8 | {1: 0x1B, 0x1C: 0x0D, 0x39: 0x20}.get(code & 0x7F, 0))
            return
        if self.vectors.get(1, (0, 0))[1] == MENU_KEYS:
            if down:
                n = self.mem(0x1903, 1)[0]
                self.uc.mem_write(BASE + 0x1906 + (n & 15), bytes([code & 0x7F]))
                self.uc.mem_write(BASE + 0x1903, bytes([n + 1 & 0xFF]))
                self.uc.mem_write(BASE + 0x1538, bytes([code & 0x7F]) + self.mem(0x1538, 3))
            return
        k = code & 0x7F
        ext = 0x80 if code & 0x80 else 0
        self.uc.mem_write(BASE + 0xD984 + ext + k, b'\xff' if down else b'\0')
        if down:
            t = self.mem(0xDA84 + ext + k, 1)[0]
            self.uc.mem_write(BASE + 0xDA84 + ext + k, bytes([t ^ 0xFF]))
            self.uc.mem_write(BASE + 0xA016, bytes([k]))
            self.uc.mem_write(BASE + 0xCC2F, bytes([k]))
        self.uc.mem_write(BASE + 0xA2C7, b'\0' if down else b'\xff')

    # ports and video memory --------------------------------------------
    def on_in(self, uc, port, size, _):
        if port == 0x3DA:
            self.toggle ^= 9
            self.vga.status_read()
            return self.toggle
        if port == 0x60:
            return self.scancode
        if port == 0x40:                      # the timer, read after one frame
            self.timer ^= 1
            n = -1193180 // self.vga.refresh() & 0xFFFF
            return n & 0xFF if self.timer else n >> 8
        return self.vga.port_in(port) if 0x3C0 <= port <= 0x3DF else 0

    def on_out(self, uc, port, size, value, _):
        if 0x3C0 <= port <= 0x3DF:
            self.vga.port_out(port, value & 0xFF)
            if size == 2:
                self.vga.port_out(port + 1, value >> 8 & 0xFF)

    def on_vga_write(self, uc, kind, a, size, value, _):
        self.vga.write(a - 0xA0000, value & (1 << 8 * size) - 1, size)

    def on_vga_read(self, uc, kind, a, size, value, _):
        uc.mem_write(a, self.vga.read(a - 0xA0000, size))

    def on_invalid(self, uc, kind, a, size, value, _):
        self.error = Stop('no memory at %X, near %X' % (a, self.r('EIP')))
        return False

    def run(self, frames):
        self.last = frames
        try:
            self.uc.emu_start(0x2A3, 0xFFFFFFFF)
        except UcError as e:
            self.error = self.error or Stop('%s at %X' % (e, self.r('EIP')))
        if self.error:
            raise self.error


def main():
    p = argparse.ArgumentParser()
    p.add_argument('game')
    p.add_argument('table', type=int)
    p.add_argument('frames', type=int)
    p.add_argument('--keys', default='')
    p.add_argument('--args', default='')
    p.add_argument('--record', default='')
    p.add_argument('--shots', default='')
    p.add_argument('--dump')
    p.add_argument('--mem', default='')
    p.add_argument('--out', default='build')
    p.add_argument('--log', action='store_true')
    o = p.parse_args()
    keys = []
    for k in filter(None, o.keys.split(',')):
        f, c, d = k.split(':')
        keys.append((int(f), int(c, 0), d == '1'))
    m = Machine(o.game, o.table, keys, o.log, o.args, bytes.fromhex(o.record))
    mem_frame, _, mem_file = o.mem.partition(':')
    shots = {int(x) for x in o.shots.split(',') if x}
    dump = open(o.dump, 'w') if o.dump else None
    os.makedirs(o.out, exist_ok=True)

    def each(m):
        if m.frame in shots:
            m.vga.save(os.path.join(o.out, 'shot_%d.png' % m.frame))
        if dump:
            dump.write(json.dumps(dict(
                frame=m.frame, mem='%08x' % zlib.crc32(m.mem(0, m.heap - BASE)),
                video='%08x' % zlib.crc32(b''.join(m.vga.planes)),
                dac='%08x' % zlib.crc32(m.vga.dac), cells=m.mem(0, 64).hex())) + '\n')
        if str(m.frame) == mem_frame:
            open(mem_file, 'wb').write(m.mem(0, m.heap - BASE))
    m.on_frame = each
    try:
        m.run(o.frames)
    except Stop as e:
        if dump:
            dump.close()
        print('stopped at frame %d: %s' % (m.frame, e))
        return 1
    if dump:
        dump.close()
    print('%d frames' % (m.frame - 1))
    return 0


if __name__ == '__main__':
    sys.exit(main())
