import struct,sys
def hunks(d):
    p=0; assert struct.unpack_from('>I',d,0)[0]==0x3f3; p=4
    while struct.unpack_from('>I',d,p)[0]: n=struct.unpack_from('>I',d,p)[0]; p+=4+4*n
    p+=4; tab,first,last=struct.unpack_from('>III',d,p); p+=12
    sizes=[struct.unpack_from('>I',d,p+4*i)[0]&0x3fffffff for i in range(last-first+1)]; p+=4*len(sizes)
    out=[]
    while p<len(d):
        t=struct.unpack_from('>I',d,p)[0]&0x3fffffff; p+=4
        if t in (0x3e9,0x3ea):
            n=struct.unpack_from('>I',d,p)[0]*4; p+=4; out.append(('CODE' if t==0x3e9 else 'DATA',d[p:p+n],[])); p+=n
        elif t==0x3eb: p+=4; out.append(('BSS',b'',[]))
        elif t==0x3ec:
            while True:
                n=struct.unpack_from('>I',d,p)[0]; p+=4
                if n==0: break
                h=struct.unpack_from('>I',d,p)[0]; p+=4
                out[-1][2].extend(struct.unpack_from('>%dI'%n,d,p)); p+=4*n
        elif t==0x3f2: pass
        elif t==0x3f0:
            while True:
                n=struct.unpack_from('>I',d,p)[0]; p+=4
                if n==0: break
                p+=4*n+4
        else: raise Exception(hex(t))
    return sizes,out
if __name__=='__main__':
    for f in sys.argv[1:]:
        s,o=hunks(open(f,'rb').read())
        print(f,[(k,len(b),len(r)) for k,b,r in o])
