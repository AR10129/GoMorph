import { DragEvent, useEffect, useRef, useState } from 'react';
import { Download, X } from 'lucide-react';
import { api, Job } from '../../lib/api';
import { convertedName, detectFormat, getOutputFormats, isVideo, MAX_FILE_SIZE_MB, MAX_VIDEO_SECONDS, videoDuration } from '../../lib/formats';
import { cn, formatSize } from '../../lib/utils';
import { useAuth } from '../../contexts/AuthContext';
import { CopyBar, Label, Sheet, Stamp } from '../zine/Zine';

const POLL_INTERVAL_MS = 2000;
const MAX_POLL_FAILURES = 5;

type State = 'idle' | 'uploading' | 'converting' | 'complete' | 'error';

async function checkFile(file: File): Promise<string> {
  if (file.size > MAX_FILE_SIZE_MB * 1024 * 1024) return `That file is larger than ${MAX_FILE_SIZE_MB} MB.`;
  if (file.size === 0) return 'That file is empty.';
  if (getOutputFormats(file.name).length === 0) return `"${file.name}" isn't a file type GoMorph can convert.`;
  // The server checks this too, for formats the browser can't play
  if (isVideo(file.name)) {
    const seconds = await videoDuration(file);
    if (seconds !== null && seconds > MAX_VIDEO_SECONDS) {
      return `Videos can be at most ${MAX_VIDEO_SECONDS} seconds long. This one is ${Math.round(seconds)} seconds.`;
    }
  }
  return '';
}

