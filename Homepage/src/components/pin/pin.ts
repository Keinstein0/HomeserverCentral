import defaultPinSrc from "../../assets/pins/Pin-01.png";

export interface PinOptions {
    anchor?: { x: number; y: number };
    artwork?: { width: number; height: number };
}

/**
 * A recolorable pushpin config that can be shared across notes.
 *
 *   const pin = new Pin('#3b82f6');
 *   <PaperNote {pin}>...</PaperNote>
 */
export class Pin {
    readonly src: string;
    readonly color: string;
    readonly size: number;
    /** Center of the pin head as a fraction of the artwork. */
    readonly anchor: { x: number; y: number };
    /** Natural artwork dimensions to prevent reflow before load. */
    readonly artwork: { width: number; height: number };

    constructor(
        color = "#d90000",
        size = 44,
        src: string = defaultPinSrc,
        options: PinOptions = {},
    ) {
        this.color = color;
        this.size = size;
        this.src = src;
        this.anchor = options.anchor ?? { x: 0.723, y: 0.361 };
        this.artwork = options.artwork ?? { width: 450, height: 352 };
    }
}
