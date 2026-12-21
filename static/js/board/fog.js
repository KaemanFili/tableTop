(() => {
    const grid = document.getElementById('grid-container');
    const canvas = document.getElementById('fog-layer');
    const context = canvas.getContext('2d');
    const confirmed = document.createElement('canvas');
    const confirmedContext = confirmed.getContext('2d');
    const confirmedMarks = [];
    let gridWidth, gridHeight;
    const error = document.getElementById('utility-error');
    const pending = new Map();
    let renderFrame = null;
    let owner = null;
    let nextMark = 0;
    let drawing = false;
    let lastPoint = null;
    let batch = null;
    let sendTimer = null;
    const settings = document.getElementById('fog-settings');
    const brushWidth = document.getElementById('fog-width');
    const eraserWidth = document.getElementById('fog-eraser-width');
    const buttons = [document.getElementById('utility-fog'), document.getElementById('utility-fog-eraser')].filter(Boolean);

    const settingsMenu = menuUI.popover(settings, buttons);
    for (const button of buttons) {
        button.addEventListener('contextmenu', event => {
            event.preventDefault();
            finish();
            settingsMenu.open(button, button.id === 'utility-fog' ? brushWidth : eraserWidth);
        });
    }
    for (const input of [brushWidth, eraserWidth].filter(Boolean)) {
        input.addEventListener('input', () => {
            document.getElementById(`${input.id}-value`).textContent = `${input.value} px`;
        });
    }

    for (const [id, covered] of [['fog-cover-board', true], ['fog-clear-board', false]]) {
        document.getElementById(id)?.addEventListener('click', () => {
            finish();
            if (!owner || newUnitUpdateSocket.readyState !== WebSocket.OPEN) {
                error.textContent = 'Could not change fog. Reconnecting automatically; try again shortly.';
                error.hidden = false;
                return;
            }
            newUnitUpdateSocket.send(JSON.stringify({type: 'fogSet', covered, generation: boardGeneration}));
            error.hidden = true;
            settingsMenu.close();
        });
    }

    function resizeFog() {
        if (gridWidth === boardGeometry.width && gridHeight === boardGeometry.height) return;
        gridWidth = boardGeometry.width;
        gridHeight = boardGeometry.height;
        // Keep native resolution for small boards and cap both backing stores.
        const pixels = Math.min(40, 2560 / Math.max(gridWidth, gridHeight));
        canvas.width = confirmed.width = Math.round(gridWidth * pixels);
        canvas.height = confirmed.height = Math.round(gridHeight * pixels);
        // Changing artwork without clearing the board keeps marks in grid coordinates.
        for (const mark of confirmedMarks) paint(confirmedContext, mark);
        renderPending();
    }
    document.addEventListener('boardBoundsChanged', resizeFog);
    resizeFog();

    function paint(target, mark) {
        if (mark.mode === 'fill') {
            target.globalCompositeOperation = 'source-over';
            target.fillStyle = '#111827';
            target.fillRect(0, 0, canvas.width, canvas.height);
            return;
        }
        target.save();
        target.scale(canvas.width / gridWidth, canvas.height / gridHeight);
        target.globalCompositeOperation = mark.mode === 'erase' ? 'destination-out' : 'source-over';
        target.beginPath();
        const first = mark.points[0];
        if (mark.points.length === 1) {
            // Some canvas renderers skip zero-length strokes, even with round caps.
            target.fillStyle = '#111827';
            target.arc(first.x, first.y, mark.width / 2, 0, Math.PI * 2);
            target.fill();
        } else {
            target.strokeStyle = '#111827';
            target.lineWidth = mark.width;
            target.lineCap = 'round';
            target.lineJoin = 'round';
            target.moveTo(first.x, first.y);
            for (let i = 1; i < mark.points.length; i++) target.lineTo(mark.points[i].x, mark.points[i].y);
            target.stroke();
        }
        target.restore();
    }

    function renderPending() {
        context.clearRect(0, 0, canvas.width, canvas.height);
        context.drawImage(confirmed, 0, 0);
        for (const mark of pending.values()) paint(context, mark);
    }

    function queueRender() {
        if (renderFrame !== null) return;
        renderFrame = requestAnimationFrame(() => {
            renderFrame = null;
            renderPending();
        });
    }

    function boardPoint(event) {
        return boardGeometry.point(grid, event, 3);
    }

    function flush() {
        clearTimeout(sendTimer);
        sendTimer = null;
        if (!batch) return;
        if (newUnitUpdateSocket.readyState !== WebSocket.OPEN) {
            error.textContent = 'Could not share fog. Reconnecting automatically; try again shortly.';
            error.hidden = false;
            pending.clear();
            batch = null;
            drawing = false;
            renderPending();
            return;
        }
        newUnitUpdateSocket.send(JSON.stringify(batch));
        batch = null;
    }

    function addPoint(point) {
        if (!point) return;
        if (lastPoint && Math.hypot(point.x - lastPoint.x, point.y - lastPoint.y) < 0.01) return;
        if (!batch) {
            const tool = document.body.dataset.tool;
            batch = {type: 'fogMark', id: String(++nextMark), mode: tool === 'fog-eraser' ? 'erase' : 'paint',
                generation: boardGeneration,
                width: Number(tool === 'fog-eraser' ? eraserWidth.value : brushWidth.value) / 40,
                points: lastPoint ? [lastPoint] : []};
            pending.set(`${owner}/${batch.id}`, batch);
        }
        batch.points.push(point);
        paint(context, {...batch, points: lastPoint ? [lastPoint, point] : [point]});
        lastPoint = point;
        if (batch.points.length === 16) flush();
        else if (!sendTimer) sendTimer = setTimeout(flush, 33);
    }

    function finish() {
        flush();
        drawing = false;
        lastPoint = null;
    }

    function resetDrawing() {
        clearTimeout(sendTimer);
        sendTimer = null;
        drawing = false;
        lastPoint = null;
        batch = null;
        pending.clear();
        confirmedMarks.length = 0;
        confirmedContext.clearRect(0, 0, canvas.width, canvas.height);
        renderPending();
    }
    document.addEventListener('fogReset', resetDrawing);
    document.addEventListener('boardCleared', resetDrawing);
    document.addEventListener('boardResync', resetDrawing);
    document.addEventListener('fogMark', event => {
        const mark = event.detail;
        confirmedMarks.push(mark);
        paint(confirmedContext, mark);
        pending.delete(mark.id);
        queueRender();
    });
    document.addEventListener('rulerSession', event => { owner = event.detail.id; });
    document.addEventListener('rulerDisconnected', () => {
        clearTimeout(sendTimer);
        sendTimer = null;
        owner = null;
        drawing = false;
        lastPoint = null;
        batch = null;
        pending.clear();
        renderPending();
    });
    document.addEventListener('toolChanged', finish);
    boardInput.addEventListener('down', event => {
        if (document.body.dataset.gm !== 'true' || !['fog', 'fog-eraser'].includes(document.body.dataset.tool) || event.button !== 0) return;
        if (!event.target.closest('#grid-container, #unitOverlay .unit')) return;
        event.preventDefault();
        if (!owner || newUnitUpdateSocket.readyState !== WebSocket.OPEN) {
            error.textContent = 'Could not share fog. Reconnecting automatically; try again shortly.';
            error.hidden = false;
            return;
        }
        finish();
        drawing = true;
        error.hidden = true;
        addPoint(boardPoint(event));
        flush();
    });
    boardInput.addEventListener('move', event => {
        if (drawing) addPoint(boardPoint(event));
    });
    boardInput.addEventListener('up', event => {
        if (!drawing || event.button !== 0) return;
        addPoint(boardPoint(event));
        finish();
    });
    boardInput.addEventListener('cancel', finish);
    window.addEventListener('blur', finish);
})();
