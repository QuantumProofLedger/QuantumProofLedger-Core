import React, { useEffect, useRef } from 'react';
import useBaseUrl from '@docusaurus/useBaseUrl';

// Ksarovar background on every page, the same as the Ksarovar Explorer, faucet and portfolio:
//  - a drifting node network in the logo's colours (blue at the top, green at the bottom),
//    with signal pulses along links and links to the mouse pointer
//  - soft glow, the logo with two rotating hexagon rings, and a moving grid floor
//  - mouse parallax for the logo (CSS variables --mx / --my)
// It stops when the tab is hidden and stays still with "reduce motion".

const BLUE = [10, 156, 255];
const GREEN = [0, 255, 176];
const LINK = 150;
const HEX = '100,4 183,52 183,148 100,196 17,148 17,52';

const mix = (t) => BLUE.map((b, i) => Math.round(b + (GREEN[i] - b) * Math.min(1, Math.max(0, t))));
const rgba = (c, a) => `rgba(${c[0]},${c[1]},${c[2]},${a})`;

function NodeNetwork() {
  const ref = useRef(null);

  useEffect(() => {
    const canvas = ref.current;
    if (!canvas) return undefined;
    const reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    let ctx = canvas.getContext('2d');
    let nodes = [];
    let pulses = [];
    const mouse = { x: -9999, y: -9999 };
    let raf = 0;

    const fit = () => {
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      canvas.width = Math.floor(innerWidth * dpr);
      canvas.height = Math.floor(innerHeight * dpr);
      ctx = canvas.getContext('2d');
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    };

    const seed = () => {
      const count = Math.min(110, Math.round((innerWidth * innerHeight) / 15000));
      nodes = Array.from({ length: count }, () => ({
        x: Math.random() * innerWidth,
        y: Math.random() * innerHeight,
        vx: (Math.random() - 0.5) * 0.28,
        vy: (Math.random() - 0.5) * 0.28,
        r: Math.random() < 0.12 ? 2.6 + Math.random() * 2 : 1 + Math.random() * 1.4,
        phase: Math.random() * Math.PI * 2,
      }));
      pulses = [];
    };

    const draw = (t) => {
      const w = innerWidth;
      const h = innerHeight;
      ctx.clearRect(0, 0, w, h);
      if (!reduced) {
        for (const n of nodes) {
          n.x += n.vx;
          n.y += n.vy;
          if (n.x < -20) n.x = w + 20;
          if (n.x > w + 20) n.x = -20;
          if (n.y < -20) n.y = h + 20;
          if (n.y > h + 20) n.y = -20;
        }
      }
      ctx.lineWidth = 1;
      for (let i = 0; i < nodes.length; i += 1) {
        const a = nodes[i];
        for (let j = i + 1; j < nodes.length; j += 1) {
          const b = nodes[j];
          const dx = a.x - b.x;
          const dy = a.y - b.y;
          const d2 = dx * dx + dy * dy;
          if (d2 < LINK * LINK) {
            ctx.strokeStyle = rgba(mix((a.y + b.y) / 2 / h), (1 - Math.sqrt(d2) / LINK) * 0.35);
            ctx.beginPath();
            ctx.moveTo(a.x, a.y);
            ctx.lineTo(b.x, b.y);
            ctx.stroke();
            if (!reduced && Math.random() < 0.0009 && pulses.length < 40) pulses.push({ a, b, p: 0 });
          }
        }
        const mx = a.x - mouse.x;
        const my = a.y - mouse.y;
        const md = Math.sqrt(mx * mx + my * my);
        if (md < 190) {
          ctx.strokeStyle = rgba(mix(a.y / h), (1 - md / 190) * 0.55);
          ctx.beginPath();
          ctx.moveTo(a.x, a.y);
          ctx.lineTo(mouse.x, mouse.y);
          ctx.stroke();
        }
      }
      for (const n of nodes) {
        const c = mix(n.y / h);
        const glow = 0.55 + 0.45 * Math.sin(t / 900 + n.phase);
        ctx.fillStyle = rgba(c, 0.5 + 0.4 * glow);
        ctx.beginPath();
        ctx.arc(n.x, n.y, n.r, 0, Math.PI * 2);
        ctx.fill();
        if (n.r > 2.5) {
          ctx.fillStyle = rgba(c, 0.08 * glow);
          ctx.beginPath();
          ctx.arc(n.x, n.y, n.r * 5, 0, Math.PI * 2);
          ctx.fill();
        }
      }
      for (let k = pulses.length - 1; k >= 0; k -= 1) {
        const s = pulses[k];
        s.p += 0.018;
        if (s.p >= 1) {
          pulses.splice(k, 1);
        } else {
          const x = s.a.x + (s.b.x - s.a.x) * s.p;
          const y = s.a.y + (s.b.y - s.a.y) * s.p;
          const c = mix(y / h);
          ctx.fillStyle = rgba(c, 0.95);
          ctx.shadowColor = rgba(c, 1);
          ctx.shadowBlur = 10;
          ctx.beginPath();
          ctx.arc(x, y, 1.8, 0, Math.PI * 2);
          ctx.fill();
          ctx.shadowBlur = 0;
        }
      }
    };

    const loop = (t) => {
      draw(t);
      if (!reduced && !document.hidden) raf = requestAnimationFrame(loop);
    };
    const onVisibility = () => {
      cancelAnimationFrame(raf);
      if (!document.hidden && !reduced) raf = requestAnimationFrame(loop);
    };
    let resizeTimer;
    const onResize = () => {
      clearTimeout(resizeTimer);
      resizeTimer = setTimeout(() => {
        fit();
        seed();
        if (reduced) draw(0);
      }, 150);
    };
    const root = document.documentElement;
    const onMove = (e) => {
      mouse.x = e.clientX;
      mouse.y = e.clientY;
      if (!reduced) {
        root.style.setProperty('--mx', ((e.clientX / innerWidth) * 2 - 1).toFixed(3));
        root.style.setProperty('--my', ((e.clientY / innerHeight) * 2 - 1).toFixed(3));
      }
    };
    const onLeave = () => {
      mouse.x = -9999;
      mouse.y = -9999;
    };

    fit();
    seed();
    if (reduced) draw(0);
    else raf = requestAnimationFrame(loop);
    addEventListener('resize', onResize);
    addEventListener('pointermove', onMove);
    document.addEventListener('pointerleave', onLeave);
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      cancelAnimationFrame(raf);
      clearTimeout(resizeTimer);
      removeEventListener('resize', onResize);
      removeEventListener('pointermove', onMove);
      document.removeEventListener('pointerleave', onLeave);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, []);

  return <canvas ref={ref} className="ksr-layer ksr-net" />;
}

export default function Root({ children }) {
  const logo = useBaseUrl('/img/ksarovar-logo.jpg');
  return (
    <>
      <div className="ksr-bgfx" aria-hidden="true">
        <NodeNetwork />
        <div className="ksr-layer ksr-glow" />
        <div className="ksr-bg-logo">
          <svg className="ksr-ring ksr-ring-a" viewBox="0 0 200 200">
            <polygon points={HEX} />
          </svg>
          <svg className="ksr-ring ksr-ring-b" viewBox="0 0 200 200">
            <polygon points={HEX} />
          </svg>
          <img src={logo} alt="" />
        </div>
        <div className="ksr-grid-floor" />
      </div>
      {children}
    </>
  );
}
