export interface Jitter {
    rotate: string;
    hoverRotate: string;
    x: string;
    y: string;
}

/** Generate subtle per-instance board placement jitter for notes and photos. */
export function randomJitter(maxRotation: number, maxOffset: number): Jitter {
    const rot = Math.random() * maxRotation * 2 - maxRotation;
    const hoverRot = rot + (rot < 0 ? -2.5 : 2.5);
    const x = Math.random() * maxOffset * 2 - maxOffset;
    const y = Math.random() * maxOffset * 2 - maxOffset;

    return {
        rotate: `${rot.toFixed(1)}deg`,
        hoverRotate: `${hoverRot.toFixed(1)}deg`,
        x: `${x.toFixed(3)}vw`,
        y: `${y.toFixed(3)}vh`,
    };
}
