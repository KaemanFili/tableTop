# Pathfinder Second Edition Remaster — token catalog v7

[`7/units.json`](7/units.json) contains 16 player character templates and 491 NPC
entries. PC templates use the class name and default to Medium. Create a copy to
choose a different size for your character. NPCs use the size listed in the source
pack. The count includes separate variants such as spellcasting dragons; it is
not a count of distinct species or printed stat blocks.

[`7/statuses.json`](7/statuses.json) lists 43 distinctly colored conditions, including Cursebound.
Colors are local display choices. Conditions are labels, not automated effects.
The catalog does not reproduce Paizo artwork, descriptive text, rules, or stat blocks.

## Artwork and maps

The [illustration tools](../../tools/portraits/README.md) use shared AI-generated paintings for portraits and eleven [environment maps](7/maps.json) at 40 pixels per square. All images are local to this pack.

The second portrait review matched 505 of 507 bundled tokens. The other two keep their previous portraits. The [private v9 catalog](../../docs/plugins.md#expanded-local-catalogs) includes 189 PC entries and 1,208 NPCs from Monster Core, Monster Core 2 and NPC Core.

## Data sources

The catalog uses the public [Foundry VTT Pathfinder system data][source] at commit
`0cf240e8178cf06afbbe57c2814a76982578be81`:

- [Monster Core][monsters]: 491 of 492 NPC records, excluding a named setting-specific character. The catalog uses `name` and
  `system.traits.size.value`. The source codes `tiny`, `sm`, `med`, `lg`, `huge`,
  and `grg` map to Tiny, Small, Medium, Large, Huge, and Gargantuan respectively.
- [Classes][classes]: names from *Pathfinder Player Core* and *Pathfinder Player
  Core 2* only, selected by `system.publication.title` (eight per book).
- [Conditions][conditions]: all names in the pack, 42 from *Player Core* and
  one from *Player Core 2*.

[source]: https://github.com/foundryvtt/pf2e/tree/0cf240e8178cf06afbbe57c2814a76982578be81/packs/pf2e
[monsters]: https://github.com/foundryvtt/pf2e/tree/0cf240e8178cf06afbbe57c2814a76982578be81/packs/pf2e/pathfinder-monster-core
[classes]: https://github.com/foundryvtt/pf2e/tree/0cf240e8178cf06afbbe57c2814a76982578be81/packs/pf2e/classes
[conditions]: https://github.com/foundryvtt/pf2e/tree/0cf240e8178cf06afbbe57c2814a76982578be81/packs/pf2e/conditions

## ORC Notice

This product is licensed under the ORC License located at the Library of Congress
at TX 9-307-067 and available online at various locations. All warranties are
disclaimed as set forth therein.

[ORC License](https://downloads.paizo.com/ORC_License_FINAL.pdf) ·
[Source system notices](https://github.com/foundryvtt/pf2e/blob/0cf240e8178cf06afbbe57c2814a76982578be81/static/licenses/ORCLicense.md) ·
[Book credits at Archives of Nethys](https://2e.aonprd.com/Licenses.aspx)

### Attribution Notice

Source data compiled by the Foundry VTT Pathfinder Second Edition system
contributors from the following Paizo publications:

- *Pathfinder Monster Core* © 2024 Paizo Inc., Authors: Alexander Augunas,
  Dennis Baker, Kate Baker, Joshua Birdsong, Joseph Blomquist, Logan Bonner,
  Jason Bulmahn, James Case, John Compton, Paris Crenshaw, Adam Daigle, Darrin
  Drader, Brian Duckwitz, Robert N. Emerson, Scott Fernandez, Eleanor Ferron,
  Leo Glass, Matthew Goodall, BJ Hensley, Thurston Hillman, Vanessa Hoskins,
  James Jacobs, Jenny Jarzabski, Miko Kallio, Jason Keeley, Jeff Lee, Lyz
  Liddell, Luis Loza, Ron Lundeen, Robert G. McCreary, Philippe-Antoine Menard,
  Jacob W. Michaels, Dave Nelson, Jason Nelson, Tim Nightengale, Stephen
  Radney-MacFarland, Mikhail Rekun, Patrick Renie, Alex Riggs, David N. Ross,
  Michael Sayre, Mark Seifter, Chris S. Sims, Amber Stewart, Jeffrey Swank,
  William Thompson, Jason Tondro, Clark Valentine, Landon Winkler, Tonya
  Woldridge, and Linda Zayas-Palmer.
- *Pathfinder Player Core* © 2023 Paizo Inc., Designed by Logan Bonner, Jason
  Bulmahn, Stephen Radney-MacFarland, and Mark Seifter. Authors: Alexander
  Augunas, Kate Baker, Logan Bonner, Jason Bulmahn, Carlos Cabrera, Calder
  CaDavid, James Case, Eleanor Ferron, Steven Hammond, Joan Hong, Vanessa
  Hoskins, James Jacobs, Jenny Jarzabski, Erik Keith, Dustin Knight, Lyz
  Liddell, Luis Loza, Patchen Mortimer, Dennis Muldoon, Stephen
  Radney-MacFarland, Mikhail Rekun, David N. Ross, Michael Sayre, Mark Seifter,
  Kendra Leigh Speedling, Mark Thompson, Clark Valentine, Andrew White, Landon
  Winkler, and Linda Zayas-Palmer.
- *Pathfinder Player Core 2* © 2024, Paizo Inc.; Authors: Amirali Attar Olyaee,
  Alexander Augunas, Brian Bauman, Joshua Birdsong, Logan Bonner, Jason Bulmahn,
  James Case, Jessica Catalan, John Compton, Paris Crenshaw, Jesse Decker,
  Eleanor Ferron, Fabby Garza Marroquín, Steven Hammond, Sasha Laranoa Harving,
  Joan Hong, Nicolas Hornyak, Vanessa Hoskins, James Jacobs, Jason Keeley,
  Dustin Knight, Avi Kool, Lyz Liddell, Nicolas Logue, Luis Loza, Ron Lundeen,
  Patchen Mortimer, Stephen Radney-MacFarland, Jessica Redekop, Mikhail Rekun,
  Alex Riggs, David N. Ross, Michael Sayre, Mark Seifter, Owen K.C. Stephens,
  Jason Tondro, Clark Valentine, Andrew White, Landon Winkler, and Tonya
  Woldridge.

### Reserved Material

All material reserved under the ORC License remains reserved, including
trademarks, proper names of specific characters and places, artwork, and trade
dress. References to those names identify the corresponding source entries only.
No additional material is expressly designated as Licensed Material.

Pathfinder is a registered trademark of Paizo Inc. This is an independent
community project, not affiliated with or endorsed by Paizo Inc. or Foundry
Gaming LLC.
