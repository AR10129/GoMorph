import { createContext, ReactNode, useContext, useEffect, useRef, useState } from 'react';
import { Link, NavLink, useLocation } from 'react-router-dom';
import { Menu, X } from 'lucide-react';
import { useAuth } from '../../contexts/AuthContext';
import { AuthDialog, AuthMode } from '../auth/AuthDialog';
import { cn } from '../../lib/utils';

const AuthDialogContext = createContext<(mode: AuthMode) => void>(() => {});

/** Opens the sign-in or sign-up dialog from anywhere on the page. */
// eslint-disable-next-line react-refresh/only-export-components
export const useAuthDialog = () => useContext(AuthDialogContext);

export function Logo({ className }: { className?: string }) {
  return (
    <span className={cn('inline-flex items-center leading-none', className)}>
      <span className="-rotate-2 bg-ink px-1.5 py-1 font-display text-sheet">GO</span>
      <span className="rotate-1 bg-xerox px-1.5 font-serif text-[1.35em] italic text-sheet">morph</span>
    </span>
  );
}

const navLink = ({ isActive }: { isActive: boolean }) =>
  cn(
    'font-type text-sm font-bold uppercase tracking-widest underline-offset-[6px] decoration-[3px] hover:underline',
    isActive ? 'underline decoration-xerox' : 'decoration-ink'
  );

function Navbar({ openAuth }: { openAuth: (mode: AuthMode) => void }) {
  const { isLoggedIn, hasSession, username, logout } = useAuth();
  const [menuOpen, setMenuOpen] = useState(false);
  const [accountOpen, setAccountOpen] = useState(false);
  const account = useRef<HTMLDivElement>(null);
  const location = useLocation();

  useEffect(() => {
    setMenuOpen(false);
    setAccountOpen(false);
  }, [location.pathname]);

  // Close the account menu on an outside click or Escape
  useEffect(() => {
    if (!accountOpen) return;
    const onClick = (e: MouseEvent) => {
      if (!account.current?.contains(e.target as Node)) setAccountOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setAccountOpen(false);
    document.addEventListener('mousedown', onClick);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onClick);
      document.removeEventListener('keydown', onKey);
    };
  }, [accountOpen]);

  const authButtons = (
    <>
      <button type="button" onClick={() => {
          setMenuOpen(false);
          openAuth('signin');
        }} className="btn-paper py-1.5 text-sm">
        Sign in
      </button>
      <button type="button" onClick={() => {
          setMenuOpen(false);
          openAuth('signup');
        }} className="btn-ink px-4 py-1.5 text-sm">
        Sign up
      </button>
    </>
  );

  return (
    <header className="sticky top-0 z-40 border-b-2 border-ink bg-paper">
      <nav className="container flex h-16 items-center justify-between gap-4" aria-label="Main">
        <Link to="/" aria-label="GoMorph home" className="text-xl">
          <Logo />
        </Link>

        <div className="hidden items-center gap-7 md:flex">
          <NavLink to="/" end className={navLink}>
            Convert
          </NavLink>
          {hasSession && (
            <NavLink to="/history" className={navLink}>
              History
            </NavLink>
          )}
          {isLoggedIn ? (
            <div ref={account} className="relative">
              <button
                type="button"
                aria-expanded={accountOpen}
                aria-haspopup="menu"
                onClick={() => setAccountOpen(!accountOpen)}
                className="btn-paper max-w-[12rem] py-1.5 text-sm normal-case"
              >
                <span className="truncate">@{username}</span>
                <span aria-hidden>▾</span>
              </button>
              {accountOpen && (
                <div role="menu" className="sheet absolute right-0 top-full z-50 mt-2 w-44 p-1">
                  <Link role="menuitem" to="/history" className="block px-3 py-2 font-type text-sm hover:bg-tape">
                    My history
                  </Link>
                  <button
                    role="menuitem"
                    type="button"
                    onClick={logout}
                    className="block w-full px-3 py-2 text-left font-type text-sm hover:bg-tape"
                  >
                    Sign out
                  </button>
                </div>
              )}
            </div>
          ) : (
            <div className="flex gap-3">{authButtons}</div>
          )}
        </div>

        <button
          type="button"
          className="p-2 md:hidden"
          aria-expanded={menuOpen}
          aria-controls="mobile-menu"
          aria-label={menuOpen ? 'Close menu' : 'Open menu'}
          onClick={() => setMenuOpen(!menuOpen)}
        >
          {menuOpen ? <X className="h-6 w-6" /> : <Menu className="h-6 w-6" />}
        </button>
      </nav>

      {menuOpen && (
        <div id="mobile-menu" className="border-t-2 border-ink bg-sheet md:hidden">
          <div className="container flex flex-col gap-4 py-5">
            <NavLink to="/" end className={navLink}>
              Convert
            </NavLink>
            {hasSession && (
              <NavLink to="/history" className={navLink}>
                History
              </NavLink>
            )}
            {isLoggedIn ? (
              <div className="flex items-center justify-between gap-3 border-t-2 border-dashed border-ink/30 pt-4">
                <span className="truncate font-type text-sm">@{username}</span>
                <button type="button" onClick={logout} className="btn-paper py-1.5 text-sm">
                  Sign out
                </button>
              </div>
            ) : (
              <div className="flex gap-3 border-t-2 border-dashed border-ink/30 pt-4">{authButtons}</div>
            )}
          </div>
        </div>
      )}
    </header>
  );
}

