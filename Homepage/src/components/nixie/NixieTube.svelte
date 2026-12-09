<script context="module" lang="ts">
    let nextId = 0;

    // Authentic bent-wire cathode paths normalized to a 100 x 160 box.
    const wirePaths: Record<string, string> = {
        "0": "M 50,30 C 31,30 27,56 27,80 C 27,104 31,130 50,130 C 69,130 73,104 73,80 C 73,56 69,30 50,30 Z",
        "1": "M 38,48 L 52,32 L 52,130 M 36,130 L 68,130",
        "2": "M 29,54 C 29,35 42,28 52,28 C 64,28 72,37 72,50 C 72,69 56,92 28,130 L 73,130",
        "3": "M 32,36 C 42,29 61,28 67,37 C 72,46 67,64 54,70 C 69,74 73,92 69,112 C 64,126 44,130 30,123",
        "4": "M 64,28 L 26,98 L 75,98 M 64,28 L 64,130",
        "5": "M 70,28 L 35,28 L 31,68 C 37,62 47,60 57,63 C 68,67 72,83 72,99 C 72,116 63,130 48,130 C 36,130 28,122 26,114",
        "6": "M 64,36 C 45,41 32,68 29,96 C 29,117 39,130 52,130 C 65,130 73,116 73,97 C 73,78 64,66 51,66 C 39,66 31,78 29,96",
        "7": "M 26,28 L 74,28 C 68,58 56,96 44,130",
        "8": "M 50,72 C 38,68 33,57 33,46 C 33,35 41,28 50,28 C 59,28 67,35 67,46 C 67,56 61,68 50,72 C 63,76 71,89 71,104 C 71,120 61,130 50,130 C 39,130 29,120 29,104 C 29,89 37,76 50,72 Z",
        "9": "M 37,124 C 55,119 68,92 71,64 C 71,43 61,30 48,30 C 35,30 27,43 27,63 C 27,82 36,94 49,94 C 61,94 69,82 71,64",
    };

    const allDigits = Object.keys(wirePaths);
</script>

<script lang="ts">
    export let digit: string | number = "";
    export let isDot = false;
    export let scale = 1;
    export let active = true;

    const uid = `nx-${nextId++}`;

    $: currentDigit = digit !== undefined && digit !== null ? String(digit) : "";
    $: litPath = active ? wirePaths[currentDigit] : undefined;

    // Subtle per-tube analog imperfections seeded once per instance.
    const seed = Math.random();
    const hueShift = `${((seed - 0.5) * 12).toFixed(2)}deg`;
    const bri = (0.95 + seed * 0.1).toFixed(3);
    const flickerDur = `${(16 + Math.random() * 8).toFixed(2)}s`;
    const flickerDelay = `${(-Math.random() * 16).toFixed(2)}s`;
</script>

<div
    class="nixie-tube-unit"
    class:is-dot-unit={isDot}
    style:--custom-scale={scale}
    style:--tube-hue={hueShift}
    style:--tube-bri={bri}
    style:--flicker-dur={flickerDur}
    style:--flicker-delay={flickerDelay}
