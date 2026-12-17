<script lang="ts">
    import { onMount } from "svelte";
    import MetalChassis from "../MetalChassis.svelte";

    export let username = "keinstein0";
    export let label = "GIT ACTIVITY";
    export let weeks = 32;
    export let showDeckHue = false;

    type Level = 0 | 1 | 2 | 3 | 4;
    interface ContributionDay {
        date: string;
        count: number;
        level: Level;
    }

    const MONTHS = [
        "Jan", "Feb", "Mar", "Apr", "May", "Jun",
        "Jul", "Aug", "Sep", "Oct", "Nov", "Dec",
    ];
    const WEEKDAYS = ["Mon", "", "Wed", "", "Fri", "", "Sun"];

    let columns: ContributionDay[][] = [];
    let monthLabels: (string | null)[] = [];
    let hoveredDay: ContributionDay | null = null;
    let totalContributions: number | null = null;

    function formatDate(iso: string): string {
        const [y, m, d] = iso.split("-");
        return y && m && d ? `${d}-${m}-${y}` : iso;
    }

    function dateKey(date: Date): string {
        const m = String(date.getMonth() + 1).padStart(2, "0");
        const d = String(date.getDate()).padStart(2, "0");
        return `${date.getFullYear()}-${m}-${d}`;
    }

    /**
     * Builds a Monday-to-Sunday calendar grid running oldest -> newest
     * (left -> right), independent of API response ordering.
     */
    function buildCalendarGrid(
        numWeeks: number,
        dayFor: (date: Date) => ContributionDay,
    ) {
        const today = new Date();
        const mondayOffset = (today.getDay() + 6) % 7;
        const start = new Date(
            today.getFullYear(),
            today.getMonth(),
            today.getDate() - mondayOffset - (numWeeks - 1) * 7,
        );

        const cols: ContributionDay[][] = [];
        const labels: (string | null)[] = [];
        let lastMonth = -1;

        for (let w = 0; w < numWeeks; w++) {
            const col: ContributionDay[] = [];
            let monthLabel: string | null = null;
            let monthIdx = -1;

            for (let d = 0; d < 7; d++) {
                const current = new Date(start);
                current.setDate(start.getDate() + w * 7 + d);
                if (current.getDate() === 1) {
                    monthIdx = current.getMonth();
                    if (w > 0 && monthIdx !== lastMonth) {
                        monthLabel = MONTHS[monthIdx];
                    }
                }
                col.push(dayFor(current));
            }

            if (monthLabel) lastMonth = monthIdx;
            cols.push(col);
            labels.push(monthLabel);
        }

        return { columns: cols, monthLabels: labels };
    }

    // Deterministic offline placeholder pattern until live data arrives.
    function makeFallbackDay() {
        let seed = 42;
        return (date: Date): ContributionDay => {
            seed = (seed * 1664525 + 1013904223) % 4294967296;
            const r = seed / 4294967296;
            const level: Level =
                r > 0.86 ? 4 : r > 0.7 ? 3 : r > 0.52 ? 2 : r > 0.36 ? 1 : 0;
            const count = level === 0 ? 0 : level * 2 + Math.floor(r * 10) % 3;
            return { date: dateKey(date), count, level };
        };
    }

    ({ columns, monthLabels } = buildCalendarGrid(weeks, makeFallbackDay()));

    onMount(() => {
        const controller = new AbortController();
        const url = `https://github-contributions-api.jogruber.de/v4/${encodeURIComponent(username)}?y=last`;

        fetch(url, { signal: controller.signal })
            .then((res) => (res.ok ? res.json() : null))
            .then((data) => {
                if (!Array.isArray(data?.contributions) || !data.contributions.length) {
                    return;
                }
                const byDate = new Map<string, ContributionDay>();
                for (const c of data.contributions) {
                    const key = String(c.date ?? "");
                    byDate.set(key, {
                        date: key,
                        count: Number(c.count ?? 0),
                        level: Math.min(4, Math.max(0, Number(c.level ?? 0))) as Level,
                    });
                }

                const today = new Date();
                let total = 0;
                const result = buildCalendarGrid(weeks, (date) => {
                    const key = dateKey(date);
                    if (date > today) return { date: key, count: 0, level: 0 };
                    const day = byDate.get(key);
                    if (day) total += day.count;
                    return day ?? { date: key, count: 0, level: 0 };
                });

                columns = result.columns;
                monthLabels = result.monthLabels;
                totalContributions = total;
            })
            .catch(() => {
                // Keep fallback grid silently when offline or aborted.
            });

        return () => controller.abort();
    });
