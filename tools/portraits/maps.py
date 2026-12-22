"""Paint the encounter set from scratch: python maps.py [key ...] (Pillow, NumPy)."""
import json
import random
import sys
from math import cos, sin, tau, hypot
from pathlib import Path
from random import uniform as u, choice

import numpy as np
from PIL import Image, ImageDraw, ImageFilter

ROOT = Path(__file__).resolve().parent
OUT = ROOT / 'maps'
INK = '282320'


def rgb(c, v=0):
    if isinstance(c, str):
        c = bytes.fromhex(c)
    return tuple(max(0, min(255, int(i + v))) for i in c)


def dot(x, y, r, c, h=None, a=255):
    h = r if h is None else h
    pen.ellipse((x-r, y-h, x+r, y+h), (*rgb(c), a))


def box(x, y, w, h, c):
    pen.rectangle((x, y, x+w, y+h), rgb(c))


def line(p, c, w=1, a=255):
    pen.line(p, (*rgb(c), a), int(w), joint='curve')


def poly(p, c, a=255):
    pen.polygon(p, (*rgb(c), a))


def ring(x, y, r, n, jitter=0, angle=0):
    return [(x+d*cos(t), y+d*sin(t)) for i in range(n)
            for t in [angle+tau*i/n] for d in [r*u(1-jitter, 1+jitter)]]


def shadow(x, y, r, h=None):
    h = h or r
    for k in (1.32, 1.18, 1.04, .92):
        dot(x+r*.19, y+h*.26, r*k, '151521', h*k, 47)


def noise(scale, stretch=1):
    z = rng.standard_normal((max(2, int(N/scale)), max(2, int(N/scale/stretch))), dtype='f')
    return np.asarray(Image.fromarray(z).resize((N, N), Image.Resampling.BICUBIC))


def wash(c, mask):
    ground[:] += (np.array(rgb(c), dtype='f')-ground)*np.clip(mask, 0, 1)[..., None]


