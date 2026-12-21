(() => {
    let dispose = () => {};

    function setup() {
        dispose();
        dispose = () => {};
        const form = document.getElementById('create-map-form');
        if (!form) return;
        const file = document.getElementById('map-image');
        const image = document.getElementById('map-preview-image');
        const width = document.getElementById('map-width');
        const height = document.getElementById('map-height');
        const x = document.getElementById('map-offset-x');
        const y = document.getElementById('map-offset-y');
        const zoom = document.getElementById('map-zoom');
        const zoomValue = document.getElementById('map-zoom-value');
        const fit = document.getElementById('fit-map-image');
        const center = document.getElementById('center-map-image');
        const preview = document.getElementById('map-preview');
        const board = document.getElementById('map-preview-board');
        const padding = document.getElementById('map-padding');
        const gridSize = document.getElementById('map-grid-size');
        const error = document.getElementById('map-preview-error');
        const cell = 16;
        const round = value => Number(value.toFixed(3));
        let url = null;
        let baseWidth, baseHeight, columns, rows;
        let drag = null;

        function position(left, top) {
            x.value = round(Math.max(0, Math.min(columns - Number(width.value), left)));
            y.value = round(Math.max(0, Math.min(rows - Number(height.value), top)));
            image.style.left = `${Number(x.value) * cell}px`;
            image.style.top = `${Number(y.value) * cell}px`;
        }
        function centerImage() {
            position((columns - Number(width.value)) / 2, (rows - Number(height.value)) / 2);
            preview.scrollTo((columns * cell - preview.clientWidth) / 2, (rows * cell - preview.clientHeight) / 2);
        }
        function resize(preservePosition = false) {
            if (image.hidden || !padding.validity.valid) return;
            const margin = padding.valueAsNumber;
            const available = 128 - 2 * margin;
            // Keep the slider on whole percentages and never exceed the grid limit.
            zoom.max = Math.min(4, Math.floor(100 * available / Math.max(baseWidth, baseHeight)) / 100);
            const scale = zoom.valueAsNumber;
            width.value = Math.max(0.1, round(baseWidth * scale));
            height.value = Math.max(0.1, round(baseHeight * scale));
            columns = Math.ceil(Number(width.value)) + 2 * margin;
            rows = Math.ceil(Number(height.value)) + 2 * margin;
            board.style.width = `${columns * cell}px`;
            board.style.height = `${rows * cell}px`;
            image.style.width = `${Number(width.value) * cell}px`;
            image.style.height = `${Number(height.value) * cell}px`;
            zoomValue.value = `${Math.round(scale * 100)}%`;
            gridSize.value = `Grid: ${columns} × ${rows}`;
            if (preservePosition) position(Number(x.value), Number(y.value));
            else centerImage();
        }
        zoom.addEventListener('input', () => resize());
        padding.addEventListener('input', () => resize());
        fit.addEventListener('click', () => {
            zoom.value = '1';
            resize();
        });
        center.addEventListener('click', centerImage);
        preview.addEventListener('keydown', event => {
            if (image.hidden) return;
            const direction = {ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1]}[event.key];
            if (!direction) return;
            event.preventDefault();
            const step = event.shiftKey ? 1 : 0.25;
            position(Number(x.value) + direction[0] * step, Number(y.value) + direction[1] * step);
        });
        file.addEventListener('change', () => {
            if (url) URL.revokeObjectURL(url);
            image.hidden = true;
            error.hidden = true;
            zoom.disabled = fit.disabled = center.disabled = true;
            gridSize.value = '';
            drag = null;
            file.setCustomValidity('');
            const upload = file.files[0];
            if (!upload) return;
            if (upload.size > 10 * 1024 * 1024) {
                error.textContent = 'Choose an image up to 10 MB.';
                error.hidden = false;
                file.setCustomValidity(error.textContent);
                return;
            }
            url = URL.createObjectURL(upload);
            file.setCustomValidity('Please wait for the image preview to load.');
            image.src = url;
        });
        image.addEventListener('load', () => {
            const preserveFit = form.dataset.preserveFit === 'true';
            const scale = Math.min(1 / 40, 128 / image.naturalWidth, 128 / image.naturalHeight);
            baseWidth = preserveFit ? Number(width.value) : image.naturalWidth * scale;
            baseHeight = preserveFit ? Number(height.value) : image.naturalHeight * scale;
            zoom.max = '4';
            zoom.value = '1';
            zoom.disabled = fit.disabled = center.disabled = false;
            file.setCustomValidity('');
            form.dataset.preserveFit = 'false';
            image.hidden = false;
            resize(preserveFit);
        });
        image.addEventListener('error', () => {
            error.textContent = 'This image could not be previewed. Choose another image.';
            error.hidden = false;
            file.setCustomValidity(error.textContent);
            image.hidden = true;
        });
        image.addEventListener('mousedown', event => {
            if (event.button !== 0) return;
            event.preventDefault();
            preview.focus({preventScroll: true});
            drag = {mouseX: event.clientX, mouseY: event.clientY, x: Number(x.value), y: Number(y.value),
                scrollX: preview.scrollLeft, scrollY: preview.scrollTop};
        });
        function move(event) {
            if (!drag) return;
            position(drag.x + (event.clientX - drag.mouseX + preview.scrollLeft - drag.scrollX) / cell,
                drag.y + (event.clientY - drag.mouseY + preview.scrollTop - drag.scrollY) / cell);
        }
        const finish = () => { drag = null; };
        document.addEventListener('mousemove', move);
        document.addEventListener('mouseup', finish);
        window.addEventListener('blur', finish);
        dispose = () => {
            if (url) URL.revokeObjectURL(url);
            document.removeEventListener('mousemove', move);
            document.removeEventListener('mouseup', finish);
            window.removeEventListener('blur', finish);
        };
    }
    document.addEventListener('htmx:afterSwap', event => {
        if (event.detail.target.id === 'map-editor') setup();
    });
    document.getElementById('map-editor')?.addEventListener('mapEditorClosed', () => dispose());
    setup();
})();
