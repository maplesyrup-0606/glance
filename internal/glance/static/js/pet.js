// Pikachu that wanders around the "pet" widget and reacts to the rest of the dashboard:
// it sleeps at night, looks hurt when a container is down and sparks when you've pushed code
// recently. Clicking it makes it hop.
//
// The sprites are the Pikachu sheets from PMD SpriteCollab (https://sprites.pmdcollab.org),
// which come from Pokémon Mystery Dungeon. They're loaded from the CDN at runtime rather than
// copied into this repository, pinned to a commit so the frame layout below can't change.

const SPRITE_BASE = "https://cdn.jsdelivr.net/gh/PMDCollab/SpriteCollab@e7868e9a7f6b931d1fb826756a490d4633879d03/sprite/0025/";
const SCALE = 2;
const TICK_MS = 1000 / 60; // sheet frame durations are in 1/60 s game ticks
const WALK_SPEED = 0.55;   // CSS px per tick
const ROWS = { down: 0, right: 2, left: 6 };

// Frame sizes and durations from the sheets' AnimData.xml
const ANIMATIONS = {
    Idle: { width: 40, height: 56, durations: [40, 2, 3, 3, 3, 2] },
    Walk: { width: 32, height: 40, durations: [8, 10, 8, 10] },
    Sleep: { width: 32, height: 40, durations: [30, 35] },
    Hop: { width: 40, height: 88, durations: [2, 1, 2, 3, 4, 4, 3, 2, 1, 2] },
    Shock: { width: 48, height: 64, durations: [8, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1] },
    Hurt: { width: 48, height: 64, durations: [2, 8] },
};

const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)").matches;

const random = (min, max) => min + Math.random() * (max - min);

function loadSheet(name) {
    return new Promise((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve({ name, url: image.src, width: image.naturalWidth, height: image.naturalHeight });
        image.onerror = () => reject(new Error(`could not load ${name} sprite sheet`));
        image.src = `${SPRITE_BASE}${name}-Anim.png`;
    });
}

// Reads the rest of the page to decide how the pet feels
function readMood() {
    const hour = new Date().getHours();
    if (hour >= 23 || hour < 7) return { mood: "sleepy" };

    const down = document.querySelectorAll(
        '.widget-type-docker-containers .docker-container-status-icon[fill="var(--color-negative)"]'
    ).length;
    if (down > 0) return { mood: "worried", down };

    const lastPush = Math.max(0, ...Array.from(
        document.querySelectorAll(".widget-type-repositories [data-dynamic-relative-time]"),
        (element) => Number(element.dataset.dynamicRelativeTime) || 0,
    ));
    const minutesAgo = Math.round((Date.now() / 1000 - lastPush) / 60);
    if (lastPush > 0 && minutesAgo < 60) return { mood: "charged", minutesAgo };

    return { mood: "chill" };
}

function describeMood(name, { mood, down, minutesAgo }) {
    switch (mood) {
        case "sleepy": return `${name} is fast asleep 💤`;
        case "worried": return `${name} is worried, ${down} app${down === 1 ? "" : "s"} down`;
        case "charged": return `${name} is charged up ⚡ you pushed ${minutesAgo}m ago`;
        default: return `${name} is hanging out`;
    }
}

