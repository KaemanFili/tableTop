"""Assign generic illustration subjects, never a publisher's character likeness."""
import colorsys
import re

FAMILIES = {
    'people': 'warrior knight mage rogue archer priest bard druid barbarian noble dwarf elf villager monk',
    'monsters': 'dragon serpent dinosaur demon goblin orc giant troll undead vampire ghost cyclops aberration',
    'beasts': 'wolf bear feline boar horse stag rodent ape bat bird owl fish shark spider insect crab frog octopus',
    'arcana': 'golem plant mushroom fire ice storm water earth ooze celestial faerie trap hazard ship cart army',
}
FAMILY = {kind: family for family, kinds in FAMILIES.items() for kind in kinds.split()}

# Specific species before modifiers such as giant, elemental, or a profession.
RULES = {
    'vampire': 'vampir|dhampir|nosferatu',
    'undead': 'undead|zombi|skelet|mummy|mummif|ghoul|ghast|wight|revenant|lich$|demilich|dracolich|skull|withered|boneclaw|entombed|deathknight|dracolisk|graveknight',
    'ghost': 'ghost|haunt|shade$|apparition|poltergeist|banshee|wraith|spectr|specter|phantom|shadow$|spirit$|wisp$',
    'dragon': 'archdragon|dragon$|dragons$|wyrm|greatwyrm|wyvern|drake$|draconic|hydra|linnorm|kobold|dragonborn|pseudodragon|ragebred|dragonkin',
    'serpent': 'snake|adder$|asp$|serpent|viper|python|cobra|worm$|worms$|naga|yuan|constrictor|basilisk|couatl|leech|centipede|anaconda',
    'dinosaur': 'dinosaur|allosaur|brontosaur|ankylosaur|tyrannosaur|triceratops|raptor|stegosaur|crocodile|lizard|alligator|iguan|saurian|xulgath|deinonychus|pteranodon|turtle|gecko|chameleon|reptile',
    'wolf': 'wolf|werewolf|wolves|warg|hound|jackal|fox$|dog$|dogs$|mastiff|hyena|gnoll|canine|coyote|worg|kitsune',
    'owl': 'owl|owls$',
    'bear': 'bear$|bears$|grizzly|ursine|panda',
    'feline': 'tiger|panther|leopard|lynx|cat$|cats$|catfolk|lion$|lions$|cougar|jaguar|tabaxi|sphinx|manticore|feline|leonin|saber|smilodon|rakshasa',
    'boar': 'boar|pig$|hog$|warthog|swine|behemoth|hippo|rhinoceros|rhino$|bison|bull$|aurochs|minotaur',
    'horse': 'horse|pony|stallion|mount$|warhorse|steed|unicorn|pegasus|nightmare$|kelpie|centaur|donkey|camel|zebra|mule$',
    'stag': 'deer|stag$|elk$|ram$|moose|goat|sheep|satyr|buck$|antelope|ibex|caribou',
    'rodent': 'rat$|rats$|ratfolk|wererat|mouse|mice|rabbit|hare$|otter|mole$|weasel|badger|porcupine|lepus|squirrel|beaver|skunk',
    'ape': 'ape$|monkey|gorilla|baboon|yeti|chimp|primate|orangutan',
    'bat': 'bat$|bats$|werebat',
    'bird': 'bird|hawk|eagle|phoenix|vulture|raven$|crow$|harpy|griff|hippogriff|gull|chicken|roc$|rooster|swan|falcon|tengu|kenku|aarakocra|heron|parrot|feather|stirge|axebeak|pigeon',
    'octopus': 'octop|squid|kraken|cephilith|tentacle|nautilus|illithid|flayer|cephalopod|aboleth|cuttlefish',
    'shark': 'shark|dolphin|whale|orca$|leviathan|megalodon',
    'fish': 'fish|piranha|eel$|barracuda|trout|merfolk|mermaid|merman|angler|sahuagin|triton|koi$',
    'spider': 'spider|tarantula|scorpion|drider|arachnid|webspinner|ettercap|tick$',
    'crab': 'crab|crayfish|lobster|shrimp|crustacean',
    'frog': 'toad|frog|amphibian|bullywug|slaad|grung|newt$',
    'insect': 'insect|swarm|bug$|mosquito|hornet|fly$|flies$|moth$|mantis|beetle|wasp|ant$|ants$|locust|maggot|bee$|roach|cockroach|cicada|scarab|mite$|butterfly|bees$',
    'mushroom': 'fungus|fungal|spore|mushroom|fungi|myconid|mold$|puffball',
    'plant': 'treant|tree$|awakened|vine$|vines$|plant|bloom|thorn|dryad|woodwraith|leshy|sapling|shrub|root$|bramble|cactus|blight$|arboreal|ent$|flower|creeper',
    'ooze': 'ooze|jelly|slime|sludge|gelatinous|pudding|oblex|amoeba|plasma',
    'golem': 'golem|animated|clockwork|automaton|robot|construct|sentient|statue|gargoyle|machin|android|scarecrow|doll|modron|drone|colossus|mechanical|soulbound|warforged',
    'cyclops': 'cyclop|one-eyed|ettin',
    'goblin': 'goblin|hobgoblin|gremlin|redcap|bugbear|bugboar|jinkin|halfling|gnome',
    'orc': 'orc$|orcs$|orog|half-orc',
    'troll': 'troll|ogre|oni$|hag$|hags$|ettin|fomorian',
    'giant': 'giant$|giants$|titan$|goliath|gargantuan',
    'demon': 'demon|devil|fiend|infernal|diabolic|imp$|hellion|balor|succub|incub|tiefling|pitlord|yugoloth|daemon|satan|abyssal|hellspawn|mephit',
    'aberration': 'aberr|horror|eye$|stalker|tentacl|beholder|gazer|chaos|devourer|monstrosity|outer$|mutant|eldritch|oozeling|fleshwarp',
    'celestial': 'celestial|seraph|angel|archon|aasimar|deva$|solar$|empyrean|divine|valkyr|azata',
    'faerie': 'faerie|fairy|fairies|fey|pixie|sprite|nymph|sylph|eladrin',
    'dwarf': 'dwarf|dwarves|dwarven|duergar',
    'elf': 'elves|elf$|elven|drow$|elfkind|half-elf',
    'archer': 'archer|ranger|poacher|hunter|bows?man|bow$|sharpshooter|marksman|longbow|sniper|scout|slinger|gunslinger',
    'priest': 'priest|cleric|acolyte|zealot|healer|chaplain|prophet|cardinal|abbot|bishop|inquisitor|fanatic|cultist|cult$|deacon|saint$|pilgrim',
    'bard': 'bard$|singer|dancer|performer|poet|actor|jester|musician|minstrel|fiddler|troubadour|harper|acrobat|clown',
    'druid': 'druid|shaman|animist|herbalist|warden|nature|forager|gardener|leshy',
    'rogue': 'assassin|rogue|thief|spy$|bandit|gang|criminal|outlaw|burglar|cutthroat|ambush|saboteur|pickpocket|pickpurse|thug|sneak|smuggler|investigator|trickster|ruffian|scoundrel|ninja|killer|swashbuckler',
    'mage': 'mage$|wizard|witch|sorcer|caster|magus|magi|necrom|abjurer|conjurer|evoker|illusionist|warlock|oracle|summoner|thaumaturge|alchemist|artificer|arcanist|enchanter|elementalist|sage$|scholar|occult|psion|psychic|seer$|inventor|kineticist|runesmith|diviner|apprentice',
    'monk': 'monk|ascetic|brawler|martial|pugilist|boxer|mystic',
    'barbarian': 'barbarian|raider|berserk|savage|brute|gladiator|chieftain|viking|marauder|juggernaut|executioner',
    'knight': 'knight|guardian|champion|paladin|armor|guard|sentinel|crusader|cavalier|elite|legion|sentry|templar|exemplar|marshal|shield|defender|lancer|patrol',
    'noble': 'lord$|prince|princess|king$|queen|emperor|baron|noble|regent|duke|dame$|lady$|courtier|diplomat|aristocrat|consul|mayor|duchess|royal|count$|countess',
    'warrior': 'warrior|fighter|blade|sword|soldier|mercenary|sailor|pirate|general|militia|veteran|admiral|rider|captain|commander|duelist|officer|spearman|bandit|war$|warlord|combatant|recruit|trooper|chief|leader|master$',
    'villager': 'commoner|villager|smith|merchant|farmer|villager|guide|child|peasant|clerk|cook|servant|artisan|baker|innkeeper|sailor|miner|beggar|farmer|laborer|worker|nurse|citizen|prentice|refugee',
    'ice': 'ice$|snow|winter|frost|cold$|glacier|blizzard|rime',
    'water': 'water|ocean|wave|tide|river|sea$|brine|rain$|whirlpool|aqua',
    'storm': 'wind|cloud|air$|breath|tempest|storm|electric|lightning|thunder|whirlwind|cyclone',
    'fire': 'fire|ember|flame|magma|lava|inferno|cinder|blaze|burning|salamander|smoke|phoenix|efreet|pyro',
    'earth': 'earth|sand$|stone|mud$|rock$|mountain|metal|dust$|crystal|boulder|elemental',
}
PATTERNS = [(kind, re.compile(r'\b(?:' + words.replace('$', r'\b') + ')')) for kind, words in RULES.items()]
TRAITS = {'undead':'undead', 'dragon':'dragon', 'fiend':'demon', 'plant':'plant', 'fungus':'mushroom',
          'construct':'golem', 'celestial':'celestial', 'animal':'wolf', 'beast':'bear', 'fey':'faerie',
          'aberration':'aberration', 'ooze':'ooze', 'aquatic':'fish', 'fire':'fire', 'air':'storm',
          'water':'water', 'earth':'earth', 'dinosaur':'dinosaur', 'spirit':'ghost', 'humanoid':'villager'}


