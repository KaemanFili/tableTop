# TODO

## Ruleset-aware combat companion

Add a **GM-only “Run combat”** button to the board that opens a companion **Combat** page. Populate it from the units currently placed on that board, keeping duplicate creatures as distinct combatants. Let the GM use it alongside the board without changing token positions.

### Shared combat workspace

- Board-linked combatants with creature details.
- Abilities and available rolls, with roll controls beside the relevant ability.
- Editable resources, conditions, and notes.
- GM-only controls and a clear way back to the board.

### Ruleset-specific behavior

Initiative must be a ruleset feature, not the foundation of the tracker.

- **D&D 5e:** initiative order, rounds, current turn, actions, bonus actions, reactions, HP, AC, attacks, damage, saves, and ability checks.
- **Daggerheart:** spotlight-based flow rather than fixed initiative, with its own resources and action structure.
- **Generic:** manual tracking without enforcing either system's combat flow.

The board's selected plugin could define combat rules and creature data. The companion page should adapt to that plugin instead of displaying an initiative table for every ruleset.

### Data and design considerations

- Units currently store appearance, name, size, and status, not creature statistics or abilities. Add explicit combat data rather than inferring statistics from creature names.
- Define how combat data connects reusable library definitions to individual placed tokens.
- Decide whether board additions/removals update an active encounter automatically or require an explicit refresh.
- Decide how encounter state persists, how multiple GM tabs synchronize, and what ending combat resets.
- Enforce GM permissions on server endpoints, not just button visibility.
- Define the shared workspace first, then choose one ruleset to implement fully. Do not claim that a generic tracker automatically supports every system.
- Prepare and review a product specification and implementation plan before coding; this entry records the concept, not an approved implementation plan.
