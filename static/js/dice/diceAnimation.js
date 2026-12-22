// Adapter for fixed-result dice animations. The roller owns requests and results.
const diceAnimation = Object.freeze({
    create(layer, status) {
        const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)');
        let renderer;
        let dice = [];
        let fadeTimer;
        let queue = Promise.resolve();
        let queued = 0;

        async function withTimeout(promise, message) {
            let timer;
            try {
                return await Promise.race([promise, new Promise((_, reject) => {
                    timer = setTimeout(() => reject(new Error(message)), 15000);
                })]);
            } finally {
                clearTimeout(timer);
            }
        }

        function load() {
            if (renderer) return renderer;
            renderer = (async () => {
                if (reducedMotion.matches) return null;
                const canvas = document.createElement('canvas');
                const gl = canvas.getContext('webgl');
                if (!gl) {
                    status.textContent = '3D animations unavailable. Rolls still work.';
                    return null;
                }
                gl.getExtension('WEBGL_lose_context')?.loseContext();
                status.textContent = 'Loading dice…';
                try {
                    const {default: DiceBox} = await import('/static/vendor/dice-box-threejs-0.0.12/dice-box-threejs.es.js');
                    const box = new DiceBox(`#${layer.id}`, {
                        sounds: false,
                        shadows: false,
                        theme_colorset: 'white',
                        theme_texture: 'none',
                        theme_material: 'plastic',
                        baseScale: 50,
                        strength: 1,
                    });
                    // The factory builds one mesh per fixed result in notation order,
                    // then reuses those meshes to replay the simulated throw.
                    const factory = box.DiceFactory;
                    const createDie = factory.create.bind(factory);
                    function useColor(index) {
                        const color = dice[index]?.color;
                        if (!/^#[0-9a-f]{6}$/i.test(color)) return factory.applyColorSet(box.colorData);
                        const [r, g, b] = color.slice(1).match(/../g).map(channel => parseInt(channel, 16));
                        const foreground = 0.299 * r + 0.587 * g + 0.114 * b > 128 ? '#000000' : '#FFFFFF';
                        factory.applyColorSet({...box.colorData, background: color, foreground, outline: 'none'});
                    }
                    factory.create = type => {
                        useColor(box.diceList.length);
                        return createDie(type);
                    };
                    // Upstream rebuilds d4 materials and keeps the old result when swapping faces.
                    const swapD4 = box.swapDiceFace_D4.bind(box);
                    box.swapDiceFace_D4 = (die, value) => {
                        useColor(box.diceList.indexOf(die));
                        factory.setMaterialInfo();
                        swapD4(die, value);
                        die.result = [];
                    };
                    await withTimeout(box.initialize(), 'Dice animation could not load');
                    status.textContent = '';
                    return box;
                } catch (error) {
                    console.warn('Could not initialize dice animation:', error);
                    status.textContent = '3D animations unavailable. Rolls still work.';
                    renderer = null;
                    layer.replaceChildren();
                    return null;
                }
            })();
            return renderer;
        }

        async function animate(message) {
            // Animate the actual faces, never the signed modifier or a set's subtotal.
            const faces = message.groups.flatMap(group => group.sets
                ? group.sets.flatMap(set => set.dice)
                : group.values.map(value => ({sides: group.sides, color: group.color, value})));
            const count = faces.reduce((total, die) => total + (die.sides === 100 ? 2 : 1), 0);
            if (count > 20) {
                clearTimeout(fadeTimer);
                layer.style.opacity = '0';
                status.textContent = '3D animation skipped for rolls over 20 dice. All results are shown.';
                return;
            }
            const box = await load();
            if (!box || reducedMotion.matches) return;
            status.textContent = '';
            clearTimeout(fadeTimer);
            layer.style.opacity = '1';
            // The engine combines repeated die types; keep their fixed values in
            // that same order while preserving separate modifier groups in the UI.
            const byType = new Map();
            const addValue = (sides, value, color) => {
                if (!byType.has(sides)) byType.set(sides, []);
                byType.get(sides).push({value, color});
            };
            for (const {sides, value, color} of faces) {
                if (sides === 100) {
                    // Percentile rolls use a tens die and a units die. Their zero
                    // faces are represented by 100 and 10 in the engine.
                    addValue(100, Math.floor((value % 100) / 10) * 10 || 100, color);
                    addValue(10, value % 10 || 10, color);
                } else addValue(sides, value, color);
            }
            const notation = [...byType].map(([sides, values]) => `${values.length}d${sides}`).join('+');
            dice = [...byType.values()].flat();
            const values = dice.map(die => die.value).join(',');
            try {
                await withTimeout(box.roll(`${notation}@${values}`), 'Dice animation did not finish');
            } catch (error) {
                console.warn('Could not animate shared dice roll:', error);
                box.clearDice();
                layer.style.opacity = '0';
            } finally {
                fadeTimer = setTimeout(() => { layer.style.opacity = '0'; }, 2500);
            }
        }

        function play(message) {
            // Results are already displayed. Keep rapid shared rolls from building
            // an unbounded physics-animation backlog on every connected browser.
            if (queued >= 3) return Promise.resolve();
            queued++;
            queue = queue.then(() => animate(message)).catch(error => {
                console.warn('Could not display dice animation:', error);
            }).finally(() => { queued--; });
            return queue;
        }
        return {load, play};
    },
});
