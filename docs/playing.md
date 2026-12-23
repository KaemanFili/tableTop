# Playing on the board

On an [invite-only server](setup-invite.md), the GM uses a password. Players
open an invitation, choose a display name and return in the same browser.
On [account-based servers](authentication.md), the tabletop’s creator is its GM.
A join code admits players to a tabletop, not to the server itself.

Only the [development sandbox](setup-local.md) lets anyone switch between
`/?gm=true` for GM controls and `/` for the player view.

## Set up your first encounter

1. As GM, open **Map Options**. Use **Load Map** for a saved or plugin map.
   On a new Built-in board there are no default maps: choose **Create New Map**,
   upload an image, align the grid and click **Save and Use Map**.
2. Open **Spawn unit**, expand PCs or NPCs and choose an entry to place a copy.
   Drag a token to move it. Right-drag the board or a token to pan your own view.
3. Choose **Save Map** before loading another map, clearing the board or
   stopping the server. After a restart, use **Load Map** to resume.

You can play on a blank grid, but you need a map to save the encounter.
Creating a map saves its background and alignment. **Save Map** captures the
placed tokens, positions, sizes, statuses, framing, pen strokes, fog and visible
rulers. It doesn't save pings or personal settings. Saving a plugin default
creates a map under **Your maps**. Further saves update that copy.

**Load Map** replaces the live board for everyone. **Clear Map** removes the
live background and contents without deleting saved maps. **Delete** in the
map library permanently removes a saved map and its saved encounter. If it was
active, its background disappears but the live tokens and drawings remain.

## Tokens and libraries

Search by name, in any word order. Search ignores case and accents. Large
rosters have **Previous** and **Next** controls. Use **Create copy** to customize
an entry under **Defaults**, or **Create new unit** to save your own template.
Saving a template doesn't spawn it. Deleting a template doesn't remove its
placed copies or tokens on saved boards.

Right-click a placed token to change just that token:

- **↑ / ↓** changes its footprint. Tiny occupies half a square per side,
  Small and Medium one, Large two, Huge three and Gargantuan four.
- **Status** opens six colored circles per row. Hover or focus for names.
  Press Down on **Status** to enter the grid, then Left/Right, Home or End to
  navigate. Choose another status to replace the current one, or select it
  again to clear it. Escape closes the grid, then the menu.
- **Remove** takes the token off the board without deleting the template.

### Uploading artwork

Use PNG, JPEG or GIF up to 4096 × 4096 pixels, with a limit of 5 MiB for a
unit or 10 MiB for a map. For tokens, adjust the circular preview independently
of the token's grid size. Drag the image or use arrow keys; hold Shift for
larger steps. **Fit image** resets zoom and position. **Center image** keeps
the current zoom. Without an upload, a new unit uses the PC or NPC default.

Maps start with five squares of padding per side, so a 20 × 10 image starts
on a 30 × 20 grid. Adjust zoom and padding to fit, up to 128 × 128 squares.
If existing content doesn't fit, increase padding or save and clear the board.

## Tools

Click a tool again or press Escape to return to moving tokens. On phones,
open **Tools** and hold a button still for half a second to see its label.
The eye button hides controls and dice notifications only in your browser.

| Tool | How to use it |
| --- | --- |
| Ruler | Drag to measure at five feet per square. Release to leave a shared measurement; draw again to replace yours. |
| Pen | Drag to draw. Right-click the button for color and thickness. |
| Eraser | Touch any pen stroke to remove the entire stroke, including other players' drawings. |
| Ping | Click to highlight a location briefly for everyone. |
| Fog of war (GM) | Paint to obscure the board for players. GMs see through the fog. Right-click to adjust brush width. |
| Erase fog (GM) | Clear just the brushed area, without affecting pen strokes. |

For details see [menus](menus.md), [movement](movement.md) and [erasers](erasers.md).

## Dice

Open **Roll dice**, choose a **Die** and count, then **Roll all**. Use **Add dice**
to mix groups. Each modifier applies once per row; the limit is 100 physical
dice. Rolls are shared by default. GMs can uncheck **Share my rolls with everyone**
for a private roll.

On Daggerheart tables, choose [Duality Dice](../plugins/daggerheart/README.md#duality-dice)
in that same dropdown. Each pair compares a gold Hope d12 with a purple Fear d12.
Advantage adds a d6 and disadvantage subtracts one from the total, without
changing which d12 wins. Doubles are a critical success with Hope.

## Keyboard shortcuts

Signed-in players can open **Preferences** in the lobby. Choose a utility,
focus **Hotkey**, press a letter or digit with optional Ctrl, Alt/Option,
Shift or Meta, then **Save hotkey**. To remove it, choose **Clear hotkey** and
save. Reload an open board to pick up changes. Settings follow the account
across tabletops; fog shortcuts only work where you're the GM.

Shortcuts ignore typing fields and pause while the controls are hidden. The
modifiers must match exactly. If your browser reserves a combination, try another.
