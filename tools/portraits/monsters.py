"""Original bestiary portraits in a 256-unit local coordinate system."""
import math

import cairo


INK = '#100e19'
BONE = '#ffebbd'
RUST = '#834537'
GOLD = '#e2a450'
WHITE = '#fff9e4'


def rgb(color):
    if isinstance(color, str):
        return tuple(int(color[i:i+2], 16) / 255 for i in (1, 3, 5))
    return color


def mix(a, b, t):
    return tuple(x + (y-x)*t for x, y in zip(rgb(a), rgb(b)))


def grad(coords, *colors):
    if len(coords) == 3:
        x, y, r = coords
        g = cairo.RadialGradient(x, y, 0, x, y, r)
    else:
        g = cairo.LinearGradient(*coords)
    for i, color in enumerate(colors):
        g.add_color_stop_rgb(i/(len(colors)-1), *rgb(color))
    return g


class _Painter:
    def __init__(self, ctx, rng, kind, palette):
        self.c, self.r, self.kind = ctx, rng, kind
        self.m, self.l, self.d, self.a = (palette[k] for k in ('main', 'light', 'dark', 'accent'))
        self.d = mix(self.d, INK, .38)
        self.h = mix(self.l, BONE, .44)
        self.fire = rng.choice([GOLD, '#f75123', self.a, '#c3dc59'])

    def paint(self, color, alpha=1, edge=None):
        c = self.c
        if isinstance(color, cairo.Pattern):
            c.set_source(color)
        else:
            c.set_source_rgba(*rgb(color), alpha)
        if edge:
            c.fill_preserve()
            c.set_source_rgba(*rgb(edge), .75)
            c.set_line_width(1.5)
            c.stroke()
        else:
            c.fill()

    def p(self, color, start, *points, alpha=1, edge=None):
        """Closed brush shape; coordinate pairs are corners, sextets are cubics."""
        c = self.c
        c.new_path()
        c.move_to(*start)
        for pt in points:
            (c.line_to if len(pt) == 2 else c.curve_to)(*pt)
        c.close_path()
        if color is not None:
            self.paint(color, alpha, edge)

    def oval(self, color, x, y, w, h, tilt=0, alpha=1):
        c = self.c
        c.save()
        c.translate(x, y)
        c.rotate(tilt)
        c.scale(w, h)
        c.new_path()
        c.arc(0, 0, 1, 0, math.tau)
        c.restore()
        self.paint(color, alpha)

    def stroke(self, color, width, start, *points, alpha=1):
        c = self.c
        c.new_path()
        c.move_to(*start)
        for pt in points:
            (c.line_to if len(pt) == 2 else c.curve_to)(*pt)
        c.set_line_width(width)
        c.set_source_rgba(*rgb(color), alpha)
        c.stroke()

    def hide(self, light, start, *points, scales=False):
        """Broken colour in the skin, clipped to the underlying volume."""
        c, r = self.c, self.r
        self.p(None, start, *points)
        x0, y0, x1, y1 = c.path_extents()
        c.save()
        c.clip_preserve()
        self.paint(grad(light, self.h, self.l, self.m, self.d, INK))
        for _ in range(int((x1-x0)*(y1-y0)/65)):
            x, y = r.uniform(x0, x1), r.uniform(y0, y1)
            s = r.uniform(.45, 3.6)
            self.oval(r.choice([self.d, self.h, self.m]), x, y, s, s*r.uniform(.18,.75),
                      r.uniform(-1,.3), r.uniform(.06,.23))
        if scales:
            for row, y in enumerate(range(int(y0), int(y1)+10, 10)):
                for x in range(int(x0)+row%2*7, int(x1)+14, 14):
                    self.scale(x+r.uniform(-2,2), y+r.uniform(-2,2), r.uniform(4,8))
        c.restore()

    def scale(self, x, y, s):
        self.p(self.d, (x-s,y), (x-s*.6,y+s,x,y+s*1.2,x+s,y-s*.45),
               (x,y+s*.55,x-s*.5,y+s*.6,x-s,y), alpha=.45)
        self.p(self.h, (x-s*.8,y-.5), (x-s*.45,y-s*.8,x+s*.5,y-s*.6,x+s,y-s*.45),
               (x,y-s*.27), alpha=.32)

    def horn(self, base, bend, tip, width, colors=None, ribs=True):
        """A tapered, curved horn or tendril with longitudinal facets and growth rings."""
        dark, mid, light = colors or ('#40252b', '#af855f', BONE)
        n = 24
        def side(i, offset):
            t = i/n
            u = 1-t
            x, y = (a*u*u+2*b*t*u+c*t*t for a,b,c in zip(base,bend,tip))
            dx, dy = ((b-a)*u+(c-b)*t for a,b,c in zip(base,bend,tip))
            f = offset*width*u**.85 / max(.01, math.hypot(dx,dy))
            return x-dy*f, y+dx*f
        for left, right, color in [(-1,1,dark),(-.63,.97,mid),(.1,.85,light),(.7,.96,mid)]:
            self.p(grad((*base,*tip), mix(color,dark,.65), color, mix(color,light,.42)),
                   *[side(i,left) for i in range(n+1)],
                   *[side(i,right) for i in reversed(range(n))])
        if ribs:
            for i in range(1,20,2):
                self.p(dark, side(i,-.94), (*side(i+2,-.3), *side(i+2,.6), *side(i,.98)),
                       side(i+1,0), alpha=.48)

    def eye(self, x, y, size, angle=0, slit=False, hollow=False):
        c, o, p = self.c, self.oval, self.p
        c.save()
        c.translate(x,y)
        c.rotate(angle)
        c.scale(size/20, size/20)
        o(grad((-5,-7,29), INK, INK, self.d),0,0,24,16)
        p(self.h, (-21,4), (-9,17,7,13,22,1), (10,19,-10,19,-21,4), alpha=.56)
        if hollow:
            o(self.fire, -3,0,4,4)
            o(WHITE,-4,-1,2,2)
        else:
            p(None, (-19,0), (-7,-8,9,-13,20,-5), (11,10,-9,15,-19,0))
            c.save()
            c.clip()
            c.set_source(grad((0,-11,0,10),INK, mix(self.fire,BONE,.4),RUST))
            c.paint()
            o(INK,-3,0,11,12)
            o(grad((-5,5,15),WHITE,self.fire,mix(self.fire,INK,.7)),-3,0,9.6,11)
            o(INK,-4,-1,2 if slit else 5.4,10 if slit else 7)
            o(WHITE,-7,-3,2.4,1.8)
            o(WHITE,2,4,1,.9)
            c.restore()
        p(INK, (-25,-7),(-8,-12,7,-10,24,-9),(15,-7,-1,-7,-19,1))
        c.restore()

    def reptile(self):
        r, p, o, c = self.r, self.p, self.oval, self.c
        m,l,d,h,a = self.m,self.l,self.d,self.h,self.a
        dragon = self.kind == 'dragon'
        snake = self.kind == 'serpent'
        if snake:
            for side in [-1,1]:
                c.save()
                c.translate(135,0)
                c.scale(side,1)
                p(grad((0,120,105),INK,d,a,d), (0,220), (59,191,143,102,91,55),
                  (55,21,13,66,0,65), edge=INK)
                for i in range(10):
                    y=49+i*13
                    p(INK,(0,115),(53,105,95,y-12,100-i*.9,y), (72,y,49,137,0,150),alpha=.33)
                o(INK,79,94,17,31,.31)
                o(a,82,91,10,21,.31)
                o(d,84,88,5,14,.31)
                c.restore()
        else:
            crest = r.choice([0,1,2])
            for i in reversed(range(6)):
                x,y = 155+i*11,72+i*25
                length = r.randint(38,64) if dragon or crest else r.randint(24,37)
                self.horn((x,y),(x+length*.7,y-7),(x+length,y-17-12*crest),17,
                          (d,m,h) if dragon else (d,a,l))
            if not dragon and crest == 2:
                for i in range(5):
                    self.horn((81+i*17,65),(93+i*16,37),(104+i*15,24-i),14,(d,m,a))
        self.hide((111,189,121),(45,292),(159,201,107,189,105,152),
                  (132,115,179,91,195,122),(233,184,199,213,283,264),scales=True)
        for i in reversed(range(8)):
            y=177+i*13
            x=127-i*i*.95
            p(grad((x,y-4,x+61,y+22),d,l,m,d), (x,y),(x+44,y+8,x+57,y-16,x+66,y-25),
              (x+62,y,x+41,y+21,x-8,y+15), edge=d)
        if dragon:
            for x,y in [(87,66),(149,61)]:
                self.horn((x,y),(x+34,55),(x+r.randint(40,78),r.randint(-8,18)),21)
            for i in range(4):
                self.horn((163,97+i*15),(198,99+i*15),(227-i*4,74+i*23),13,(INK,m,h))
        # Skull, hinged mandible, then the receding gums and rows of fangs.
        self.hide((70,53,143),(37,146),(63,96,59,50,117,43),
                  (165,34,214,77,186,135),(167,177,103,179,37,146),scales=True)
        gape = r.randint(5,17) if not snake else 20
        c.save()
        c.translate(146,143)
        c.rotate(-math.radians(gape))
        c.translate(-146,-143)
        self.hide((45,163,118),(32,149),(60,153,120,130,165,134),
                  (153,170,89,192,45,180),(35,178,29,162,32,149), scales=True)
        p(grad((70,126,89,163),INK,'#421626',RUST),(34,157),(48,114),(150,137),
          (113,155,57,169,34,157))
        p('#c65853',(35,156),(73,150,72,159,115,145),(93,155,51,165,35,156))
        if snake:
            self.stroke('#d55062',4,(84,154),(56,158,32,165,27,195))
            for x in (14,32):
                p('#d55062',(25,191),(x,214),(29,193))
        for x in range(41,137,10):
            y=162-((x-55)/20)**2
            self.horn((x,y),(x-1,y-5),(x+2,y-r.randint(8,16)),5,ribs=False)
        c.restore()
        for x in range(34,135,11):
            y=144-((x-63)/16)**2*.52
            length = (39 if snake else 26) if x==45 else r.randint(9,19)
            self.horn((x,y),(x-6,y+length*.7),(x+2,y+length),6,ribs=False)
        self.hide((43,103,105),(25,142),(17,124,36,111,55,110),
                  (79,94,74,79,88,76),(97,111,119,119,155,130),
                  (118,130,96,149,69,146),(46,145,35,154,25,142),scales=True)
        p(d,(25,140),(43,149,79,134,109,139),(68,153,47,146,29,147))
        o(d,43,123,11,6,-.51)
        o(INK,45,124,8,4,-.5)
        self.stroke(h,2,(31,125),(35,116,43,113,49,116))
        if dragon or (not snake and crest == 1):
            self.horn((55,109),(46,97),(51,r.randint(67,88)),9)
        self.eye(108,95,23 if snake else 19,-.22,True)
        p(grad((88,68,120,99),h,l,m,d),(70,94),(88,57,118,80,163,52),
          (129,93,118,79,89,99),edge=d)
        self.stroke(h,2,(78,83),(97,66,122,79,148,60))
        for i in range(3):
            y=104+i*13
            p(grad((148,y-7,159,y+13),l,m,d),(115+i*8,y+10),(153,y-6,156,y,184,y-20),
              (170,y+7,144,y+12,115+i*8,y+10),edge=d)
        if dragon:
            self.horn((138,81),(177,75),(r.randint(197,228),r.randint(21,59)),17)

    def aberration(self):
        r, p, o = self.r, self.p, self.oval
        m,l,d,h,a = self.m,self.l,self.d,self.h,self.a
        for i in range(14):
            t = math.tau*i/14
            x,y = math.cos(t),math.sin(t)
            reach = r.randint(94,121)
            root = (128+43*x,128+43*y)
            end = (128+reach*x,128+reach*y)
            self.horn(root,(128+128*x-63*y,128+128*y+63*x),end,20,(INK,m,l))
            if i%2:
                o(d,*end,16,15)
                self.eye(*end,13,-x*.6,True)
        self.hide((90,63,134),(51,129),(32,26,199,13,206,111),
                  (213,178,149,216,95,189),(67,178,53,155,51,129),scales=True)
        p(INK,(67,147),(115,171,168,136,187,125),(176,193,102,221,67,147))
        for i in range(13):
            x=74+i*8
            y=154-((x-99)/16)**2
            self.horn((x,y),(x,y+8),(x+3,y+r.randint(8,22)),5,ribs=False)
        for i in range(6):
            x=81+i*16
            self.horn((x,175-((x-123)/11)**2),(x+r.randint(-77,65),290),
                      (x+r.randint(-65,65),r.randint(190,255)),14,(d,m,l))
        self.eye(120,106,54,-.13,True)
        for i in range(3):
            self.stroke(h,2,(65+i*6,89-i*7),(86,68-i*6,141,64-i*6,168,81-i*6),alpha=.5)

    def hair(self, x, y, dx, dy, width, color):
        # Pointed tufts taper at both ends, with fine highlights on one edge.
        r, p = self.r, self.p
        dark, mid, light = color
        for i in range(-3,4):
            u = x+i*width*.19
            v = y+dy*r.uniform(-.07,.12)
            w = width*r.uniform(.32,.58)
            tx, ty = u+dx+i*width*.08+r.uniform(-7,7), y+dy*r.uniform(.72,1.18)
            bx, by = u+dx*.66+r.uniform(-8,8), v+dy*.28
            paint = grad((u,v,tx,ty),dark,mix(mid,light,r.random()*.26),dark)
            p(paint,(u,v),(bx-w,by,tx-w,ty-dy*.36,tx,ty),
              (tx-w*.18,ty-dy*.36,bx+w,by,u,v))
            p(light,(u,v),(bx-w,by,tx-w,ty-dy*.36,tx,ty),
              (tx-w*.84,ty-dy*.36,bx-w*.53,by,u,v),alpha=r.uniform(.35,.85))

    def humanoid(self):
        r, p, o, c = self.r, self.p, self.oval, self.c
        m,l,d,h,a = self.m,self.l,self.d,self.h,self.a
        k = self.kind
        dead = k in ('undead','ghost')
        thin = k in ('goblin','vampire','demon') or dead
        brute = not thin or k == 'orc'
        cyclops = k == 'cyclops'
        ghost = k == 'ghost'
        hair = (INK,mix(d,'#9c785b',.32),mix(l,'#86533d',.5))
        if k in ('giant','troll') and r.random()<.55:
            hair = (INK,'#776453','#d9c39a')
        if k == 'vampire':
            self.fire = '#fa3628'
        if ghost:
            self.fire = '#91fff9'
            hair = (d,l,WHITE)
        style = r.randrange(3)
        # Mantle and exposed throat.
        self.hide((68,182,150),(0,278),(7,192,85,203,81,140),(162,120),
                  (177,215,252,166,279,282))
        p(d,(78,155),(169,138),(134,218),(103,235),alpha=.76)
        cloth = (INK,mix(a,INK,.68),a) if not ghost else hair
        for side in (-1,1):
            c.save()
            c.translate(123,0)
            c.scale(side,1)
            top = 82 if k in ('vampire','undead','ghost') else r.randint(152,171)
            p(grad((35,220,111,156),*cloth),(16,287),(48,228,68,182,110,top),
              (88,201,153,193,150,268),edge=d)
            for i in range(4):
                self.horn((39+i*21,262),(66+i*13,199),(105-i*9,top+r.randint(2,29)),
                          16,cloth,False)
            c.restore()
        if k == 'demon':
            for x,way in [(79,-1),(171,1)]:
                self.horn((x,80),(x+way*r.randint(53,80),55),(x+way*26,7),22)
        if ghost or k == 'vampire' or (k=='undead' and style==2):
            p(grad((80,40,100,193),hair[0],hair[1],hair[0]),(52,137),
              (36,22,144,-9,184,57),(205,101,193,133,213,177),
              (181,131),(174,183),(147,118))
            for x in [70,153,166]:
                self.hair(x,54,45 if ghost else 25,145,47,hair)
        if not dead:
            length = {'goblin':72,'troll':53,'demon':58,'orc':46,'vampire':35}.get(k,27)
            for x,y,way in [(70,109,-1),(172,117,1)]:
                c.save()
                c.translate(x,y)
                c.scale(way,1)
                tip = -length*r.uniform(.49,.95)
                p(grad((10,-23,59),h,m,d),(0,0),(16,-17,23,-9,length,tip),
                  (length-9,0,26,28,7,29),edge=d)
                p(grad((12,-8,40),INK,d,RUST),(7,17),(9,-9,27,-6,length-9,tip+14),
                  (28,6,18,-3,20,15),(14,8))
                if way==1 and k in ('orc','goblin','troll'):
                    self.stroke(GOLD,3,(21,17),(35,35,9,40,14,23))
                    o(BONE,24,25,1.4,3)
                c.restore()
        c.save()
        c.translate(119,118)
        c.scale((1.1 if brute else .94)*r.uniform(.95,1.05),r.uniform(.97,1.05))
        c.translate(-119,-118)
        chin = 207 if brute else 195
        jaw = 159 if brute else 132
        self.hide((76,63,131),(61,115),(44,65,82,29,122,34),
                  (178,34,198,89,178,124),(173,164,jaw+21,chin-26,jaw,chin-8),
                  (117,chin+6,91,chin+1,81,chin-9),(70,170,57,146,61,115))
        p(d,(159,52),(202,83,174,138,167,165),(140,192),
          (151,151,148,138,158,119),(145,99),alpha=.59)
        # Carved cheek planes, temple and creases.
        for x,side in [(87,-.68),(111,1)]:
            c.save()
            c.translate(x,114)
            c.scale(side,1)
            p(grad((28,0,34,41),l,m,d),(0,8),(25,4,31,12,58,-9),
              (64,14,42,22,37,39),(15,25),edge=d)
            p(h,(10,11),(30,11,44,6,54,0),(34,17),alpha=.5)
            p(INK,(24,26),(41,20),(52,14),(31,50),alpha=.75 if thin else .32)
            for i in range(3):
                y=8+i*4
                self.stroke(d,1.2,(6,y),(23,y+5,35,y-2,41,y-7),alpha=.65)
            c.restore()
        if k == 'demon':
            for x in (70,153):
                self.horn((x,77),(x+23,39),(x+15,19),13,(d,m,h))
        elif k not in ('undead','cyclops'):
            if k in ('orc','goblin','troll'):
                if style == 1 or (k=='orc' and style==0):
                    for x in range(104,152,13):
                        self.hair(x,51,29,-42,23,hair)
                if k=='troll':
                    for x in (69,154):
                        self.hair(x,56,17,60,21,hair)
                    for _ in range(11):
                        x,y=r.uniform(74,151),r.uniform(50,83)
                        o(grad((x-2,y-2,7),h,m,d),x,y,r.uniform(2,5),4)
            else:
                p(grad((83,33,84),*hair[::-1]),(54,88),(55,11,173,0,185,87),
                  (149,57,115,40,54,88))
                if k != 'vampire':
                    for x in range(72,173,18):
                        self.hair(x,58+abs(x-120)*.28,39 if ghost else 20,-43,29,hair)
            if k == 'vampire':
                p(grad((90,26,100,74),*hair[::-1]),(54,88),(58,8,183,8,187,89),
                  (158,45,129,43,94,76),(78,56,65,66,54,88))
                for i in range(8):
                    p(hair[2],(95+i*3,66-i*4),(107+i*4,40-i,136+i*3,34,176,66),
                      (131+i*2,33,112+i*4,42-i,95+i*3,66-i*4),alpha=.5)
        for i in range(3):
            y=70+i*5
            p(d,(76,y),(98,y-11,112,y+2,139,y-5),(113,y+5,91,y-6,76,y),alpha=.7)
        if cyclops:
            self.eye(104,97,35,-.08)
            p(grad((100,63,100,88),h,m,d),(58,99),(62,48,140,56,165,75),
              (131,71,85,81,58,99),edge=d)
        else:
            size = 22 if k in ('goblin','demon') or dead else r.randint(16,19)
            for x,side in [(77,-.73),(128,1)]:
                self.eye(x,106,size*abs(side),-.17*side,k in ('demon','goblin'),dead)
                c.save()
                c.translate(x,106)
                c.scale(side,1)
                p(grad((0,-24,0,3),l,m,d,INK),(-26,2),(-29,-14,-17,-28,-10,-24),
                  (-6,-17,24,-29,38,-31),(24,-14,1,-11,-26,2),edge=d)
                p(h,(-22,-12),(-13,-24,5,-14,32,-28),(12,-12),alpha=.48)
                if k in ('giant','vampire','troll','orc'):
                    p(hair[0],(-23,-1),(-9,-22,14,-17,37,-24),(24,-13),
                      (28,-13),(0,-11,-7,0,-23,-1))
                c.restore()
        # Projecting muzzle and mobile lower lip.
        self.hide((85,150,69),(68,158),(73,129,110,130,130,143),
                  (147,160,143,179,121,189),(89,202,65,188,68,158))
        p(d,(75,174),(102,182,117,170,132,172),(98,187),(88,184))
        p(h,(78,184),(89,178,106,188,118,182),(101,194,85,190,78,184),alpha=.39)
        p(INK,(67,166),(77,155,110,153,140,162),(122,164,85,178,67,166))
        for i in range(9):
            x = 72+i*7
            y = 157+(x-98)**2*.006
            if dead or k in ('vampire','demon','goblin','troll') or r.random()<.5:
                length = 18 if k in ('demon','vampire') and i in (1,7) else r.randint(4,8)
                self.horn((x,y),(x,y+length*.65),(x+2,y+length),4,ribs=False)
        if k in ('orc','troll','goblin'):
            for x,s in [(74,-1),(128,1)]:
                length = r.randint(20,36) if k=='orc' else r.randint(10,20)
                self.horn((x,171),(x+10*s,162),(x+6*s,171-length),length*.33,ribs=False)
        if dead:
            p(INK,(94,116),(106,141,110,149,99,147),(94,143),(84,148),(81,142))
            self.stroke(l,2,(80,139),(91,118),(91,112))
            if ghost:
                for x in (77,128):
                    p(self.fire,(x-4,107),(x+1,116,x-4,132,x+5,145),
                      (x,117,x+4,122,x+4,106),alpha=.6)
            else:
                self.stroke(d,2,(131,37),(118,55),(128,57),(116,79))
        else:
            c.save()
            if cyclops:
                c.translate(0,61)
                c.scale(1,.6)
            broad = brute or k=='troll'
            nose = r.randint(148,156) if k in ('goblin','troll') else 141
            x = 68 if k in ('goblin','troll') else 78
            w = 120 if broad else 110
            p(grad((x,nose-9,48),h,l,m,d),(94,99),(94,116,x,128,x,nose),
              (86,nose+5,93,nose+10,102,nose+3),(w+9,145,w,131,109,129),
              (105,121),(105,106),edge=d)
            p(d,(x,nose),(89,nose+3,98,nose-9,w,137),(100,nose+7),(89,nose+7))
            o(INK,106,nose-3,6,3,-.32)
            self.stroke(h,2,(93,114),(91,124,x+2,nose-10,x+3,nose-4))
            c.restore()
        if k in ('giant','cyclops') and (style or k=='giant'):
            for x in range(80,159,13):
                self.hair(x,187-abs(110-x)*.35,r.randint(-9,16),r.randint(53,74),20,hair)
            for x in (77,110):
                self.hair(x,150,x-98,23,16,hair)
        c.restore()


def draw(ctx, rng, kind, palette):
    """Draw one bust. Preserve the caller's transform and clipping region."""
    ctx.save()
    try:
        ctx.set_line_join(cairo.LINE_JOIN_ROUND)
        ctx.set_line_cap(cairo.LINE_CAP_ROUND)
        ctx.translate(128,128)
        ctx.scale(rng.choice((-1,1)),1)
        ctx.rotate(rng.uniform(-.15,.15))
        ctx.translate(-128,-128)
        painter = _Painter(ctx,rng,kind,palette)
        if kind in ('dragon','serpent','dinosaur'):
            painter.reptile()
        elif kind == 'aberration':
            painter.aberration()
        else:
            painter.humanoid()
    finally:
        ctx.restore()