</script>

<MetalChassis
    maxWidth="680px"
    apparatusMaxWidth="720px"
    deckHeight="22px"
    facePadding="10px 2.2rem 2.1rem"
    mobileFacePadding="10px 1.2rem 1.8rem"
>
    <svelte:fragment slot="deck">
        {#if showDeckHue}
            <div class="led-deck-reflection"></div>
        {/if}
    </svelte:fragment>

    <div class="matrix-scroller">
        <div class="matrix-content">
            <div class="month-row">
                {#each columns as _, w}
                    <span class="month-cell">{monthLabels[w] ?? ""}</span>
                {/each}
            </div>

            <div class="bezel-row">
                <div class="weekday-labels" aria-hidden="true">
                    {#each WEEKDAYS as dayName}
                        <span>{dayName}</span>
                    {/each}
                </div>

                <div class="led-bezel">
                    <div
                        class="led-matrix"
                        role="img"
                        aria-label="Git activity LED matrix for {username}"
                        on:mouseleave={() => (hoveredDay = null)}
                    >
                        {#each columns as week}
                            <div class="led-col">
                                {#each week as day}
                                    <span
                                        class="led level-{day.level}"
                                        role="presentation"
                                        title="{formatDate(day.date)}: {day.count} contribution{day.count === 1 ? '' : 's'}"
                                        on:mouseenter={() => (hoveredDay = day)}
                                    ></span>
                                {/each}
                            </div>
                        {/each}
                    </div>
                </div>
            </div>
        </div>
    </div>

    <div class="face-footer">
        <div class="readout">
            {#if hoveredDay}
                <span>
                    {formatDate(hoveredDay.date)} · {hoveredDay.count} commit{hoveredDay.count === 1 ? "" : "s"}
                </span>
            {:else if totalContributions !== null}
                <span>{totalContributions} commits / {weeks}w</span>
            {:else}
                <span>@{username}</span>
            {/if}
        </div>

        {#if label}
            <span class="engraved-label">{label}</span>
        {/if}
    </div>
</MetalChassis>

<style>
    .led-deck-reflection {
        position: absolute;
        inset: 0;
        background: radial-gradient(
            ellipse at 50% 100%,
            rgba(34, 255, 102, 0.22) 0%,
            rgba(16, 185, 72, 0.08) 55%,
            transparent 80%
        );
        pointer-events: none;
    }

    .matrix-scroller {
        width: 100%;
        min-width: 0;
        overflow-x: auto;
    }

    .matrix-content {
        min-width: 410px;
        position: relative;
    }

    .month-row {
        display: flex;
        justify-content: space-between;
        margin: 0 14px 8px calc(30px + 6px + 14px);
        line-height: 1;
        box-sizing: border-box;
    }

    .month-cell,
    .weekday-labels {
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
            monospace;
        font-size: 0.7rem;
        font-weight: 700;
        color: #060503;
        text-shadow: 0 1px 0 rgba(255, 255, 255, 0.35);
    }

    .month-cell {
        flex: none;
        width: 10px;
        line-height: 1;
        white-space: nowrap;
    }

    .bezel-row {
        display: flex;
        align-items: flex-start;
        gap: 6px;
        width: 100%;
    }

    .weekday-labels {
        display: flex;
        flex-direction: column;
        width: 30px;
        flex: none;
        text-align: right;
        user-select: none;
        padding-top: 10px;
        box-sizing: border-box;
    }

    .weekday-labels span {
        height: 14px;
        line-height: 14px;
        white-space: nowrap;
    }

    .led-bezel {
        width: 100%;
        background: linear-gradient(180deg, #070a08 0%, #0d130f 100%);
        border-radius: 6px;
        padding: 12px 14px;
        box-sizing: border-box;
        border-top: 2px solid #030403;
        border-left: 1.5px solid #050706;
        border-right: 1.5px solid rgba(255, 255, 255, 0.08);
        border-bottom: 1.5px solid rgba(255, 255, 255, 0.14);
        box-shadow:
            inset 0 4px 12px rgba(0, 0, 0, 0.95),
            0 1px 0 rgba(255, 255, 255, 0.12);
    }

    .led-matrix {
        display: flex;
        justify-content: space-between;
        gap: 4px;
    }

    .led-col {
        display: flex;
        flex-direction: column;
        gap: 4px;
    }

    .led {
        width: 10px;
        height: 10px;
        border-radius: 50%;
        display: block;
        cursor: default;
        background: radial-gradient(
            circle at 35% 35%,
            var(--hi) 0%,
            var(--mid) 60%,
            var(--lo) 100%
        );
        box-shadow: var(--glow);
        transition: transform 0.12s ease;
    }

    .led:hover {
        transform: scale(1.35);
        z-index: 3;
    }

    .level-0 {
        --hi: #1d2e22;
        --mid: #0d1710;
        --lo: #070d09;
        --glow: inset 0 1px 2px rgba(0, 0, 0, 0.85), 0 0 1px rgba(0, 0, 0, 0.6);
    }
    .level-1 {
        --hi: #4ade80;
        --mid: #166534;
        --lo: #0d3b1e;
        --glow: 0 0 4px rgba(34, 197, 94, 0.45),
            inset 0 1px 1px rgba(255, 255, 255, 0.25);
    }
    .level-2 {
        --hi: #86efac;
        --mid: #22c55e;
        --lo: #15803d;
        --glow: 0 0 6px rgba(34, 197, 94, 0.7),
            0 0 10px rgba(34, 197, 94, 0.25),
            inset 0 1px 1px rgba(255, 255, 255, 0.35);
    }
    .level-3 {
        --hi: #bbf7d0;
        --mid: #4ade80;
        --lo: #16a34a;
        --glow: 0 0 7px rgba(74, 222, 128, 0.85),
            0 0 14px rgba(34, 197, 94, 0.45),
            inset 0 1px 1.5px rgba(255, 255, 255, 0.5);
    }
    .level-4 {
        --hi: #ecfdf5;
        --mid: #6ee7b7;
        --lo: #22c55e;
        --glow: 0 0 8px rgba(110, 231, 183, 0.95),
            0 0 16px rgba(34, 197, 94, 0.65),
            inset 0 1px 2px rgba(255, 255, 255, 0.75);
    }

    .face-footer {
        width: 100%;
        display: flex;
        flex-wrap: wrap;
        align-items: center;
        justify-content: space-between;
        gap: 0.35rem 0.75rem;
        padding: 0 0.5rem;
        box-sizing: border-box;
        min-height: 1.4rem;
    }

    .readout {
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
            monospace;
        font-size: 0.75rem;
        letter-spacing: 0.06em;
        color: rgba(134, 239, 172, 0.78);
        text-shadow: 0 0 6px rgba(34, 197, 94, 0.45);
    }

    .engraved-label {
        font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas,
            monospace;
        font-size: 1.05rem;
        font-weight: 800;
        letter-spacing: 0.22em;
        text-transform: uppercase;
        color: #060503;
        text-shadow: 0 1px 0 rgba(255, 255, 255, 0.4);
        user-select: none;
    }
</style>
