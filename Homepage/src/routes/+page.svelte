<script lang="ts">
    import PaperNote from "../components/PaperNote.svelte";
    import PhotoNote from "../components/PhotoNote.svelte";
    import StoryTimeline from "../components/StoryTimeline.svelte";
    import NixieAgeCounter from "../components/nixie/NixieAgeCounter.svelte";
    import GitActivityCounter from "../components/git/GitActivityCounter.svelte";
    import { Pin } from "../components/pin/pin";
    import { techCategories, storyEvents } from "../lib/content";

    import me from "../assets/images/me.jpg";
    import github from "../assets/images/github.png";
    import modernpainterdemo from "../assets/images/modernpainterdemo.gif";

    const MainPin = new Pin("#ff0000");
    const LinkPin = new Pin("#8080ff");
</script>

<main class="board">
    <header class="title-container">
        <PaperNote
            variant="lined"
            color="#cbf5e1"
            pin={MainPin}
            width="min(560px, 94vw)"
            maxRotation={2}
        >
            <h1 class="main-title">Welcome to my website</h1>
            <p class="subtitle">I hope you enjoy it</p>
        </PaperNote>
    </header>

    <section class="board-grid">
        <div class="portrait-cell">
            <PhotoNote src={me} alt="a picture of me" pin={MainPin}>
                <h2>that's me :D</h2>
                <p class="small-caption">
                    Actually why am I putting my face on the internet?
                </p>
            </PhotoNote>
        </div>

        <div class="about-cell">
            <PaperNote color="#e8da89" pin={MainPin} width="min(390px, 100%)">
                <h2>About me:</h2>
                <p class="lead-text">
                    Hi, I'm Alexander Straub, and I'm currently enrolled in the IMS
                    program at the Alte Kanti and the Berufsbildung Baden. <br />
                    For me, the most exciting thing about computer science is
                    <b>turning ideas into finished products</b>. Does that sound
                    generic? Yes it does. But I still love seeing an idea or
                    architecture go from a piece of paper to something that actually
                    runs.
                </p>
            </PaperNote>
        </div>

        <div class="main-column">
            <div class="full-span centered">
                <NixieAgeCounter
                    birthDate="2008-09-24T00:00"
                    decimals={8}
                    label="MY AGE"
                />
            </div>

            <PaperNote color="#e8da89" pin={MainPin}>
                <h2>My projects:</h2>
                <p class="lead-text">
                    Take a look at my projects on my GitHub account or the dedicated
                    page here:
                    <br />
                </p>

                <PaperNote
                    color="#ded9d9"
                    hoverColor="#cfe4ff"
                    link="https://example.com"
                    pin={LinkPin}
                    maxOffset={0}
                >
                    <h3 class="link-title">My projects</h3>
                </PaperNote>
            </PaperNote>

            <div class="github-tile">
                <a
                    class="github-link"
                    href="https://github.com/keinstein0"
                    target="_blank"
                    rel="noopener noreferrer"
                    aria-label="Link to my GitHub account"
                >
                    <img src={github} alt="Link to my GitHub account" />
                </a>

                <PaperNote
                    color="#ded9d9"
                    hoverColor="#cfe4ff"
                    link="https://github.com/keinstein0"
                    pin={LinkPin}
                    maxOffset={0}
                >
                    <h3 class="link-title">My github</h3>
                </PaperNote>
            </div>

            <div class="full-span painter-image-note">
                <PhotoNote
                    src={modernpainterdemo}
                    alt="a gif of smartpainter"
                    pin={MainPin}
                >
                    <h2>That's SmartPainter</h2>
                    <p class="small-caption">
                        in fact I was lying: its modern painter, the evolution of
                        SPainter
                    </p>
                </PhotoNote>
            </div>

            <div class="full-span my-technologies-note">
                <PaperNote color="#e8da89" pin={MainPin} width="min(460px, 100%)">
                    <h2>My technologies:</h2>
                </PaperNote>
            </div>

            {#each techCategories as category}
                <div class="tech-note">
                    <PaperNote color="#e8da89" pin={MainPin} variant="lined">
                        <h3>{category.title}</h3>
                        <ul class="tech-list">
                            {#each category.lines as line}
                                <li>
                                    {#each line as link, i}
                                        {#if i > 0}
                                            <span class="tech-sep"
                                                >&nbsp;{link.sep ?? "·"}&nbsp;</span
                                            >
                                        {/if}
                                        <a
                                            class="tech-link"
                                            href={link.url}
                                            target="_blank"
                                            rel="noreferrer">{link.label}</a
                                        >
                                    {/each}
                                </li>
                            {/each}
                        </ul>
                    </PaperNote>
                </div>
            {/each}

            <div class="full-span git-activity-counter-container">
                <GitActivityCounter
                    username="keinstein0"
                    label="GIT ACTIVITY"
                    showDeckHue={false}
                />
            </div>
        </div>

        <aside class="story-column">
            <StoryTimeline events={storyEvents} pin={MainPin} />
        </aside>
    </section>

    <div class="contact-section">
        <PaperNote color="#e8da89" pin={MainPin} variant="lined">
            <h2>Contact me:</h2>
            <p class="lead-text">
                Hi, I'm Alexander Straub, and I'm currently enrolled in the IMS
                program at the Alte Kanti and the Berufsbildung Baden. <br />
                For me, the most exciting thing about computer science is
                <b>turning ideas into finished products</b>. Does that sound
                generic? Yes it does. But I still love seeing an idea or
                architecture go from a piece of paper to something that actually
                runs.
            </p>
        </PaperNote>
    </div>
</main>

<style>
    @font-face {
        font-family: "handwritten";
        src: url("../assets/dreaming-outloud-pro-regular.otf")
            format("opentype");
    }

    :global(html) {
        background-color: #2b221a;
        overscroll-behavior: none;
    }

    :global(body) {
        margin: 0;
        min-height: 100vh;
        background-image: url("../assets/cardboard.webp");
        background-size: 75%;
        background-position: center;
        background-repeat: repeat;
        background-color: #2b221a;
        font-family: "handwritten", cursive, sans-serif;
    }

    .board {
        max-width: 1120px;
        margin: 0 auto;
        padding: 2.5rem 1.25rem 4rem;
        box-sizing: border-box;
        overflow-x: clip;
    }

    .title-container {
        display: flex;
        justify-content: center;
        margin-bottom: clamp(2.5rem, 6vw, 6rem);
    }

    .main-title {
        font-size: clamp(2rem, 6vw, 3rem);
        letter-spacing: 1px;
        margin: 0;
    }

    .board p.subtitle {
        text-align: center;
        margin-top: 0.2rem;
        font-weight: 400;
        font-size: 24px;
    }

    .board p.lead-text {
        font-size: 20px;
    }

    .board p.small-caption {
        font-size: 10px;
    }

    .board h3.link-title {
        color: #0000af;
    }

    /* Main board layout: stacks cleanly on mobile/tablet, switches to the
       3-column layout (2-col main area + right story sidebar) at 1000px. */
    .board-grid {
        display: grid;
        grid-template-columns: minmax(0, 1fr);
        gap: 2.5rem 2.25rem;
        align-items: start;
    }

    .board-grid > *,
    .main-column > * {
        min-width: 0;
    }

    .portrait-cell {
        justify-self: center;
        width: min(360px, 100%);
    }

    .about-cell {
        display: flex;
        justify-content: center;
        width: 100%;
    }

    .main-column {
        display: grid;
        grid-template-columns: minmax(0, 1fr);
        gap: 2.5rem 2.25rem;
        align-items: start;
    }

    .full-span {
        grid-column: 1 / -1;
    }

    .centered {
        justify-self: center;
        width: 100%;
    }

    @media (min-width: 640px) {
        .main-column {
            grid-template-columns: repeat(2, minmax(0, 1fr));
        }

        .painter-image-note {
            width: 50%;
            justify-self: center;
        }
    }

    @media (min-width: 1000px) {
        .board-grid {
            grid-template-columns: repeat(3, minmax(0, 1fr));
        }

        .portrait-cell {
            width: 100%;
        }

        .about-cell {
            grid-column: 2 / 4;
        }

        .main-column {
            grid-column: 1 / 3;
        }

        .story-column {
            grid-column: 3;
        }
    }

    .my-technologies-note {
        text-align: center;
    }

    .git-activity-counter-container {
        justify-self: center;
        width: 100%;
        max-width: 720px;
    }

    .contact-section {
        margin-top: 2.5rem;
    }

    .tech-note h3 {
        margin: 0 0 0.35rem;
        padding-bottom: 0.15rem;
        font-size: 1.1rem;
        letter-spacing: 0.04em;
        border-bottom: 1.5px dashed rgba(26, 26, 26, 0.35);
    }

    .tech-list {
        list-style: none;
        margin: 0;
        padding: 0;
        font-size: 1.25rem;
        line-height: 1.35;
        display: flex;
        flex-direction: column;
        gap: 0.2rem;
    }

    .tech-list li {
        margin: 0;
    }

    .tech-link {
        color: inherit;
        text-decoration: none;
        transition: color 0.15s ease;
    }

    .tech-link:hover,
    .tech-link:focus-visible {
        color: #0000af;
        text-decoration: underline;
    }

    .tech-sep {
        white-space: nowrap;
    }

    /* GitHub sticker + pinned note overlap as one unit so the single pin
       reads as pinning both layers together. */
    .github-tile {
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-self: center;
        width: min(280px, 100%);
    }

    .github-link {
        position: relative;
        z-index: 2;
    }

    .github-link img {
        display: block;
        width: 210px;
        height: auto;
        transform: rotate(15deg);
        filter: drop-shadow(0 2px 4px rgba(0, 0, 0, 0.25));
        transition:
            transform 0.28s cubic-bezier(0.175, 0.885, 0.32, 1.275),
            filter 0.28s ease;
    }

    .github-link:hover img {
        transform: rotate(10deg) scale(1.04);
        filter: drop-shadow(0 4px 7px rgba(0, 0, 0, 0.3));
    }

    .github-tile :global(.note-wrapper) {
        width: 100%;
        margin-top: -34px;
    }

    .github-tile:hover .github-link {
        z-index: 22;
    }

    .github-tile:hover :global(.note-wrapper .paper) {
        background-color: #cfe4ff;
    }
</style>