def terrain(key):
    global ground, pen, canvas
    y, x = np.indices((N, N), dtype='f')
    broad, fine = noise(98), noise(14)
    grain = broad*.45 + noise(45)*.3 + fine*.22 + noise(5)*.16
    rough = grain*21 + noise(3)*2
    ground = np.zeros((N, N, 3), dtype='f')
    wash('49623b', x+1)
    wash('abb252', .52+grain*.73)
    wash('cbaa65', .16+noise(83)*.28)
    track = water = None
    if key == 'forest':
        wash('264b39', np.hypot(x-571, y-610)/620 + grain*.33-.24)
        track = np.minimum(abs(x-560-150*np.sin(y/169)), abs(y-642-86*np.sin(x/187)) + np.maximum(0, 535-x)) - 48
    elif key == 'field':
        track = abs(y-885+x*.52-69*np.sin(x/197))-57
    elif key == 'wagon-road':
        mid = 407+85*np.sin(y/163)-y*.055
        track = abs(x-mid)-112
    elif key == 'village-center':
        track = np.minimum.reduce([abs(y-621+45*np.sin(x/189))-67, abs(x-605-65*np.sin(y/196))-73, np.hypot(x-600, y-605)-214])
    elif key == 'river-crossing':
        track = abs(y-589-37*np.sin((x-600)/134))-79
        water = abs(x-594-86*np.sin((y-607)/152))-180-25*np.cos(y/64)
    elif key == 'desert':
        dune = y/51+x/102+1.7*np.sin(x/204)+.18*broad
        wash('e1b573', x+1)
        wash('b26a41', .55*np.maximum(0, np.sin(dune))**4)
        wash('ffe09b', .6*np.maximum(0, np.sin(dune+1))**4)
        water = np.hypot((x-657)*.84, (y-572)*1.15) - 211 + 60*np.sin(x/94+y/105)+broad*17
        wash('758a42', 1.45-water/104+grain*.56)
    elif key == 'mountain-region':
        track = abs(x-596-137*np.sin(y/178))-99
        wash('566271', x+1)
        wash('e1edf2', .92+grain*.56)
    elif key == 'rocky-outcropping':
        wash('854d3d', x+1)
        wash('d99758', .68+grain*.44)
        track = abs(x-550+222*np.cos(y/208))-101
    elif key == 'ancient-ruins':
        wash('344e3e', .43+grain*.48)
        track = abs(x-604)-94
    elif key == 'boat':
        water = -140+noise(170)*53
    if track is not None:
        wash('85633f', .6-(track+rough)/105)
        wash('dcc48b' if key != 'mountain-region' else 'a19d94', .6-(track+rough)/56)
        if key == 'wagon-road':
            for sign in (-1, 1):
                wash('875f40', .64-abs(x-mid+sign*48+fine*2)/12)
    if water is not None:
        water += rough*.62
        if key != 'boat':
            wash('e7d697', 1-water/22)
            wash('70543e', .95-water/8)
        wash('72c7ad', .57-water/4)
        wash('167f89', -water/68+grain*.25)
        wash('123e5b', -water/132-.57+grain*.34)
        waves = noise(4, 6)*5+noise(12, 4)*8
        ground += (np.where(water < 0, waves, 0))[..., None]
        wash('dcffff', (water < -4)*np.maximum(0, waves-17)*.064)
    canvas = Image.fromarray(np.clip(ground+rough[..., None]*.57, 0, 255).astype('uint8'))
    pen = ImageDraw.Draw(canvas, 'RGBA')
    if key in ('boat', 'city-square'):
        return
    for _ in range(N*N//86):
        i, j = random.randrange(N), random.randrange(N)
        if water is not None and water[j, i] < 0:
            continue
        if (track is not None and track[j, i] < -rough[j, i]) or key in ('desert', 'mountain-region', 'rocky-outcropping'):
            dot(i, j, u(1, 4), choice(['fffac5', '563837']), u(.4, 2), 68)
        else:
            for k in range(3):
                line([(i+k*2, j), (i+u(-3, 7), j-u(2, 8))], choice(['e0d571', '2a432d']), 1, 102)


def rock(x, y, r, c='908b7b', snow=False):
    shadow(x, y, r)
    p = ring(x, y, r, random.randrange(6, 10), .22, u(0, 1))
    q = [(x+(i-x)*.69-r*.1, y+(j-y)*.7-r*.15) for i, j in p]
    for k, (i, j) in enumerate(p):
        v = -32 - (i-x+j-y)/r*30
        poly([p[k-1], (i, j), q[k], q[k-1]], rgb(c, v))
        line([p[k-1], (i, j)], INK, 2, 125)
    poly(q, rgb(c, u(-5, 26)))
    for k in range(len(q)):
        line([q[k-1], q[k]], 'fff6cc', 2, 82)
    if snow:
        for k in range(len(q)):
            a,b = q[k-1],q[k]
            v = 14-(b[0]-x+b[1]-y)*26/r
            poly([a,b,(x,y)],rgb('d8e5ea',v))
            for _ in range(22):
                t = u(0,1)
                dot(a[0]*t+b[0]*(1-t), a[1]*t+b[1]*(1-t), u(2,9), rgb('e4edf2',v))
        return
    if r > 22:
        line([choice(q), (x+3, y-5), (x-6, y)], INK, 2, 109)
        for _ in range(int(r/3)):
            dot(x+u(-.41,.41)*r, y+u(-.4,.4)*r, u(1,4), 'ffedbb', a=45)


def scree(x, y, r, c='908b7b', snow=False):
    for i in range(18):
        rock(x+u(-1.3,1.3)*r, y+u(-1,1)*r, r*u(.06,.33), rgb(c, u(-20,20)))
    rock(x, y, r, c, snow)


def tree(x, y, r, c='527335'):
    shadow(x+r*.14, y+r*.18, r*1.14)
    for k in range(8):
        poly(ring(x, y, r*.96, 25, .16, k), '1d3727', 130)
    for k in range(32):
        d, t = r*.83*(1-k/32)**.57, k*2.4
        i, j = x+cos(t)*d, y+sin(t)*d
        v = 24-(d+i-x+j-y)/r*35+u(-14, 11)
        s = u(.2,.38)*r
        poly(ring(i+3, j+5, s, 14, .28), '102821', 135)
        poly(ring(i, j, s, 17, .27), rgb(c, v))
        for _ in range(24):
            dx, dy = u(-s,s), u(-s,s)
            if hypot(dx,dy) < s:
                dot(i+dx, j+dy, u(1,5), rgb(c, v+u(-21,37)-(dx+dy)/s*20), u(1,4), 200)


def grove(points):
    for x,y in points:
        tree(x, y, u(48,104), choice(['476b3c','5d7733','366339','747d31']))


def palm(x, y):
    shadow(x+14, y+20, 54)
    for i, j in ring(x, y, 86, 12, .33):
        a, b = (i-x)/4, (j-y)/4
        v = u(-19, 22)
        for k in range(22):
            t = k/22
            m, n = x+4*a*t-b*sin(t*3), y+4*b*t+a*sin(t*3)
            for side in (-1,1):
                w = side*sin(t*3.14)**.66*u(.54,.95)
                line([(m,n),(m+a*.63-b*w,n+b*.63+a*w)], rgb('57732b', v+side*22+u(-13,13)), 4)
        line([(x,y),(x+2*a-b,y+2*b+a),(i,j)], 'cec25b', 2, 149)
    for i,j in ring(x,y,8,6):
        dot(i,j,5,'785032')


def fence(x,y,n):
    for i in range(n):
        box(x+i*51, y+5, 54, 12, '543e2a')
        box(x+i*51, y, 53, 8, 'aa7644')
        line([(x+i*51, y), (x+i*51+51, y)], 'edc586', 2)
    for i in range(n+1):
        rock(x+i*51, y+6, 10, '996736')


def planks(x,y,w,h):
    box(x,y,w,h, INK)
    for j in range(y, y+h-1, 14):
        box(x+1, j+1, w-2, min(y+h-j-1,12), rgb('ad7645',u(-19,22)))
        line([(x+1,j+1), (x+w-1,j+1)], 'f1bd7b', 2, 152)
        for k in range(w//16):
            i,b = u(x+2,x+w-3), j+u(3,10)
            line([(i,b),(min(i+u(9,61),x+w-2),b+u(-2,2))], INK,1,94)
        for i in [x+6, x+w-7]:
            dot(i, j+7, 1.5, INK)


def cargo(x,y):
    shadow(x,y,32)
    planks(x-25,y-25,50,50)
    for p in [[(x-24,y-24),(x+24,y+24)], [(x+24,y-24),(x-24,y+24)]]:
        line(p,'492f20',9)
        line(p,'d1a264',5)
    for i,j in [(x+39,y-18),(x+40,y+15),(x+68,y)]:
        shadow(i,j,16)
        for r,c in [(16,INK),(14,'a9977f'),(12,'5d361e'),(10,'ba874e')]:
            dot(i,j,r,c)
        for k in [-5,2,7]:
            line([(i+k,j-7),(i+k,j+7)],INK,1,160)


def roof(x,y,w,h,c):
    box(x+17,y+28,w,h,'463b32')
    box(x-6,y-6,w+12,h+12,INK)
    for j in range(0,h,15):
        for i in range(0,w,23):
            v = u(-15,14)+(14 if j<h/2 else -33)
            b = y+j
            a = x+i
            box(a,b,22,14,rgb(c,v))
            line([(a,b),(a+20,b)],rgb(c,v+36),2)
            line([(a+4,b+3),(a+4,b+11)],INK,1,80)
    for j in range(0,w,21):
        box(x+j,y+h//2-9,21,19,'412d2a')
        box(x+j,y+h//2-8,19,14,rgb(c,u(15,36)))
    box(x+47,y+28,48,49,'524337')
    box(x+40,y+23,43,43,'beb1a0')
    box(x+47,y+30,29,29,INK)


def masonry(x,y,w,h,c='a9a393'):
    box(x+3,y+4,w,h,'4a4840')
    box(x,y,w,h,rgb(c,u(-14,15)))
    line([(x,y+h),(x,y),(x+w,y)],rgb(c,41),3)
    line([(x+w,y),(x+w,y+h),(x,y+h)],rgb(c,-33),4)


def basin(x,y,r):
    shadow(x,y,r)
    for radius,c in [(r+5,'544637'),(r,'bea684'),(r-9,'82745a'),(r-14,'d2c2a8'),(r-25,INK),(r-28,'246472')]:
        dot(x,y,radius,c)
    for i,j in ring(x,y,r,20):
        line([(i,j),(x+(i-x)*.71,y+(j-y)*.71)],INK,2,133)
    if r>85:
        dot(x,y,r-35,'3f9e9b')
        for i,j in ring(x,y,58,8):
            for _ in range(70):
                dot(i+u(-13,13),j+u(-13,13),u(.5,3),'ddfff4',a=129)
            line([(i,j),(x,y)],'f7fff8',4,184)
        for k,c in [(34,INK),(32,'bbac8d'),(24,'286864'),(15,'ecffe8')]:
            dot(x,y,k,c)


def town(city):
    if city:
        for y in range(-11,N,23):
            for x in range(-int(y%2)*22,N,44):
                masonry(x,y,42,21,'a69887')
        for r in [292,270,180]:
            dot(600,600,r,'63564b')
            dot(600,600,r-5,'af9e89')
        for i,j in ring(600,600,270,32):
            line([(i,j),(600,600)],'726554',2)
        for i,j in ring(0,0,240,8):
            for side in [-1,1]:
                base = (600+i*.52-j*.14*side,600+j*.52+i*.14*side)
                poly([(600+i,600+j),base,(600,600)], '764e3b' if side==1 else '94674b')
        basin(600,600,111)
        for x,y,c in [(146,360,'ae3932'),(890,754,'42668a'),(900,320,'507c4d'),(173,767,'d99639')]:
            box(x+10,y+15,167,101,INK)
            for k in range(10):
                a = x+17*k
                col = c if k%2 else 'f6e0ad'
                box(a,y,17,94,col)
                box(a,y+47,17,47,rgb(col,-35))
                dot(a+8,y+94,8,col)
            cargo(x+19,y+132)
    else:
        for x,y in [(40,237),(840,788),(88,772)]:
            box(x,y,247,147,'62472e')
            for i in range(8):
                for j in range(5):
                    a,b=x+16+i*30+u(-4,4),y+14+j*29+u(-4,4)
                    shadow(a,b,10)
                    for m,n in ring(a,b,6,6,.4):
                        dot(m,n,u(4,9),rgb('778b36',u(-29,29)))
                    dot(a,b,5,choice(['d69e45','bfca69']))
        basin(570,594,65)
        line([(529,593),(612,593)],INK,12)
        line([(529,591),(612,591)],'b97940',6)
        for i in [529,612]:
            dot(i,593,10,'5b321a')
            dot(i,591,7,'ddaf71')
        fence(40,390,5)
        fence(838,770,6)
        for x,y in [(673,697),(258,470),(862,462),(362,834)]:
            cargo(x,y)
    for x,y in [(-52,-40),(223,-113),(833,-71),(1090,178),(-91,962),(179,1043),(839,1007),(1106,846)]:
        roof(x,y,253,255,choice(['995038','A96139','68473b'] if not city else ['596476','983f32']))
    grove([(83,290),(1118,644),(670,1118),(416,178),(23,813),(790,921)])


def ship():
    # Chord widths follow the flared bow and squared quarterdeck.
    def beam(y):
        return min(222, int(12+1.39*(y-44)-.00243*(y-44)**2) if y<318 else 222-int((y-318)**2*.00036))
    hull = [(400+s*beam(y),y) for s in [-1,1] for y in (range(44,752,7) if s<0 else range(751,43,-7))]
    for x,y in hull:
        for _ in range(25):
            dot(x+u(-25,25),y+u(-30,30),u(2,7),'d3fcf2',a=60)
    poly(hull,'43271b')
    for y in range(58,747,14):
        r = beam(y)-12
        planks(400-r,y,r*2,14)
    for w,c in [(21,INK),(15,'b3763a'),(5,'ecc57a')]:
        line(hull+[hull[0]],c,w)
    for x,y in hull[::6]:
        dot(x,y,9,INK)
        dot(x-1,y-2,7,'99653d')
    for y in [228,597]:
        fence(203,y,3)
        fence(444,y,3)
        planks(356,y-17,88,56)
    for y in [163,372,667]:
        for x in [400-beam(y)+7,400+beam(y)-7]:
            line([(x,y+72),(400,y),(x,y-68)], INK,3)
        for r,c in [(30,INK),(27,'ca954f'),(22,'513629'),(18,'956337'),(13,'d9b078')]:
            dot(400,y,r,c)
    for x,y in [(245,310),(481,525),(272,679),(475,683)]:
        cargo(x,y)
    box(352,453,96,82,INK)
    for i in range(8):
        line([(358+i*12,455),(358+i*12,531)],'9e744a',5)
        line([(355,459+i*10),(445,459+i*10)],'97704a',5)
    line([(400,162),(400,-10)],INK,18)
    line([(399,162),(399,-10)],'cb935f',12)


def wagon():
    for x in [347,438]:
        box(x,161,9,179,'68432b')
    shadow(394,389,83,112)
    planks(334,291,124,194)
    for x in [307,464]:
        for y in [294,414]:
            box(x,y,20,68,INK)
            box(x+4,y,10,68,'975a30')
            box(x-4,y+27,28,14,INK)
    for x in [326,454]:
        box(x,289,13,199,'522e1c')
        box(x,289,6,199,'dcad64')
    cargo(371,346)
    cargo(362,427)
    cargo(510,495)


def ruins():
    for i in range(-7,8):
        for j in range(-7,8):
            if hypot(i,j)+u(-1,2)<7.5:
                masonry(578+i*45,578+j*45,42,42,'8a8b75')
    for r,c in [(166,'544c40'),(160,'b4a677'),(151,'50594a'),(145,'898a71')]:
        dot(600,600,r,c)
    for p in [ring(600,600,142,8,0,t) for t in [0,tau/16]]:
        line(p+[p[0]],'c7b576',6)
    p = ring(600,600,114,8)
    for k in range(8):
        line([p[k-3],p[k]],'4b5745',9)
        line([p[k-3],p[k]],'c6b26d',4)
        dot(*p[k],8,'bfb990')
        dot(*p[k],5,'42615c')
    for i,j in ring(600,600,293,12,0,tau/24):
        scree(i,j,30)
        shadow(i+14,j+21,57)
        masonry(i-39,j-39,78,78)
        for r,c in [(39,'554b40'),(36,'bdaf92'),(30,'7e7761'),(26,'aeaa97')]:
            dot(i,j,r,c)
        line([choice(ring(i,j,25,7)),(i+5,j+2),(i+1,j+11),(i+16,j+23)],INK,2,146)
        if u(0,1)<.4:
            for a,b in ring(i-10,j-16,24,7,.5):
                dot(a,b,u(6,14),'5e692d',a=174)
    for x in [170,978]:
        for y in [163,735]:
            for k in range(6):
                masonry(x,y+54*k,55,50)
                masonry(x+(1 if x<600 else -1)*59*k, y+(0 if y<600 else 270),54,50)
            scree(x+25,y+134,42)
            tree(x+70,y+40,40)


def scene(key):
    if key in ('city-square','village-center'):
        town(key=='city-square')
    elif key=='boat':
        ship()
    elif key=='desert':
        for x,y,r in [(153,289,83),(965,879,72),(838,228,43),(102,1097,98),(349,680,36),(695,799,42),(1124,157,68)]:
            scree(x,y,r,'bd794d')
        for x,y in [(388,453),(470,359),(420,558),(593,795),(805,775),(871,687),(925,578),(759,328),(277,978),(228,1034)]:
            palm(x,y)
    elif key in ('mountain-region','rocky-outcropping'):
        snow = key=='mountain-region'
        for side in [-1,1]:
            for depth in [500,360,224]:
                for y in range(-20,1270,133):
                    x = (596+137*sin(y/178) if snow else 550-222*cos(y/208))+side*(depth+u(-48,70))
                    if not snow and 423<y<811 and side<0:
                        continue
                    r = u(63,139)
                    c = choice(['758394','89949e','65707f'] if snow else ['b0583b','bf7046','a45534'])
                    scree(x,y,r,c,snow and r>80)
        if not snow:
            scree(412,630,116,'ae5934')
            for x,y in [(210,256),(920,815),(1045,1066),(460,929),(445,490),(105,721)]:
                tree(x,y,42,'797027')
    else:
        if key in ('field','wagon-road','forest'):
            for _ in range(145):
                x,y=u(0,N),u(0,N)
                c=choice(['fff0b0','ffd15a','f1f1eb','da6d52'])
                if canvas.getpixel((int(x),int(y)))[0]<147:
                    for _ in range(24):
                        a,b=x+random.gauss(0,18),y+random.gauss(0,13)
                        dot(a,b+2,2,'344121',a=135)
                        dot(a,b,u(.6,2.4),c,a=184)
        if key=='ancient-ruins':
            ruins()
        if key=='river-crossing':
            for y in range(30,1200,88):
                if abs(y-590)>140:
                    x = 594+86*sin((y-607)/152)+choice([-1,1])*176
                    scree(x,y,u(16,43))
            for y in [509,675]:
                line([(276,y+11),(909,y+11)],INK,18)
            planks(275,508,635,169)
            for y in [504,668]:
                fence(280,y,12)
        if key=='field':
            fence(13,445,6)
            fence(867,865,7)
            for x,y in [(978,744),(892,761),(927,691),(208,531)]:
                shadow(x,y,38)
                for r in range(37,0,-3):
                    dot(x,y,r,rgb('cd953d',u(-20,35)))
                for i in [-14,14]:
                    line([(x+i,y-33),(x+i,y+33)],'674423',4)
        if key=='wagon-road':
            wagon()
        for x,y in [(128,721),(284,203),(956,930),(808,170),(245,1009),(1032,547)]:
            if x<N and y<N:
                scree(x,y,u(28,54))
        if key=='forest':
            for d in [560,430,337]:
                grove([(x,y) for x,y in ring(600,600,d,round(d/13),.24) if abs(x-600)>104 and abs(y-600)>116])
        else:
            grove([(32,103),(150,128),(53,272),(115,1046),(14,1141),(1090,174),(1158,53),(1090,1073),(1032,1161),(1165,986)])
        if key=='wagon-road':
            grove([(716,23),(745,171),(624,93),(667,662),(778,706),(56,561),(166,666)])


def render(spec):
    global N, rng
    key = spec['key']
    N = spec['width']*40
    seed = int.from_bytes(key.encode())
    rng = np.random.default_rng(seed)
    random.seed(seed)
    terrain(key)
    scene(key)
    # A common paper grain and pigment variation tie the layers together.
    v = noise(53)*4 + noise(11)*4 + noise(3)*4 + noise(1)*3
    y,x = np.indices((N,N),dtype='f')/N-.5
    v -= (x*x+y*y)**2*94
    result = np.clip(np.asarray(canvas)+v[..., None],0,255).astype('uint8')
    Image.fromarray(result).quantize(256).save(OUT/f'{key}.png')


if __name__ == '__main__':
    OUT.mkdir(exist_ok=True)
    specs = json.loads((ROOT.parent.parent/'plugins/dnd-5e/1/maps.json').read_text())
    for entry in specs:
        if len(sys.argv)==1 or entry['key'] in sys.argv[1:]:
            render(entry)
