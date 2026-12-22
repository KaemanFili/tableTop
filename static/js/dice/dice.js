(() => {
    const button = document.getElementById('roll-dice');
    const panel = document.getElementById('dice-menu');
    const result = document.getElementById('dice-result');
    const animation = diceAnimation.create(document.getElementById('dice-layer'), document.getElementById('dice-status'));
    const notifications = notificationUI.create(document.getElementById('dice-notifications'), document.getElementById('notification-template'));
    const form = document.getElementById('dice-form');
    const inputs = document.getElementById('dice-inputs');
    const groups = document.getElementById('dice-groups');
    const addButton = document.getElementById('add-dice-group');
    const template = document.getElementById('dice-group-template');
    const presets = new Map();
    const definitions = document.getElementById('dice-presets');
    if (definitions) {
        const select = template.content.querySelector('[name="sides"]');
        for (const preset of JSON.parse(definitions.textContent)) {
            presets.set(preset.id, preset);
            select.add(new Option(dieName(preset.name), preset.id));
        }
    }
    const errorMessage = document.getElementById('dice-error');
    const shareRolls = document.getElementById('share-dice-rolls');
    const backdrop = document.getElementById('dice-backdrop');
    const mobile = menuUI.usesTouchControls;
    const menu = menuUI.popover(panel, [button], {
        placement: 'above', backdrop,
        onOpen() {
            boardInput.cancel();
            boardZoom.cancel();
            backdrop.hidden = !mobile();
        },
        onClose() {
            backdrop.hidden = true;
            if (panel.contains(document.activeElement)) document.activeElement.blur();
        },
    });
    backdrop.addEventListener('click', event => {
        event.stopPropagation();
        menu.close();
    });
    let busy = false;
    const ownRequests = new Set();
    const received = new Map();

    function focusTarget(row = groups) {
        return mobile() ? null : row.querySelector('input');
    }

    // Existing packs name standalone rolls. Present them as dice without editing pinned files.
    function dieName(name) {
        return name.replace(/ Roll$/, ' Dice');
    }

    function dieChip(die, negative = false) {
        const chip = document.createElement('span');
        chip.className = 'dice-die';
        if (die.color) chip.style.borderLeftColor = die.color;
        chip.textContent = die.name ? `${die.name} d${die.sides}` : `d${die.sides}`;
        if (die.value !== undefined) chip.append(`: ${negative ? '−' : ''}${die.value}`);
        return chip;
    }

    groups.addEventListener('change', event => {
        if (event.target.name !== 'sides' || !presets.size) return;
        const row = event.target.closest('.dice-group');
        const preset = presets.get(event.target.value);
        const options = row.querySelector('.dice-options');
        const mode = options.querySelector('[name="mode"]');
        options.hidden = !preset;
        row.querySelectorAll('.dice-modifier input, .dice-modifier button').forEach(control => {
            control.disabled = !!preset && !preset.allowModifier;
        });
        mode.replaceChildren(new Option('Normal', 'normal'));
        if (preset) {
            options.querySelector('.dice-breakdown').replaceChildren(...preset.dice.map(d => dieChip(d)));
            if (preset.advantage) mode.add(new Option(`Advantage (+d${preset.advantage.sides})`, 'advantage'));
            if (preset.disadvantage) mode.add(new Option(`Disadvantage (−d${preset.disadvantage.sides})`, 'disadvantage'));
        }
        mode.hidden = mode.disabled = mode.options.length === 1;
        errorMessage.hidden = true;
        menuUI.position(panel, button, {placement: 'above'});
    });

    function addGroup() {
        groups.append(template.content.cloneNode(true));
        updateRemoveButtons();
        return groups.lastElementChild;
    }

    function updateRemoveButtons() {
        groups.querySelectorAll('[data-remove-dice]').forEach(button => {
            button.disabled = groups.children.length === 1;
        });
    }

    function readGroups() {
        let count = 0;
        const selected = [...groups.children].map(row => {
            const qty = row.querySelector('[name="quantity"]').valueAsNumber;
            const die = row.querySelector('[name="sides"]').value;
            const preset = presets.get(die);
            const modifier = preset && !preset.allowModifier ? 0 : row.querySelector('[name="modifier"]').valueAsNumber;
            if (!Number.isInteger(qty) || qty < 1 || !Number.isSafeInteger(modifier) || Math.abs(modifier) > 1000000) {
                throw new Error('Use whole numbers for counts and modifiers.');
            }
            if (preset) {
                const mode = row.querySelector('[name="mode"]').value || 'normal';
                count += qty * (preset.dice.length + (mode === 'normal' ? 0 : 1));
                return {qty, preset: preset.id, mode, modifier};
            }
            count += qty;
            return {qty, sides: Number(die), modifier};
        });
        if (count > 100) {
            throw new Error('Roll up to 100 dice at a time.');
        }
        return selected;
    }

    function rollTitle(message) {
        return message.rollerName
            ? `${message.rollerName} rolled${message.private ? ' privately' : ''}`
            : message.private ? 'Your private roll' : ownRequests.has(message.requestId) ? 'You rolled' : 'A player rolled';
    }

    function showSets(line, group) {
        for (const set of group.sets) {
            const breakdown = document.createElement('div');
            breakdown.className = 'dice-breakdown';
            set.dice.forEach((die, i) => {
                const negative = group.mode === 'disadvantage' && i === set.dice.length - 1;
                breakdown.append(dieChip(die, negative));
            });
            if (set.outcome) {
                const outcome = document.createElement('span');
                outcome.className = 'dice-outcome';
                outcome.textContent = set.outcome;
                breakdown.append(outcome);
            }
            line.append(breakdown);
        }
    }

    function showResults(target, message) {
        target.replaceChildren();
        if (target === result && message.rollerName) {
            const roller = document.createElement('div');
            roller.textContent = rollTitle(message);
            target.append(roller);
        }
        message.groups.forEach(group => {
            const modifier = group.modifier === 0 ? '' : ` ${group.modifier > 0 ? '+' : '−'}${Math.abs(group.modifier)}`;
            const line = document.createElement('div');
            line.className = 'dice-group-result';
            if (group.preset) {
                line.textContent = `${group.qty} × ${dieName(group.name)}${modifier} = ${group.subtotal}`;
                showSets(line, group);
            } else {
                line.textContent = `${group.qty}d${group.sides}${modifier}: [${group.values.join(', ')}]${modifier} = ${group.subtotal}`;
            }
            target.append(line);
        });
        const summary = document.createElement('strong');
        summary.textContent = `Total: ${message.total}`;
        target.append(summary);
    }

    function notify(message) {
        const details = document.createElement('div');
        showResults(details, message);
        notifications.show(rollTitle(message), details);
    }

    function receiveRoll(message) {
        if (received.has(message.id)) return received.get(message.id);
        notify(message);
        showResults(result, message);
        if (presets.size && !panel.hidden) menuUI.position(panel, button, {placement: 'above'});
        const task = animation.play(message);
        received.set(message.id, task);
        if (received.size > 1000) received.delete(received.keys().next().value);
        return task;
    }

    async function roll(selected) {
        if (busy) return;
        busy = true;
        inputs.disabled = true;
        panel.setAttribute('aria-busy', 'true');
        result.textContent = 'Rolling dice…';
        const requestId = Array.from(crypto.getRandomValues(new Uint8Array(16)),
            value => value.toString(16).padStart(2, '0')).join('');
        ownRequests.add(requestId);
        try {
            if (newUnitUpdateSocket.readyState !== WebSocket.OPEN) {
                throw new Error('Reconnecting automatically. Try rolling dice again shortly.');
            }
            const response = await fetch(boardURL(`/dice/roll${shareRolls ? '?gm=true' : ''}`), {
                method: 'POST',
                headers: {'Content-Type': 'application/json'},
                body: JSON.stringify({requestId, groups: selected, private: shareRolls ? !shareRolls.checked : false}),
                signal: AbortSignal.timeout(10000),
            });
            if (!response.ok) throw new Error((await response.text()).trim());
            receiveRoll(await response.json());
        } catch (error) {
            errorMessage.textContent = error.message || 'Could not roll. Try again.';
            errorMessage.hidden = false;
            if (result.textContent === 'Rolling dice…') result.textContent = 'Roll failed.';
        } finally {
            ownRequests.delete(requestId);
            busy = false;
            inputs.disabled = false;
            panel.setAttribute('aria-busy', 'false');
        }
    }

    document.addEventListener('diceRolled', event => receiveRoll(event.detail));
    shareRolls?.addEventListener('change', () => {
        document.getElementById('dice-visibility-hint').textContent = shareRolls.checked
            ? 'Everyone sees your results and animations.'
            : 'Only you see your results and animations.';
    });

    button.addEventListener('click', () => {
        if (panel.hidden) {
            menu.open(button, focusTarget());
        }
        else menu.close();
    });
    addButton.addEventListener('click', () => {
        const row = addGroup();
        menuUI.position(panel, button, {placement: 'above'});
        focusTarget(row)?.focus({preventScroll: true});
    });
    inputs.addEventListener('click', event => {
        const step = event.target.closest('[data-dice-step]');
        if (step) {
            const input = step.closest('.dice-stepper').querySelector('input');
            const value = input.value === '' ? 0 : Number(input.value);
            input.value = Math.max(Number(input.min), Math.min(Number(input.max),
                (Number.isFinite(value) ? Math.trunc(value) : 0) + Number(step.dataset.diceStep)));
            input.dispatchEvent(new Event('input', {bubbles: true}));
            input.dispatchEvent(new Event('change', {bubbles: true}));
            return;
        }
        const remove = event.target.closest('[data-remove-dice]');
        if (!remove || groups.children.length === 1) return;
        remove.closest('.dice-group').remove();
        updateRemoveButtons();
        focusTarget(groups)?.focus({preventScroll: true});
    });
    form.addEventListener('submit', event => {
        event.preventDefault();
        if (busy || !form.reportValidity()) return;
        errorMessage.hidden = true;
        try {
            roll(readGroups());
        } catch (error) {
            errorMessage.textContent = error.message;
            errorMessage.hidden = false;
        }
    });
    addGroup();
})();
