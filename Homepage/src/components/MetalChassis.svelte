<script lang="ts">
    import scratchedMetalTile from "../assets/scratched-metal-tile.webp";

    export let maxWidth = "680px";
    export let apparatusMaxWidth = "720px";
    export let deckHeight = "22px";
    export let facePadding = "10px 2.2rem 2.1rem";
    export let mobileFacePadding = facePadding;
    export let screwAngles: [number, number, number, number] = [34, -52, 78, -18];

    const corners = ["top-left", "top-right", "bottom-left", "bottom-right"] as const;
</script>

<div
    class="physical-apparatus"
    style:--apparatus-max-width={apparatusMaxWidth}
    style:--chassis-max-width={maxWidth}
    style:--deck-height={deckHeight}
    style:--face-padding={facePadding}
    style:--mobile-face-padding={mobileFacePadding}
>
    <slot name="above" />

    <div class="metal-chassis-box">
        <div
            class="chassis-top-deck"
            style:background-image="linear-gradient(180deg, rgba(255, 255, 255, 0.22) 0%, transparent 60%), url({scratchedMetalTile})"
        >
            <slot name="deck" />
        </div>

        <div
            class="chassis-front-face"
            style:background-image="linear-gradient(180deg, rgba(255, 255, 255, 0.1) 0%, rgba(0, 0, 0, 0.25) 100%), url({scratchedMetalTile})"
        >
            {#each corners as corner, i}
                <div class="bolt-socket {corner}" aria-hidden="true">
                    <span
                        class="slotted-screw"
                        style:transform="rotate({screwAngles[i]}deg)"
                    ></span>
                </div>
            {/each}

            <slot />
        </div>

        <div class="chassis-ground-shadow" aria-hidden="true"></div>
    </div>
</div>

<style>
    .physical-apparatus {
        width: 100%;
        min-width: 0;
        max-width: var(--apparatus-max-width);
        margin: 2.2rem auto 3.8rem;
        padding: 0 16px;
        box-sizing: border-box;
        display: flex;
        flex-direction: column;
        align-items: center;
        position: relative;
    }

    .metal-chassis-box {
        position: relative;
        width: 100%;
        min-width: 0;
        max-width: var(--chassis-max-width);
        box-sizing: border-box;
        z-index: 2;
        border-radius: 8px;
        box-shadow:
            0 10px 22px rgba(0, 0, 0, 0.28),
            0 3px 6px rgba(0, 0, 0, 0.18);
    }

    .chassis-top-deck {
        position: relative;
        height: var(--deck-height);
        width: 100%;
        box-sizing: border-box;
        overflow: hidden;
        background-repeat: repeat-x;
        background-size: 547px auto;
        background-position: top left;
        border-radius: 8px 8px 0 0;
        border-top: 1.5px solid rgba(255, 255, 255, 0.42);
        border-left: 1.5px solid rgba(255, 255, 255, 0.18);
        border-right: 1.5px solid rgba(0, 0, 0, 0.6);
    }

    .chassis-front-face {
        position: relative;
        width: 100%;
        min-width: 0;
        padding: var(--face-padding);
        box-sizing: border-box;
        display: flex;
        flex-direction: column;
        align-items: center;
        gap: 0.75rem;
        background-repeat: repeat-x;
        background-size: 547px auto;
        background-position: left center;
        border-radius: 0 0 8px 8px;
        border-top: 2px solid #554437;
        border-left: 1.5px solid rgba(255, 255, 255, 0.14);
        border-right: 2px solid #080605;
        border-bottom: 2.5px solid #080605;
        box-shadow:
            inset 0 1px 2px rgba(255, 255, 255, 0.2),
            inset 0 -2px 5px rgba(0, 0, 0, 0.7);
    }

    .bolt-socket {
        position: absolute;
        width: 17px;
        height: 17px;
        border-radius: 50%;
        background: #090706;
        box-shadow:
            inset 0 2px 4px rgba(0, 0, 0, 0.95),
            0 1px 1px rgba(255, 255, 255, 0.25);
        display: flex;
        align-items: center;
        justify-content: center;
        z-index: 12;
    }

    .top-left {
        top: 10px;
        left: 12px;
    }
    .top-right {
        top: 10px;
        right: 12px;
    }
    .bottom-left {
        bottom: 10px;
        left: 12px;
    }
    .bottom-right {
        bottom: 10px;
        right: 12px;
    }

    .slotted-screw {
        width: 12px;
        height: 12px;
        border-radius: 50%;
        background: radial-gradient(
            circle at 35% 35%,
            #d0d0d0 0%,
            #777 55%,
            #2a2a2a 100%
        );
        box-shadow: 0 1px 2px rgba(0, 0, 0, 0.8);
        position: relative;
    }

    .slotted-screw::after {
        content: "";
        position: absolute;
        top: 50%;
        left: 1.5px;
        right: 1.5px;
        height: 1.8px;
        background: #111;
        transform: translateY(-50%);
        box-shadow: 0 1px 0 rgba(255, 255, 255, 0.3);
    }

    .chassis-ground-shadow {
        position: absolute;
        bottom: -12px;
        left: 3%;
        right: 3%;
        height: 20px;
        background: radial-gradient(
            ellipse at center,
            rgba(0, 0, 0, 0.45) 0%,
            rgba(0, 0, 0, 0.16) 55%,
            transparent 80%
        );
        filter: blur(6px);
        z-index: -1;
        pointer-events: none;
    }

    @media (max-width: 600px) {
        .physical-apparatus {
            padding: 0;
            margin: 1.2rem auto 2.2rem;
        }

        .chassis-front-face {
            padding: var(--mobile-face-padding);
        }
    }
</style>