export function Converter() {
  const { refresh } = useAuth();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [format, setFormat] = useState('');
  const [state, setState] = useState<State>('idle');
  const [error, setError] = useState('');
  const [job, setJob] = useState<Job | null>(null);
  const [dragging, setDragging] = useState(false);

  const busy = state === 'uploading' || state === 'converting';
  const formats = file ? getOutputFormats(file.name) : [];

  const reset = () => {
    setFile(null);
    setFormat('');
    setState('idle');
    setError('');
    setJob(null);
  };

  const pick = async (files: FileList | null) => {
    if (busy || !files?.length) return;
    if (files.length > 1) {
      setError('One file at a time, please.');
      return;
    }
    const chosen = files[0];
    const problem = await checkFile(chosen);
    if (problem) {
      setError(problem);
      return;
    }
    reset();
    setFile(chosen);
  };

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    pick(e.dataTransfer.files);
  };

  const convert = async () => {
    if (!file || !format) return;
    setState('uploading');
    setError('');
    setJob(null);
    try {
      const started = await api.uploadFile(file, format);
      refresh(); // the upload may have started a guest session
      setJob(started);
      setState('converting');
    } catch (err) {
      refresh();
      setError(err instanceof Error ? err.message : 'Upload failed');
      setState('error');
    }
  };

  // Poll the job while it converts
  const jobId = job?.id;
  useEffect(() => {
    if (state !== 'converting' || !jobId) return;
    let active = true;
    let failures = 0;
    let timer: ReturnType<typeof setTimeout>;

    const poll = async () => {
      try {
        const latest = await api.getJob(jobId);
        if (!active) return;
        failures = 0;
        setJob(latest);
        if (latest.status === 'completed') return setState('complete');
        if (latest.status === 'failed') {
          setError(latest.error_message || 'Conversion failed');
          return setState('error');
        }
      } catch (err) {
        if (!active) return;
        // The job keeps running on the server, so ride out short network problems
        if (++failures >= MAX_POLL_FAILURES) {
          setError(err instanceof Error ? err.message : "Couldn't check on the conversion");
          return setState('error');
        }
      }
      timer = setTimeout(poll, POLL_INTERVAL_MS);
    };

    timer = setTimeout(poll, POLL_INTERVAL_MS);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [state, jobId]);

  const download = async () => {
    if (!job) return;
    setError('');
    try {
      const { download_url } = await api.getDownloadUrl(job.id);
      // Served as an attachment, so this downloads without leaving the page
      window.location.assign(download_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Download failed');
    }
  };

  return (
    <Sheet className="p-5 sm:p-7">
      <div className="flex items-center justify-between">
        <Label>Copy desk</Label>
        <Label className="text-ink-soft/70">✂ - - - cut here</Label>
      </div>

      {!file ? (
        <div
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={() => setDragging(false)}
          onDrop={onDrop}
          className={cn(
            'mt-4 border-[3px] border-dashed border-ink transition-colors',
            dragging ? 'bg-tape' : 'bg-paper/60 hover:bg-tape/50'
          )}
        >
          <button
            type="button"
            onClick={() => input.current?.click()}
            className="flex w-full flex-col items-center px-4 py-12 text-center sm:py-16"
          >
            <span className="font-display text-2xl leading-tight sm:text-3xl">
              {dragging ? 'LET GO' : 'PASTE A FILE'}
            </span>
            <span className="mt-2 font-serif text-xl italic">
              {dragging ? 'right here' : 'drop it here, or tap to pick one'}
            </span>
            <span className="mt-5 font-type text-xs uppercase tracking-wider text-ink-soft">
              Up to {MAX_FILE_SIZE_MB} MB · videos up to {MAX_VIDEO_SECONDS} s
            </span>
          </button>
          <input
            ref={input}
            type="file"
            className="sr-only"
            tabIndex={-1}
            aria-hidden
            onChange={(e) => {
              pick(e.target.files);
              e.target.value = '';
            }}
          />
        </div>
      ) : (
        <div className="mt-4 space-y-6">
          <div className="flex items-start justify-between gap-3 border-2 border-ink bg-paper px-4 py-3">
            <div className="min-w-0 font-type">
              <p className="truncate font-bold" title={file.name}>
                {file.name}
              </p>
              <p className="text-sm text-ink-soft">
                {detectFormat(file.name).toUpperCase()} · {formatSize(file.size)}
              </p>
            </div>
            {!busy && (
              <button type="button" onClick={reset} aria-label="Remove file" className="shrink-0 p-1 hover:text-xerox">
                <X className="h-5 w-5" />
              </button>
            )}
          </div>

          {state !== 'complete' && (
            <fieldset disabled={busy}>
              <legend className="font-type text-xs font-bold uppercase tracking-[0.18em]">Turn it into</legend>
              <div className="mt-3 flex flex-wrap gap-2">
                {formats.map((f) => (
                  <label key={f} className="cursor-pointer">
                    <input
                      type="radio"
                      name="format"
                      value={f}
                      checked={format === f}
                      onChange={() => setFormat(f)}
                      className="peer sr-only"
                    />
                    <span className="block border-2 border-ink bg-sheet px-3.5 py-2 font-type font-bold uppercase transition-colors hover:bg-tape peer-checked:bg-ink peer-checked:text-sheet peer-focus-visible:outline peer-focus-visible:outline-[3px] peer-focus-visible:outline-offset-2 peer-focus-visible:outline-xerox">
                      .{f}
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          )}

          {state === 'uploading' && <CopyBar label="Feeding the machine…" />}
          {state === 'converting' && (
            <div>
              <CopyBar label={job?.status === 'processing' ? 'Photocopying…' : 'In the queue…'} />
              <p className="mt-2 font-type text-xs text-ink-soft">
                Big videos take a few minutes. You can leave this open.
              </p>
            </div>
          )}

          {state === 'complete' && job && (
            <div className="relative border-2 border-ink bg-paper px-4 py-5">
              <Stamp tone="done" className="absolute -top-4 right-4 rotate-6 bg-paper text-base">
                Done
              </Stamp>
              <Label>Your copy</Label>
              <p className="mt-1 truncate font-type text-lg font-bold">{convertedName(file.name, job.output_format)}</p>
              <div className="mt-4 flex flex-wrap gap-3">
                <button type="button" onClick={download} className="btn-ink">
                  <Download className="h-4 w-4" /> Download
                </button>
                <button type="button" onClick={reset} className="btn-paper">
                  Convert another
                </button>
              </div>
              <p className="mt-3 font-type text-xs text-ink-soft">The file is deleted after 24 hours.</p>
            </div>
          )}

          {(state === 'idle' || state === 'error') && (
            <button type="button" onClick={convert} disabled={!format} className="btn-ink w-full text-base">
              {format ? (state === 'error' ? `Try again: .${format}` : `Convert to .${format} ⟶`) : 'Pick a format'}
            </button>
          )}
        </div>
      )}

      {error && (
        <p role="alert" className="mt-5 -rotate-[0.5deg] border-2 border-xerox bg-xerox/10 px-4 py-3 font-type text-sm">
          <span className="font-bold text-xerox">✗ </span>
          {error}
        </p>
      )}
    </Sheet>
  );
}
