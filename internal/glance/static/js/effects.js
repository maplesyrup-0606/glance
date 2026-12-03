// Vanilla ports of a few React Bits (https://reactbits.dev) effects:
// Particles (background), SpotlightCard + GlareHover + TiltedCard + Magnet (bookmark tiles),
// ShinyText (widget titles), CountUp (server stats) and DecryptedText (current page name).
// The soft-aurora background is React Bits' own component, bundled from web/react-bits/.

const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
const finePointer = window.matchMedia("(hover: hover) and (pointer: fine)").matches;

export function setupEffects(options) {
    if (!options) return;

    if (options.background === "particles") setupParticlesBackground();
    if (options.background === "soft-aurora") setupSoftAuroraBackground();
    if (options.tiles) setupTileEffects();
    if (options.text) setupTextEffects();
}

// Custom properties hold unresolved var() chains, so let the browser resolve them on a probe element
function readThemeColor(variable) {
    const probe = document.createElement("div");
    probe.style.display = "none";
    probe.style.color = `var(${variable})`;
    document.body.appendChild(probe);
    const color = getComputedStyle(probe).color;
    probe.remove();

    const channels = color.match(/[\d.]+/g);
    return channels ? channels.slice(0, 3).map(Number) : [255, 255, 255];
}

function setupParticlesBackground() {
    const canvas = createBackgroundCanvas();

    const ctx = canvas.getContext("2d");
    const count = window.innerWidth < 800 ? 90 : 200;

    // Points spread evenly through a unit sphere
    const particles = Array.from({ length: count }, () => {
        const theta = Math.random() * Math.PI * 2;
        const phi = Math.acos(2 * Math.random() - 1);
        const r = Math.cbrt(Math.random());

        return {
            x: r * Math.sin(phi) * Math.cos(theta),
            y: r * Math.sin(phi) * Math.sin(theta),
            z: r * Math.cos(phi),
            size: 0.6 + Math.random() * 1.6,
            phase: Math.random() * Math.PI * 2,
            colorIndex: Math.random() < 0.35 ? 0 : 1,
        };
    });

    let colors = [];
    let width = 0, height = 0;
    let mouseX = 0, mouseY = 0, targetX = 0, targetY = 0;
    let angle = 0, last = performance.now(), frameId = null;

    const readColors = () => {
        colors = [readThemeColor("--color-primary"), readThemeColor("--color-text-subdue")];
    };

    const resize = () => {
        const dpr = Math.min(window.devicePixelRatio || 1, 2);
        width = window.innerWidth;
        height = window.innerHeight;
        canvas.width = width * dpr;
        canvas.height = height * dpr;
        ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const draw = (time) => {
        const dt = Math.min(time - last, 50);
        last = time;
        angle += dt * 0.00004;
        mouseX += (targetX - mouseX) * 0.03;
        mouseY += (targetY - mouseY) * 0.03;

        ctx.clearRect(0, 0, width, height);

        const spread = Math.max(width, height) * 0.6;
        const fov = 1.6;
        const cosA = Math.cos(angle), sinA = Math.sin(angle);
        const tilt = 0.35 + mouseY * 0.15;
        const cosT = Math.cos(tilt), sinT = Math.sin(tilt);

        for (const p of particles) {
            const x = p.x * cosA - p.z * sinA;
            let z = p.x * sinA + p.z * cosA;
            const y = p.y * cosT - z * sinT;
            z = p.y * sinT + z * cosT;

            const scale = fov / (fov + z);
            const sx = width / 2 + (x + mouseX * 0.06) * scale * spread;
            const sy = height / 2 + (y + mouseY * 0.06) * scale * spread;
            const twinkle = 0.75 + 0.25 * Math.sin(time * 0.001 + p.phase);
            const alpha = (0.15 + 0.45 * (1 - (z + 1) / 2)) * twinkle;
            const [r, g, b] = colors[p.colorIndex];

            ctx.fillStyle = `rgba(${r}, ${g}, ${b}, ${alpha.toFixed(3)})`;
            ctx.beginPath();
            ctx.arc(sx, sy, p.size * scale, 0, Math.PI * 2);
            ctx.fill();
        }

        frameId = reducedMotion ? null : requestAnimationFrame(draw);
    };

    const start = () => {
        if (frameId !== null) return;
        last = performance.now();
        frameId = requestAnimationFrame(draw);
    };

    const stop = () => {
        cancelAnimationFrame(frameId);
        frameId = null;
    };

    readColors();
    resize();
    start();

    // With reduced motion only a single static frame is drawn, so redraw it when something changes
    window.addEventListener("resize", () => { resize(); if (reducedMotion) start(); });

    // Don't burn GPU on a tab nobody is looking at
    document.addEventListener("visibilitychange", () => {
        if (document.hidden) stop(); else start();
    });

    if (finePointer) {
        window.addEventListener("pointermove", (e) => {
            targetX = e.clientX / width * 2 - 1;
            targetY = e.clientY / height * 2 - 1;
        }, { passive: true });
    }

    onThemeChange(() => {
        readColors();
        if (reducedMotion) start();
    });
}

// Calls back after the theme picker swaps the theme
function onThemeChange(callback) {
    const observer = new MutationObserver(() => requestAnimationFrame(callback));
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme", "data-scheme"] });
    const themeStyle = document.getElementById("theme-style");
    if (themeStyle) observer.observe(themeStyle, { childList: true, characterData: true, subtree: true });
}

function createBackgroundCanvas() {
    const canvas = document.createElement("canvas");
    canvas.className = "effects-background";
    canvas.setAttribute("aria-hidden", "true");
    document.body.prepend(canvas);
    document.documentElement.classList.add("effects-has-background");
    return canvas;
}

// Blends two [r, g, b] colors, used to derive a lighter companion from the theme's primary
function mixColors(a, b, amount) {
    return a.map((channel, i) => channel + (b[i] - channel) * amount);
}

async function setupSoftAuroraBackground() {
    const container = document.createElement("div");
    container.className = "effects-background";
    container.setAttribute("aria-hidden", "true");
    document.body.prepend(container);
    document.documentElement.classList.add("effects-has-background");

    let mountSoftAurora;
    try {
        ({ mountSoftAurora } = await import("./vendor/soft-aurora.js"));
    } catch (error) {
        console.error("Could not load the soft-aurora background, falling back to particles:", error);
        container.remove();
        setupParticlesBackground();
        return;
    }

    const hex = (color) => "#" + color.map((c) => Math.round(c).toString(16).padStart(2, "0")).join("");

    // Bands of the theme's primary color with a pale tint of it on top, no other hues
    const render = () => {
        const primary = readThemeColor("--color-primary");
        const highlight = readThemeColor("--color-text-highlight");

        mountSoftAurora(container, {
            color1: hex(mixColors(primary, highlight, 0.6)),
            color2: hex(primary),
            brightness: 0.8,
            speed: 0.4,
            // The background sits behind the page with pointer-events disabled, so it can't see the mouse
            enableMouseInteraction: false,
        });
    };

    render();
    onThemeChange(render);
}

function setupTileEffects() {
    document.documentElement.classList.add("effects-tiles");
    if (!finePointer || reducedMotion) return;

    for (const tile of document.querySelectorAll(".bookmarks-tile")) {
        let frameId = null;

        tile.addEventListener("pointermove", (e) => {
            const rect = tile.getBoundingClientRect();
            const px = (e.clientX - rect.left) / rect.width;
            const py = (e.clientY - rect.top) / rect.height;

            cancelAnimationFrame(frameId);
            frameId = requestAnimationFrame(() => {
                tile.style.setProperty("--effects-x", `${px * 100}%`);
                tile.style.setProperty("--effects-y", `${py * 100}%`);

                const rotateX = (0.5 - py) * 14;
                const rotateY = (px - 0.5) * 14;
                const pullX = (px - 0.5) * 8;
                const pullY = (py - 0.5) * 8;
                tile.style.transform = `perspective(500px) translate(${pullX}px, ${pullY}px) rotateX(${rotateX}deg) rotateY(${rotateY}deg) scale(1.04)`;
            });
        });

        tile.addEventListener("pointerleave", () => {
            cancelAnimationFrame(frameId);
            tile.style.transform = "";
        });
    }
}

function setupTextEffects() {
    document.documentElement.classList.add("effects-text");
    if (reducedMotion) return;

    for (const element of document.querySelectorAll(".widget-type-server-stats .color-highlight")) {
        countUp(element);
    }

    const pageName = document.querySelector(".nav-item-current .nav-item-text");
    if (pageName) decryptText(pageName);
}

function countUp(element, duration = 1200) {
    const node = element.firstChild;
    if (!node || node.nodeType !== Node.TEXT_NODE) return;

    const match = node.textContent.match(/^(\s*)(\d+(?:\.\d+)?)(\s*)$/);
    if (!match) return;

    const [, before, value, after] = match;
    const target = parseFloat(value);
    const decimals = (value.split(".")[1] || "").length;
    const startTime = performance.now();

    const step = (time) => {
        const progress = Math.min((time - startTime) / duration, 1);
        const eased = 1 - Math.pow(1 - progress, 4);
        node.textContent = before + (target * eased).toFixed(decimals) + after;
        if (progress < 1) requestAnimationFrame(step);
    };

    requestAnimationFrame(step);
}

function decryptText(element, speed = 45) {
    const original = element.textContent;
    const charset = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789#%&*+<>/";
    let frame = 0;

    element.setAttribute("aria-label", original);

    const interval = setInterval(() => {
        frame++;
        let output = "";

        for (let i = 0; i < original.length; i++) {
            const settled = frame > i * 3 + 4;
            output += settled || original[i] === " "
                ? original[i]
                : charset[Math.floor(Math.random() * charset.length)];
        }

        element.textContent = output;

        if (frame > original.length * 3 + 4) {
            clearInterval(interval);
            element.textContent = original;
            element.removeAttribute("aria-label");
        }
    }, speed);
}