def classify(unit, rng):
    name = unit['name'].casefold().split(' (')[0]
    key = unit['key']
    if key.startswith('hazard-'):
        return 'trap' if re.search('trap|blade|spike|pit|door|bolt|dart|spear|blade|arrow|net |gear', name) else 'hazard'
    if key.startswith('vehicle-'):
        return 'ship' if re.search('boat|barge|sail|ship|galley|raft|cutter|canoe|sea|carrack|sloop|whale|yacht', name) else 'cart'
    if key.startswith('army-'):
        return 'army'
    # Match the particular creature rather than a size adjective.
    for kind, pattern in PATTERNS:
        if pattern.search(name):
            return kind
    for trait, kind in TRAITS.items():
        if trait in unit.get('traits', ()):
            return kind
    if key.startswith('familiar-'):
        return rng.choice(['bird','feline','owl','rodent'])
    if unit['unitType'] == 'pc':
        return rng.choice(FAMILIES['people'].split())
    if unit['size'] in ('huge', 'gargantuan'):
        return rng.choice(['giant','troll','demon','aberration','golem','dragon'])
    if unit['size'] == 'tiny':
        return rng.choice(['faerie','insect','rodent','bat','goblin'])
    return rng.choice(FAMILIES['people'].split() + ['orc','troll','demon','ghost','aberration'])


