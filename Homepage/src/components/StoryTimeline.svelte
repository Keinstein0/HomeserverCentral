<script lang="ts">
    import { onMount, tick } from "svelte";
    import PaperNote from "./PaperNote.svelte";
    import type { Pin } from "./pin/pin";
    import type { StoryEvent } from "../lib/content";

    export let title = "My story";
    export let events: StoryEvent[] = [];
    export let pin: Pin | undefined = undefined;
    export let color = "#bfe8a8";
    export let linkColor = "#f2a9a4";
    export let linkHoverColor = "#e8857f";

    // Alternating left/right zig-zag margins so the column reads as
    // deliberately staggered rather than random noise.
    const staggerOffset = (i: number) =>
        `${(i % 2 === 0 ? -1 : 1) * Math.round(Math.random() * 25 + 8)}px`;

    const headerOffset = staggerOffset(0);
    const eventOffsets = events.map((_, i) => staggerOffset(i + 1));

    let stackEl: HTMLElement | undefined;
    let threadBox = { w: 0, h: 0 };
    let threadPaths: string[] = [];

    function measureThread() {
        if (!stackEl) return;
        const stack = stackEl.getBoundingClientRect();
        threadBox = { w: stack.width, h: stack.height };

        // Each note's first .pin-anchor sits at the exact transformed
        // coordinates of its left pin head — no trigonometry needed.
        const pins: { x: number; y: number }[] = [];
        for (const wrapper of stackEl.querySelectorAll<HTMLElement>(".note-wrapper")) {
            const anchor = wrapper.querySelector<HTMLElement>(".pin-anchor");
            if (!anchor) continue;
            const rect = anchor.getBoundingClientRect();
            pins.push({ x: rect.left - stack.left, y: rect.top - stack.top });
        }

        const paths: string[] = [];
        for (let i = 0; i + 1 < pins.length; i++) {
            const a = pins[i];
            const b = pins[i + 1];
            const dy = b.y - a.y;
            const sag = Math.min(90, Math.max(24, Math.abs(dy) * 0.3));
            const bx = 10;
            paths.push(
                `M ${a.x.toFixed(1)} ${a.y.toFixed(1)} ` +
                    `C ${(a.x - bx).toFixed(1)} ${(a.y + dy * 0.25 + sag).toFixed(1)}, ` +
                    `${(b.x - bx).toFixed(1)} ${(b.y - dy * 0.25 + sag).toFixed(1)}, ` +
                    `${b.x.toFixed(1)} ${b.y.toFixed(1)}`,
            );
        }
        threadPaths = paths;
    }

    onMount(() => {
        let raf = 0;
        tick().then(() => {
            measureThread();
            raf = requestAnimationFrame(measureThread);
        });

        document.fonts?.ready.then(measureThread);

        const observer =
            typeof ResizeObserver === "undefined"
                ? undefined
                : new ResizeObserver(measureThread);

        if (observer && stackEl) {
            observer.observe(stackEl);
            for (const wrapper of stackEl.querySelectorAll(".note-wrapper")) {
                observer.observe(wrapper);
            }
        }

        return () => {
            cancelAnimationFrame(raf);
            observer?.disconnect();
        };
    });
</script>

<div class="story-stack" bind:this={stackEl}>
    <div class="story-item story-header" style:--stagger={headerOffset}>
        <PaperNote {color} {pin} pinLayout="corners">
            <h2>{title}</h2>
        </PaperNote>
    </div>

    <div class="story-timeline">
        {#each events as event, i}
            <div class="story-item" style:--stagger={eventOffsets[i]}>
                <PaperNote
                    color={event.link ? linkColor : color}
                    hoverColor={event.link ? linkHoverColor : ""}
                    link={event.link}
                    {pin}
                    maxOffset={1.5}
                    pinLayout="corners"
                >
                    <p class="event-date">{event.date}</p>
                    <h3>{event.title}</h3>
                    <p>{event.text}</p>
                </PaperNote>
            </div>
        {/each}
    </div>

    <svg
        class="red-string"
        viewBox="0 0 {threadBox.w} {threadBox.h}"
        aria-hidden="true"
    >
        {#each threadPaths as d}
            <path {d} />
        {/each}
    </svg>
</div>

<style>
    .story-stack {
        position: relative;
        display: flex;
        flex-direction: column;
        align-items: center;
        width: 100%;
    }

    .story-item {
        width: min(480px, 100%);
        margin-left: var(--stagger, 0px);
    }

    .story-header {
        width: min(560px, 100%);
    }

    @media (max-width: 640px) {
        .story-item {
            margin-left: 0;
        }
    }

    .story-timeline {
        position: relative;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 2.25rem;
        margin-top: 3rem;
        width: 100%;
    }

    .story-timeline p.event-date {
        font-size: 0.95rem;
        letter-spacing: 1.5px;
        text-transform: uppercase;
        opacity: 0.72;
        margin-bottom: 0.35rem;
    }

    /* Sits between the paper (z-index 1) and the pins (z-index 25). */
    .red-string {
        position: absolute;
        inset: 0;
        width: 100%;
        height: 100%;
        overflow: visible;
        pointer-events: none;
        z-index: 2;
        filter: drop-shadow(0 1px 1px rgba(0, 0, 0, 0.35));
    }

    .red-string path {
        fill: none;
        stroke: rgba(178, 34, 34, 0.9);
        stroke-width: 2;
        stroke-linecap: round;
    }
</style>
