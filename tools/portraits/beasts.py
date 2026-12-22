"""Original wildlife studies. Points are in the token's 256-unit art space."""
from math import cos, sin, pi, hypot

import cairo


def _rgb(h):
    return tuple(v / 255 for v in bytes.fromhex(h[1:])) if isinstance(h, str) else h


def _mix(a, b, t=.5):
    return tuple(x + t * (y - x) for x, y in zip(_rgb(a), _rgb(b)))


def draw(ctx, rng, kind, palette):
    c, k, u, pick = ctx, kind, rng.uniform, rng.choice
    M, L, D, A = (palette[n] for n in ('main', 'light', 'dark', 'accent'))
    I, W = '#110f1c', '#fff4d6'
    D = _mix(D, I, .32)
    H, B, S = _mix(L, W, .46), _mix(M, L), _mix(D, M, .44)
    pink, red = _mix('#df8876', M, .37), _mix('#742339', D)
    c.save()
    c.set_line_join(cairo.LINE_JOIN_ROUND)
    c.set_line_cap(cairo.LINE_CAP_ROUND)
    c.translate(128, 128)
    c.rotate(u(-.16, .16))
    c.scale(pick((-1, 1))*u(.95,1.06), u(.96,1.06))
    c.translate(-128, -128)

    def glow(x, y, r, *colors):
        g = cairo.RadialGradient(x, y, 0, x, y, r)
        for i, color in enumerate(colors or (L, M, D)):
            g.add_color_stop_rgb(i / ((len(colors) or 3) - 1), *_rgb(color))
        return g

    def source(col, a=1):
        if isinstance(col, cairo.Pattern):
            c.set_source(col)
        else:
            c.set_source_rgba(*_rgb(col), a)

    def path(points):
        c.new_path()
        c.move_to(*points[0])
        for p in points[1:]:
            if len(p) == 2:
                c.line_to(*p)
            else:
                c.curve_to(*p)

    def finish(col, edge=None, width=1, alpha=1):
        if col:
            c.close_path()
            source(col, alpha)
            c.fill_preserve()
        if edge:
            source(edge, alpha)
            c.set_line_width(width)
            c.stroke()
        c.new_path()

    def shape(col, *pts, edge=None, w=1, a=1):
        path(pts)
        finish(col, edge, w, a)

    def line(col, w, *pts, a=1):
        path(pts)
        finish(None, col, w, a)

    def oval(col, x, y, rx, ry, angle=0, edge=None, w=1, a=1):
        c.save()
        c.translate(x, y)
        c.rotate(angle)
        c.scale(rx, ry)
        c.new_path()
        c.arc(0, 0, 1, 0, 2*pi)
        c.restore()
        finish(col, edge, w, a)

    def blade(col, x, y, dx, dy, width, bend=0, a=1):
        # Tapered, bowed brush stroke with control points in its own normal frame.
        n = max(.01, hypot(dx, dy))
        def pt(t, d):
            return x + t*dx - d*dy/n, y + t*dy + d*dx/n
        shape(col, (x,y), (*pt(.2,bend+width), *pt(.7,bend+width*.38), *pt(1,0)),
              (*pt(.7,bend-width*.38), *pt(.2,bend-width), x,y), a=a)

    def fur(x, y, rx, ry, dx, dy, count=65, colors=None):
        for _ in range(count):
            t, r = u(0, 2*pi), u(0, 1)**.5
            f, j = u(.35, 1.4), u(-.3, .3)
            blade(pick(colors or (I,D,L,H)), x+rx*r*cos(t), y+ry*r*sin(t),
                  (dx-dy*j)*f, (dy+dx*j)*f, u(.45,2.7), u(-2,2), u(.08,.42))

    def stipple(x, y, rx, ry, count, scale=1):
        for _ in range(count):
            t, f = u(0, 2*pi), u(0, 1)**.5
            px, py = x+rx*f*cos(t), y+ry*f*sin(t)
            r = u(.4,2.3)*scale
            oval(D,px,py,r,r*.69,a=u(.16,.55))
            oval(H,px-r*.22,py-r*.55,r*.75,r*.36,a=u(.14,.56))

    def eye(x, y, r, slit=1, color=A, tilt=0):
        oval(D, x, y+1, 1.35*r, 1.16*r, tilt)
        oval(glow(x,y+r*.45,r,H,color,_mix(color,I,.8)), x,y,r,r*.94,edge=I,w=2)
        for j in range(22):
            t = j*pi/11
            blade(pick((W,I)),x+cos(t)*r*.93,y+sin(t)*r*.88,-cos(t)*.4*r,-sin(t)*.4*r,.68,a=.26)
        if slit:
            oval(I,x,y-.05*r,r*.53*slit,r*(.84-.25*min(1,slit)))
        else:
            oval(I,x,y,.92*r,.25*r)
        oval(W,x-r*.32,y-r*.38,r*.23,r*.17,-.45)
        oval(W,x+r*.42,y+r*.41,r*.09,r*.09)

    def ivory(*pts):
        shape(glow(*pts[0],65,'#94745b','#ead099',W),*pts,edge=D,w=1.7)

    def neck():
        shape(glow(78,189,141,B,M,S,I),(76,110),(143,55,199,123,214,159),(231,195,269,183,284,269),
              (12,280),(36,223,75,215,76,110))
        for i in range(18):
            x = u(78,209)
            blade(pick((D,S,M,B)),x,148,(x-110)*.55,u(65,113),u(9,28),-11,.6)
        fur(145,205,75,33,18,34,180)

    def snout(x,y,r):
        c.save()
        c.translate(x,y)
        c.scale(r/24,r/24)
        shape(glow(-8,-9,24,'#a19492','#423642',I),(-23,-4),(-26,-18,19,-17,24,-9),
              (25,0,12,13,4,16),(-4,18,-22,4,-23,-4),edge=I,w=1.4)
        for s in (-1,1):
            oval(I,s*13,0,7,3.6,-s*.48)
            blade(B,s*19,-3,-s*8,11,1.5,s*3)
        oval(H,-9,-10,7,1.3,a=.7)
        c.restore()

    def whiskers(x,y,n):
        for _ in range(n):
            px,py=x+u(-14,14),y+u(-9,9)
            oval(D,px,py,u(.7,1.7),1.2,a=.8)
            blade(H,px,py,u(39,80),u(-13,33),.64,-12,.65)

    def carnivore():
        cat, bear, boar = k=='feline', k=='bear', k=='boar'
        neck()
        if boar:
            for i in range(55):
                x = u(77,194)
                blade(pick((D,S,M,B)),x,84,x*.43-35,u(-61,-30),u(6,17),7)
        for s in (-1,1):
            c.save()
            c.translate(120+s*56,79)
            c.scale(s,1)
            c.rotate(u(-.15,.13)+(.58 if boar else .19 if cat else 0))
            if bear:
                oval(glow(9,-17,38),14,-9,27,31,.45,edge=D,w=2)
                oval(glow(18,1,23,red,I),14,-9,17,21,.45)
            else:
                h=47 if cat else 66
                shape(glow(18,-45,70,H,M,D),(-28,-6),(-10,-36,16,-h,32,-h),
                      (44,-21,34,23,18,40),edge=D,w=2)
                shape(glow(22,-h+19,h,pink,red,I),(-13,-7),(7,-36,17,-h+7,27,-h+9),
                      (31,-28,23,6,15,13))
                fur(15,-13,9,17,-10,13,40)
            c.restore()
        face=((43,117),(42,70,76,44,114,46),(183,35,211,86,212,135),
              (217,183,164,218,106,206),(62,202,45,175,43,117))
        shape(glow(85,76,144,H,M,S,D),*face,edge=D,w=2)
        for s in (-1,1):
            for j in range(26):
                y=89+j*3
                x=127+s*(59+u(-9,6))
                blade(pick((D,S,M,B) if s>0 else (B,M,L)),x,y,s*u(17,45),u(17,45),u(6,18),s*7,.82)
            fur(127+s*62,134,14,33,s*26,29,115)
        fur(115,74,50,22,3,21,160)
        if cat and rng.random() < .4:
            for x,y in ((110,70),(184,117),(64,83),(179,91)):
                for _ in range(11):
                    px, py=x+u(-17,17), y+u(-12,12)
                    oval(D,px,py,u(2,5),u(3,8),u(-.5,.5),a=.8)
                    oval(S,px,py,1.5,3,a=.8)
        elif cat:
            for x in (72,87,103,127,144,164):
                blade(D,x,57+(x-112)**2*.004, (104-x)*.47,u(16,41),u(5,11),-4,.9)
            for j in range(3):
                blade(D,203,99+j*20,-51+j*4,26,10,-4)
        if k=='wolf':
            for s in (-1,1):
                blade(B,106,127,s*59,-63,17,-9*s)
                blade(H,111,127,s*49,-57,8,-6*s)
                blade(L,111+s*10,140,s*59,44,27,7*s)
                fur(110+s*38,142,18,10,34*s,22,75)
        for x,s in ((71,-1),(143,1)):
            y=113 if not boar else 119
            shape(D,(x-s*18,y+15),(x-s*14,y-21,x+s*13,y-18,x+s*26,y-11),
                  (x+s*14,y+2,x+s*8,y+11,x-s*18,y+15))
            eye(x,y,11 if cat else 7 if boar or bear else 9,.44 if cat else 1)
            blade(S,x-s*16,y-1,s*42,-14,7,-s*3)
            fur(x,y+17,17,8,s*17,20,47)
            blade(L,x-s*13,y-8,s*35,-17,8,-s*2)
            blade(H,x-s*9,y+10,s*30,-5,4,s*5)
            fur(x,y-18,17,7,s*16,-9,40)
        y=159 if cat else 173 if bear else 183
        oval(glow(91,y+25,55,L,S,D),99,y+14,45,28)
        oval(I,98,y+10,49,17)
        fur(104,y+28,29,5,6,10,65)
        for x in (64,127):
            if boar:
                s=1 if x>80 else -1
                ivory((x,y+23),(x+s*31,y+13,x+s*42,y-3,x+s*39,y-40),
                      (x+s*26,y-7,x+s*15,y-6,x,y+2))
            elif not bear:
                ivory((x,y+12),(x+3,y+26),(x+10,y+11))
        shape(glow(87,137,90,H,B,S),(92,104),(87,137,46,y-24,47,y),
              (47,y+19,71,y+23,89,y+15),(118,y+32,161,y+9,139,y-12),
              (126,y-26,118,130,116,111),(110,120,100,118,92,104))
        fur(99,141,14,19,-6,15,70)
        fur(129,y-14,10,13,17,12,74)
        fur(73,y-24,7,10,-10,8,46)
        line(D,2,(88,y),(90,y+16))
        if boar:
            oval(glow(73,y-12,44,pink,red,D),86,y-2,35,24,-.12,edge=D,w=2)
            for x in (69,97):
                oval(I,x,y-2,6,11,.28)
        else:
            snout(86,y-4,26 if bear else 17 if cat else 22)
            whiskers(118,y+5,7 if bear else 13)
            for j in range(6):
                blade(W,65,y+u(1,12),-47,u(-18,20),.65,9,.64)

    def ungulate():
        deer = k=='stag'
        neck()
        if deer:
            for s in (-1,1):
                c.save()
                c.translate(121,22)
                c.scale(s*.83,.82)
                for col,w,off in ((D,12,0),('#bc8f57',8,0),(W,2,-3)):
                    line(col,w,(23+off,88),(34+off,47,88+off,68,76+off,5))
                    line(col,w*.6,(51+off,60),(40+off,38,53+off,27,43+off,14))
                    line(col,w*.56,(76+off,40),(98+off,40),(108+off,21))
                c.restore()
        else:
            for _ in range(65):
                x=u(123,173)
                blade(pick((I,D,S,M)),x,56, u(34,99),u(89,191),u(8,26),-31)
            fur(188,108,20,36,42,98,85)
        for x,s in ((94,-1),(151,1)):
            c.save()
            c.translate(x,86)
            c.scale(s,1)
            c.rotate(u(.79,1.12) if deer else u(.08,.36))
            shape(glow(18,-40,65),(-11,9),(-19,-34,15,-64,22,-64),(28,-37,31,-6,12,12),edge=D,w=2)
            shape(glow(11,-36,38,pink,red,D),(-5,2),(-2,-34,12,-43,18,-54),(18,-27,19,-9,-5,2))
            fur(5,-15,8,11,6,-13,29)
            c.restore()
        shape(glow(92,94,115,L,M,S,D),(95,60),(147,44,190,99,175,149),
              (163,182,138,169,112,191),(90,223,73,233,43,215),
              (21,194,64,165,68,109),(70,87,76,69,95,60),edge=D,w=2)
        blade(B,162,114,-45,53,28,-17,.47)
        blade(D,146,145,-64,54,12,5,.5)
        fur(142,125,24,29,-12,25,110)
        if deer or rng.random()<.6:
            blade(H,94,72,-36,119,18,-2,.77)
        fur(93,99,20,22,-16,37,60)
        for x,y,r in ((75,110,5),(125,113,11)):
            blade(D,x-r,y+9,3*r,-20,1.6*r,-5)
            eye(x,y,r,1.34,_mix(A,M))
            blade(H,x-r,y+8,3*r,-4,4,4)
            blade(L,x-r,y-9,3*r,-9,5,-6)
        oval(glow(50,179,48,B,S,D),69,196,35,25,-.49)
        fur(88,178,23,9,-15,18,50)
        if deer:
            snout(52,186,18)
            for j in range(9):
                oval(H,u(144,161),u(129,148),2,2.5,a=.7)
        else:
            for x in (43,74):
                oval(I,x,188,6,11,.56,edge=B,w=1.6)
            for _ in range(24):
                blade(pick((D,I,S,B)),u(108,152),u(49,62),u(-72,-31),u(22,61),u(3,12),13)
        line(I,2.6,(49,212),(65,216,88,201,104,191))
        blade(L,56,217,32,-11,3,2)

    def small_mammal():
        ape, bat = k=='ape', k=='bat'
        neck()
        for s in (-1,1):
            c.save()
            c.translate(125+s*62,107 if ape else 86)
            c.scale(s,1)
            if bat:
                shape(glow(27,-43,78),(-31,7),(-10,-40,42,-77,51,-73),
                      (58,-27,48,25,5,55),edge=D,w=3)
                shape(glow(28,-31,59,pink,red,I),(-5,0),(15,-38,40,-58,44,-59),
                      (33,-12,50,-7,9,37))
                for i in range(7):
                    blade(D,7,16-i*5,28,-22-i*3,2,4,.66)
            else:
                r=21 if ape else 38
                oval(glow(15,-18,49),9,0,r,r*1.13,.51,edge=D,w=2)
                oval(glow(22,-15,r*1.1,pink,red,D),10,0,r*.75,r*.91,.51)
                blade(pink,4,15,19,-24,5,6)
            c.restore()
        oval(glow(92,65,130),122,129,82,84,edge=D,w=2)
        for s in (-1,1):
            fur(123+s*61,125,17,40,s*20,30,170)
        fur(118,78,39,21,11,-25,145)
        if ape:
            shape(glow(91,106,102,B,S,D),(49,110),(56,68,98,110,112,96),
                  (150,74,207,93,158,150),(139,189),(74,184))
        for x,s in ((79,-1),(147,1)):
            eye(x,118,8 if ape else 11 if bat else 15,1 if ape else 1.47,A if bat or ape else S)
            if bat or ape:
                blade(D,112,111,s*57,-13,19,s*-6)
                blade(B,109,106,s*56,-14,9,s*-6)
                fur(x,97,15,7,s*21,-8,59)
                fur(x,133,18,7,s*13,17,38)
                blade(B,x-s*11,126,s*26,-1,3,s*5)
        if ape:
            oval(glow(89,167,76,B,S,D),109,177,55,47)
            oval(glow(100,132,44,B,D,I),106,145,37,19)
            for x in (89,118):
                oval(I,x,149,11,7,.25 if x<100 else -.25)
            blade(I,63,186,88,-2,6,-6)
            blade(B,82,190,50,-1,6,-4)
            fur(116,201,32,8,6,14,54)
            for j in range(6):
                blade(D,85+j,77+j*3,50-j*2,0,1.6,4,.6)
                blade(D,78+j,163+j*3,60-j*2,0,1.3,2,.46)
            for s in (-1,1):
                blade(D,106+s*26,148,s*16,38,5,-8*s)
                blade(B,106+s*28,148,s*18,39,3,-8*s)
        elif bat:
            oval(I,108,175,37,25,edge=red,w=4)
            fur(106,195,32,7,4,15,53)
            oval(red,109,187,20,8)
            for x in (81,127):
                ivory((x,163),(x+8,189),(x+13,161))
            shape(glow(105,132,40,pink,red,D),(69,145),(97,149),(105,107),(120,145),(147,137),
                  (127,181,89,180,69,145))
            for x in (94,118):
                oval(I,x,156,6,9,.51 if x<100 else -.51)
        else:
            for x in (81,98):
                shape(W,(x,180),(x+17,180),(x+13,208),(x+1,205),edge=D)
            for x in (74,119):
                oval(glow(x-10,153,47,H,B,S),x,166,34,25)
            whiskers(121,167,13)
            for _ in range(10):
                blade(H,67,u(156,179),-55,u(-30,26),.78,8,.7)
            fur(111,151,23,8,19,14,75)
            oval(glow(82,148,26,W,pink,red),90,154,16,11)

    def feathers(x,y,dx,dy,r):
        blade(D,x,y,dx,dy,r+2,-3)
        blade(glow(x,y,hypot(dx,dy),S,M,L),x,y,dx,dy,r,-3)
        blade(H,x,y,dx,dy,1.2,-3,.65)

    def avian():
        owl=k=='owl'
        neck()
        for row in range(4):
            for i in range(9):
                x=55+i*19+u(-6,6)
                feathers(x,190-row*16,(x-96)*.45,u(49,78),u(13,22))
        if owl:
            oval(glow(98,83,116),128,119,98,85,edge=D,w=2)
            for s in (-1,1):
                x=128+39*s
                for j in range(38):
                    t=j*.166
                    blade(pick((L,B,H,M)),x+27*cos(t),111+33*sin(t),
                          25*cos(t),u(27,40)*sin(t),10,4,.78)
                oval(glow(x,109,45,I,D,S,B),x,113,41,48,s*.43)
                fur(x,152,20,13,-s*11,22,80,(H,L,M))
                eye(x,112,24,1.13)
                for i in range(6):
                    feathers(128+s*(12+i*5),87,s*u(54,73),-u(30,68),12)
                blade(D,128,111,s*90,-60,20,s*9)
                blade(H,128,105,s*90,-60,13,s*9)
                fur(127+s*40,82,26,8,s*26,-16,47)
            shape(glow(121,129,39,L,S,I),(112,136),(127,116),(145,135),(128,175),edge=I,w=2)
            blade(H,126,127,1,41,3,2)
            for s in (-1,1):
                fur(128+s*65,153,12,18,s*-18,30,82)
                fur(128+s*23,69,14,11,-s*6,26,51)
        else:
            shape(glow(104,60,146,H,B,M,D),(60,127),(56,60,110,30,158,46),
                  (215,63,206,117,244,175),(178,156),(191,195),(94,185),edge=D,w=2)
            for row in range(4):
                for i in range(5):
                    x=121+i*16
                    feathers(x,120-row*17+i*4,u(18,56),u(39,65),u(14,21))
            fur(139,72,47,15,34,17,147)
            for j in range(8):
                feathers(89+9*j,136,10+3*j,u(54,72),15)
            fur(121,153,34,17,20,33,110)
            fur(110,72,34,13,25,-4,81)
            blade(D,68,125,118,-36,29,-4)
            eye(106,108,16)
            blade(S,61,112,129,-33,17,-9)
            blade(H,62,108,124,-35,11,-9)
            fur(135,80,43,11,36,-10,60)
            shape(glow(66,157,53,'#d4943a','#773b26',I),(41,151),(111,146),
                  (104,171,76,180,56,175),edge=I,w=2)
            shape(glow(52,126,60,W,'#e7ae3f','#91492a',I),(37,188),
                  (8,154,33,122,66,112),(80,115,75,137,126,145),
                  (89,163,43,143,37,188),edge=D,w=2)
            blade(W,31,148,32,-27,4,-5)
            oval(D,60,134,8,3,-.36)
            blade(H,81,151,42,-6,2,2)

    def aquatic():
        shark=k=='shark'
        if shark:
            shape(glow(147,60,81),(92,98),(122,54,180,20,212,23),(177,78,204,76,213,110),edge=D,w=2)
        else:
            for j in range(8):
                x=62+j*15
                blade(glow(x,98,79,D,M,A),x,102,26,u(-86,-54),21,-5)
        body=((16,134),(65,46,152,28,236,98),(290,151,265,229,300,270),
              (98,277),(54,217,39,181,16,134))
        shape(glow(91,82,147,H,M,S,D),*body,edge=D,w=2)
        c.save()
        path(body)
        c.clip()
        if not shark:
            for j in range(9):
                for i in reversed(range(11)):
                    x,y=93+i*15+j%2*8,57+j*15+.003*(i*15)**2
                    oval(glow(x+5,y-3,15,B,M,S),x,y,12,11,.3,edge=S)
                    blade(H,x+6,y-7,4,11,2,-2,.65)
        for _ in range(122):
            oval(pick((D,H)),u(40,215),u(55,127),u(.5,3),u(.6,1.8),a=.35)
        shape(glow(80,167,142,W,L,S),(11,135),(64,161,169,115,263,232),(268,293),(14,269))
        stipple(121,200,49,34,65)
        if not shark:
            for j in range(7):
                blade(S,56+j*5,155,73-j*4,42+j*3,1.5,-5,.31)
        c.restore()
        for i in range(5 if shark else 2):
            x=139+i*11
            blade(D,x,106+i*3,-4,65,6,-12)
            blade(L,x-3,111+i*3,-5,57,2.7,-12)
        blade(glow(161,167,90,L,M,D),150,161,100,58,35,-8)
        for j in range(6):
            blade(B,157,160+j*2,83,23+j*7,2,-6,.65)
        eye(85,111,11 if shark else 22,1.25)
        if shark:
            blade(S,56,111,79,-15,9,-4)
            blade(H,59,105,63,-16,5,-4)
            mouth=((33,153),(69,143,116,148,139,167),(103,167,99,212,69,208))
            shape(glow(81,200,41,red,I),*mouth,edge=D,w=5)
            c.save()
            path(mouth)
            c.clip()
            for j in range(10):
                x=33+j*10
                y=146+.005*(x-67)**2
                ivory((x,y-5),(x+7,y+u(12,22)),(x+14,y-5))
                y=244-x*.56
                ivory((x,y+6),(x+2,y-u(7,15)),(x+13,y))
            c.restore()
            blade(H,47,145,78,10,3,-7)
            oval(D,40,131,7,2,-.4)
        else:
            blade(S,46,104,2,66,13,10)
            oval(glow(32,136,42,B,M,D),40,148,16,28,-.37)
            blade(D,25,143,69,18,5,10)
            blade(H,27,149,45,15,4,7)
            for j in range(3):
                blade(A,100+j*9,129,-40,14+j*7,4,-4,.65)

    def frog():
        oval(glow(95,174,110,W,L,M,D),131,210,85,71)
        for s in (-1,1):
            oval(glow(112+s*83,192,76),128+s*88,221,38,64,-s*.57)
            stipple(128+s*82,204,22,16,34,1.8)
        shape(glow(90,88,138,H,B,M,D),(23,142),(39,74,112,45,181,80),
              (236,107,266,171,191,194),(139,211,17,203,23,142),edge=D,w=2)
        for x,y in ((74,92),(167,90)):
            oval(glow(x-9,y-21,65,H,M,S),x,y,41,46,edge=S,w=2)
            eye(x,y,27,0)
            blade(H,x-31,y-16,61,-3,4,-17)
            stipple(x,58,18,7,24)
        for _ in range(102):
            x,y=u(49,206),u(128,159)
            r=u(1,4)
            oval(S,x,y,r,r*.76,a=.55)
            oval(L,x-1,y-1,r*.6,r*.4,a=.9)
        shape(glow(91,163,108,W,L,S),(29,155),(112,182,201,160,227,141),
              (222,205,76,233,29,155))
        blade(I,27,152,199,-11,5,33)
        blade(L,37,161,170,-5,5,23)
        for x in (91,134):
            oval(H,x,142,9,5)
            oval(D,x,144,7,4)
        for j in range(4):
            blade(M,66+j*4,199+j*10,110-j*9,-5,2,12,.6)

    def shellfish():
        crab, bug = k=='crab', k=='insect'
        oval(glow(96,165,100,B,S,I),128,215,92,83,edge=I,w=3)
        for j in range(4):
            blade(S,51,179+j*18,154,3,17,32)
            blade(B,58,185+j*18,140,3,3,29)
        if bug:
            for s in (-1,1):
                for j in range(3):
                    blade(glow(128+s*70,165,81,L,M,D),128+s*57,155+j*22,s*85,-96+j*20,23,-s*20)
        for s in (-1,1):
            c.save()
            c.translate(128,0)
            c.scale(s,1)
            if bug:
                for col,w in ((I,8),(M,5),(H,1)):
                    line(col,w,(24,100),(45,49,74,56,76,7))
                oval(glow(77,25,18,H,A,D),76,21,5,17,.22)
            else:
                for j in range(4):
                    x,y=64+17*j,37+j*46
                    blade(I,45,155,x-43,y-116,23,3)
                    blade(glow(x,y+35,91),45,155,x-43,y-116,19,3)
                    blade(D,x,y+18,54,88,19,-6)
                    blade(M,x,y+18,47,76,10,-6)
                    oval(glow(x-4,y+17,23),x,y+23,12,16,-.41,edge=D)
            if crab:
                shape(glow(78,164,89,H,M,D),(55,225),(38,169,57,147,86,141),
                      (63,179,86,182,86,181),(101,142,89,122,80,103),
                      (146,144,131,203,94,224),(76,248,51,243,55,225),edge=I,w=2)
                blade(L,94,126,19,77,6,-22)
                stipple(97,197,16,22,44,1.35)
                line(D,22,(39,122),(49,77))
                line(B,12,(38,122),(48,77))
                eye(49,75,14,1.5)
            c.restore()
        if crab:
            shape(glow(101,108,106,H,M,D),(27,116),(79,87,175,87,228,116),
                  (203,127),(216,136),(191,144),(198,157),(128,212,69,174,27,116),edge=D,w=3)
            for _ in range(75):
                x,y=u(66,190),u(107,142)
                r=u(1,5)
                oval(glow(x-1,y-2,r+2,L,M,S),x,y,r,r*.7)
            blade(L,58,115,148,1,5,-20)
        else:
            oval(glow(101,69,121),128,123,82,78,edge=I,w=3)
            if not bug:
                for s in (-1,1):
                    fur(128+s*53,105,22,38,s*21,-18,110)
                    for j in range(3):
                        eye(128+s*(17+22*j),80+j*9,8+j,1.28)
                    eye(128+s*26,124,23,1.43)
                    blade(S,128+s*7,109,s*54,-18,9,-s*6)
                    fur(128+s*50,148,14,13,21*s,25,70)
            else:
                for s in (-1,1):
                    x=128+s*48
                    oval(glow(x-11,95,63,H,A,red,I),x,116,34,49,s*.38,edge=D,w=5)
                    for i in range(-5,6):
                        for j in range(-4,5):
                            if (i/5.4)**2+(j/4.3)**2<1:
                                oval(D,x+j*7+i%2*3-2-s*i*2.4,116+i*8,3,3,a=.33)
                    oval(W,x-11,94,8,5,-.58,a=.88)
                    blade(L,128,147,s*23,-78,9,-s*8)
                    for j in range(6):
                        blade(D,128,142-j*12,s*23,-27,4,4*s,.47)
                        blade(B,128,139-j*12,s*22,-27,3,4*s,.6)
        for s in (-1,1):
            c.save()
            c.translate(128,166)
            c.scale(s*(.65 if crab else 1),.58 if crab else 1)
            shape(glow(32,11,61,L,M,D,I),(11,12),(33,41,19,56,5,67),
                  (53,62,72,13,41,-9),edge=I,w=2)
            blade(H,47,4,-29,57,3,-21,.79)
            oval(glow(18,-5,39,H,M,D),24,7,24,27,.41,edge=D,w=2)
            blade(B,10,-6,21,29,5,-5)
            stipple(24,8,18,19,29)
            if not (crab or bug):
                fur(26,13,17,13,5,19,64)
            c.restore()

    def octopus():
        def arm(x,y,bx,by,ex,ey):
            for width,col in ((33,D),(28,M),(16,B),(7,L)):
                line(col,width,(x,y),(bx,by,ex,ey,ex+16,ey-28))
                x-=1.5
                y-=2
            for j in range(10):
                t=j*.095
                p=1-t
                xx=x*p**3+3*bx*t*p*p+ex*3*t*t*p+(ex+16)*t**3
                yy=y*p**3+3*by*t*p*p+ey*3*t*t*p+(ey-28)*t**3
                oval(red,xx+8,yy+7,4,3,edge=pink,w=2)
        arm(110,169,16,243,24,u(90,130))
        arm(142,154,250,236,213,u(102,142))
        shape(glow(96,56,144,H,B,M,D),(64,114),(42,26,148,-5,189,57),
              (215,102,161,118,202,164),(207,193,124,212,70,183),(30,158,73,142,64,114),edge=D,w=2)
        for _ in range(102):
            t,r=u(0,2*pi),u(0,1)**.5
            x,y=125+60*r*cos(t),81+44*r*sin(t)
            w=u(1,6)
            oval(pick((H,S,D,pink)),x,y,w,w*.7,a=.36)
        for x in (77,164):
            oval(glow(x-13,117,57),x,137,37,34)
            eye(x,137,21,0)
            blade(S,x-31,127,65,-6,10,-13)
            blade(L,x-31,122,65,-6,4,-15)
            stipple(x,112,27,8,38)
            for j in range(3):
                blade(S,x-24,148+j*5,48,-6,2.2,13,.8)
        arm(102,182,43,148,54,236)
        arm(159,184,218,160,186,250)
        arm(119,180,144,198,86,237)
        arm(144,192,183,219,138,262)

    if k in ('wolf','bear','feline','boar'):
        carnivore()
    elif k in ('horse','stag'):
        ungulate()
    elif k in ('ape','bat','rodent'):
        small_mammal()
    elif k in ('bird','owl'):
        avian()
    elif k in ('fish','shark'):
        aquatic()
    elif k=='frog':
        frog()
    elif k=='octopus':
        octopus()
    elif k in ('crab','insect','spider'):
        shellfish()
    c.restore()