export async function setupPet(root) {
    const stage = root.querySelector(".pet-stage");
    const sprite = root.querySelector(".pet-sprite");
    const bubble = root.querySelector(".pet-bubble");
    const status = root.querySelector("[data-pet-status]");
    const name = root.dataset.petName || "Pikachu";

    let sheets;
    try {
        const loaded = await Promise.all(Object.keys(ANIMATIONS).map(loadSheet));
        sheets = Object.fromEntries(loaded.map((sheet) => [sheet.name, sheet]));
    } catch (error) {
        console.error("Pet sprites failed to load:", error);
        status.textContent = `${name} couldn't load its sprites`;
        return;
    }

    let x = stage.clientWidth / 2;
    let facing = "down";
    let animation = null;
    let frame = 0;
    let frameTicks = 0;
    let onAnimationEnd = null;
    let state = { kind: "idle", ticksLeft: 60 };
    let mood = readMood();
    let moodCheckTicks = 0;
    let bubbleTimeout = null;

    const play = (name, { once = false, then = null } = {}) => {
        animation = name;
        frame = 0;
        frameTicks = 0;
        onAnimationEnd = once ? then : null;
    };

    const render = () => {
        const { width, height } = ANIMATIONS[animation];
        const sheet = sheets[animation];
        const rows = Math.round(sheet.height / height);
        const row = rows > 1 ? ROWS[facing] : 0;
        // Frames share a common center, so anchoring every animation by it keeps the feet in place
        const centerY = stage.clientHeight - 32;

        sprite.style.width = `${width * SCALE}px`;
        sprite.style.height = `${height * SCALE}px`;
        sprite.style.backgroundImage = `url("${sheet.url}")`;
        sprite.style.backgroundSize = `${sheet.width * SCALE}px ${sheet.height * SCALE}px`;
        sprite.style.backgroundPosition = `-${frame * width * SCALE}px -${row * height * SCALE}px`;
        sprite.style.transform = `translate(${x - (width * SCALE) / 2}px, ${centerY - (height * SCALE) / 2}px)`;
        bubble.style.transform = `translate(${x}px, 0) translateX(-50%)`;
    };

    const say = (text) => {
        bubble.textContent = text;
        bubble.classList.add("pet-bubble-visible");
        clearTimeout(bubbleTimeout);
        bubbleTimeout = setTimeout(() => bubble.classList.remove("pet-bubble-visible"), 1800);
    };

    const goIdle = (ticks = random(90, 300)) => {
        facing = "down";
        state = { kind: "idle", ticksLeft: ticks };
        play("Idle");
    };

    const advanceFrames = (ticks) => {
        const durations = ANIMATIONS[animation].durations;
        frameTicks += ticks;

        while (frameTicks >= durations[frame]) {
            frameTicks -= durations[frame];
            frame++;

            if (frame >= durations.length) {
                if (onAnimationEnd) {
                    const callback = onAnimationEnd;
                    onAnimationEnd = null;
                    frame = durations.length - 1;
                    callback();
                    return;
                }
                frame = 0;
            }
        }
    };

    const behave = (ticks) => {
        moodCheckTicks -= ticks;
        if (moodCheckTicks <= 0) {
            mood = readMood();
            moodCheckTicks = 5 * 60;
            status.textContent = describeMood(name, mood);
        }

        if (state.kind === "oneshot") return;

        if (mood.mood === "sleepy") {
            if (state.kind !== "sleep") {
                facing = "down";
                state = { kind: "sleep" };
                play("Sleep");
            }
            return;
        }

        if (state.kind === "sleep") goIdle(60);

        if (state.kind === "idle") {
            state.ticksLeft -= ticks;
            if (state.ticksLeft > 0) return;

            if (mood.mood === "worried") {
                state = { kind: "oneshot" };
                play("Hurt", { once: true, then: () => goIdle(random(120, 200)) });
            } else if (mood.mood === "charged" && Math.random() < 0.4) {
                state = { kind: "oneshot" };
                play("Shock", { once: true, then: () => goIdle() });
            } else {
                const margin = 30;
                state = { kind: "walk", target: random(margin, stage.clientWidth - margin) };
                play("Walk");
            }
            return;
        }

        if (state.kind === "walk") {
            const distance = state.target - x;
            const speed = WALK_SPEED * (mood.mood === "worried" ? 0.6 : 1) * ticks;
            facing = distance > 0 ? "right" : "left";
            x += Math.sign(distance) * Math.min(Math.abs(distance), speed);
            if (Math.abs(state.target - x) < 0.5) goIdle();
        }
    };

    stage.addEventListener("click", () => {
        if (state.kind === "oneshot") return;

        const wasSleeping = state.kind === "sleep";
        say(wasSleeping ? "Pika…? 😴" : "Pika pika! ⚡");
        facing = "down";
        state = { kind: "oneshot" };
        play("Hop", {
            once: true,
            then: () => {
                if (wasSleeping) {
                    state = { kind: "sleep" };
                    play("Sleep");
                } else {
                    goIdle(120);
                }
            },
        });
    });

    status.textContent = describeMood(name, mood);
    goIdle(60);
    render();

    if (reducedMotion) return;

    let last = performance.now();
    const loop = (time) => {
        requestAnimationFrame(loop);
        // Large gaps happen when the tab was hidden; don't fast-forward through them
        const ticks = Math.min((time - last) / TICK_MS, 6);
        last = time;

        x = Math.min(Math.max(x, 20), stage.clientWidth - 20);
        behave(ticks);
        advanceFrames(ticks);
        render();
    };

    requestAnimationFrame(loop);
}
