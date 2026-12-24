"""The part of a VGA card the game uses: four planes, the write and read
modes, the palette and the display start. Slow and simple, for oracle.py."""
import struct
import zlib


SVGA = {0x2E: 3, 0x30: 5}      # 640x480 and 800x600 in 256 colors: code for the height


class Vga:
    def __init__(self):
        self.planes = [bytearray(0x10000) for _ in range(4)]
        self.latch = [0, 0, 0, 0]
        self.seq = bytearray(8)
        self.gfx = bytearray(16)
        self.crtc = bytearray(32)
        self.attr = bytearray(32)
        self.dac = bytearray(768)
        self.index = {0x3C4: 0, 0x3CE: 0, 0x3D4: 0}
        self.attr_index, self.attr_data = 0, False
        self.dac_write = self.dac_read = 0
        self.misc = 0
        self.bios_mode(0x13)

    def bios_mode(self, ax):
        if ax >> 8:
            return
        self.mode = ax & 0x7F
        self.misc = 0x63
        self.seq[2], self.seq[4] = 15, 0x0E if self.mode == 0x13 else 6
        self.gfx[3], self.gfx[4], self.gfx[5], self.gfx[8] = 0, 0, 0x40, 0xFF
        self.gfx[1] = 0
        self.crtc[:0x19] = bytes.fromhex('5f4f50825480bf1f0041000000000000'
                                         '9c8e8f284096b9a3ff')
        self.attr[0x13] = 0
        if self.mode == 0x0D:                  # 320x200 in 16 colors
            self.gfx[5] = 0
            self.crtc[:0x19] = bytes.fromhex('2d2728902b80bf1f00c0000000000000'
                                             '9c8e8f140096b9e3ff')
            self.attr[:0x13] = bytes.fromhex('0001020304050607101112131415161701000f')
        if self.mode in SVGA:
            self.misc, self.seq[4] = 0xE3, 0x0E
            self.crtc[:0x19] = bytes.fromhex(
                'c39fa086a4000b3e0040000000000000ea8cdf506' '0e704e3ff' if self.mode == 0x2E else
                '03c7c886d21a72f00060000000000000588c576460' '5872e3ff')
        if not ax & 0x80:
            for p in self.planes:
                p[:] = bytes(0x10000)

    # ports
    def status_read(self):
        self.attr_data = False

    def port_out(self, port, v):
        if port == 0x3C0:
            if self.attr_data:
                self.attr[self.attr_index & 31] = v
            else:
                self.attr_index = v
            self.attr_data = not self.attr_data
        elif port == 0x3C2:
            self.misc = v
        elif port in self.index:
            self.index[port] = v
        elif port - 1 in self.index:
            regs = {0x3C5: self.seq, 0x3CF: self.gfx, 0x3D5: self.crtc}[port]
            i = self.index[port - 1]
            if i < len(regs) and not (port == 0x3D5 and i < 7 and self.crtc[0x11] & 0x80):
                regs[i] = v
        elif port == 0x3C7:
            self.dac_read = v * 3
        elif port == 0x3C8:
            self.dac_write = v * 3
        elif port == 0x3C9:
            self.dac[self.dac_write % 768] = v & 63
            self.dac_write += 1

    def port_in(self, port):
        if port in self.index:
            return self.index[port]
        if port - 1 in self.index:
            regs = {0x3C5: self.seq, 0x3CF: self.gfx, 0x3D5: self.crtc}[port]
            return regs[self.index[port - 1] % len(regs)]
        if port == 0x3C9:
            v = self.dac[self.dac_read % 768]
            self.dac_read += 1
            return v
        if port == 0x3CC:
            return self.misc
        if port == 0x3C1:
            return self.attr[self.attr_index & 31]
        return 0

    # memory
    def write(self, a, value, size):
        for k in range(size):
            self.write8(a + k, value >> 8 * k & 0xFF)

    def write8(self, a, v):
        if self.seq[4] & 8:
            self.planes[a & 3][a & 0xFFFC] = v
            return
        mask, g = self.seq[2], self.gfx
        mode, bits = g[5] & 3, g[8]
        for p in range(4):
            if not mask >> p & 1:
                continue
            if mode == 1:
                self.planes[p][a & 0xFFFF] = self.latch[p]
                continue
            if mode == 0:
                x = v if not g[1] >> p & 1 else 0xFF * (g[0] >> p & 1)
            else:
                x = 0xFF * (v >> p & 1) if mode == 2 else 0xFF * (g[0] >> p & 1)
            m = bits if mode != 3 else bits & v
            op, l = g[3] >> 3 & 3, self.latch[p]
            x = x if op == 0 else x & l if op == 1 else x | l if op == 2 else x ^ l
            self.planes[p][a & 0xFFFF] = x & m | l & ~m & 0xFF

    def read(self, a, size):
        out = bytearray()
        for k in range(a, a + size):
            if self.seq[4] & 8:
                out.append(self.planes[k & 3][k & 0xFFFC])
            else:
                self.latch = [p[k & 0xFFFF] for p in self.planes]
                out.append(self.latch[self.gfx[4] & 3])
        return bytes(out)

    def refresh(self):
        """Frames per second: the sync polarity tells 480 lines from the rest."""
        return 60 if self.misc & 0xC0 == 0xC0 else 70

    # picture
    def picture(self):
        """Width, height and palette indexes of the screen."""
        c = self.crtc
        planar = not self.gfx[5] & 0x40        # 16 colors, 8 pixels to a byte
        width = (c[1] + 1) * (8 if planar else 4)
        over = c[7]
        height = (c[0x12] | (over & 2) << 7 | (over & 0x40) << 3) + 1
        rep = ((c[9] & 31) + 1) << (c[9] >> 7)
        height //= rep
        split = c[0x18] | (over & 0x10) << 4 | (c[9] & 0x40) << 3
        pitch, start = c[0x13] * 2, c[0x0C] << 8 | c[0x0D]
        pan = self.attr[0x13] & 7 if planar else self.attr[0x13] >> 1 & 3
        if self.seq[4] & 8:
            pitch, start = pitch * 4, start * 4
        out = bytearray()
        for y in range(height):
            if y * rep > split:
                row, shift = (y - split // rep - 1) * pitch, 0
                if not self.attr[0x10] & 0x20:
                    shift = pan
            else:
                row, shift = start + y * pitch, pan
            for x in range(shift, shift + width):
                if planar:
                    at, bit = row + (x >> 3) & 0xFFFF, 7 - (x & 7)
                    k = sum((self.planes[p][at] >> bit & 1) << p for p in range(4))
                    out.append(self.attr[k & self.attr[0x12]] & 63)
                elif self.seq[4] & 8:
                    out.append(self.planes[x & 3][row + x & 0xFFFC])
                else:
                    out.append(self.planes[x & 3][row + (x >> 2) & 0xFFFF])
        return width, height, bytes(out)

    def save(self, path):
        w, h, px = self.picture()
        pal = bytes((v << 2 | v >> 4) for v in self.dac)

        def chunk(t, d):
            return struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d))
        rows = b''.join(b'\0' + px[y * w:(y + 1) * w] for y in range(h))
        with open(path, 'wb') as f:
            f.write(b'\x89PNG\r\n\x1a\n' + chunk(b'IHDR', struct.pack('>IIBBBBB', w, h, 8, 3, 0, 0, 0))
                    + chunk(b'PLTE', pal) + chunk(b'IDAT', zlib.compress(rows, 6)) + chunk(b'IEND', b''))
