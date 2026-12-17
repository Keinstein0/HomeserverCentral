<script lang="ts">
    import PaperNote from "./PaperNote.svelte";
    import type { Pin } from "./pin/pin";
    import type { ContactItem } from "../lib/content";

    export let title = "Get in touch";
    export let items: ContactItem[] = [];
    export let pin: Pin | undefined = undefined;
    export let color = "#cbf5e1";
</script>

<section class="contact-section" aria-labelledby="contact-heading">
    <PaperNote
        variant="lined"
        {color}
        {pin}
        maxRotation={1}
        maxOffset={1}
    >
        <div class="contact-layout">
            <h2 id="contact-heading" class="contact-title">{title}</h2>

            <ul class="contact-grid">
                {#each items as item (item.id)}
                    <li>
                        <a
                            class="contact-item"
                            href={item.href}
                            target={item.external ? "_blank" : undefined}
                            rel={item.external ? "noopener noreferrer" : undefined}
                        >
                            <span class="contact-icon" aria-hidden="true">
                                {#if item.id === "email"}
                                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                                        <rect x="2.5" y="4.5" width="19" height="15" rx="2" />
                                        <path d="M3.5 6l8.5 6.5L20.5 6" />
                                    </svg>
                                {:else if item.id === "github"}
                                    <svg viewBox="0 0 24 24" fill="currentColor">
                                        <path
                                            fill-rule="evenodd"
                                            clip-rule="evenodd"
                                            d="M12 2C6.477 2 2 6.484 2 12.017c0 4.425 2.865 8.18 6.839 9.504.5.092.682-.217.682-.483 0-.237-.008-.868-.013-1.703-2.782.605-3.369-1.343-3.369-1.343-.454-1.158-1.11-1.466-1.11-1.466-.908-.62.069-.608.069-.608 1.003.07 1.53 1.032 1.53 1.032.892 1.53 2.341 1.088 2.91.832.092-.647.35-1.088.636-1.338-2.22-.253-4.555-1.113-4.555-4.951 0-1.093.39-1.988 1.029-2.688-.103-.253-.446-1.272.098-2.65 0 0 .84-.27 2.75 1.026A9.564 9.564 0 0 1 12 6.844a9.59 9.59 0 0 1 2.504.337c1.909-1.296 2.747-1.027 2.747-1.027.546 1.379.202 2.398.1 2.651.64.7 1.028 1.595 1.028 2.688 0 3.848-2.339 4.695-4.566 4.943.359.309.678.92.678 1.855 0 1.338-.012 2.419-.012 2.747 0 .268.18.58.688.482A10.02 10.02 0 0 0 22 12.017C22 6.484 17.522 2 12 2Z"
                                        />
                                    </svg>
                                {:else if item.id === "linkedin"}
                                    <svg viewBox="0 0 24 24" fill="currentColor">
                                        <path
                                            d="M19 3A2 2 0 0 1 21 5V19A2 2 0 0 1 19 21H5A2 2 0 0 1 3 19V5A2 2 0 0 1 5 3H19M8.34 17.34V10.17H6.09V17.34H8.34M7.22 9.21C7.95 9.21 8.53 8.62 8.53 7.89C8.53 7.17 7.95 6.58 7.22 6.58C6.49 6.58 5.91 7.17 5.91 7.89C5.91 8.62 6.49 9.21 7.22 9.21M18 17.34V13.4C18 11.3 16.88 10.02 15.17 10.02C13.97 10.02 13.3 10.68 12.97 11.2V10.17H10.72C10.75 10.8 10.72 17.34 10.72 17.34H12.97V13.34C12.97 13.12 12.99 12.91 13.05 12.76C13.23 12.33 13.63 11.88 14.31 11.88C15.2 11.88 15.75 12.56 15.75 13.56V17.34H18Z"
                                        />
                                    </svg>
                                {:else if item.id === "matrix"}
                                    <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
                                        <path d="M5.5 4.5H3.5V19.5H5.5" />
                                        <path d="M18.5 4.5H20.5V19.5H18.5" />
                                        <path d="M7.5 16V9.2" />
                                        <path d="M7.5 11.2C7.5 9.8 8.6 9 9.8 9C11 9 12 9.8 12 11.2V16" />
                                        <path d="M12 11.2C12 9.8 13.1 9 14.3 9C15.5 9 16.5 9.8 16.5 11.2V16" />
                                    </svg>
                                {/if}
                            </span>

                            <span class="contact-text">
                                <span class="contact-label">{item.label}</span>
                                <span class="contact-value">{item.value}</span>
                            </span>
                        </a>
                    </li>
                {/each}
            </ul>
        </div>
    </PaperNote>
</section>

<style>
    .contact-section {
        margin-top: 3rem;
        width: 100%;
    }

    .contact-layout {
        display: grid;
        grid-template-columns: minmax(0, 1fr);
        gap: 1.5rem 2.5rem;
        padding: 1.1rem 1rem 1.25rem;
        box-sizing: border-box;
        align-items: end;
    }

    .contact-layout .contact-title {
        margin: 0;
        text-align: left;
        font-size: clamp(2.1rem, 4.4vw, 3.25rem);
        font-weight: 700;
        line-height: 1.05;
        letter-spacing: 0.01em;
        color: #163022;
    }

    .contact-layout .contact-grid {
        list-style: none;
        margin: 0;
        padding: 0;
        display: grid;
        grid-template-columns: minmax(0, 1fr);
        gap: 1.35rem 2.5rem;
    }

    .contact-layout .contact-grid li {
        margin: 0;
        min-width: 0;
    }

    .contact-item {
        display: inline-flex;
        align-items: center;
        gap: 0.9rem;
        color: #163022;
        text-decoration: none;
        max-width: 100%;
        transition: color 0.15s ease;
    }

    .contact-icon {
        flex-shrink: 0;
        width: 24px;
        height: 24px;
        display: inline-flex;
        align-items: center;
        justify-content: center;
        color: #163022;
        transition:
            color 0.15s ease,
            transform 0.18s ease;
    }

    .contact-icon svg {
        width: 100%;
        height: 100%;
        display: block;
    }

    .contact-text {
        display: flex;
        flex-direction: column;
        min-width: 0;
        line-height: 1.25;
    }

    .contact-label {
        font-size: 0.9rem;
        color: rgba(22, 48, 34, 0.65);
        letter-spacing: 0.02em;
    }

    .contact-value {
        font-size: 1.15rem;
        text-decoration: underline;
        text-underline-offset: 4px;
        text-decoration-thickness: 1.5px;
        text-decoration-color: rgba(22, 48, 34, 0.55);
        overflow-wrap: anywhere;
        transition:
            color 0.15s ease,
            text-decoration-color 0.15s ease;
    }

    .contact-item:hover,
    .contact-item:focus-visible {
        color: #0000af;
        outline: none;
    }

    .contact-item:hover .contact-icon,
    .contact-item:focus-visible .contact-icon {
        color: #0000af;
        transform: scale(1.08);
    }

    .contact-item:hover .contact-value,
    .contact-item:focus-visible .contact-value {
        text-decoration-color: #0000af;
    }

    .contact-item:focus-visible .contact-value {
        outline: 2px solid #0000af;
        outline-offset: 3px;
        border-radius: 2px;
    }

    @media (min-width: 600px) {
        .contact-layout .contact-grid {
            grid-template-columns: minmax(0, auto) minmax(0, 1fr);
            gap: 1.5rem 2.75rem;
        }
    }

    @media (min-width: 860px) {
        .contact-layout {
            grid-template-columns: minmax(210px, 0.85fr) minmax(0, 2fr);
            padding: 1.65rem 1.75rem 1.8rem;
        }
    }
</style>
