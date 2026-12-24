"""Unpack the archive inside Pinball Illusions' ILLUSION.EXE.

Usage: python3 pmax.py ILLUSION.EXE OUTDIR [--all]

The program is a pMAX 1.30 loader followed by an archive: u16 count, u16
directory length, then name (each byte rotated left by 3, 0 at the end),
offset, size and packed size. Files are packed with NLZW: LZW with codes up
to 1F3Eh under an arithmetic coder whose alphabet is the current dictionary.
FILE1.DAT to FILE8.DAT are noise that fills the CD; --all unpacks them too.
"""
import os
import struct
import sys

M=0xFFFFFFFF
def entries(d,B=0x5C50):
    cnt,dl=struct.unpack_from('<HH',d,B); p=B+4; out=[]
    for i in range(cnt):
        n=b''
        while d[p]: n+=bytes([((d[p]>>3)|(d[p]<<5))&0xff]); p+=1
        p+=1; off,us,ps=struct.unpack_from('<III',d,p); p+=12
        out.append((n.decode('latin1'),B+off,us,ps))
    return out
def clz(x): return 32-x.bit_length()
def decode(src,usize):
    src=bytes(src)+b'\0'*16; bp=[0]
    nbits=len(src)*8
    bitpos=[32]
    def take(n):
        p=bitpos[0]; bitpos[0]+=n
        if n==0: return 0
        v=int.from_bytes(src[p//8:p//8+ (n+7)//8+1],'big')
        tot=((n+7)//8+1)*8
        return (v>>(tot-(p%8)-n))&((1<<n)-1)
    code=int.from_bytes(src[0:4],'big'); low=0; high=M; pend=0
    def shift(n):
        nonlocal code,low,high
        code=((code<<n)|take(n))&M; low=(low<<n)&M; high=((high<<n)|((1<<n)-1))&M
    out=bytearray(); par=[]; fch=[]; ln=[]
    def reset():
        par.clear(); fch.clear(); ln.clear()
        for i in range(256): par.append(-1); fch.append(i); ln.append(1)
    reset(); alpha=256; nxt=256
    def string(c):
        r=bytearray()
        while c!=-1: r.append(fch[c]); c=par[c]
        r.reverse(); return r
    def dsym():
        nonlocal low,high,code
        rng=(high-low+1)&M
        if rng: sym=((code-low+1)*alpha-1)//rng
        else:
            t=(code-low+1)&M
            sym=(t*alpha-1)>>32 if t else alpha-1
        if rng:
            h=(sym+1)*rng//alpha+low-1; l=low+sym*rng//alpha
        else:
            h=(((sym+1)<<32)//alpha - 1 + low) if sym+1!=alpha else (M+low)
            l=low+((sym<<32)//alpha)
        high=h&M; low=l&M
        return sym
    def norm():
        nonlocal low,high,code,pend
        while True:
            x=low^high
            cl=clz(x) if x else 32
            if cl==0:
                a=(((~low)&M)<<1)&M; b=(high<<1)&M
                bl=max(a.bit_length()-1, b.bit_length()-1)
                u=31-bl if bl>=0 else 32
                if u==0: return
                pend+=u; shift(u); code^=0x80000000; high^=0x80000000; low^=0x80000000; return
            if pend:
                shift(1); pend=0; continue
            shift(cl); return
    first=True
    while len(out)<usize:
        if first:
            s=dsym(); norm(); alpha+=1
            out+=string(s); prev=s; first=False; continue
        c=dsym(); norm(); alpha+=1
        if c==nxt: st=string(prev); st.append(st[0])
        else: st=string(c)
        out+=st
        par.append(prev); fch.append(st[0]); ln.append(0); nxt+=1
        # pMAX stores parent=prev and char=first char of current: our string() walks par/fch so fix char order
        prev=c
        if len(out)>=usize: break
        if nxt>=0x1F3F:
            reset(); alpha=256; nxt=256; first=True
    return bytes(out[:usize])


def main(exe, outdir, everything):
    d = open(exe, 'rb').read()
    for name, off, size, packed in entries(d):
        if name.split('\\')[-1].startswith('FILE') and name.endswith('.DAT') and not everything:
            continue
        parts = name.split('\\')
        if '..' in parts or ':' in name:
            raise SystemExit('odd name in the archive: %r' % name)
        path = os.path.join(outdir, *parts)
        os.makedirs(os.path.dirname(path) or '.', exist_ok=True)
        with open(path, 'wb') as f:
            f.write(decode(d[off + 4:off + 4 + packed], size))
        print(name, size, flush=True)


if __name__ == '__main__':
    main(sys.argv[1], sys.argv[2], '--all' in sys.argv)
