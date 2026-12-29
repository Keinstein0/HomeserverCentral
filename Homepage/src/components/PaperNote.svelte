<script lang="ts">
    import type { Pin } from "./pin/pin";
    import PinView from "./pin/PinView.svelte";
    import { randomJitter } from "../lib/jitter";

    export let variant: "sticky" | "lined" = "sticky";
    export let color = "#fff677";
    export let hoverColor = "";
    export let pin: Pin | undefined = undefined;
    export let pinLayout: "center" | "corners" = "center";
    export let width = "100%";
    export let maxRotation = 4;
    export let maxOffset = 2;
    export let link = "";

    let className = "";
    export { className as class };

    const jitter = randomJitter(maxRotation, maxOffset);
</script>

<div
    class="note-wrapper {className}"
    style:--note-width={width}
    style:--paper-hover-color={hoverColor || undefined}
    style:--base-rot={jitter.rotate}
    style:--hover-rot={jitter.hoverRotate}
    style:--x-off={jitter.x}
    style:--y-off={jitter.y}
>
    <div class="paper-layer">
        <svelte:element
            this={link ? "a" : "div"}
            class={link ? "note-link" : ""}
            href={link || undefined}
        >
            <div
                class="paper"
                class:variant-sticky={variant === "sticky"}
                class:variant-lined={variant === "lined"}
                style:--paper-color={color}
            >
                {#if variant === "lined"}
                    <div class="holes-strip" aria-hidden="true">
                        {#each Array(6) as _}
                            <span class="hole"></span>
                        {/each}
                    </div>
                {/if}

                <div class="content" class:lined-content={variant === "lined"}>
                    <slot />
                </div>
            </div>
        </svelte:element>
    </div>

    {#if pin}
        <div class="pin-layer">
            {#if pinLayout === "corners"}
                <PinView {pin} x="5px" y="50%" centered />
                <PinView {pin} x="calc(100% - 5px)" y="50%" centered />
            {:else}
                <PinView {pin} />
            {/if}
        </div>
    {/if}
</div>

<style>
    .note-wrapper {
        position: relative;
        width: var(--note-width);
        max-width: 100%;
        box-sizing: border-box;
        display: inline-block;
    }

    .note-link {
        display: block;
        color: inherit;
        text-decoration: none;
    }

    /* Paper and pin layers share the exact same transform so they move together
       while keeping pins (z-index 25) above overlays like the story thread (z-index 2). */
    .paper-layer,
    .pin-layer {
        transform: rotate(var(--base-rot)) translate(var(--x-off), var(--y-off));
        transition: transform 0.28s cubic-bezier(0.175, 0.885, 0.32, 1.275);
    }

    .paper-layer {
        position: relative;
        z-index: 1;
    }

    .pin-layer {
        position: absolute;
        inset: 0;
        z-index: 25;
        pointer-events: none;
    }

    .note-wrapper:hover .paper-layer,
    .note-wrapper:hover .pin-layer {
        transform: rotate(var(--hover-rot))
            translate(var(--x-off), var(--y-off)) scale(1.025);
    }

    .note-wrapper:hover .paper-layer {
        z-index: 20;
    }

    .paper {
        position: relative;
        box-sizing: border-box;
        background-color: var(--paper-color);
        transition: background-color 0.25s ease;
        width: 100%;
        border-radius: 2px 3px 6px 3px;
        border-top: 1px solid rgba(255, 255, 255, 0.45);
        border-left: 1px solid rgba(255, 255, 255, 0.25);
    }

    .note-wrapper:hover .paper {
        background-color: var(--paper-hover-color, var(--paper-color));
    }

    .variant-sticky {
        padding: 1.4rem 1.6rem 1.6rem;
        background-image: linear-gradient(
            150deg,
            rgba(255, 255, 255, 0.32) 0%,
            transparent 35%,
            rgba(0, 0, 0, 0.03) 80%,
            rgba(0, 0, 0, 0.12) 100%
        );
        box-shadow:
            0 2px 4px rgba(0, 0, 0, 0.1),
            -2px 8px 14px rgba(0, 0, 0, 0.2),
            6px 14px 22px rgba(0, 0, 0, 0.16);
    }

    .variant-lined {
        display: flex;
        flex-direction: row;
        padding: 1.2rem 1.4rem 1.4rem 0.6rem;
        border-radius: 4px;
        background-image: repeating-linear-gradient(
            to bottom,
            transparent,
            transparent 28px,
            rgba(50, 110, 85, 0.22) 29px
        );
        background-size: 100% 29px;
        background-position: 0 18px;
        box-shadow:
            0 2px 5px rgba(0, 0, 0, 0.12),
            -2px 8px 16px rgba(0, 0, 0, 0.22),
            4px 14px 22px rgba(0, 0, 0, 0.18);
    }

    .holes-strip {
        display: flex;
        flex-direction: column;
        justify-content: space-around;
        padding: 0 10px;
        user-select: none;
        flex-shrink: 0;
    }

    .hole {
        width: 13px;
        height: 13px;
        border-radius: 50%;
        background: #1e1e1e;
        box-shadow:
            inset 0 1.5px 3px rgba(0, 0, 0, 0.95),
            0 1px 1px rgba(255, 255, 255, 0.4);
        display: block;
        margin: 8px 0;
    }

    .content {
        width: 100%;
        font-family: "handwritten", cursive, sans-serif;
        color: #1a1a1a;
        word-break: break-word;
        box-sizing: border-box;
    }

    .lined-content {
        padding-left: 0.8rem;
        line-height: 29px;
    }

    .content > :global(*) {
        margin: 0 0 0.5rem 0;
    }

    .content > :global(*:last-child) {
        margin-bottom: 0;
    }

    .content :global(h1),
    .content :global(h2),
    .content :global(h3) {
        font-weight: 700;
        line-height: 1.25;
        text-align: center;
    }

    .content :global(p) {
        line-height: 1.4;
        font-size: 1.15rem;
    }

    .content :global(ul) {
        padding-left: 1.3rem;
        margin: 0.4rem 0;
        font-size: 1.1rem;
    }

    .content :global(li) {
        line-height: 1.3;
        margin-bottom: 0.3rem;
    }
</style>
