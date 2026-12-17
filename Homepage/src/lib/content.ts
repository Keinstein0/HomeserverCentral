export interface TechLink {
    label: string;
    url: string;
    sep?: string;
}

export interface TechCategory {
    title: string;
    lines: TechLink[][];
}

export interface StoryEvent {
    date: string;
    title: string;
    text: string;
    link?: string;
}

export type ContactIcon = "email" | "matrix" | "github" | "linkedin";

export interface ContactItem {
    id: ContactIcon;
    label: string;
    value: string;
    href: string;
    external?: boolean;
}

// Dedicated robotics page — placeholder until defined.
export const roboticsUrl = "https://example.com";

// LinkedIn profile — placeholder until exact profile URL is filled in.
export const linkedinUrl = "https://www.linkedin.com/";

export const contactItems: ContactItem[] = [
    {
        id: "email",
        label: "Email",
        value: "alex@see5.ch",
        href: "mailto:alex@see5.ch",
    },
    {
        id: "matrix",
        label: "Matrix",
        value: "@keinstein:matrix.keinstein0.ch",
        href: "https://matrix.to/#/@keinstein:matrix.keinstein0.ch",
        external: true,
    },
    {
        id: "github",
        label: "GitHub",
        value: "github.com/keinstein0",
        href: "https://github.com/keinstein0",
        external: true,
    },
    {
        id: "linkedin",
        label: "LinkedIn",
        value: "Alexander Straub",
        href: linkedinUrl,
        external: true,
    },
];

export const techCategories: TechCategory[] = [
    {
        title: "Programming Languages",
        lines: [
            [
                { label: "C#", url: "https://dotnet.microsoft.com/languages/csharp" },
                {
                    label: "(ASP.NET, EF, AOT, MonoGame)",
                    url: "https://dotnet.microsoft.com/languages/csharp",
                    sep: "",
                },
            ],
            [
                { label: "Python", url: "https://www.python.org/" },
                { label: "(Flask, Pygame, ML)", url: "https://www.python.org/", sep: "" },
            ],
            [
                { label: "Astro", url: "https://astro.build/" },
                { label: "Svelte", url: "https://svelte.dev/" },
                { label: "Node.js", url: "https://nodejs.org/" },
            ],
            [
                { label: "HTML/CSS/JS", url: "https://developer.mozilla.org/docs/Web" },
                { label: "SQL", url: "https://en.wikipedia.org/wiki/SQL" },
                { label: "MongoDB", url: "https://www.mongodb.com/" },
            ],
        ],
    },
    {
        title: "General Tech",
        lines: [
            [{ label: "Fedora Linux", url: "https://fedoraproject.org/" }],
            [
                { label: "MCP", url: "https://modelcontextprotocol.io/" },
                { label: "A2A", url: "https://a2a-protocol.org/" },
                { label: "OpenRouter", url: "https://openrouter.ai/" },
            ],
            [
                { label: "Docker", url: "https://www.docker.com/" },
                { label: "(Dev Containers)", url: "https://containers.dev/", sep: "" },
                { label: "Caddy", url: "https://caddyserver.com/" },
            ],
            [
                { label: "Matrix", url: "https://matrix.org/" },
                {
                    label: "(Tuwunel)",
                    url: "https://github.com/matrix-construct/tuwunel",
                    sep: "",
                },
            ],
            [
                { label: "Git", url: "https://git-scm.com/" },
                { label: "GitHub Actions", url: "https://github.com/features/actions" },
            ],
        ],
    },
];

export const storyEvents: StoryEvent[] = [
    {
        date: "November 2026",
        title: "This website goes live",
        text: "Moved my personal site over to my homeserver, with a fresh redesign that looks way better.",
    },
    {
        date: "May 2025",
        title: "1st place at FLL Open Africa Championship",
        text: "Traveled all the way to South Africa with my robotics team and ended up winning 1st place overall!",
        link: roboticsUrl,
    },
    {
        date: "August 2024",
        title: "Started the IMS program",
        text: "Started IMS and immediately dove into my biggest project so far: SmartPainter.",
    },
    {
        date: "July 2024",
        title: "My first internship",
        text: "Landed an internship at VGT in Aarau, which turned into my full-time IMS apprenticeship.",
    },
    {
        date: "March 2024",
        title: "First GitHub repo",
        text: "After tinkering with little games in WebTigerJython, I finally pushed my first real project to GitHub.",
    },
    {
        date: "Summer 2023",
        title: "Joined the robotics team 'mindfactory'",
        text: "After 5 years in the cantonal robotics course, I joined our competitive FIRST LEGO League team.",
        link: roboticsUrl,
    },
];
