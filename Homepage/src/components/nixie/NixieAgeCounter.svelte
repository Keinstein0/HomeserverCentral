<script lang="ts">
    import { onMount } from "svelte";
    import MetalChassis from "../MetalChassis.svelte";
    import NixieTube from "./NixieTube.svelte";

    /** Engraved nameplate text; set to '' to omit the plate entirely */
    export let birthDate = "2008-04-15T08:00";
    export let decimals = 8;
    export let label = "MY AGE";
    export let showDeckHue = true;

    const MS_PER_YEAR = 1000 * 60 * 60 * 24 * 365.2425;

    function parseBirthTimestamp(raw: string): number {
        // Accept both ISO "YYYY-MM-DDTHH:MM" and legacy "YYYY-MM-DD-HH:MM".
        const normalized = raw.replace(
            /^(\d{4}-\d{2}-\d{2})-(\d{2}:\d{2})/,
            "$1T$2",
        );
        return Date.parse(normalized);
    }

    function computeDigits(birthTs: number, precision: number) {
        if (Number.isNaN(birthTs)) {
            return {
                whole: ["0", "0"],
                frac: Array(precision).fill("0") as string[],
            };
        }
        const age = Math.max(0, (Date.now() - birthTs) / MS_PER_YEAR);
        const [whole, frac = ""] = age.toFixed(precision).split(".");
        return {
            whole: whole.padStart(2, "0").split(""),
            frac: frac.split(""),
        };
    }

    $: birthTimestamp = parseBirthTimestamp(birthDate);

    let wholeDigits: string[] = [];
    let fracDigits: string[] = [];

    function updateAge() {
        const next = computeDigits(birthTimestamp, decimals);
        if (next.whole.join("") !== wholeDigits.join("")) {
            wholeDigits = next.whole;
        }
        fracDigits = next.frac;
    }

    // Populate immediately so the tubes don't jump on mount.
    $: {
        const initial = computeDigits(birthTimestamp, decimals);
        wholeDigits = initial.whole;
        fracDigits = initial.frac;
    }

    // Total tube-widths needed (accounting for per-tube overlap margins)
    // so fluid container-query sizing always fits inside the socket runway.
    $: tubeSlots =
        (wholeDigits.length + fracDigits.length) * (70 / 74) + 26 / 74;

    onMount(() => {
        // At 8 decimals the last digit changes every ~315ms; 100ms is plenty.
        const intervalMs = decimals >= 9 ? 30 : 100;
        const id = setInterval(updateAge, intervalMs);
        return () => clearInterval(id);
    });
</script>

<MetalChassis
    maxWidth="980px"
    apparatusMaxWidth="1040px"
    deckHeight="30px"
    facePadding="2.5rem 1.8rem 2.2rem"
    mobileFacePadding="1.8rem 1.2rem 1.6rem"
    screwAngles={[34, -52, 18, -74]}
>
    <div slot="above" class="tubes-row">
        <div class="tubes-inner" style:--tube-slots={tubeSlots}>
            <div class="digits-group">
                {#each wholeDigits as d}
                    <NixieTube digit={d} />
                {/each}
            </div>

            <NixieTube isDot active />

            <div class="digits-group">
                {#each fracDigits as d}
                    <NixieTube digit={d} />
                {/each}
            </div>
        </div>
    </div>

    <svelte:fragment slot="deck">
        {#if showDeckHue}
            <div class="neon-deck-reflection"></div>
        {/if}
        <div class="socket-runway"></div>
    </svelte:fragment>

    {#if label}
        <span class="engraved-label">{label}</span>
    {/if}
</MetalChassis>

<style>
    .tubes-row {
        width: 100%;
        max-width: 980px;
        container-type: inline-size;
        position: relative;
        z-index: 5;
    }

    .tubes-inner {
        --tube-w: min(74px, calc(92cqi / var(--tube-slots, 9.81)));
        display: flex;
        align-items: flex-end;
        justify-content: center;
        margin-bottom: calc(var(--tube-w) * -18 / 74);
    }

    .digits-group {
        display: flex;
        align-items: flex-end;
    }

    .neon-deck-reflection {
        position: absolute;
        inset: 0;
        background: radial-gradient(
            ellipse at 50% 100%,
            rgba(255, 100, 0, 0.32) 0%,
            rgba(255, 50, 0, 0.1) 55%,
            transparent 80%
        );
        pointer-events: none;
        z-index: 1;
    }

    .socket-runway {
        position: absolute;
        bottom: 2px;
        left: 3%;
        right: 3%;
        height: 14px;
        background: linear-gradient(180deg, #070504 0%, #16120e 100%);
        border-radius: 7px;
        border-top: 1px solid #000;
        border-bottom: 1px solid rgba(255, 255, 255, 0.15);
        box-shadow: inset 0 2px 5px rgba(0, 0, 0, 0.85);
        z-index: 2;
    }

    .engraved-label {
        position: absolute;
        left: 50%;
        top: 50%;
        transform: translate(-50%, -50%);
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
            monospace;
        font-size: clamp(1.1rem, 5vw, 2.3rem);
        letter-spacing: clamp(4px, 1.5vw, 9px);
        color: rgba(0, 0, 0, 0.82);
        text-shadow:
            0 -1px 1px rgba(0, 0, 0, 0.85),
            0 1px 1px rgba(255, 255, 255, 0.32);
        z-index: 12;
        user-select: none;
        white-space: nowrap;
    }
</style>
