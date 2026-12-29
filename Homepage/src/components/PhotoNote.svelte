<script lang="ts">
    import type { Pin } from "./pin/pin";
    import PinView from "./pin/PinView.svelte";
    import { randomJitter } from "../lib/jitter";

    export let src: string | undefined = undefined;
    export let alt = "";
    export let caption = "";
    export let frame = "#141414";
    export let pin: Pin | undefined = undefined;
    export let width = "100%";
    export let maxRotation = 4;
    export let maxOffset = 2;

    const jitter = randomJitter(maxRotation, maxOffset);
</script>

<div
    class="photo-wrapper"
    style:--photo-width={width}
    style:--base-rot={jitter.rotate}
    style:--hover-rot={jitter.hoverRotate}
    style:--x-off={jitter.x}
    style:--y-off={jitter.y}
    style:--frame-color={frame}
>
    {#if pin}
        <PinView {pin} />
    {/if}

    <div class="film-frame">
        <div class="sprocket" aria-hidden="true"></div>

        <div class="film-window">
            <img {src} {alt} class="photo-img" />
        </div>

        <div class="sprocket" aria-hidden="true"></div>

        {#if caption || $$slots.default}
            <div class="film-caption">
                {#if caption}
                    <p>{caption}</p>
                {/if}
                <slot />
            </div>
        {/if}

        <div class="film-sheen" aria-hidden="true"></div>
    </div>
</div>

<style>
    .photo-wrapper {
        position: relative;
        width: var(--photo-width);
        max-width: 100%;
        transform: rotate(var(--base-rot)) translate(var(--x-off), var(--y-off));
        transition: transform 0.28s cubic-bezier(0.175, 0.885, 0.32, 1.275);
        box-sizing: border-box;
        display: inline-block;
    }

    .photo-wrapper:hover {
        transform: rotate(var(--hover-rot))
            translate(var(--x-off), var(--y-off)) scale(1.025);
        z-index: 20;
    }

    .film-frame {
        position: relative;
        display: flex;
        flex-wrap: wrap;
        align-items: stretch;
        box-sizing: border-box;
        background: var(--frame-color);
        background-image: linear-gradient(
            165deg,
            rgba(255, 255, 255, 0.07) 0%,
            transparent 25%,
            rgba(0, 0, 0, 0.25) 100%
        );
        padding: 0.55rem;
        border-radius: 4px;
        box-shadow:
            0 2px 4px rgba(0, 0, 0, 0.14),
            -2px 8px 14px rgba(0, 0, 0, 0.24),
            6px 14px 22px rgba(0, 0, 0, 0.2);
    }

    .sprocket {
        flex-shrink: 0;
        width: 17px;
        background-image: radial-gradient(
            3.5px 2.5px at 50% 50%,
            rgba(255, 255, 255, 0.16) 55%,
            rgba(255, 255, 255, 0.04) 72%,
            transparent 78%
        );
        background-size: 100% 22px;
        background-repeat: repeat-y;
        background-position: 0 8px;
    }

    .film-window {
        flex: 1;
        min-width: 0;
        display: flex;
        align-items: center;
        justify-content: center;
        padding: 0.45rem 0.55rem;
        border-left: 1px solid rgba(255, 255, 255, 0.07);
        border-right: 1px solid rgba(255, 255, 255, 0.07);
    }

    .photo-img {
        display: block;
        max-width: 100%;
        max-height: 340px;
        width: auto;
        height: auto;
        object-fit: contain;
        filter: saturate(0.92) contrast(1.05);
        box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.09);
    }

    .film-caption {
        width: 100%;
        font-family: "handwritten", cursive, sans-serif;
        color: #ece7d9;
        text-align: center;
        padding: 0.55rem 0.8rem 0.25rem;
        word-break: break-word;
    }

    .film-caption p {
        margin: 0;
        font-size: 1.05rem;
        line-height: 1.4;
    }

    .film-caption > :global(*) {
        margin: 0 0 0.4rem 0;
    }

    .film-caption > :global(*:last-child) {
        margin-bottom: 0;
    }

    .film-sheen {
        position: absolute;
        inset: 0;
        pointer-events: none;
        border-radius: 4px;
        background: linear-gradient(
            115deg,
            transparent 26%,
            rgba(255, 255, 255, 0.07) 38%,
            rgba(255, 255, 255, 0.2) 46%,
            rgba(255, 255, 255, 0.06) 55%,
            transparent 66%
        );
    }
</style>
