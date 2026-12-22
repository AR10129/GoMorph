import { createContext, useCallback, useContext, useEffect, useState, ReactNode } from 'react';
import { api } from '../lib/api';

type Session = 'none' | 'guest' | 'user';

interface AuthContextType {
  /** Signed in with an account */
  isLoggedIn: boolean;
  /** Converting without an account */
  isGuest: boolean;
  /** Any session, so there may be history to show */
  hasSession: boolean;
  userEmail: string;
  username: string;
  login: (email: string, username: string, token: string) => void;
  logout: () => void;
  /** Re-reads the session after the API client started a guest one */
  refresh: () => void;
}

const AuthContext = createContext<AuthContextType | null>(null);

function currentSession(): Session {
  if (!api.hasSession) return 'none';
  if (api.isGuest) return 'guest';
  return localStorage.getItem('userEmail') ? 'user' : 'none';
}

export const AuthProvider = ({ children }: { children: ReactNode }) => {
  // Read the stored session right away: pages redirect if the first render has none
  const [session, setSession] = useState<Session>(currentSession);
  const [userEmail, setUserEmail] = useState(() => localStorage.getItem('userEmail') || '');
  const [username, setUsername] = useState(() => localStorage.getItem('username') || '');

  const login = (email: string, name: string, token: string) => {
    api.setToken(token);
    localStorage.setItem('userEmail', email);
    localStorage.setItem('username', name);
    setUserEmail(email);
    setUsername(name);
    setSession('user');
  };

  const logout = useCallback(() => {
    api.clearToken();
    localStorage.removeItem('userEmail');
    localStorage.removeItem('username');
    setUserEmail('');
    setUsername('');
    setSession('none');
  }, []);

  const refresh = useCallback(() => setSession(currentSession()), []);

  useEffect(() => {
    api.onSessionExpired = logout;
    api.wake();
  }, [logout]);

  return (
    <AuthContext.Provider
      value={{
        isLoggedIn: session === 'user',
        isGuest: session === 'guest',
        hasSession: session !== 'none',
        userEmail,
        username,
        login,
        logout,
        refresh,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};

// eslint-disable-next-line react-refresh/only-export-components
export const useAuth = () => {
  const value = useContext(AuthContext);
  if (!value) throw new Error('useAuth must be used inside AuthProvider');
  return value;
};
