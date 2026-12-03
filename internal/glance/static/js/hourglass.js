// Pixel-art hourglass for the clock widget. The top chamber empties and the bottom one fills
// over the course of each hour, single-pixel grains trickle through the neck, and the whole
// thing flips over when a new hour starts.

const COLUMNS = 15;
const ROWS = 25;
const CELL = 4; // CSS pixels per sand pixel
const CENTER = 7;
const NECK = 12;
const TICK_MS = 70;

const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

// Half-width of the glass interior on each row, widest at the caps and closed at the neck
function halfWidth(y) {
    const distance = Math.abs(y - NECK);
    return Math.min(6, Math.round(Math.pow(distance / (NECK - 1), 0.7) * 6));
}

// Order in which cells hold sand. Top chamber: rows nearest the neck first and, within a row,
// edges before the center, so a partly empty row dips in the middle. Bottom chamber: rows from
// the floor up and center first, so it builds a mound.
function chamberCells(top) {
    const cells = [];
    const rows = top
        ? Array.from({ length: NECK - 1 }, (_, i) => NECK - 1 - i)
        : Array.from({ length: NECK - 1 }, (_, i) => ROWS - 2 - i);

    for (const y of rows) {
        const width = halfWidth(y);
        const row = [];
        for (let x = CENTER - width; x <= CENTER + width; x++) row.push(x);
        row.sort((a, b) => top
            ? Math.abs(b - CENTER) - Math.abs(a - CENTER)
            : Math.abs(a - CENTER) - Math.abs(b - CENTER));
        for (const x of row) cells.push([x, y]);
    }

    return cells;
}

const topCells = chamberCells(true);
const bottomCells = chamberCells(false);
const totalGrains = topCells.length;

// Small fixed per-pixel brightness variation so the sand looks grainy rather than flat
function grainShade(x, y) {
    const noise = Math.sin(x * 12.9898 + y * 78.233) * 43758.5453;
    return 0.82 + (noise - Math.floor(noise)) * 0.3;
}

function readColor(variable) {
    const probe = document.createElement("div");
    probe.style.display = "none";
    probe.style.color = `var(${variable})`;
    document.body.appendChild(probe);
    const channels = getComputedStyle(probe).color.match(/[\d.]+/g) || [255, 255, 255];
    probe.remove();
    return channels.slice(0, 3).map(Number);
}

export function setupHourglass(container) {
    const canvas = container.querySelector("canvas");
    const ctx = canvas.getContext("2d");
    const dpr = Math.min(window.devicePixelRatio || 1, 2);

    canvas.style.width = `${COLUMNS * CELL}px`;
    canvas.style.height = `${ROWS * CELL}px`;
    canvas.width = COLUMNS * CELL * dpr;
    canvas.height = ROWS * CELL * dpr;
    ctx.scale(dpr, dpr);

    let colors;
    const readColors = () => {
        colors = {
            sand: readColor("--color-primary"),
            glass: readColor("--color-text-subdue"),
            frame: readColor("--color-text-base"),
        };
    };

    const falling = []; // y positions of grains currently dropping through the neck
    let lastHour = new Date().getHours();
    let lastTick = 0;

    const pixel = ([r, g, b], x, y, alpha = 1, shade = 1) => {
        ctx.fillStyle = `rgba(${r * shade}, ${g * shade}, ${b * shade}, ${alpha})`;
        ctx.fillRect(x * CELL, y * CELL, CELL, CELL);
    };

    const draw = (now) => {
        const progress = (now.getMinutes() * 60 + now.getSeconds()) / 3600;
        const grainsTop = Math.round(totalGrains * (1 - progress));
        const grainsBottom = totalGrains - grainsTop;

        ctx.clearRect(0, 0, COLUMNS * CELL, ROWS * CELL);

        // Frame caps and glass walls
        for (let x = 0; x < COLUMNS; x++) {
            pixel(colors.frame, x, 0);
            pixel(colors.frame, x, ROWS - 1);
        }

        for (let y = 1; y < ROWS - 1; y++) {
            const width = halfWidth(y);
            pixel(colors.glass, CENTER - width - 1, y, 0.7);
            pixel(colors.glass, CENTER + width + 1, y, 0.7);
            for (let x = CENTER - width; x <= CENTER + width; x++) pixel(colors.glass, x, y, 0.06);
        }

        for (let i = 0; i < grainsTop; i++) {
            const [x, y] = topCells[i];
            pixel(colors.sand, x, y, 1, grainShade(x, y));
        }

        let pileTop = ROWS - 1;
        for (let i = 0; i < grainsBottom; i++) {
            const [x, y] = bottomCells[i];
            pixel(colors.sand, x, y, 1, grainShade(x, y));
            if (x === CENTER) pileTop = Math.min(pileTop, y);
        }

        for (const y of falling) {
            if (y < pileTop) pixel(colors.sand, CENTER, y, 0.9);
        }

        return { grainsTop, pileTop };
    };

    const tick = (time) => {
        requestAnimationFrame(tick);
        if (time - lastTick < TICK_MS) return;
        lastTick = time;

        const now = new Date();

        if (now.getHours() !== lastHour) {
            lastHour = now.getHours();
            falling.length = 0;
            container.classList.remove("clock-hourglass-flip");
            void container.offsetWidth; // restart the animation
            container.classList.add("clock-hourglass-flip");
        }

        const { grainsTop, pileTop } = draw(now);

        // Advance grains through the neck; they vanish into the pile when they reach it
        for (let i = falling.length - 1; i >= 0; i--) {
            falling[i]++;
            if (falling[i] >= pileTop) falling.splice(i, 1);
        }

        if (grainsTop > 0 && Math.random() < 0.45) falling.push(NECK);
    };

    readColors();

    if (reducedMotion) {
        const redraw = () => draw(new Date());
        redraw();
        setInterval(redraw, 60 * 1000);
    } else {
        requestAnimationFrame(tick);
    }

    // Pick up theme changes made with the theme picker
    new MutationObserver(() => requestAnimationFrame(() => {
        readColors();
        if (reducedMotion) draw(new Date());
    })).observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-scheme"] });
}
