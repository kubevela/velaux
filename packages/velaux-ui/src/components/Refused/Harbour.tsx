import React from 'react';

import { customisationService } from '../../services/CustomisationService';
import { harbourSign } from '../../utils/harbourSign';

// One wave is 20 units wide; the water runs a wave past each edge so it can drift by one.
const waves = (y: number, height: number) => {
  let d = `M -20 ${y}`;
  for (let x = -20; x < 380; x += 20) {
    d += ` Q ${x + 5} ${y - height}, ${x + 10} ${y} Q ${x + 15} ${y + height}, ${x + 20} ${y}`;
  }
  return d;
};

// Ship is the KubeVela mark (src/assets/KubeVela-01.svg) under a pirate flag on a
// staff at the tall sail's tip, scaled and placed so its waterline is y 0.
const Ship = () => (
  <g className="harbour-ship-bob">
    <line className="harbour-staff" x1="5.8" y1="-45" x2="5.8" y2="-58" />
    <rect className="harbour-flag" x="6.3" y="-58" width="13" height="8" rx="0.8" />
    <circle className="harbour-flag-mark" cx="12.8" cy="-54.8" r="1.6" />
    <path className="harbour-flag-bones" d="M 9.6 -51.5 L 16 -53.1 M 9.6 -53.1 L 16 -51.5" />
    <g transform="translate(-35 -55) scale(0.6)">
      <path
        className="harbour-hull"
        d="M32.05,96.24a11.58,11.58,0,0,0,10,5.79,11.34,11.34,0,0,0,5.62-1.47,6,6,0,0,1,5.89,0A11.33,11.33,0,0,0,59.19,102a11.52,11.52,0,0,0,5.27-1.27,6.17,6.17,0,0,1,5.7,0,11.55,11.55,0,0,0,15.28-4.52Z"
      />
      <path className="harbour-sail" d="M91.52,76.27,91.38,74C90,51.79,81.7,30.91,68.07,15.23h0v60Z" />
      <path className="harbour-sail" d="M64.86,75.05V27.8A79.26,79.26,0,0,0,42,74Z" />
      <path
        className="harbour-hull"
        d="M43.87,78.38,42,74,20.35,73l6,14.12h0a10.16,10.16,0,0,0,8.79,5.08A10,10,0,0,0,40,91a7.32,7.32,0,0,1,7.17,0,10,10,0,0,0,9.78,0,7.3,7.3,0,0,1,7.17,0,10,10,0,0,0,9.78,0,7.32,7.32,0,0,1,7.17,0A10,10,0,0,0,86,92.23a10.16,10.16,0,0,0,8.79-5.08l2.46-5L46,79.84A2.38,2.38,0,0,1,43.87,78.38Z"
      />
    </g>
  </g>
);

// The board is a fixed width, sized for a line of the sign, and grows upward
// for a second line; its foot stays on the post.
const boardLeft = 140;
const boardWidth = 106;
const boardFoot = 89;
const lineHeight = 12;

// Puff is a gun's smoke, Splash is its warning shot falling short of the bow.
const Puff = (props: { n: number }) => (
  <g className={`harbour-puff harbour-puff-${props.n}`}>
    <circle cx="261" cy="69" r="5.5" />
    <circle cx="257" cy="63" r="4" />
    <circle cx="267" cy="62" r="4.5" />
    <circle cx="272" cy="68" r="3.5" />
  </g>
);

const Splash = (props: { n: number; x: number }) => (
  <path
    className={`harbour-splash harbour-splash-${props.n}`}
    d={`M ${props.x} 112 Q ${props.x - 2} 102 ${props.x - 6} 98 M ${props.x} 112 Q ${props.x} 100 ${props.x} 94 M ${
      props.x
    } 112 Q ${props.x + 2} 102 ${props.x + 6} 98`}
  />
);

/**
 * Harbour is a port turning a ship away: the ship sails in, the fort fires two
 * warning shots ahead of its bow, and it turns and flees. It plays once over
 * 8s and ends on the empty harbour; with reduced motion only that last frame shows.
 */
export const Harbour = (props: { name: string }) => {
  const sign = harbourSign(props.name);
  const pennant = customisationService.get().accentColor || '#006fff';
  const centre = boardLeft + boardWidth / 2;
  const height = 4 + lineHeight * Math.max(1, sign.lines.length);
  return (
    <svg
      className="harbour"
      viewBox="0 0 360 150"
      role="img"
      aria-label={sign.title ? `${sign.title} turns the ship away` : 'The harbour turns the ship away'}
    >
      <defs>
        <linearGradient id="harbour-depth" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#dbeafe" />
          <stop offset="1" stopColor="#dbeafe" stopOpacity="0" />
        </linearGradient>
      </defs>
      <path className="harbour-water-back" d={waves(108, 1.6)} />

      <g className="harbour-fort">
        <line className="harbour-pole" x1="322" y1="57" x2="322" y2="34" />
        <path className="harbour-pennant" d="M 322 35 L 338 39 L 322 43 Z" style={{ fill: pennant }} />
        <path
          className="harbour-wall"
          d="M 266 112 V 78 H 272 V 73 H 280 V 78 H 288 V 73 H 296 V 78 H 304 V 57 H 308 V 52 H 314 V 57 H 320 V 52 H 326 V 57 H 332 V 52 H 338 V 57 H 342 V 78 H 346 V 73 H 354 V 112 Z"
        />
        <path
          className="harbour-stones"
          d="M 266 90 H 354 M 266 101 H 354 M 284 78 V 90 M 312 90 V 101 M 296 101 V 112 M 330 78 V 90 M 352 90 V 101"
        />
        <rect className="harbour-gate" x="315" y="88" width="16" height="24" rx="8" />
        {/* The gun sits on the wall's top, so its smoke rises clear of the sign. */}
        <rect className="harbour-cannon" x="262" y="73.5" width="20" height="4.5" rx="2" />
        <circle className="harbour-flash harbour-flash-1" cx="261" cy="75.7" r="2.6" />
        <circle className="harbour-flash harbour-flash-2" cx="261" cy="75.7" r="2.6" />
      </g>

      <g className="harbour-sign">
        <title>{sign.title}</title>
        <rect className="harbour-jetty" x={boardLeft - 6} y="108" width={268 - boardLeft + 6} height="4" rx="1" />
        <line className="harbour-post" x1={centre} y1="108" x2={centre} y2={boardFoot} />
        <rect
          className="harbour-board"
          x={boardLeft}
          y={boardFoot - height}
          width={boardWidth}
          height={height}
          rx="2"
        />
        {sign.lines.map((line, i) => (
          <text
            key={i}
            className="harbour-board-text"
            x={centre}
            y={boardFoot - 5 - lineHeight * (sign.lines.length - 1 - i)}
            textAnchor="middle"
          >
            {line}
          </text>
        ))}
      </g>

      <Puff n={1} />
      <Puff n={2} />

      <g transform="translate(0 112)">
        <g className="harbour-ship">
          <g className="harbour-ship-turn">
            <Ship />
          </g>
        </g>
      </g>

      <Splash n={1} x={136} />
      <Splash n={2} x={128} />

      <g className="harbour-water">
        <path className="harbour-sea" fill="url(#harbour-depth)" d={`${waves(112, 2.2)} V 150 H -20 Z`} />
        <path className="harbour-line" d={waves(112, 2.2)} />
      </g>
    </svg>
  );
};
