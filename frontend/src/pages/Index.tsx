import { Layout } from '../components/layout/Layout';
import { Converter } from '../components/convert/Converter';
import { Cutout, Label, Ransom, Sheet, Stamp } from '../components/zine/Zine';
import { CATEGORIES, MAX_FILE_SIZE_MB, MAX_VIDEO_SECONDS } from '../lib/formats';

const kinds: { key: keyof typeof CATEGORIES; title: [string, Cutout]; tilt: string }[] = [
  { key: 'document', title: ['Docs', 'ink'], tilt: 'md:-rotate-1' },
  { key: 'image', title: ['Images', 'red'], tilt: 'md:rotate-1' },
  { key: 'video', title: ['Video', 'box'], tilt: 'md:-rotate-[0.5deg]' },
  { key: 'audio', title: ['Audio', 'tape'], tilt: 'md:rotate-[1.5deg]' },
  { key: 'archive', title: ['Archives', 'ink'], tilt: 'md:-rotate-1' },
];

const steps = [
  ['Drop a file in', 'Any of the formats below. Nothing to install, no account needed.'],
  ['Pick a format', 'Only the formats your file can actually become are shown.'],
  ['Take the copy', 'Download it. The original and the copy are deleted after 24 hours.'],
];

const marquee = 'PDF → DOCX ✶ MP4 → WEBM ✶ PNG → JPG ✶ WAV → MP3 ✶ ZIP → 7Z ✶ MOV → MP4 ✶ FLAC → OGG ✶ DOCX → PDF ✶ ';

const Index = () => (
  <Layout>
    {/* Hero, with the converter right in it */}
    <section className="container grid items-start gap-12 pb-16 pt-10 md:grid-cols-[1.05fr_1fr] md:gap-10 md:pt-16">
      <div className="pt-2">
        <Label>Free file converter</Label>
        <Ransom
          as="h1"
          className="mt-5 text-[2.6rem] sm:text-6xl lg:text-7xl"
          words={[
            ['SWAP', 'ink'],
            ['any', 'serif'],
            ['file', 'red'],
            ['for', 'serif'],
            ['ANOTHER', 'box'],
            ['one.', 'tape'],
          ]}
        />
        <p className="mt-6 max-w-md font-type text-base sm:mt-8 sm:text-lg leading-relaxed">
          Documents, images, video, audio and archives. Drop it in, pick a format, take the copy home. No sign-up.
        </p>
        <ul className="mt-6 hidden space-y-1.5 font-type sm:block text-sm text-ink-soft">
          <li>✶ Up to {MAX_FILE_SIZE_MB} MB a file</li>
          <li>✶ Videos up to {MAX_VIDEO_SECONDS} seconds</li>
          <li>✶ Everything is deleted after 24 hours</li>
        </ul>
      </div>

      <div id="convert" className="scroll-mt-24 md:rotate-[0.6deg]">
        <Converter />
      </div>
    </section>

    {/* Ticker tape */}
    <div className="overflow-hidden border-y-2 border-ink bg-xerox py-2.5 text-sheet" aria-hidden>
      <div className="flex w-max animate-marquee whitespace-nowrap font-display text-sm">
        <span>{marquee.repeat(3)}</span>
        <span>{marquee.repeat(3)}</span>
      </div>
    </div>

    {/* Formats */}
    <section className="container py-20" aria-labelledby="formats-title">
      <div id="formats-title">
        <Ransom words={[['WHAT', 'ink'], ['goes in', 'serif'], ['the', 'serif'], ['MACHINE', 'red']]} className="text-3xl sm:text-5xl" />
      </div>
      <div className="mt-12 grid gap-8 sm:grid-cols-2 lg:grid-cols-3">
        {kinds.map(({ key, title, tilt }, i) => (
          <Sheet key={key} tape={i % 2 ? 'right' : 'left'} className={`p-6 ${tilt}`}>
            <Ransom as="h3" words={[title]} className="text-2xl" />
            <dl className="mt-5 space-y-3 font-type text-sm">
              <div>
                <dt className="text-xs font-bold uppercase tracking-widest text-ink-soft">In</dt>
                <dd className="mt-0.5 uppercase">{CATEGORIES[key].inputs.join(' · ')}</dd>
              </div>
              <div>
                <dt className="text-xs font-bold uppercase tracking-widest text-ink-soft">Out</dt>
                <dd className="mt-0.5 uppercase">{CATEGORIES[key].outputs.join(' · ')}</dd>
              </div>
            </dl>
          </Sheet>
        ))}
        <div className="flex items-center justify-center p-6">
          <p className="max-w-[16rem] text-center font-serif text-2xl italic leading-snug">
            “Text, tables and pictures survive the trip.”
          </p>
        </div>
      </div>
    </section>

    {/* How it works */}
    <section className="border-y-2 border-ink bg-sheet py-20" aria-labelledby="how-title">
      <div className="container">
        <div id="how-title">
          <Ransom words={[['HOW', 'tape'], ['it', 'serif'], ['works', 'red']]} className="text-3xl sm:text-5xl" />
        </div>
        <ol className="mt-12 grid gap-10 md:grid-cols-3">
          {steps.map(([title, text], i) => (
            <li key={title} className="flex gap-4">
              <Stamp tone={i === 2 ? 'done' : 'ink'} className="h-14 w-14 shrink-0 -rotate-6 text-xl">
                0{i + 1}
              </Stamp>
              <div>
                <h3 className="font-type text-lg font-bold uppercase">{title}</h3>
                <p className="mt-1 font-type text-ink-soft">{text}</p>
              </div>
            </li>
          ))}
        </ol>
      </div>
    </section>

    {/* Small print */}
    <section className="container pt-20" aria-labelledby="small-print">
      <div className="mx-auto max-w-2xl border-[3px] border-double border-ink p-6 sm:p-8">
        <h2 id="small-print" className="font-display text-xl">
          The small print
        </h2>
        <ul className="mt-4 space-y-2 font-type text-sm leading-relaxed">
          <li>
            → Without an account you can convert 10 files a day. Sign up (free) for more, and to keep your history.
          </li>
          <li>→ GoMorph runs on a free server. After a quiet spell the first file can take a minute while it wakes up.</li>
          <li>→ An animated GIF becomes a single picture in PNG, JPG or PDF.</li>
          <li>→ Files are private to you and deleted after 24 hours.</li>
        </ul>
      </div>
    </section>
  </Layout>
);

export default Index;
