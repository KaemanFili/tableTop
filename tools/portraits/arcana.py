"""Original Cairo fantasy portraits. Coordinates use a 256-unit square artboard."""
import math

import cairo


INK = '#130f21'
WHITE = '#fff9dc'
GOLD = '#efac45'


def rgb(color):
    return tuple(int(color[i:i + 2], 16) / 255 for i in (1, 3, 5))


def mix(a, b, t=.5):
    return '#' + ''.join(f'{round(255 * ((1-t)*x + t*y)):02x}' for x, y in zip(rgb(a), rgb(b)))


class Painter:
    def __init__(self, ctx, rng, palette):
        self.c, self.r = ctx, rng
        self.m, self.l, self.d, self.a = (palette[k] for k in ('main', 'light', 'dark', 'accent'))
        self.d = mix(self.d, INK, .38)
        self.w = mix(self.l, WHITE, .68)
        ctx.set_line_join(cairo.LINE_JOIN_ROUND)
        ctx.set_line_cap(cairo.LINE_CAP_ROUND)

    def paint(self, color):
        if isinstance(color, str):
            self.c.set_source_rgb(*rgb(color))
        else:
            self.c.set_source(color)

    def grad(self, top, bottom, *colors):
        g = cairo.LinearGradient(128, top, 128 + (bottom-top)*.11, bottom)
        for i, col in enumerate(colors):
            g.add_color_stop_rgb(i / (len(colors)-1), *rgb(col))
        return g

    def path(self, fill, *pts, edge=None, width=1.5):
        c = self.c
        c.new_path()
        c.move_to(*pts[0])
        for p in pts[1:]:
            (c.line_to if len(p) == 2 else c.curve_to)(*p)
        if fill:
            c.close_path()
            self.paint(fill)
            c.fill_preserve()
        if edge:
            self.paint(edge)
            c.set_line_width(width)
            c.stroke()
        c.new_path()

    def line(self, col, width, *pts):
        self.path(None, *pts, edge=col, width=width)

    def oval(self, x, y, rx, ry, col, edge=None, width=1):
        c = self.c
        c.save()
        c.translate(x, y)
        c.scale(rx, ry)
        c.new_path()
        c.arc(0, 0, 1, 0, math.tau)
        c.restore()
        self.paint(col)
        c.fill_preserve()
        if edge:
            self.paint(edge)
            c.set_line_width(width)
            c.stroke()
        c.new_path()

    def glow(self, x, y, radius, col, alpha=.7):
        g = cairo.RadialGradient(x, y, 0, x, y, radius)
        g.add_color_stop_rgba(0, *rgb(col), alpha)
        g.add_color_stop_rgba(1, *rgb(col), 0)
        self.oval(x, y, radius, radius, g)

    def sides(self):
        for sign in (-1, 1):
            self.c.save()
            self.c.translate(128, 0)
            self.c.scale(sign, 1)
            self.c.translate(-128, 0)
            yield sign
            self.c.restore()

    def sparks(self, color, count=35):
        for _ in range(count):
            x, y = self.r.uniform(12, 244), self.r.uniform(15, 230)
            if 70 < x < 186 and 62 < y < 181:
                continue
            size = self.r.uniform(.6, 2)
            self.glow(x, y, size*5, color, .35)
            self.oval(x, y, size*.65, size, mix(color, WHITE))

    def gem(self, x, y, s, col):
        self.path(self.grad(y-s, y+s, WHITE, col, INK), (x, y-s), (x+s*.7, y), (x, y+s), (x-s*.7, y), edge=INK, width=2)
        self.path(WHITE, (x, y-s*.8), (x-1, y), (x-s*.5, y))
        self.glow(x, y, 2*s, col, .35)

    def stone(self, kind):
        p, g, r = self.path, self.grad, self.r
        m, d, l, w, a = self.m, self.d, self.l, self.w, self.a
        ice, golem = kind == 'ice', kind == 'golem'
        metal = mix(m, GOLD, .57) if golem else m
        for _ in self.sides():
            p(g(143, 229, l, m, d, INK), (128, 144), (184, 136), (218, 150), (265, 195), (256, 260), (125, 260), edge=INK, width=5)
            for i in range(4):
                x, y = 164+i*19, 156+i*11+r.uniform(-6, 5)
                p(g(y-15, y+32, l, m, d), (x-15, y+7), (x+4, y-17), (x+20, y-9), (x+26, y+12), (x+6, y+31), edge=INK, width=3)
                p(d, (x+20, y-9), (x+26, y+12), (x+6, y+31), (x+11, y+5))
                p(w, (x-15, y+7), (x+4, y-17), (x+15, y-11), (x+4, y-13))
            if golem:
                self.oval(188, 119, 25, 38, g(80, 151, metal, d, INK), INK, 4)
                self.oval(190, 117, 13, 24, d, l, 2)
                self.oval(191, 115, 6, 14, metal, INK, 2)
            else:
                for i in range(6):
                    x, y = 133+i*11, 94+i*13
                    tx = x+r.uniform(6, 43)
                    ty = y-r.uniform(66, 99) + (0 if ice else 21)
                    p(g(ty, y, w, l, m, d), (x-18, y+1), (tx, ty), (tx+8, ty+(24 if ice else 7)), (x+14, y+13), edge=d, width=3)
                    p(m, (tx, ty), (tx+8, ty+(24 if ice else 7)), (x+14, y+13), (x+1, y))
                    p(w, (tx, ty), (x-13, y-4), (x-5, y-15))
        p(INK, (64, 95), (84, 59), (128, 40), (174, 59), (192, 95), (184, 167), (149, 211), (107, 211), (72, 167))
        if golem and r.random() < .62:
            height = r.randrange(20, 57)
            for _ in self.sides():
                p(g(height, 98, w, metal, d), (164, 63), (199, 62), (206, height), (219, height+28), (206, 85), (169, 101), edge=INK, width=4)
                p(d, (207, height+6), (216, height+28), (204, 83), (175, 93), (201, 73))
                self.line(w, 2, (180, 65), (200, 64), (205, height+7))
        slope = r.randrange(5, 20)
        for sign in self.sides():
            lit = l if sign < 0 else mix(m, l, .45)
            p(g(35, 112, lit, m, d), (128, 41), (166, 48), (191, 80), (185, 108), (128, 131), edge=INK, width=3)
            p(lit, (129, 44), (165, 50), (181, 73), (152, 60), (128, 64))
            p(d, (154, 65), (184, 77), (174, 104), (149, 110), (163, 84))
            p(g(81, 124, lit, m, d), (130, 102), (178, 76+slope/2), (194, 93), (188, 105), (137, 125), edge=INK, width=3)
            p(lit, (133, 103), (178, 78+slope/2), (189, 92), (176, 89+slope/2))
            p(d, (140, 141), (175, 124), (189, 119), (174, 178), (145, 191))
            p(g(121, 165, lit, m, d), (144, 146), (181, 122), (190, 133), (173, 165), (151, 165), edge=INK, width=2)
            p(lit, (144, 146), (181, 122), (166, 142))
            p(g(161, 216, lit, m, d, INK), (128, 176), (151, 176), (168, 157), (176, 175), (155, 205), (127, 217), edge=INK, width=3)
            p(d, (130, 180), (151, 181), (145, 197), (128, 203))
            p(lit, (151, 179), (169, 161), (159, 179), (148, 193))
            if ice:
                p(g(163, 222, m, w, l), (151, 168), (173, 153), (143, 225), (141, 199), edge=d)
            elif not golem:
                self.line(d, 2, (170, 132), (169, 141), (160, 151), (162, 156))
                for i in range(9):
                    x = r.randrange(135, 180)
                    self.oval(x, 49+(x-136)*.46+r.uniform(-6, 5), r.uniform(4, 10), r.uniform(3, 9), r.choice(['#49613b', '#85934c', '#33452e']))
            self.glow(157, 124, 25, a)
            p(a, (139, 126), (174, 114), (165, 129), (144, 134))
            p(WHITE, (141, 127), (171, 116), (159, 126), (145, 131))
        p(g(104, 169, l, m, d), (128, 99), (139, 119), (145, 150), (157, 169), (128, 162), (99, 169), (111, 150), (117, 119), edge=INK, width=3)
        p(d, (128, 105), (142, 148), (127, 157))
        p(l, (128, 104), (126, 144), (111, 152))
        if golem:
            p(g(36, 99, w, metal, d), (105, 49), (127, 36), (152, 49), (128, 105), edge=INK, width=3)
            self.gem(128, 70, r.randrange(12, 20), a)
            for _ in self.sides():
                for x in (134, 142):
                    self.line(INK, 3, (x, 188), (x-2, 204))
        self.sparks(a)

    def plume(self, x, y, angle, size, col, tip):
        c, p = self.c, self.path
        c.save()
        c.translate(x, y)
        c.rotate(angle)
        c.scale(size, size)
        p(self.grad(-90, 10, tip, col, self.d), (-5, 12), (-44, -28, 16, -48, -4, -94), (37, -52, -3, -50, 21, -21), (26, -37, 34, -38, 38, -45), (31, -19, 47, 3, -5, 12), edge=self.d)
        p(tip, (-12, -10), (-17, -46, 17, -46, -4, -94), (27, -50, -9, -39, -12, -10))
        c.restore()

    def elemental(self, kind):
        p, g, r = self.path, self.grad, self.r
        l, m, d, a, w = self.l, self.m, self.d, self.a, self.w
        fire, water = kind == 'fire', kind == 'water'
        if fire:
            a, l = '#ffdb54', mix(l, '#ff791c')
        p(g(135, 240, m, d, INK), (0, 240), (43, 134, 113, 177, 127, 87), (142, 158, 219, 125, 256, 239), (256, 265), (0, 265))
        for _ in self.sides():
            for i in range(8):
                x, y = 127+i*10, 100+i*i*2.3
                if fire:
                    self.plume(x, y, r.uniform(-.3, .57), r.uniform(.7, 1.23), m, l)
                else:
                    rad = r.randrange(21, 40)
                    self.oval(x, y-20, rad, rad, g(y-rad-20, y, w, m, d))
                    self.oval(x+9, y-10, rad*.85, rad*.9, g(y-rad-10, y, l, m, d))
            if water:
                p(g(48, 183, w, l, m, d), (130, 191), (252, 151, 141, 47, 212, 43), (198, 76, 254, 81, 221, 128), (237, 88, 202, 108, 207, 119), (234, 168, 159, 195, 130, 191), edge=d)
            elif not fire:
                x = r.randrange(201, 225)
                pts = ((x-8, 23), (x-34, 87), (x, 73), (x-20, 135), (x+11, 117), (x-18, 207))
                for col, weight in ((d, 8), (a, 5), (WHITE, 2)):
                    self.line(col, weight, *pts)
                self.line(w, 1, pts[3], (x-1, 162), (x-5, 178), (x+26, 208))
        p(g(61, 201, m, d, INK, m), (128, 65), (188, 51, 211, 137, 150, 180), (128, 203), (106, 180), (45, 137, 68, 51, 128, 65))
        for _ in self.sides():
            p(g(60, 147, l, m, d), (128, 121), (148, 84, 178, 107, 182, 61), (203, 115, 154, 95, 128, 144))
            p(l, (130, 120), (148, 85, 178, 109, 182, 61), (189, 110, 152, 91, 130, 120))
            p(g(130, 199, m, d, l), (139, 148), (157, 146, 186, 119, 185, 107), (191, 175, 153, 164, 129, 196), (158, 157, 150, 151, 139, 148))
            p(l, (150, 148), (164, 140, 180, 132, 182, 117), (180, 151, 166, 134, 150, 148))
            self.glow(153, 126, 27, a)
            p(a, (137, 133), (151, 119, 166, 125, 177, 107), (170, 130, 153, 139, 137, 133))
            p(WHITE, (138, 132), (150, 123, 164, 125, 171, 116), (157, 134, 152, 133, 138, 132))
            for i in range(3):
                x, y = 137+i*21, 245-i*8
                if fire:
                    self.plume(x, y, .43, r.uniform(.65, 1.05), m, a)
                else:
                    p(g(y-56, y+15, w, m, d), (x-31, y+5), (x-30, y-49, x+46, y-76, x+28, y-35), (x+15, y-14, x+10, y-52, x+21, y-43), (x+9, y-57, x+2, y-4, x-31, y+5))
        p(m, (127, 130), (136, 152), (119, 152))
        p(l, (128, 132), (128, 149), (120, 151))
        p(a if fire else m, (105, 155), (127, 168, 132, 155, 151, 155), (130, 167, 133, 178, 105, 155))
        if fire:
            self.plume(124, 96, r.uniform(-.25, .2), .99, l, a)
        elif water:
            for _ in self.sides():
                for j in range(3):
                    x, y = 147+11*j, r.randrange(22, 42)+j*9
                    p(g(y, 102, w, l, m, d), (127, 104), (124, 76, x-17, y+6, x, y), (x-7, y+42, 155, 80, 127, 104), edge=d)
            self.gem(128, 91, 13, a)
        else:
            # A crack in the thunderhead catches the same light as the bolts.
            self.line(a, 3, (109, 50), (125, 72), (117, 69), (132, 97), (130, 79), (143, 69))
            self.line(w, 1, (111, 52), (125, 72), (117, 69), (132, 97))
            self.glow(127, 83, 18, a)
        self.sparks(a, 57)

    def spirit(self, kind):
        p, g, r = self.path, self.grad, self.r
        m, l, d, a, w = self.m, self.l, self.d, self.a, self.w
        angel = kind == 'celestial'
        skin = mix(l, '#d58872', .33 if angel else r.uniform(.18, .65))
        shade = mix(d, '#823b53', .46)
        hair = mix(m, GOLD, .7) if angel else mix(m, d, .52)
        tip = GOLD if angel else a
        if angel:
            self.glow(126, 86, 110, GOLD)
            self.oval(128, 83, 77, 70, d, GOLD, 7)
            self.oval(128, 83, 72, 65, g(22, 151, GOLD, '#98422e', d), WHITE, 2)
        for _ in self.sides():
            if angel:
                for j in (-52, 27, 94):
                    for i in range(6):
                        x, y = 215+i*6, 76+j+i*8
                        p(g(y, y+53, WHITE, l, m, d), (155, y+65), (183, y+29, x-13, y+37, x, y), (x+10, y+34, 179, y+88, 155, y+65), edge=d)
                        p(WHITE, (179, y+52), (x-6, y+22), (x-15, y+38))
            else:
                x = r.randrange(219, 245)
                p(g(15, 145, d, m, a, d), (150, 170), (161, 79, 191, 65, x, 25), (x+1, 63, 257, 159, 150, 170), edge=INK, width=6)
                p(g(135, 224, a, m, d), (146, 172), (207, 114, 244, 136, 227, 173), (206, 225, 194, 210, 146, 172), edge=INK, width=5)
                for i in range(6):
                    y = 62+i*20
                    self.line(d, 2, (166, 157), (196, y+30, 224, y, x-9, y-13))
                    self.oval(x-17, y+1, 4, 6, w, d, 2)
            p(g(61, 204, l, hair, d, INK), (126, 52), (170, 37, 195, 89, 182, 129), (170, 166, 219, 174, 193, 217), (172, 186, 149, 212, 126, 174))
            p(g(176, 245, l, m, d), (127, 160), (157, 176), (225, 196), (240, 263), (126, 266), edge=d, width=3)
            p(tip, (128, 219), (192, 190), (174, 208), (195, 210), (128, 238))
            p(d, (128, 224), (171, 203), (162, 217), (128, 234))
            if not angel:
                p(g(91, 146, w, skin, shade), (157, 109), (184, 113, 197, 99, 213, 86), (197, 118, 180, 148, 160, 143), edge=d, width=3)
                p(shade, (168, 119), (194, 110), (166, 136))
                self.gem(178, 144, 10, tip)
        p(g(153, 215, shade, d, skin), (108, 149), (148, 149), (150, 179), (173, 190), (128, 218), (83, 190), (106, 179), edge=d)
        p(g(52, 175, shade, skin, skin, shade), (128, 56), (187, 42, 185, 133, 157, 157), (135, 182, 127, 191, 99, 157), (71, 133, 69, 42, 128, 56), edge=INK, width=3)
        p(mix(skin, w, .28), (125, 99), (142, 152), (152, 145), (129, 176), (97, 144), (112, 137))
        for _ in self.sides():
            p(shade, (131, 116), (144, 97, 162, 102, 169, 100), (163, 116, 145, 106, 131, 116))
            p(INK, (133, 112), (153, 93, 156, 106, 168, 97), (159, 109, 154, 96, 133, 112))
            p(INK, (134, 125), (147, 104, 156, 120, 167, 107), (163, 116), (170, 114), (157, 129, 146, 133, 134, 125))
            p(WHITE, (136, 125), (146, 116, 151, 118, 159, 117), (152, 129, 146, 129, 136, 125))
            if angel:
                self.glow(147, 122, 25, GOLD)
                p(GOLD, (143, 131), (153, 130), (148, 148))
            else:
                self.oval(147, 122, 5.7, 6, a, INK, 1.5)
                self.oval(146, 121, 3, 4, INK)
                self.oval(144, 120, 1.8, 1.8, WHITE)
                for i in range(3):
                    self.oval(153+i*4, 134-i*2, 1.3, 1.3, w)
            p(g(29, 158, w, hair, d), (127, 50), (147, 6, 215, 64, 172, 143), (176, 90, 143, 102, 127, 50), edge=d, width=2)
            p(w, (132, 48), (160, 29, 185, 59, 177, 89), (178, 64, 149, 41, 132, 48))
            for j in range(3):
                p(l, (131, 57+j*3), (152, 60+j*6, 162, 66+j*7, 169, 92+j*6), (159, 73+j*7, 132, 73+j*3, 131, 57+j*3))
            p(g(23, 104, WHITE, tip, shade), (128, 91), (165, 79, 172, 53, 180, 32), (188, 72, 155, 88, 128, 102), edge=d)
        p(shade, (129, 122), (135, 142), (122, 141), (130, 145), (136, 141))
        p('#83324c', (114, 153), (125, 153), (128, 151), (132, 153), (142, 153), (130, 164, 123, 161, 114, 153))
        self.line(w, 1.4, (124, 157), (130, 157))
        if r.random() < .53:
            for _ in self.sides():
                p(g(21, 91, WHITE, tip, shade), (127, 93), (128, 22), (142, 62), (158, 47), (145, 80), edge=d, width=2)
                p(w, (130, 38), (131, 79), (139, 66))
        self.gem(128, 93, r.randrange(9, 15), tip)
        self.gem(128, 219, 14, a)
        self.sparks(tip)

    def forest(self, kind):
        p, g, r = self.path, self.grad, self.r
        m, l, d, a, w = self.m, self.l, self.d, self.a, self.w
        cap = kind == 'mushroom'
        skin = mix('#f6d287', l, .4) if cap else l
        mid = mix('#986153', m) if cap else m
        for _ in self.sides():
            for i in range(9):
                x, y = 115+i*3, 111+i*14
                tx, ty = r.randrange(174, 245), r.randrange(-20, 70)+i*21
                p(g(ty, y+21, skin, m, d), (x, y), (x+42, y-70, tx-50, ty+34, tx, ty), (tx-35, ty+60, tx-2, y+34, x, y), edge=INK, width=2)
                p(d, (x, y), (tx-52, ty+48), (tx-18, ty+27), (x+42, y))
            for i in range(4):
                x = 174+i*17
                y = 131+i*14+r.randrange(-10, 10)
                self.line(d, 8, (118, 252), (x+60, 226, x-38, 160, x, y))
                self.line(l, 2, (118, 248), (x+56, 222, x-42, 156, x, y))
                if cap:
                    s = r.randrange(10, 19)
                    p(g(y-s, y+3, skin, m, d), (x-s, y-4), (x-s*.3, y-s*1.7, x+s, y-s, x+s, y+6), edge=d, width=2)
                    self.oval(x+1, y-s*.49, 2, 2, WHITE)
        p(g(47, 231, skin, d, mid, skin, d), (128, 50), (213, 49, 186, 151, 154, 178), (159, 221, 183, 226, 191, 252), (69, 252), (84, 216, 96, 231, 102, 178), (70, 151, 43, 49, 128, 50), edge=INK, width=4)
        for _ in self.sides():
            for i in range(4):
                x = 127+i*7
                p(mid, (x, 173), (x-6, 205, x+13, 210, x+15, 246), (x+20, 213, x+6, 214, x, 173))
            p(g(104, 175, skin, mid, d), (133, 118), (147, 105, 163, 118, 183, 96), (177, 145, 165, 152, 136, 153), edge=d, width=2)
            self.oval(153, 132, 18, 16, INK, d, 3)
            self.glow(150, 130, 28, a, .44)
            self.oval(150, 131, 9 if cap else 6, 11, a)
            self.oval(149, 130, 3, 8, INK)
            self.oval(146, 126, 2.8, 2.8, WHITE)
            p(skin, (131, 125), (146, 102, 157, 120, 180, 96), (166, 121, 151, 109, 131, 125))
            for i in range(3):
                self.oval(162+i*5, 150-i*5, 1.8, 2.7, skin)
        if cap:
            p(INK, (108, 157), (126, 168, 143, 159, 149, 154), (134, 175, 121, 174, 108, 157))
            p(WHITE, (114, 160), (120, 162), (118, 166))
            top = r.randrange(9, 30)
            self.oval(128, 99, 109, 22, g(80, 119, '#622939', '#cc7953', skin), INK, 4)
            for x in range(30, 231, 6):
                self.line('#692939', 1.5, (128+(x-128)*.42, 79), (x, 117-.0018*(x-128)**2))
            p(g(top-7, 110, w, l, m, d), (17, 102), (29, 71, 64, top, 125, top), (203, top, 214, 74, 239, 102), (228, 120, 212, 86, 123, 97), (47, 90, 43, 124, 17, 102), edge=INK, width=4)
            for x, y, s in [(58, 78, 10), (89, 54, 15), (99, 80, 6), (128, 38, 9), (153, 67, 18), (193, 76, 7), (119, 65, 4)]:
                s *= r.uniform(.6, 1.18)
                self.oval(x, y, s, s*.77, g(y-s, y+s, WHITE, skin, mid), d)
            p(WHITE, (58, 57), (80, 32, 100, 28, 119, 26), (101, 31, 88, 36, 58, 57))
        else:
            p(INK, (84, 143), (111, 168, 145, 166, 172, 143), (141, 209, 114, 209, 84, 143), edge=d, width=4)
            for x in range(94, 167, 8):
                y = 161-.0085*(x-128)**2
                p(WHITE, (x-4, y), (x+3, y), (x+1, y+r.randrange(7, 16)))
                y = 191-.02*(x-128)**2
                p(skin, (x-3, y), (x+3, y), (x-2, y-10))
            for _ in self.sides():
                for i in range(4):
                    x, y = 142+i*21, 19+i*18
                    p(g(y, 121, w, a, d), (127, 119), (128, 42, x-23, y, x, y), (x+28, y+46, 185, 92, 127, 119), edge=d, width=3)
                    p(a, (129, 115), (143, 88, x-11, y+35, x-3, y+9), (x-4, y+38, 154, 103, 129, 115))
        self.sparks(a)

    def ooze(self):
        p, g, r = self.path, self.grad, self.r
        m, l, d, a, w = self.m, self.l, self.d, self.a, self.w
        for i in range(10):
            x, y = i*28, r.randrange(188, 229)
            self.oval(x, y, 37, 32, g(y-34, y+24, w, m, d), d, 3)
        shift = r.randrange(-22, 23)
        p(g(22, 223, w, m, d, m, d), (16, 205), (50, 176, 15, 43, 131+shift, 37), (249, 50, 173, 155, 244, 203), (229, 239, 31, 237, 16, 205), edge=l, width=3)
        for i in range(40):
            x, y, s = r.randrange(66, 182), r.randrange(68, 215), r.uniform(1, 6)
            self.oval(x, y, s, s, m, d)
            self.oval(x-1, y-s*.5, s*.4, s*.28, w)
        p(INK, (67, 140), (94, 148, 125, 174, 185, 138), (165, 219, 94, 213, 67, 140), edge=d, width=5)
        p(m, (100, 184), (123, 164, 136, 184, 151, 179), (143, 196, 115, 192, 100, 184))
        for _ in self.sides():
            self.oval(154, 116, 22, 24, d, m, 2)
            self.glow(151, 115, 32, a)
            self.oval(151, 115, 12, 16, a, INK, 2)
            self.oval(150, 116, 6, 10, d)
            self.oval(145, 109, 4, 5, WHITE)
            self.oval(161, 104, 2, 2, WHITE)
            for x, y in [(133, 152), (153, 149), (177, 139), (194, 157)]:
                h = r.randrange(9, 31)
                p(g(y, y+h, d, m, l), (x-9, y), (x+8, y-4), (x, y+4, x+9, y+h, x+1, y+h), (x-7, y+h, x, y+6, x-9, y))
                self.oval(x, y+h-3, 1.5, 2, w)
            for i in range(5):
                x, y, s = r.randrange(189, 230), r.randrange(45, 180), r.uniform(3, 13)
                self.oval(x, y, s, s, g(y-s, y+s, l, d, m), l)
                self.oval(x-2, y-s*.56, s*.4, s*.2, WHITE)
        p(w, (58, 112), (62, 77, 87, 46, 129+shift, 45), (98+shift, 58, 87, 53, 58, 112))
        self.oval(88, 77, 8, 5, WHITE)
        self.sparks(l)

    def ground(self, y):
        p, r = self.path, self.r
        for _ in self.sides():
            for i in range(8):
                x, base = 126+i*19, y+r.randrange(-13, 6)
                h = r.uniform(.31, .63)*(x-58)
                p(mix(self.d, self.m, r.uniform(.0, .4)), (x-27, base), (x-8, base-h*.57), (x-17, base-h*.48), (x, base-h), (x+17, base-h*.48), (x+10, base-h*.57), (x+24, base))
        p(self.grad(y-8, 250, self.m, self.d, INK), (-5, y), (110, y-18, 169, y+12, 263, y-7), (259, 266), (-5, 266))
        for i in range(83):
            x, v = r.uniform(0, 256), r.uniform(y, 254)
            self.oval(x, v, r.uniform(2, 12), r.uniform(.4, 2), mix(self.d, self.l, r.uniform(.04, .55)))

    def trap(self):
        p, g, r = self.path, self.grad, self.r
        d, m, l = '#222031', mix(self.m, '#686677', .7), mix(self.l, '#c2c5ca', .7)
        self.ground(66)
        self.oval(124, 170, 105, 47, INK)
        for i in range(7):
            x, y = 234-i*5, 93+i*14
            self.oval(x, y, 6 if i % 2 else 10, 13, d, INK, 6)
            self.oval(x, y, 6 if i % 2 else 10, 13, d, l, 2)
        self.oval(128, 145, 105, 63, g(69, 211, m, d, m, d), INK, 4)
        self.oval(128, 135, 105, 57, g(77, 194, l, m, l), d, 3)
        self.oval(128, 135, 86, 44, g(85, 176, INK, self.d, INK), d, 3)
        p(g(118, 152, m, d), (31, 130), (225, 130), (222, 149), (40, 149), edge=INK, width=3)
        self.oval(128, 142, 42, 23, d, INK, 2)
        self.oval(128, 135, 42, 23, g(110, 161, GOLD, '#884732', d), l, 2)
        self.oval(128, 134, 32, 17, g(112, 155, '#a15531', GOLD), d, 2)
        self.glow(128, 134, 35, '#fa5035')
        self.gem(128, 133, 11, '#ff361d')
        n = r.randrange(10, 14)
        for i in range(2):
            for j in range(n+1):
                t = math.pi*(j/n+i)
                x, y = 128+97*math.cos(t), 135-53*math.sin(t)
                tx = x-23*math.cos(t)
                ty = y-r.uniform(37, 58)*(1 if i == 0 else .78)
                p(g(ty, y+6, WHITE, l, m, d), (x-10, y), (tx, ty), (x+11, y), (x, y+8), edge=INK, width=3)
                p(d, (tx, ty+3), (x+10, y), (x, y+7))
                p(WHITE, (tx, ty+4), (x-9, y), (x-5, y-3))
                self.oval(x, y+8, 2.7, 2.2, l, INK)
        for x in (31, 225):
            self.oval(x, 142, 14, 18, g(124, 157, l, d), INK, 3)
            self.oval(x, 142, 7, 9, GOLD, INK, 2)
        self.sparks(GOLD, 25)

    def hazard(self):
        p, g, r = self.path, self.grad, self.r
        lava, hot = '#fb481c', '#ffda55'
        self.glow(130, 104, 143, lava)
        for i in range(29):
            y = r.uniform(1, 78)
            x = r.uniform(23, 233)
            s = r.uniform(12, 39)
            self.oval(x, y, s, s*.87, g(y-s, y+s, INK, self.d, '#974335'))
        for _ in self.sides():
            p(self.d, (126, 214), (184, 103), (202, 105), (231, 72), (263, 121), (261, 231))
            for i in range(8):
                x, y = r.randrange(135, 218), r.randrange(37, 97)
                p(lava, (128, 118), (x-23, 54, x, y-16, x, y), (x-12, y-13, x-33, 64, 128, 118))
                self.oval(x, y, 3, 5, hot)
        for i in range(8):
            self.plume(128, 108, r.uniform(-.47, .49), r.uniform(.46, 1.1), lava, hot)
        self.glow(128, 99, 81, hot)
        p(g(77, 227, hot, lava, '#7c221e', INK), (-3, 184), (63, 133), (95, 92), (157, 91), (209, 151), (262, 176), (263, 271), (-3, 271))
        for _ in self.sides():
            p(g(86, 196, '#a23d27', self.d, INK), (141, 101), (158, 85), (178, 120), (224, 162), (261, 168), (262, 236), (184, 216), (160, 164))
            for i in range(8):
                x = 133+i*4
                y = r.randrange(92, 114)
                tx, ty = x+r.randrange(4, 66), y+r.randrange(72, 114)
                p(r.choice([self.d, INK, '#612c31']), (x, y), (x+13, y+29), (tx+12, ty), (tx-11, ty), (x+2, y+36))
                p(lava, (x, y), (x+13, y+29), (tx, ty), (x+11, y+32))
            for i in range(6):
                x, y = r.randrange(153, 251), r.randrange(163, 236)
                p(g(y-18, y+28, '#c34829', self.d, INK), (x-25, y), (x, y-21), (x+40, y-12), (x+61, 264), (x, 264), edge=INK, width=2)
                p(lava, (x-25, y), (x, y-21), (x+32, y-13), (x, y-16))
        p(hot, (127, 96), (119, 143, 166, 160, 128, 180), (80, 211, 164, 216, 136, 256), (140, 215, 55, 213, 121, 176), (156, 165, 114, 124, 127, 96))
        self.sparks(hot, 75)

    def flag(self, x, y, s, col):
        p = self.path
        p(self.grad(y, y+s*.5, self.w, col, self.d), (x, y), (x+s*.41, y-s*.23, x+s*.5, y+s*.28, x+s, y+s*.12), (x+s*.77, y+s*.33), (x+s*.95, y+s*.55), (x+s*.46, y+s*.64, x+s*.47, y+s*.28, x, y+s*.46), edge=INK)
        p(self.d, (x+s*.3, y+s*.04), (x+s*.47, y+s*.16), (x+s*.52, y+s*.44))

    def ship(self):
        p, g, r = self.path, self.grad, self.r
        d, sea, l = '#311d26', '#267688', '#79d6ce'
        canvas = mix('#edd5ab', self.l, .35)
        p(g(145, 244, l, sea, '#18344b', INK), (-2, 144), (260, 144), (260, 260), (-2, 260))
        for i in range(90):
            x, y = r.randrange(0, 256), r.randrange(145, 231)
            self.line(sea if i%3 else l, 1.5, (x, y), (x+r.randrange(8, 33), y))
        for x, y, w in [(176, 59, 53), (115, 22, 86)]:
            self.line(d, 5, (x, y), (x, 182))
            self.line(GOLD, 1.6, (x-1, y), (x-1, 162))
            self.line(d, 1.5, (20, 143), (x, y+14), (224, 158))
            self.flag(x, y, r.randrange(36, 58), self.m)
            for j in range(2):
                v = y+31+j*w*.49
                s = w*(.4 if j == 0 else .54)
                h = w*(.45 if j == 0 else .67)
                self.line(d, 4, (x-s-7, v-3), (x+s+7, v+3))
                p(g(v-14, v+h, '#ad8467', WHITE, canvas, '#966248'), (x-s, v-3), (x+s, v+3), (x+s-15, v+12, x+s-5, v+h-2, x+s, v+h), (x-s, v+h-5), (x-s-18, v+h-15, x-s-14, v+11, x-s, v-3), edge=d, width=2)
                for k in range(-1, 3):
                    z = x+s*k*.4
                    self.line('#be9876', 1, (z, v+3), (z-12, v+11, z-8, v+h-6, z, v+h-4))
                p(self.m, (x-s, v+h-11), (x+s-4, v+h-6), (x+s, v+h), (x-s, v+h-5))
        p(g(65, 151, WHITE, canvas, '#986649'), (89, 71), (54, 127), (12, 137), edge=d, width=2)
        self.line(d, 5, (14, 129), (89, 172))
        p(g(141, 201, '#bd7240', '#6b3829', d, INK), (38, 140), (108, 172, 159, 150, 183, 149), (193, 138), (227, 135), (209, 189), (180, 211), (86, 204), edge=INK, width=4)
        for i in range(4):
            y = 149+i*11
            self.line(GOLD if i in (0, 2) else d, 2, (46+i*10, y), (115, y+27, 167, y+3, 219-i*4, y-5))
        for x in range(85, 205, 17):
            self.oval(x, 176-(x-85)*.10, 4, 4, INK, GOLD)
        for i in range(10):
            x, y = 14+26*i, r.randrange(188, 209)
            p(g(y-19, y+34, WHITE, l, sea, '#112740'), (x-40, y+30), (x-14, y, x-12, y-29, x+12, y-22), (x, y-5, x+28, y+9, x+45, y+18), (x+30, y+52), (x-24, y+41))
        self.sparks(WHITE, 19)

    def cart(self):
        p, g, r = self.path, self.grad, self.r
        wood, sun = '#5a3126', '#c18048'
        self.ground(138)
        self.oval(133, 192, 115, 31, INK)
        for x, y, s in [(66, 171, 32), (194, 168, 33), (91, 186, 40), (180, 183, 37)]:
            if x == 91:
                p(g(120, 178, sun, wood, INK), (29, 122), (101, 138), (221, 118), (206, 160), (100, 183), (47, 167), edge=INK, width=3)
                for j in range(4):
                    self.line(sun, 2, (39+j*4, 128+j*11), (100, 143+j*11), (217-j*4, 123+j*11))
                for z in (49, 102, 149, 210):
                    self.line(INK, 8, (z, 120), (z-3, 164))
                    self.line(sun, 3, (z, 120), (z-3, 164))
                p(g(34, 144, WHITE, '#d3b989', '#9d6652'), (29, 119), (19, 23, 54, 49, 167, 33), (206, 26, 218, 67, 219, 119), (103, 135), edge=INK, width=3)
                for j in range(5):
                    z = 64+25*j
                    self.line(wood, 5, (z, 47-j*3), (z+33, 47-j*3, z+39, 75-j*3, z+39, 134-j*4))
                    self.line(sun, 2, (z-1, 47-j*3), (z+32, 47-j*3, z+38, 75-j*3, z+38, 134-j*4))
                p(g(53, 121, INK, wood), (35, 119), (32, 26, 96, 24, 98, 131), edge=wood, width=4)
                for z in (44, 63, 85):
                    self.oval(z, 120, 11, 15, g(102, 138, sun, wood, INK), INK, 2)
                p(g(56, 112, self.l, self.m, self.d), (62, 49), (17, 63, 43, 99, 28, 124), (51, 126), (45, 77, 73, 82, 62, 49))
                self.line(wood, 7, (83, 164), (19, 189))
                self.line(sun, 2, (83, 162), (19, 187))
                self.line(INK, 2, (100, 72), (89, 76), (89, 89))
                self.oval(89, 97, 7, 10, GOLD, INK, 3)
                self.glow(89, 97, r.randrange(17, 31), GOLD)
                self.oval(89, 97, 3, 6, WHITE)
            self.oval(x, y, s*.84, s, INK, INK, 7)
            for j in range(10):
                t = j*math.tau/10
                end = (x+s*.78*math.cos(t), y+s*.95*math.sin(t))
                self.line(wood, 6, (x, y), end)
                self.line(sun, 1.6, (x-1, y-2), end)
            self.c.save()
            self.c.translate(x, y)
            self.c.scale(.84, 1)
            self.c.arc(0, 0, s-2, 0, math.tau)
            self.c.restore()
            self.paint(g(y-s, y+s, WHITE, sun, wood))
            self.c.set_line_width(6)
            self.c.stroke()
            self.oval(x, y, 9, 10, wood, INK, 2)
            self.oval(x-2, y-1, 5, 6, sun, GOLD)
        self.sparks(GOLD, 25)

    def army(self):
        p, g, r = self.path, self.grad, self.r
        steel, light = '#51536b', '#cfdae1'
        for i in range(17):
            x = 7+i*15
            y = r.randrange(23, 89)
            lean = r.randrange(-23, 24)
            self.line(INK, 4, (x, y), (x+lean, 169))
            p(g(y-20, y+17, WHITE, steel, INK), (x, y-18), (x-6, y+3), (x, y+11), (x+6, y+3), edge=INK)
            if i in (2, 5, 11):
                self.flag(x, y+5, r.randrange(42, 76), self.m)
        for row in range(3):
            for j in range(8-row*2):
                x = (j+.5)*256/(8-row*2)
                y = 106+row*28+r.uniform(-6, 6)
                s = 16+row*6
                self.oval(x, y+2.6*s, s*1.7, s*2.5, g(y+s, y+3*s, self.m, self.d), INK, 3)
                self.oval(x, y, s, s*1.3, g(y-s, y+s, light, steel, INK), INK, 2)
                p(INK, (x-s, y), (x+s, y-3), (x+s*.6, y+s*.75), (x, y+s), (x-s*.6, y+s*.75))
                self.line(light, 3, (x, y-3), (x, y+s*.72))
                self.oval(x, y+s*2.5, s*1.4, s*1.6, g(y+s, y+3*s, self.m, self.d), INK, 3)
                self.oval(x, y+s*2.5, s*.4, s*.5, GOLD, INK, 2)
        p(g(152, 242, self.l, self.m, self.d, INK), (14, 250), (49, 172, 83, 161, 128, 163), (173, 161, 207, 172, 242, 250), (240, 262), (14, 262), edge=INK, width=5)
        p(g(22, 107, self.l, self.m, self.d), (109, 91), (107, 12, 193, 6, 211, 69), (180, 50, 129, 62, 139, 93), edge=INK, width=3)
        for i in range(10):
            x = 119+i*7
            self.line(self.d, 2, (x, 59), (x+5+i, 39))
        self.oval(128, 135, 49, 65, g(65, 168, WHITE, steel, INK), INK, 4)
        for _ in self.sides():
            p(g(104, 194, light, steel, INK), (128, 110), (180, 100), (171, 169), (138, 204), (128, 196), edge=INK, width=3)
            p(INK, (128, 127), (173, 116), (165, 132), (134, 144))
            p(GOLD, (128, 115), (178, 102), (174, 112), (128, 125))
            p(self.a, (139, 135), (160, 125), (149, 134))
            for j in range(3):
                x = 142+j*8
                self.line(INK, 3, (x, 151-j*3), (x-1, 183-j*8))
            p(g(170, 229, light, steel, INK), (158, 192), (197, 164), (225, 196), (182, 228), (138, 230), edge=INK, width=3)
            p(GOLD, (151, 200), (193, 166), (166, 196))
        p(g(62, 193, WHITE, GOLD, '#693e2b'), (128, 63), (138, 116), (135, 187), (128, 210), (121, 187), (118, 116), edge=INK, width=2)
        self.gem(128, 114, 9, self.a)
        self.sparks(GOLD, 20)


def draw(ctx, rng, kind, palette):
    ctx.save()
    try:
        # Slight tilt and framing changes keep repeated encounters distinct.
        ctx.translate(128, 128)
        ctx.rotate(rng.uniform(-.13, .13))
        zoom = rng.uniform(1.00, 1.13)
        ctx.scale(rng.choice((-zoom, zoom)), zoom)
        ctx.translate(-128, -128)
        painter = Painter(ctx, rng, palette)
        if kind in ('golem', 'earth', 'ice'):
            painter.stone(kind)
        elif kind in ('fire', 'storm', 'water'):
            painter.elemental(kind)
        elif kind in ('plant', 'mushroom'):
            painter.forest(kind)
        elif kind in ('celestial', 'faerie'):
            painter.spirit(kind)
        elif kind in ('ooze', 'trap', 'hazard', 'ship', 'cart', 'army'):
            getattr(painter, kind)()
        else:
            raise ValueError(f'Unknown arcana kind: {kind}')
    finally:
        ctx.restore()