>
    {#if isDot}
        <svg viewBox="0 0 60 250" class="tube-svg dot-tube-svg" aria-hidden="true">
            <defs>
                <linearGradient id="{uid}-brass" x1="0%" y1="0%" x2="100%" y2="0%">
                    <stop offset="0%" stop-color="#3a2b0c" />
                    <stop offset="30%" stop-color="#c9a232" />
                    <stop offset="55%" stop-color="#fae896" />
                    <stop offset="80%" stop-color="#a07d1e" />
                    <stop offset="100%" stop-color="#2c1f07" />
                </linearGradient>
                <radialGradient id="{uid}-glow" cx="50%" cy="65%" r="50%">
                    <stop offset="0%" stop-color="#ff7700" stop-opacity="0.38" />
                    <stop offset="60%" stop-color="#ff3300" stop-opacity="0.1" />
                    <stop offset="100%" stop-color="#ff2200" stop-opacity="0" />
                </radialGradient>
            </defs>

            <rect x="18" y="90" width="24" height="116" rx="12" fill="#000" opacity="0.12" filter="blur(5px)" />
            <ellipse cx="30" cy="226" rx="20" ry="7" fill="#000" opacity="0.55" filter="blur(2px)" />
            <ellipse cx="30" cy="216" rx="18" ry="6" fill="#080605" stroke="#251d16" stroke-width="1.2" />

            <!-- Brass collar -->
            <path d="M 14,208 C 14,201 46,201 46,208 L 46,218 C 46,225 14,225 14,218 Z" fill="url(#{uid}-brass)" />
            <ellipse cx="30" cy="208" rx="16" ry="6" fill="#7a5f1e" stroke="#fae896" stroke-width="0.8" />

            <!-- Glass bulb + optional amber wash -->
            <path d="M 15,206 L 15,108 C 15,74 45,74 45,108 L 45,206 Z" fill="rgba(255,255,255,0.03)" />
            {#if active}
                <path class="glow-live" d="M 15,206 L 15,108 C 15,74 45,74 45,108 L 45,206 Z" fill="url(#{uid}-glow)" />
                <circle class="glow-live" cx="30" cy="162" r="15" fill="none" stroke="#ff5000" stroke-width="8" opacity="0.7" filter="blur(4px)" />
            {/if}
            <circle cx="30" cy="162" r="4.5" fill={active ? "#fffdf5" : "#1e1814"} />

            <!-- Glass rim & glare -->
            <path d="M 15,206 L 15,108 C 15,74 45,74 45,108 L 45,206" fill="none" stroke="rgba(255,255,255,0.28)" stroke-width="1.1" />
            <ellipse cx="30" cy="96" rx="12" ry="5.5" fill="rgba(255,255,255,0.32)" />
            <ellipse cx="30" cy="85" rx="3.5" ry="2" fill="rgba(255,255,255,0.65)" stroke="#382d24" stroke-width="0.6" />
            <rect x="17" y="110" width="2" height="92" fill="rgba(255,255,255,0.35)" />
        </svg>
    {:else}
        <svg viewBox="0 0 130 250" class="tube-svg" aria-hidden="true">
            <defs>
                <radialGradient id="{uid}-mica" cx="50%" cy="50%" r="50%">
                    <stop offset="0%" stop-color="#807267" stop-opacity="0.38" />
                    <stop offset="85%" stop-color="#4a3e35" stop-opacity="0.5" />
                    <stop offset="100%" stop-color="#2a221a" stop-opacity="0.65" />
                </radialGradient>
                <linearGradient id="{uid}-brass" x1="0%" y1="0%" x2="100%" y2="0%">
                    <stop offset="0%" stop-color="#3c2c0e" />
                    <stop offset="25%" stop-color="#cda635" />
                    <stop offset="50%" stop-color="#fceda4" />
                    <stop offset="75%" stop-color="#b08824" />
                    <stop offset="100%" stop-color="#281c06" />
                </linearGradient>
                <pattern id="{uid}-mesh" width="3.5" height="3.5" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
                    <path d="M 0,0 L 3.5,0 M 0,0 L 0,3.5" fill="none" stroke="rgba(215, 205, 195, 0.18)" stroke-width="0.55" />
                </pattern>
                <radialGradient id="{uid}-glow" cx="50%" cy="55%" r="50%">
                    <stop offset="0%" stop-color="#ff7700" stop-opacity="0.32" />
                    <stop offset="55%" stop-color="#ff4400" stop-opacity="0.12" />
                    <stop offset="100%" stop-color="#ff2200" stop-opacity="0" />
                </radialGradient>
            </defs>

            <!-- Soft backdrop & deck shadows -->
            <rect x="30" y="52" width="70" height="152" rx="20" fill="#000" opacity="0.14" filter="blur(6px)" />
            <ellipse cx="65" cy="234" rx="46" ry="11" fill="#000" opacity="0.55" filter="blur(3px)" />

            {#if litPath}
                <ellipse class="glow-live" cx="65" cy="234" rx="52" ry="14" fill="#ff5500" opacity="0.45" filter="blur(5px)" />
            {/if}

            <!-- Socket cutout, bakelite rim & brass collar -->
            <ellipse cx="65" cy="222" rx="44" ry="10" fill="#080605" stroke="#251d16" stroke-width="1.3" />
            <path d="M 22,212 C 22,201 108,201 108,212 L 108,223 C 108,234 22,234 22,223 Z" fill="#14110f" stroke="#080605" />
            <ellipse cx="65" cy="223" rx="43" ry="11" fill="#1c1613" />
            <path d="M 24,204 C 24,194 106,194 106,204 L 106,214 C 106,224 24,224 24,214 Z" fill="url(#{uid}-brass)" />
            <ellipse cx="65" cy="204" rx="41" ry="10" fill="#88681b" stroke="#fceda4" stroke-width="0.8" />

            <!-- Clear glass interior & optional warm internal wash -->
            <path d="M 25,204 L 25,65 C 25,24 105,24 105,65 L 105,204 Z" fill="rgba(255,255,255,0.03)" />
            {#if litPath}
                <path d="M 26,202 L 26,66 C 26,28 104,28 104,66 L 104,202 Z" fill="url(#{uid}-glow)" />
            {/if}

            <!-- Internal support posts, mica disc, ceramic base & anode mesh -->
            <line x1="31" y1="52" x2="31" y2="200" stroke="#60544a" stroke-width="1.3" opacity="0.55" />
            <line x1="99" y1="52" x2="99" y2="200" stroke="#4a4038" stroke-width="1.3" opacity="0.55" />
            <ellipse cx="65" cy="52" rx="38" ry="12" fill="url(#{uid}-mica)" stroke="#685c52" stroke-width="0.7" opacity="0.55" />
            <ellipse cx="65" cy="198" rx="38" ry="11" fill="#241d18" stroke="#3d3128" stroke-width="0.8" opacity="0.6" />
            <rect x="27" y="52" width="76" height="146" fill="url(#{uid}-mesh)" rx="8" opacity="0.75" />

            <!-- Static cold nickel cathode stack (rendered once; active digit hides via opacity) -->
            <g fill="none" stroke-linecap="round" stroke-linejoin="round">
                {#each allDigits as d, i}
                    {@const z = (i - 4.5) * 0.9}
                    <g
                        opacity={litPath && d === currentDigit ? 0 : 1}
                        transform="translate({65 + z * 0.6}, {126 - z * 1.2}) scale(0.82) translate(-50, -80)"
                    >
                        <line x1="50" y1="130" x2="50" y2="152" stroke="#1c1612" stroke-width="1.2" opacity="0.45" />
                        <path d={wirePaths[d]} stroke="#221b16" stroke-width="2" opacity="0.5" />
                    </g>
                {/each}
            </g>

            <!-- Active glowing cathode -->
            {#if litPath}
                <g
                    class="glow-live"
                    fill="none"
                    stroke-linecap="round"
                    stroke-linejoin="round"
                    transform="translate(65, 126) scale(0.84) translate(-50, -80)"
                >
                    <line x1="50" y1="130" x2="50" y2="152" stroke="#ff8800" stroke-width="2.4" opacity="0.9" />
                    <path d={litPath} stroke="#ff2600" stroke-width="22" opacity="0.72" filter="blur(6px)" />
                    <path d={litPath} stroke="#ff8c00" stroke-width="9.5" filter="blur(1.2px)" />
                    <path d={litPath} stroke="#fffdf5" stroke-width="3.2" />
                </g>
            {/if}

            <!-- Glass rim, exhaust pip & specular highlights -->
            <path d="M 28,63 C 28,33 102,33 102,63" fill="none" stroke="rgba(255,255,255,0.48)" stroke-width="2.2" stroke-linecap="round" />
            <ellipse cx="65" cy="45" rx="33" ry="12" fill="rgba(255,255,255,0.16)" />
            <path d="M 25,204 L 25,65 C 25,24 105,24 105,65 L 105,204" fill="none" stroke="rgba(255,255,255,0.28)" stroke-width="1.2" />
            <ellipse cx="65" cy="23" rx="6" ry="3.5" fill="rgba(255,255,255,0.7)" stroke="#382d24" stroke-width="0.7" />
            <rect x="27" y="68" width="5" height="132" fill="rgba(255,255,255,0.28)" />
            <rect x="98" y="68" width="4" height="132" fill="rgba(255,255,255,0.15)" />

            {#if litPath}
                <rect x="26" y="72" width="4" height="124" fill="rgba(255,140,0,0.45)" filter="blur(1px)" />
                <rect x="98" y="72" width="4" height="124" fill="rgba(255,140,0,0.4)" filter="blur(1px)" />
            {/if}
        </svg>
    {/if}
</div>

<style>
    .nixie-tube-unit {
        --s: calc(var(--responsive-tube-scale, 1) * var(--custom-scale, 1));
        display: inline-flex;
        flex-direction: column;
        align-items: center;
        position: relative;
        user-select: none;
        margin: 0 calc(-2px * var(--s));
        flex-shrink: 0;
    }

    .is-dot-unit {
        margin: 0 calc(-5px * var(--s));
    }

    .tube-svg {
        width: calc(74px * var(--s));
        height: calc(142px * var(--s));
        overflow: visible;
        display: block;
        --tube-shadow: drop-shadow(0 4px 6px rgba(0, 0, 0, 0.15));
        filter: var(--tube-shadow) hue-rotate(var(--tube-hue, 0deg))
            brightness(var(--tube-bri, 1));
    }

    .dot-tube-svg {
        width: calc(36px * var(--s));
        --tube-shadow: drop-shadow(0 3px 5px rgba(0, 0, 0, 0.12));
    }

    .glow-live {
        animation: tube-plasma-flicker var(--flicker-dur, 18s) linear
            var(--flicker-delay, 0s) infinite;
    }

    .is-dot-unit .glow-live {
        animation-duration: calc(var(--flicker-dur, 18s) * 0.7);
    }

    @keyframes tube-plasma-flicker {
        0%, 35%, 40%, 74%, 80%, 100% {
            opacity: 1;
        }
        36.6% {
            opacity: 0.15;
        }
        37.4% {
            opacity: 0.55;
        }
        38.4% {
            opacity: 0.25;
        }
        78.2% {
            opacity: 0.28;
        }
        79% {
            opacity: 0.65;
        }
    }

    @media (prefers-reduced-motion: reduce) {
        .glow-live {
            animation: none;
        }
    }
</style>
