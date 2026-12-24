"""Play the original and the translation side by side and compare every frame.

Usage: python3 tools/compare.py GAMEDIR [--frames N] [--seed N] [--tables 1234]

Each table gets random key presses (start, plunger, flippers, nudge) and runs
in tools/oracle.py and build/pirecomp. All memory of the program, the video
memory and the palette must be the same after every frame.
"""
import argparse
import json
import os
import random
import subprocess
import sys
from concurrent.futures import ThreadPoolExecutor

HERE = os.path.dirname(os.path.abspath(__file__))
F1, ENTER, SPACE = 0x3B, 0x1C, 0x39
FLIPPERS = (0x2A, 0x36, 0x1D, 0x9D)


def keys(seed, frames):
    r, out = random.Random(seed), []

    def press(f, key, n):
        out.extend([(f, key, 1), (f + n, key, 0)])
    for k in range(1 + seed % 2):                  # one or two players
        press(100 + 20 * k, F1, 4)
    for f in range(300, frames, 240):
        press(f, ENTER, r.randint(10, 60))
    for key in FLIPPERS + (SPACE,):
        f = 350
        while f < frames:
            f += r.randint(100, 900) if key == SPACE else r.randint(4, 40)
            n = r.randint(3, 20)
            press(f, key, n)
            f += n
    return ','.join('%d:%d:%d' % k for k in sorted(out))


def run(o, table):
    spec = keys(o.seed + table, o.frames)
    a, b = ['build/%s%d.jsonl' % (n, table) for n in ('oracle', 'recomp')]
    one = subprocess.Popen([sys.executable, os.path.join(HERE, 'oracle.py'), o.game, str(table),
                            str(o.frames), '--keys', spec, '--dump', a],
                           stdout=subprocess.PIPE, stderr=subprocess.STDOUT, text=True)
    two = subprocess.run(['build/pirecomp', '-game', o.game, '-table', str(table), '-frames',
                          str(o.frames), '-keys', spec, '-dump', b], capture_output=True, text=True)
    said = one.communicate()[0]
    if one.returncode or two.returncode:
        return False, (said[-500:] if one.returncode else '') + two.stderr[:500]
    with open(a) as f, open(b) as g:
        n = 0
        for x, y in zip(f, g):
            x, y = json.loads(x), json.loads(y)
            bad = [k for k in x if x[k] != y[k]]
            if bad:
                return False, 'frame %d differs: %s' % (x['frame'], ', '.join(bad))
            n += 1
    return n == o.frames + 1, '%d frames compared' % n


def main():
    p = argparse.ArgumentParser()
    p.add_argument('game')
    p.add_argument('--frames', type=int, default=3000)
    p.add_argument('--seed', type=int, default=0)
    p.add_argument('--tables', default='1234')
    o = p.parse_args()
    tables = [int(t) for t in o.tables]
    good = True
    with ThreadPoolExecutor(len(tables)) as pool:
        for t, (ok, text) in zip(tables, pool.map(lambda t: run(o, t), tables)):
            print('table %d: %s, %s' % (t, 'same' if ok else 'DIFFERENT', text))
            good &= ok
    return not good


if __name__ == '__main__':
    sys.exit(main())
