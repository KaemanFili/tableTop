"""Layered, three-quarter character studies for the token painter."""
import math
import cairo


def _rgb(s):
    return tuple(int(s[i:i+2], 16)/255 for i in (1, 3, 5)) if isinstance(s, str) else s


def _mix(a, b, t):
    return tuple(x + (y-x)*t for x, y in zip(_rgb(a), _rgb(b)))


def draw(ctx, rng, kind, palette):
    c, r, k = ctx, rng, kind
    c.save()
    c.set_line_join(cairo.LINE_JOIN_ROUND)
    c.set_line_cap(cairo.LINE_CAP_ROUND)
    ink, warm, white = '#170f1c', '#692d2c', '#fff4cd'
    main, light, dark, accent = (palette[x] for x in ('main', 'light', 'dark', 'accent'))
    gold, gilt, brass = '#d99d49', '#fff0a3', '#77422a'
    steel, silver, iron = '#84929a', '#efffff', '#222239'
    female = r.random() < (.22 if k in ('dwarf','barbarian','mage') else .56)
    old = k in ('mage','dwarf') or r.random() < .16
    beard = not female and (old or k in ('barbarian','druid','warrior') or r.random() < .35)
    helmet = k == 'knight' or (k in ('dwarf','warrior') and r.random() < .53)
    hood = k in ('rogue','mage') or (k in ('archer','priest') and r.random() < .55)
    long = female or k in ('elf','druid','barbarian','bard','mage')
    bald = k == 'monk'
    metal = k in ('warrior','knight','dwarf')
    skin = r.choice(['#b46743','#e49967','#8e4e35','#774231','#dc8760','#e39777','#ad674c'])
    hair = r.choice(['#282135','#433039','#482319','#a94d2a','#82502a','#bf8545','#29202a'])
    if old or (k == 'elf' and r.random() < .6):
        hair = r.choice(['#b3a698','#e3cfaa','#9893a5'])
    eye = r.choice(['#729691','#754223','#809952','#738ab0','#b58236'])
    sh = _mix(skin, '#35172b', .58)
    deep = _mix(sh, ink, .58)
    blush = _mix(skin, '#a3362a', .52)
    sun = _mix(skin, '#ffdc98', .47)
    shine = _mix(sun, white, .52)
    hd, hl = _mix(hair, ink, .72), _mix(hair, '#ffc876', .36)
    if r.random() < .5:
        c.translate(256, 0)
        c.scale(-1, 1)
    c.translate(128, 148)
    c.rotate(r.uniform(-.085, .085))
    c.translate(-128, -148)

    def paint(col, opacity=1):
        if isinstance(col, cairo.Pattern):
            c.set_source(col)
        else:
            c.set_source_rgba(*_rgb(col), opacity)

    def grad(x, y, u, v, *cols):
        g = cairo.LinearGradient(x, y, u, v)
        for i, col in enumerate(cols):
            g.add_color_stop_rgb(i/(len(cols)-1), *_rgb(col))
        return g

    def path(col, x, y, *pts, w=0, a=1):
        c.new_path()
        c.move_to(x, y)
        for pt in pts:
            if len(pt) == 2:
                c.line_to(*pt)
            else:
                c.curve_to(*pt)
        paint(col, a)
        if w:
            c.set_line_width(w)
            c.stroke()
        else:
            c.fill()

    def oval(col, x, y, rx, ry, a=1):
        c.save()
        c.translate(x, y)
        c.scale(rx, ry)
        c.new_path()
        c.arc(0, 0, 1, 0, math.tau)
        paint(col, a)
        c.fill()
        c.restore()

    def jewel(x, y, z, col):
        for f, color in ((1.22, ink), (1.1, grad(x-z,y-z,x+z,y+z,gilt,gold,brass)), (.78, ink), (.61, col)):
            d = z*f
            path(color,x,y-d*1.33,(x+d,y),(x,y+1.33*d),(x-d,y))
        path(white,x-z*.48,y,(x,y-z*.71),(x,y-z*.24),a=.79)
        path(light,x,y+z*.69,(x+z*.48,y),(x,y+z*.15))

    def lock(x, y, u, v, tx, ty, width, base=hair, shadow=hd, glint=hl):
        # Taper a curved brush stroke about a quadratic spine.
        dx, dy = tx-x, ty-y
        n = max(math.hypot(dx,dy), 1)
        dx, dy = -dy*width/n, dx*width/n
        def edge(f, rev=False):
            a,b = u+dx*f, v+dy*f
            out = (x+(a-x)*.67,y+(b-y)*.67,tx+(a-tx)*.67,ty+(b-ty)*.67)
            return out[2:]+out[:2]+(x,y) if rev else out+(tx,ty)
        path(shadow,x,y,edge(1),edge(-1,True))
        path(base,x,y,edge(.82),edge(-.48,True),a=.88)
        path(glint,x,y,edge(.65),edge(.36,True),a=.78)
        path(glint,x,y,edge(-.05),edge(-.13,True),a=.6)

    # Equipment behind the silhouette.
    if k == 'archer':
        for i in range(5):
            c.save()
            c.translate(201,196)
            c.rotate(.23+i*.105)
            y = -r.randint(115,147)
            path(ink,0,0,(0,y),w=6)
            path(gold,-1,0,(-1,y),w=2)
            for s in (-1,1):
                path(light if s<0 else main,s,y+2,(s*8,y+10),(s*8,y+34),(s,y+27))
                for j in range(5):
                    path(dark,s,y+6+j*4,(s*8,y+13+j*4),w=1)
            c.restore()
    if long and not hood and not bald:
        path(hd,118,30,(47,45,76,125,42,195),(100,228),(224,215),(185,146,228,50,150,29))
        for i in range(9):
            lock(169,48,188+i*3,148,163+i*8,r.randint(175,230),r.randint(14,29))
    if hood:
        path(grad(48,60,204,132,light,main,dark,ink),30,211,(46,144,32,112,54,65),(74,17,128,4,156,18),(191,30,217,87,210,126),(208,160,244,192,239,215))
        path(ink,41,191,(68,104,41,88,120,45),(211,74,162,124,216,197))
    # Mantle, neck, and cast shadow.
    path(grad(28,185,230,235,main,dark,ink),-32,300,(-5,223,19,201,82,185),(156,157),(273,199,273,224,302,300))
    path(grad(95,179,173,192,sh,skin,deep),99,145,(96,185),(77,196),(110,247),(183,189),(167,174),(166,117))
    path(deep,97,154,(96,189),(113,217),(126,188),(166,149))
    path(sun,133,205,(155,169),(146,193),a=.48)
    c.save()
    c.translate(126,114)
    c.scale((.95 if female else 1.04) * (1.11 if k=='dwarf' else r.uniform(.96,1.055)),
            .92 if k=='dwarf' else r.uniform(.965,1.05))
    c.translate(-126,-114)
    jaw = r.randint(126,135) if female else r.randint(137,148)
    relaxed = k in ('bard','villager','monk','priest','noble') or r.random() < .18
    smile = r.uniform(2,6) if relaxed else r.uniform(-3,1)
    nose = r.uniform(.89,1.09)
    freckles = r.random() < .32
    # Broad planes of the cranium, cheeks, and jaw.
    face = ((61,38,111,21,152,37),(195,52,186,105,171,131),(163,154),(jaw,177),(118,185),(101,181),(90,165),(83,146),(73,128),(77,106),(72,91))
    path(deep,72,91,*face,w=5)
    path(grad(78,89,177,113,sun,skin,sh,deep),72,91,*face)
    path(skin,75,95,(82,43,129,49,153,68),(145,91),(118,112),(123,136),(146,142),(130,164),(123,178),(103,180),(90,162),(79,128))
    path(grad(90,56,102,101,sh,sun,skin),75,87,(83,53,109,42,142,65),(133,83),(115,101),(104,99))
    path(sun,76,90,(85,65),(106,65),(93,81),(104,95),(93,91),a=.72)
    path(sh,148,78,(177,78),(167,141),(142,162),(128,175),(143,145),(125,134),(124,116))
    path(deep,157,89,(169,90),(163,138),(150,145),(155,127),(145,113))
    path(blush,78,115,(101,122),(95,143),(82,137))
    path(sun,74,124,(82,116),(96,121),(85,130),(81,139))
    path(grad(121,121,148,140,sun,skin,blush,sh),116,119,(155,112),(148,128),(128,139),(118,135))
    path(shine,120,120,(145,117),(131,124),(122,129),a=.6)
    path(sh,146,127,(127,144),(135,153),(137,141))
    if freckles:
        for i in range(31):
            x = r.uniform(119,144) if i < 22 else r.uniform(80,96)
            oval(sh,x,r.uniform(121,131),r.uniform(.4,1.1),.77,.6)
    for i in range(9):
        x = 143+i*1.1
        path(blush,x,131-i*.8,(x-6,137-i*.55),w=.75,a=.5)
    # Ear with a warm reflected edge.
    tip = (219,78) if k == 'elf' else (187,100)
    path(deep,163,111,(172,102),tip,(185,126,183,142,163,145),(157,137))
    path(grad(166,118,185,135,skin,blush,sh),162,113,(173,103),tip,(185,115,181,139,166,141),(162,134))
    path(sh,166,119,(170,111,176,110,182,108),(176,131),(169,135),(173,122))
    path(sun,166,116,(173,107),tip,w=1.6)
    path(skin,168,130,(176,115),(172,129))
    if female or k in ('bard','rogue','elf','noble'):
        oval(brass,169,138,4,4)
        oval(gilt,168,137,2,2)
        path(gold,168,138,(160,151,173,160,176,142),w=2)
        jewel(166,155,4,accent)
    # Eye sockets and eyelids; far eye foreshortened.
    path(sh,76,97,(90,93),(105,102),(98,119),(87,115),(77,118))
    path(sh,111,102,(142,88),(156,99),(143,116),(121,116),(114,123))
    path(deep,111,108,(131,95),(151,97),(140,108),(116,115))
    for x, y, scale in ((89,109,.75),(132,108,1)):
        c.save()
        c.translate(x,y)
        c.scale(scale,1)
        path(ink,-15,3,(-6,-7,3,-8,15,-3),(19,-5),(12,2),(2,6),(-7,6))
        path('#e1c8aa',-13,3,(-6,-3,3,-4,12,-1),(4,6,-7,5,-13,3))
        oval(ink,-2,.8,5.4,4.65)
        oval(eye,-2,1,4.1,3.7)
        oval(ink,-2,.2,2.5,3.1)
        oval(white,-3.7,-.6,1.2,1.1)
        path(ink,-15,2,(-7,-5,5,-8,16,-3),(7,-2),(-4,-2))
        path(sun,-11,6,(0,8),(11,4),(4,8))
        path(sh,-12,8,(-3,11),(10,7),w=.9)
        path(skin,-16,-2,(-8,-11,4,-10,13,-8),(3,-8),(-7,-6))
        if old:
            path(deep,-9,10,(1,13),(11,8),w=1)
            path(sh,11,4,(21,7),(14,6))
        c.restore()
    brow = hd if not old else _mix(hd,hair,.4)
    b = 96 if female else 93
    c.save()
    if relaxed:
        c.translate(0,-3)
        b += 5
    path(brow,75,96,(81,b-4),(102,100),(103,105),(94,103),(82,97))
    path(brow,113,100,(139,b-5),(156,94),(141,95),(123,104),(114,105))
    for i in range(6):
        path(hair,116+i*4,101-i*1.5,(122+i*4,96-i*1.2),w=1)
    c.restore()
    path(sh,105,99,(101,89),(108,96))
    path(sun,107,94,(116,85),(113,95))
    # Nose, philtrum, and mouth.
    c.save()
    c.translate(106,104)
    c.scale(.9 if female else 1.14,nose)
    c.translate(-106,-104)
    path(sh,111,105,(113,125),(122,136),(118,141),(102,144),(95,139))
    path(grad(98,127,114,132,sun,skin,blush),103,102,(108,104),(111,126),(118,134),(113,138),(104,140),(95,135),(100,123))
    path(sun,103,103,(106,110),(103,126),(99,133),(95,134))
    path(shine,96,134,(101,130),(107,133),(100,135))
    path(deep,96,137,(104,140),(108,139),(102,143))
    path(deep,108,139,(111,134,116,135,118,138),(113,137))
    c.restore()
    path(sh,107,143,(103,150),(112,151))
    path(sun,112,143,(115,149),(110,149))
    path(sh,118,139,(127,145),(131,155),(124,146))
    path(sun,97,142,(94,153),(99,148))
    lip = '#962f37' if female else _mix(sh,blush,.6)
    path(lip,94,155-smile*.6,(102,150),(107,151),(112,149),(128,154-smile),(110,157))
    path(blush,95,155-smile*.6,(124,154-smile),(116,162),(105,163))
    path(deep,93,155-smile*.6,(106,152),(110,154),(117,152),(129,153-smile),(121,155-smile*.5),(109,157))
    path(sun,101,157,(113,158),(108,160))
    path(sh,99,163,(119,162),(107,167))
    path(sun,98,169,(109,166),(119,169),(109,176),(102,175))
    if old:
        for i in range(3):
            path(sh,89,79+i*4,(101,84+i*4,117,77+i*4,131,80+i*4),w=.8,a=.52)
        path(sh,120,136,(134,150),(130,162),w=1.3)
    if k in ('warrior','barbarian','rogue'):
        path(deep,151,76,(139,103),(133,113),(126,139),(134,116),(142,103),a=.8)
        path(sun,152,77,(142,104),(134,117),(128,136),w=1)
    if k == 'barbarian':
        path(main,151,113,(147,134),(130,147),(137,131),(122,135),a=.83)
        path(main,76,117,(92,125),(80,134),a=.83)
    if beard:
        end = 215 if k in ('dwarf','mage','druid') else r.randint(185,202)
        path(grad(87,164,151,184,hair,hd,ink),83,143,(98,164),(116,164),(139,152),(157,115),(163,139),(146,184),(111,end),(94,181))
        for i in range(16):
            x = 91+i*4.4
            y = 166-abs(109-x)*.68
            lock(x,y,x+r.uniform(-8,5),y+21,109+(x-110)*.7,end-abs(x-111)*.68+r.uniform(-4,5),r.uniform(6,14))
        lock(109,143,93,142,87,169,12)
        lock(106,144,126,138,139,165,14)
        lock(102,163,111,167,110,183,8)
        if k == 'dwarf':
            for x in (103,130):
                for i in range(5):
                    lock(x+(-1)**i*6,173+i*8,x,185+i*8,x-(-1)**i*5,188+i*8,12)
                jewel(x,210,6,accent)
    elif not female and k not in ('elf','monk'):
        for i in range(95):
            x = r.uniform(96,147)
            y = r.uniform(143,181)
            if 164-max(x-123,0)*.8 < y < 182-abs(x-114)*.65:
                path(hd,x,y,(x-1,y+2),w=.8,a=.55)
    if not bald and not helmet:
        c.save()
        if hood or k in ('bard','villager'):
            c.new_path()
            c.move_to(69,49)
            c.line_to(160,46)
            c.line_to(179,80)
            c.line_to(179,128)
            c.line_to(60,128)
            c.close_path()
            c.clip()
        path(hd,71,104,(43,42,102,6,151,26),(189,31,205,79,182,104),(165,100),(157,123),(144,77),(117,58),(87,73))
        style = r.randrange(3)
        if style == 0:
            for i in range(10):
                lock(68+i*8,87-i*3,49+i*12,r.randint(-6,19),133+i*7,39+i*4,r.randint(17,27))
            for i in range(8):
                lock(138+i*4,37,174+i*4,42+i*3,159+i*4,r.randint(87,115),r.randint(14,26))
            lock(88,33,73,47,83,83,11)
        elif style == 1:
            for i in range(19):
                x = 68+i*6.8
                y = 31+((x-130)/12)**2+r.uniform(-6,8)
                for j in range(2):
                    oval(hd,x,y+19*j,15,16)
                    lock(x-9,y+14+19*j,x-16,y-22+19*j,x+14,y+2+19*j,13)
            for i in range(12):
                x = 72+i*9
                lock(x,45,x-17,62,x+r.randint(-16,9),r.randint(73,91),17)
        else:
            for i in range(9):
                lock(132+i*3,34,67+i*2,12+i*5,62+i*3,98-i*3+r.randint(-7,7),22-i*.65)
            for i in range(11):
                lock(102+i*3,37,174+i*4,24+i*4,154+i*4,r.randint(84,123),r.randint(13,24))
            lock(120,39,117,75,81,91,15)
            lock(128,36,99,51,100,82,8)
        c.restore()
        if long and not hood:
            lock(151,65,186,125,143,183,14)
            lock(152,66,178,121,151,157,6)
    if bald:
        path(shine,81,69,(87,38,120,35,134,44),(102,44,97,66,81,69),a=.52)
        oval(blush,107,81,5,7)
        oval(gold,106,81,2,4)
    c.restore()
    # Distinct headgear silhouettes.
    if helmet:
        bg = grad(55,70,188,76,iron,steel,silver,steel,iron,steel)
        path(ink,53,99,(56,49,80,15,128,17),(186,17,201,79,190,108),(144,88),(99,79))
        path(bg,56,90,(64,0,187,-8,189,97),(150,85),(97,74))
        path(iron,104,74,(105,51,108,32,128,19),(124,43,119,59,124,77))
        path(gold,94,74,(99,38,105,24,130,18),(113,30,109,53,109,76))
        path(gilt,97,74,(104,29,114,25,127,19),w=2)
        path(iron,55,81,(95,67),(193,86),(190,109),(149,90),(101,83),(53,100))
        path(grad(55,73,190,95,gold,gilt,gold,brass,gold),54,83,(95,69),(192,87),(189,99),(146,86),(97,80),(54,95))
        for i in range(7):
            x = 64+i*19
            y = 75+abs(x-97)*(.35 if x<97 else .19)
            oval(brass,x,y,3,3)
            oval(gilt,x-1,y-1,1.7,1.7)
        path(iron,161,89,(192,95),(178,149),(143,169),(151,130))
        path(grad(150,112,187,123,silver,steel,iron,steel),164,93,(189,97),(175,145),(148,162),(155,132))
        path(gold,164,95,(156,131),(147,162),w=3)
        jewel(175,108,9,accent)
        jewel(101,77,10,accent)
    if hood:
        path(grad(63,43,197,109,light,main,dark,main,dark),35,163,(43,76,59,29,110,17),(164,-10,213,65,210,142),(216,170),(167,196),(185,121,163,78,108,55),(73,69,66,111,35,163))
        path(dark,47,123,(69,48,97,36,134,23),(115,45),(151,60),(201,128),(150,76),(109,53))
        path(light,48,111,(57,72,79,36,117,24),(85,47,78,55,48,111))
        path(accent,47,142,(63,97,70,71,107,52),(166,71,189,118,173,185),w=3)
        path(ink,108,56,(155,80,180,106,166,181),(174,177),(182,112,158,72,108,56))
        if k == 'mage':
            jewel(110,49,12,accent)
    if k in ('noble','elf','priest','druid') and not hood:
        path(brass,66,75,(108,81),(178,62),(143,84),(108,89))
        path(gilt,67,73,(107,83),(178,61),(140,79),(108,86))
        for i in range(-2,4):
            x, y = 108+i*15, 83-abs(i)*4
            if k == 'druid':
                lock(x,y,x+i*7,y-23,x+i*11,y-40,18,main,dark,light)
                oval(gold,x,y,3,3)
            elif k == 'noble':
                path(grad(x-8,y,x+5,y,gilt,gold,brass),x-8,y,(x,y-25+abs(i)*4),(x+7,y),(x,y+4))
        jewel(108,81,9,accent)
    if k in ('bard','villager'):
        path(grad(93,15,120,80,light,main,dark),48,75,(42,34,84,24,112,26),(174,3,218,24,204,63),(164,77),(117,62))
        path(dark,39,78,(89,45,170,45,203,74),(172,84),(116,65))
        path(accent,41,75,(110,43,148,59,193,72),w=3)
        if k=='bard':
            lock(164,66,170,16,235,4,30,accent,brass,gilt)
            jewel(164,65,9,accent)
    # Collar and layered cloth folds.
    trim = gold if k not in ('villager','monk','rogue') else light
    for s in (-1,1):
        c.save()
        c.translate(114,0)
        c.scale(s,1)
        reach = 81 if s>0 else 47
        high = 149 if s>0 else 168
        path(grad(12,201,reach,251,dark,main,dark,ink),-9,238,(reach,high),(reach+16,183),(146,217),(171,291),(-19,290))
        path(grad(0,241,reach,high,dark,main,light),-7,241,(reach-14,193),(reach,high),(reach+14,180),(reach-9,199),(37,213))
        path(trim,0,234,(reach-21,194),(reach,high),w=3)
        for i in range(5):
            x = reach+10+i*11
            y = 186+i*6
            path(main,x,y,(x-23,y+3,17+i*8,235,4+i*15,267),(x-14,y+13))
            path(light,x,y,(x-26,y+4,27+i*8,231,4+i*15,267),w=1.6,a=.48)
        if metal:
            for i in reversed(range(3)):
                y = 180+i*20
                path(iron,reach-25,y+49,(reach-18,y-18,reach+53,y-7,reach+69,y+46),(reach+26,y+32))
                path(grad(reach-18,y,reach+46,y+26,iron,steel,silver,steel,iron),reach-22,y+42,(reach-12,y-15,reach+52,y,reach+64,y+41),(reach+26,y+27))
                path(gold,reach-22,y+42,(reach+26,y+27),(reach+64,y+41),w=3)
                oval(gilt,reach+6,y+20,3,3)
        if k in ('barbarian','druid'):
            for i in range(19):
                x = reach-26+i*5
                y = 181+i*2+r.randint(-8,9)
                lock(x-10,y+34,x-7,y,x+14,y-14,23,'#976449','#442636','#e1b67a')
        c.restore()
    if k in ('rogue','archer'):
        y = 139 if k=='rogue' else 181
        path(grad(100,y,125,239,main,dark,main,ink),69,y+5,(111,y+4),(168,y-12),(184,183),(147,216),(98,231),(77,201))
        path(light,70,y+6,(109,y+3),(170,y-13),(117,y+9))
        path(dark,76,y+21,(107,y+23),(167,y+4),(135,y+23),(111,y+32))
        path(main,82,y+30,(116,212),(170,176),(125,219))
    if k in ('monk','priest'):
        for i in range(17):
            x = 118+(i-8)*8
            y = 237-abs(i-8)**1.65*1.5
            oval(brass,x,y,5,6)
            oval(gold,x-1,y-1,4,4)
            oval(gilt,x-2,y-3,1.5,1.5)
    if k not in ('villager','barbarian','rogue'):
        jewel(151,211,13,accent)
    c.restore()
