// Drawing coordinates use grid squares; the DOM owns the rendered grid size.
const boardGeometry = {
    setGrid(definition) {
        // A blank board and maps saved before variable grids use the original size.
        this.width = definition?.gridWidth || 64;
        this.height = definition?.gridHeight || 64;
        const world = document.getElementById('board-world');
        world.style.setProperty('--grid-width', this.width);
        world.style.setProperty('--grid-height', this.height);
        document.getElementById('drawing-layer').setAttribute('viewBox', `0 0 ${this.width} ${this.height}`);
    },

    localPoint(element, event) {
        const bounds = element.getBoundingClientRect();
        return {
            x: (event.clientX - bounds.left) * element.offsetWidth / bounds.width,
            y: (event.clientY - bounds.top) * element.offsetHeight / bounds.height,
        };
    },

    // Screen-space sizes are for hit testing and cursor previews.
    cellSize(grid) {
        const bounds = grid.getBoundingClientRect();
        return {width: bounds.width / this.width, height: bounds.height / this.height};
    },

    // Renderers inside the zoomed world must use unscaled board pixels.
    localCellSize(grid) {
        return {width: grid.offsetWidth / this.width, height: grid.offsetHeight / this.height};
    },

    point(grid, event, precision) {
        const bounds = grid.getBoundingClientRect();
        if (!bounds.width || !bounds.height) return null;
        const round = value => precision === undefined ? value : Number(value.toFixed(precision));
        // Normalize against the whole grid: individual cells may round differently
        // at fractional zoom levels. This also matches the SVG's viewBox.
        return {
            x: round(Math.max(0, Math.min(this.width, (event.clientX - bounds.left) / bounds.width * this.width))),
            y: round(Math.max(0, Math.min(this.height, (event.clientY - bounds.top) / bounds.height * this.height))),
        };
    },
};
boardGeometry.setGrid(null);
