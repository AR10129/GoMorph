import { ReactNode } from 'react';
import { cn } from '../../lib/utils';

/** Letters cut from different magazines. */
export type Cutout = 'ink' | 'red' | 'box' | 'tape' | 'serif';

const cutoutStyles: Record<Cutout, string> = {
  ink: 'bg-ink text-sheet font-display px-[0.18em] py-[0.06em]',
  red: 'bg-xerox text-sheet font-serif italic px-[0.2em] leading-[0.95]',
  box: 'bg-sheet text-ink font-serif border-[3px] border-ink px-[0.16em]',
  tape: 'bg-tape text-ink font-display px-[0.18em] py-[0.06em]',
  serif: 'text-ink font-serif italic px-[0.05em]',
};

// Small fixed tilts, so the page looks pasted up but renders the same every time
const tilts = ['-rotate-2', 'rotate-1', '-rotate-1', 'rotate-2', 'rotate-0', '-rotate-[1.5deg]'];

interface RansomProps {
  words: [string, Cutout][];
  as?: 'h1' | 'h2' | 'h3' | 'p' | 'span';
  className?: string;
}

/** A heading pasted together from cut-out words. */
export function Ransom({ words, as: Tag = 'h2', className }: RansomProps) {
  return (
    <Tag className={cn('flex flex-wrap items-center gap-x-[0.2em] gap-y-[0.15em] leading-none', className)}>
      {words.map(([word, style], i) => (
        <span key={i} className={cn('inline-block', cutoutStyles[style], tilts[i % tilts.length])}>
          {word}
        </span>
      ))}
    </Tag>
  );
}

/** A white sheet held on with tape. */
export function Sheet({
  children,
  className,
  tape = 'both',
}: {
  children: ReactNode;
  className?: string;
  tape?: 'both' | 'left' | 'right' | 'top' | 'none';
}) {
  return (
    <div className={cn('sheet', className)}>
      {(tape === 'both' || tape === 'left') && <span className="tape -left-5 -top-2 -rotate-[24deg]" />}
      {(tape === 'both' || tape === 'right') && <span className="tape -right-5 -top-2 rotate-[22deg]" />}
      {tape === 'top' && <span className="tape -top-3 left-1/2 -translate-x-1/2 -rotate-2" />}
      {children}
    </div>
  );
}

const stampColors = {
  done: 'border-done text-done',
  failed: 'border-xerox text-xerox',
  ink: 'border-ink text-ink',
};

/** A rubber stamp. */
export function Stamp({
  children,
  tone = 'ink',
  className,
}: {
  children: ReactNode;
  tone?: keyof typeof stampColors;
  className?: string;
}) {
  return <span className={cn('stamp', stampColors[tone], className)}>{children}</span>;
}

/** A small typewritten label. */
export function Label({ children, className }: { children: ReactNode; className?: string }) {
  return <p className={cn('font-type text-xs font-bold uppercase tracking-[0.18em] text-ink-soft', className)}>{children}</p>;
}

/** The progress bar of a photocopier with an LCD made of block characters. */
export function CopyBar({ label }: { label: string }) {
  return (
    <div role="status" className="font-type">
      <p className="text-sm font-bold uppercase tracking-wider">{label}</p>
      <div className="mt-2 flex h-4 gap-[3px] overflow-hidden" aria-hidden>
        {Array.from({ length: 16 }, (_, i) => (
          <span key={i} className="h-full flex-1 bg-ink animate-copy" style={{ animationDelay: `${i * 90}ms` }} />
        ))}
      </div>
    </div>
  );
}
