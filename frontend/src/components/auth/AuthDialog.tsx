import { FormEvent, useEffect, useRef, useState } from 'react';
import { X } from 'lucide-react';
import { api } from '../../lib/api';
import { useAuth } from '../../contexts/AuthContext';
import { Ransom } from '../zine/Zine';

export type AuthMode = 'signup' | 'signin';

interface AuthDialogProps {
  mode: AuthMode | null;
  onModeChange: (mode: AuthMode) => void;
  onClose: () => void;
}

const field =
  'mt-1 w-full border-2 border-ink bg-paper px-3 py-2.5 font-type text-base text-ink placeholder:text-ink-soft/70 focus:bg-sheet focus:outline-none focus:ring-2 focus:ring-xerox';

/** Sign in or sign up, in the browser's own modal dialog: Escape and focus work natively. */
export function AuthDialog({ mode, onModeChange, onClose }: AuthDialogProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const { login, isGuest } = useAuth();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [form, setForm] = useState({ username: '', email: '', password: '' });
  const isSignUp = mode === 'signup';

  useEffect(() => {
    const el = dialog.current;
    if (!el) return;
    if (mode && !el.open) el.showModal();
    if (!mode && el.open) el.close();
    setError('');
  }, [mode]);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      if (isSignUp) await api.register(form.username, form.email, form.password);
      const { token, user } = await api.login(form.email, form.password);
      login(user.email, user.username, token);
      setForm({ username: '', email: '', password: '' });
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Something went wrong');
    } finally {
      setBusy(false);
    }
  };

  const update = (key: keyof typeof form) => (e: React.ChangeEvent<HTMLInputElement>) =>
    setForm({ ...form, [key]: e.target.value });

  return (
    <dialog
      ref={dialog}
      onClose={onClose}
      // A click on the backdrop lands on the dialog element itself
      onClick={(e) => e.target === dialog.current && onClose()}
      aria-labelledby="auth-title"
      className="m-auto w-[min(26rem,calc(100vw-2rem))] overflow-visible bg-transparent p-0 backdrop:bg-ink/60"
    >
      <div className="sheet px-6 pb-6 pt-8 sm:px-8">
        <span className="tape -top-3 left-1/2 -translate-x-1/2 -rotate-2" />
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="absolute right-3 top-3 p-1 text-ink hover:text-xerox"
        >
          <X className="h-5 w-5" />
        </button>

        <div id="auth-title">
          <Ransom
            as="h2"
            className="text-3xl"
            words={isSignUp ? [['JOIN', 'ink'], ['the', 'serif'], ['club', 'red']] : [['SIGN', 'ink'], ['in', 'red']]}
          />
        </div>
        <p className="mt-4 font-type text-sm text-ink-soft">
          {isSignUp ? 'Free. Your conversions are kept in your history.' : 'Welcome back.'}
          {isGuest && ' Files you converted as a guest move to your account.'}
        </p>

        <form onSubmit={submit} className="mt-5 space-y-4">
          {isSignUp && (
            <label className="block font-type text-xs font-bold uppercase tracking-widest">
              Username
              <input
                required
                minLength={3}
                maxLength={50}
                autoComplete="username"
                value={form.username}
                onChange={update('username')}
                className={field}
              />
            </label>
          )}
          <label className="block font-type text-xs font-bold uppercase tracking-widest">
            Email
            <input
              required
              type="email"
              autoComplete="email"
              value={form.email}
              onChange={update('email')}
              className={field}
            />
          </label>
          <label className="block font-type text-xs font-bold uppercase tracking-widest">
            Password
            <input
              required
              type="password"
              minLength={isSignUp ? 8 : undefined}
              maxLength={72}
              autoComplete={isSignUp ? 'new-password' : 'current-password'}
              value={form.password}
              onChange={update('password')}
              className={field}
            />
          </label>

          {error && (
            <p role="alert" className="border-l-4 border-xerox bg-xerox/10 px-3 py-2 font-type text-sm text-ink">
              {error}
            </p>
          )}

          <button type="submit" disabled={busy} className="btn-ink w-full">
            {busy ? 'One moment…' : isSignUp ? 'Create account' : 'Sign in'}
          </button>
        </form>

        <p className="mt-5 text-center font-type text-sm">
          {isSignUp ? 'Already in?' : 'New here?'}{' '}
          <button
            type="button"
            onClick={() => onModeChange(isSignUp ? 'signin' : 'signup')}
            className="font-bold underline decoration-xerox decoration-2 underline-offset-4 hover:text-xerox"
          >
            {isSignUp ? 'Sign in' : 'Make an account'}
          </button>
        </p>
      </div>
    </dialog>
  );
}
