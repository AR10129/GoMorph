import { useEffect, useState } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import { Download, Trash2 } from 'lucide-react';
import { Layout, useAuthDialog } from '../components/layout/Layout';
import { Label, Ransom, Stamp } from '../components/zine/Zine';
import { api, ConversionHistory, HistoryStats } from '../lib/api';
import { useAuth } from '../contexts/AuthContext';
import { cn, formatSize } from '../lib/utils';

const PAGE_SIZE = 10;

type Filter = 'all' | 'completed' | 'failed';
const filters: [Filter, string][] = [
  ['all', 'All'],
  ['completed', 'Done'],
  ['failed', 'Failed'],
];

const dateFormat = new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' });

function Entry({ item, onDeleted }: { item: ConversionHistory; onDeleted: () => void }) {
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const done = item.status === 'completed';
  const failed = item.status === 'failed';

  const download = async () => {
    setError('');
    try {
      const { download_url } = await api.getDownloadUrl(item.job_id);
      window.location.assign(download_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Download failed');
    }
  };

  const remove = async () => {
    setBusy(true);
    setError('');
    try {
      await api.deleteHistory(item.id);
      onDeleted();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Couldn't delete it");
      setBusy(false);
      setConfirming(false);
    }
  };

  return (
    <li className="sheet p-4 sm:p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0 flex-1 font-type">
          <p className="truncate font-bold" title={item.original_filename}>
            {item.original_filename || 'Untitled file'}
          </p>
          <p className="mt-1 text-sm text-ink-soft">
            <span className="font-bold uppercase text-ink">
              {item.input_format} → {item.output_format}
            </span>
            {' · '}
            {formatSize(item.file_size_bytes)} · {dateFormat.format(new Date(item.converted_at))}
          </p>
          {failed && item.error_message && <p className="mt-1 text-sm text-xerox">{item.error_message}</p>}
        </div>
        <Stamp tone={done ? 'done' : failed ? 'failed' : 'ink'} className="rotate-3 text-xs">
          {done ? 'Done' : failed ? 'Failed' : 'Working'}
        </Stamp>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-3 border-t-2 border-dashed border-ink/25 pt-3">
        {item.downloadable ? (
          <button type="button" onClick={download} className="btn-paper py-1.5 text-sm">
            <Download className="h-4 w-4" /> Download
          </button>
        ) : (
          done && <span className="font-type text-xs text-ink-soft">File deleted after 24 hours</span>
        )}
        <div className="ml-auto flex items-center gap-2">
          {confirming ? (
            <>
              <span className="font-type text-sm">Delete for good?</span>
              <button
                type="button"
                onClick={remove}
                disabled={busy}
                className="border-2 border-xerox bg-xerox px-3 py-1 font-type text-sm font-bold text-sheet"
              >
                {busy ? '…' : 'Yes'}
              </button>
              <button type="button" onClick={() => setConfirming(false)} className="btn-paper px-3 py-1 text-sm">
                No
              </button>
            </>
          ) : (
            <button
              type="button"
              onClick={() => setConfirming(true)}
              className="flex items-center gap-1.5 p-1 font-type text-sm text-ink-soft hover:text-xerox"
              aria-label={`Delete ${item.original_filename || 'this entry'}`}
            >
              <Trash2 className="h-4 w-4" /> Delete
            </button>
          )}
        </div>
      </div>
      {error && (
        <p role="alert" className="mt-2 font-type text-sm text-xerox">
          {error}
        </p>
      )}
    </li>
  );
}

// Rendered inside Layout, which provides the dialog
function GuestBanner() {
  const openAuth = useAuthDialog();
  return (
    <div className="mt-8 flex flex-wrap items-center justify-between gap-4 border-2 border-ink bg-tape px-5 py-4">
      <p className="max-w-md font-type text-sm">
        You're converting as a guest. This list lives in this browser for 7 days. Sign up to keep it.
      </p>
      <button type="button" onClick={() => openAuth('signup')} className="btn-ink py-2 text-sm">
        Sign up free
      </button>
    </div>
  );
}

const History = () => {
  const navigate = useNavigate();
  const { hasSession, isGuest, isLoggedIn } = useAuth();
  const [history, setHistory] = useState<ConversionHistory[]>([]);
  const [stats, setStats] = useState<HistoryStats | null>(null);
  const [total, setTotal] = useState(0);
  const [offset, setOffset] = useState(0);
  const [filter, setFilter] = useState<Filter>('all');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [reload, setReload] = useState(0);

  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const page = Math.floor(offset / PAGE_SIZE) + 1;

  useEffect(() => {
    if (!hasSession) navigate('/');
  }, [hasSession, navigate]);

  // Signing in can bring a guest's files along, so reload then too
  useEffect(() => {
    if (!hasSession) return;
    let active = true;
    setLoading(true);
    setError('');
    Promise.all([
      api.getHistory({ limit: PAGE_SIZE, offset, status: filter === 'all' ? undefined : filter }),
      api.getHistoryStats().catch(() => null),
    ])
      .then(([list, s]) => {
        if (!active) return;
        setHistory(list.history);
        setTotal(list.total_count);
        setStats(s);
      })
      .catch((err) => active && setError(err instanceof Error ? err.message : "Couldn't load your history"))
      .finally(() => active && setLoading(false));
    return () => {
      active = false;
    };
  }, [hasSession, isLoggedIn, offset, filter, reload]);

  const deleted = () => {
    // That was the last entry on this page
    if (history.length === 1 && offset > 0) setOffset(offset - PAGE_SIZE);
    else setReload((n) => n + 1);
  };

  return (
    <Layout>
      <section className="container max-w-3xl py-12">
        <Label>Past conversions</Label>
        <Ransom as="h1" className="mt-4 text-4xl sm:text-6xl" words={[['YOUR', 'ink'], ['history', 'red']]} />

        {stats && (
          <p className="mt-6 font-type text-ink-soft">
            {stats.total_conversions} {stats.total_conversions === 1 ? 'file' : 'files'} here ·{' '}
            {stats.total_data_size_mb.toFixed(1)} MB converted
          </p>
        )}

        {isGuest && <GuestBanner />}

        <div className="mt-8 flex gap-2" role="group" aria-label="Show">
          {filters.map(([value, label]) => (
            <button
              key={value}
              type="button"
              aria-pressed={filter === value}
              onClick={() => {
                setFilter(value);
                setOffset(0);
              }}
              className={cn(
                'border-2 border-ink px-4 py-1.5 font-type text-sm font-bold uppercase',
                filter === value ? 'bg-ink text-sheet' : 'bg-sheet hover:bg-tape'
              )}
            >
              {label}
            </button>
          ))}
        </div>

        {error && (
          <p role="alert" className="mt-6 border-2 border-xerox bg-xerox/10 px-4 py-3 font-type text-sm">
            {error}{' '}
            <button type="button" onClick={() => setReload((n) => n + 1)} className="font-bold underline">
              Try again
            </button>
          </p>
        )}

        {loading && history.length === 0 ? (
          <p className="mt-10 font-type text-ink-soft" role="status">
            Digging through the files…
          </p>
        ) : history.length === 0 && !error ? (
          <div className="mt-10 border-[3px] border-dashed border-ink/40 px-6 py-12 text-center">
            <p className="font-serif text-2xl italic">Nothing here yet.</p>
            <Link to="/" className="btn-ink mt-6">
              Convert a file
            </Link>
          </div>
        ) : (
          <ul className={cn('mt-6 space-y-4 transition-opacity', loading && 'opacity-60')}>
            {history.map((item) => (
              <Entry key={item.id} item={item} onDeleted={deleted} />
            ))}
          </ul>
        )}

        {pages > 1 && (
          <nav className="mt-8 flex items-center justify-between font-type text-sm" aria-label="Pages">
            <button
              type="button"
              disabled={page === 1 || loading}
              onClick={() => setOffset(offset - PAGE_SIZE)}
              className="btn-paper py-1.5 disabled:opacity-40"
            >
              ← Newer
            </button>
            <span>
              Page {page} of {pages}
            </span>
            <button
              type="button"
              disabled={page >= pages || loading}
              onClick={() => setOffset(offset + PAGE_SIZE)}
              className="btn-paper py-1.5 disabled:opacity-40"
            >
              Older →
            </button>
          </nav>
        )}
      </section>
    </Layout>
  );
};

export default History;
