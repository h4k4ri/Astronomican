import React, { useId } from 'react';

// Astronomican mark: golden eight-point star (long cardinal rays, short
// diagonals), ring, inner star and dark core. Simplified so it stays clean at
// 20–32px; `glow` adds a soft halo for large sizes only.

const CARDINAL = 'M32 3 L35.2 24 L32 27.5 L28.8 24 Z';
const DIAGONAL = 'M32 12 L34.4 25 L32 27.5 L29.6 25 Z';
const INNER_STAR = 'M32 22 L34.7 29.3 L42 32 L34.7 34.7 L32 42 L29.3 34.7 L22 32 L29.3 29.3 Z';

function AstronomicanIcon({ size = 32, glow = false, title, className }) {
  // Unique per instance: several marks on one page must not share gradient
  // ids (a hidden instance would break the others' fill in Chrome).
  const uid = useId().replace(/[^a-zA-Z0-9_-]/g, '');
  const gold = `astro-gold-${uid}`;
  const halo = `astro-glow-${uid}`;

  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 64 64"
      fill="none"
      xmlns="http://www.w3.org/2000/svg"
      className={className}
      role={title ? 'img' : undefined}
      aria-hidden={title ? undefined : true}
      aria-label={title}
    >
      <defs>
        <linearGradient id={gold} x1="0" y1="0" x2="64" y2="64" gradientUnits="userSpaceOnUse">
          <stop offset="0%" stopColor="#F6D27A" />
          <stop offset="45%" stopColor="#E7AE45" />
          <stop offset="100%" stopColor="#B97820" />
        </linearGradient>
        {glow && (
          <filter id={halo} x="-50%" y="-50%" width="200%" height="200%">
            <feGaussianBlur stdDeviation="1.6" result="blur" />
            <feMerge>
              <feMergeNode in="blur" />
              <feMergeNode in="SourceGraphic" />
            </feMerge>
          </filter>
        )}
      </defs>

      <g fill={`url(#${gold})`} filter={glow ? `url(#${halo})` : undefined}>
        {[0, 90, 180, 270].map((deg) => (
          <path key={`c${deg}`} d={CARDINAL} transform={`rotate(${deg} 32 32)`} />
        ))}
        {[45, 135, 225, 315].map((deg) => (
          <path key={`d${deg}`} d={DIAGONAL} transform={`rotate(${deg} 32 32)`} />
        ))}
      </g>

      <circle cx="32" cy="32" r="14" stroke={`url(#${gold})`} strokeWidth="1.8" opacity="0.85" />
      <path d={INNER_STAR} fill={`url(#${gold})`} />
      <circle cx="32" cy="32" r="3.6" fill="#0B0F12" stroke="#F2C15A" strokeWidth="1.5" />
    </svg>
  );
}

export default AstronomicanIcon;