# Hue in degrees, saturation and lightness for specific materials and species.
NATURAL = {
    'wolf':(211,.16,.46), 'bear':(27,.40,.35), 'feline':(33,.62,.54), 'horse':(21,.47,.43),
    'boar':(14,.32,.39), 'stag':(31,.44,.46), 'rodent':(32,.27,.46), 'ape':(21,.19,.34),
    'bat':(266,.20,.35), 'owl':(33,.28,.56), 'frog':(90,.55,.46), 'shark':(208,.35,.50),
    'goblin':(83,.42,.43), 'orc':(98,.32,.41), 'troll':(107,.28,.39), 'undead':(38,.29,.63),
    'ghost':(180,.45,.59), 'demon':(7,.56,.40), 'plant':(107,.47,.38), 'water':(192,.68,.43),
    'storm':(225,.43,.50), 'ice':(195,.55,.61), 'fire':(18,.91,.51), 'earth':(29,.34,.40),
    'celestial':(45,.65,.59), 'vampire':(340,.51,.35), 'dinosaur':(98,.39,.41),
}
DYES = {'red':(3,.68,.45), 'blue':(214,.68,.46), 'green':(127,.53,.38), 'gold':(40,.75,.55),
        'yellow':(49,.78,.54), 'silver':(208,.15,.70), 'white':(205,.13,.78), 'black':(242,.19,.22),
        'bronze':(34,.57,.45), 'brass':(45,.58,.54), 'copper':(22,.63,.50), 'purple':(273,.50,.41),
        'emerald':(155,.68,.38), 'ruby':(349,.70,.44), 'amethyst':(279,.56,.47), 'sapphire':(222,.72,.45)}


def tint(hue, saturation, lightness):
    return '#%02x%02x%02x' % tuple(round(255*x) for x in colorsys.hls_to_rgb(hue%360/360, lightness, saturation))


def palette(kind, name, rng):
    base = NATURAL.get(kind, (rng.choice([9,24,39,86,140,172,191,211,242,264,314,345]),rng.uniform(.36,.65),rng.uniform(.34,.53)))
    h,s,l = next((DYES[w] for w in name.lower().split() if w in DYES), base)
    h += rng.uniform(-12,12)
    l += rng.uniform(-.055,.055)
    accent = rng.choice([33,43,168,191,207,355])
    return dict(main=tint(h,s,l), dark=tint(h-12,s*.85,l*.38), light=tint(h+9,s*.78,l+.42*(1-l)),
                accent=tint(accent,.88,.63))
