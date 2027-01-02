// A card that is carried swings like a thing held by its middle: it lags behind the hand and comes to rest.

export interface Swing {
  /** In degrees, and in degrees per second */
  angle: number;
  speed: number;
}

const STIFFNESS = 220;
const DAMPING = 15;
const MOST_DEG = 16;
const DEG_PER_PX_MS = 9;

/** The swing after `ms`, while the card is carried at `velocity` pixels per millisecond to the right. */
export function swingStep({ angle, speed }: Swing, velocity: number, ms: number): Swing {
  const seconds = Math.min(ms, 32) / 1000; // after a pause of the page it would fly off
  const pull = Math.min(MOST_DEG, Math.max(-MOST_DEG, velocity * DEG_PER_PX_MS));
  const nextSpeed = speed + ((pull - angle) * STIFFNESS - speed * DAMPING) * seconds;
  return { angle: angle + nextSpeed * seconds, speed: nextSpeed };
}
