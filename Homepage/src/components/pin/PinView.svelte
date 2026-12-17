<script context="module" lang="ts">
    let nextFilterId = 0;
</script>

<script lang="ts">
    import type { Pin } from "./pin";

    export let pin: Pin;
    export let x = "50%";
    export let y = "-16px";
    export let centered = false;

    const filterId = `pin-tint-${nextFilterId++}`;

    $: renderedHeight = pin.size * (pin.artwork.height / pin.artwork.width);
    $: marginLeft = `${((0.5 - pin.anchor.x) * pin.size).toFixed(1)}px`;
    $: marginTop = centered
        ? `${((0.5 - pin.anchor.y) * renderedHeight).toFixed(1)}px`
        : undefined;
    $: anchorTop = centered
        ? y
        : `calc(${y} + ${(pin.anchor.y * renderedHeight).toFixed(1)}px)`;
</script>

<svg
    width="0"
    height="0"
    style="position: absolute; pointer-events: none;"
    aria-hidden="true"
>
    <defs>
        <filter id={filterId} color-interpolation-filters="sRGB">
            <feColorMatrix in="SourceGraphic" type="saturate" values="0" result="gray" />
            <feComponentTransfer in="gray" result="lifted">
                <feFuncR type="linear" slope="2.6" intercept="0.12" />
                <feFuncG type="linear" slope="2.6" intercept="0.12" />
                <feFuncB type="linear" slope="2.6" intercept="0.12" />
            </feComponentTransfer>
            <feFlood flood-color={pin.color} result="tint" />
            <feBlend in="lifted" in2="tint" mode="multiply" result="colored" />
            <feComponentTransfer in="SourceGraphic" result="w">
                <feFuncA type="table" tableValues="0 0 0 1 1" />
            </feComponentTransfer>
            <feComposite in="colored" in2="w" operator="in" result="coloredW" />
            <feComposite in="coloredW" in2="gray" operator="over" />
        </filter>
    </defs>
</svg>

<span
    class="pin-anchor"
    style:left={x}
    style:top={anchorTop}
    aria-hidden="true"
></span>

<img
    src={pin.src}
    class="pin-img"
    class:centered
    width={pin.artwork.width}
    height={pin.artwork.height}
    style:width="{pin.size}px"
    style:top={y}
    style:left={x}
    style:margin-left={marginLeft}
    style:margin-top={marginTop}
    style:filter="url(#{filterId})"
    alt=""
    aria-hidden="true"
/>

<style>
    .pin-anchor {
        position: absolute;
        width: 0;
        height: 0;
        pointer-events: none;
    }

    .pin-img {
        position: absolute;
        transform: translateX(-50%);
        height: auto;
        z-index: 25;
        pointer-events: none;
    }

    .pin-img.centered {
        transform: translate(-50%, -50%);
    }
</style>