function Footer() {
  return (
    <footer className="mt-20 border-t-2 border-ink bg-ink text-sheet">
      <div className="container flex flex-col gap-4 py-8 font-type text-sm sm:flex-row sm:items-center sm:justify-between">
        <div className="flex items-center gap-4">
          <Logo className="text-lg" />
          <span className="text-sheet/70">Free file conversion. Files are deleted after 24 hours.</span>
        </div>
        <a
          href="https://github.com/AR10129/GoMorph"
          target="_blank"
          rel="noreferrer"
          aria-label="GoMorph on GitHub"
          title="GoMorph on GitHub"
          className="self-start p-1 text-sheet transition-colors hover:text-xerox sm:self-auto"
        >
          <svg viewBox="0 0 16 16" className="h-7 w-7" fill="currentColor" aria-hidden>
            <path d="M8 0C3.58 0 0 3.58 0 8c0 3.54 2.29 6.53 5.47 7.59.4.07.55-.17.55-.38 0-.19-.01-.82-.01-1.49-2.01.37-2.53-.49-2.69-.94-.09-.23-.48-.94-.82-1.13-.28-.15-.68-.52-.01-.53.63-.01 1.08.58 1.23.82.72 1.21 1.87.87 2.33.66.07-.52.28-.87.51-1.07-1.78-.2-3.64-.89-3.64-3.95 0-.87.31-1.59.82-2.15-.08-.2-.36-1.02.08-2.12 0 0 .67-.21 2.2.82.64-.18 1.32-.27 2-.27.68 0 1.36.09 2 .27 1.53-1.04 2.2-.82 2.2-.82.44 1.1.16 1.92.08 2.12.51.56.82 1.27.82 2.15 0 3.07-1.87 3.75-3.65 3.95.29.25.54.73.54 1.48 0 1.07-.01 1.93-.01 2.2 0 .21.15.46.55.38A8.013 8.013 0 0016 8c0-4.42-3.58-8-8-8z" />
          </svg>
        </a>
      </div>
    </footer>
  );
}

export function Layout({ children }: { children: ReactNode }) {
  const [authMode, setAuthMode] = useState<AuthMode | null>(null);

  return (
    <AuthDialogContext.Provider value={setAuthMode}>
      <div className="flex min-h-screen flex-col overflow-x-clip">
        <a
          href="#main"
          className="sr-only focus:not-sr-only focus:absolute focus:left-3 focus:top-3 focus:z-50 focus:bg-sheet focus:p-2"
        >
          Skip to content
        </a>
        <Navbar openAuth={setAuthMode} />
        <main id="main" className="flex-1">
          {children}
        </main>
        <Footer />
      </div>
      <AuthDialog mode={authMode} onModeChange={setAuthMode} onClose={() => setAuthMode(null)} />
    </AuthDialogContext.Provider>
  );
}
