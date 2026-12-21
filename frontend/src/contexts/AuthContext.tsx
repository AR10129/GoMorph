import { createContext, useContext, useState, useEffect, ReactNode } from 'react';
import { api } from '../lib/api';

interface AuthContextType {
  isLoggedIn: boolean;
  userEmail: string;
  username: string;
  login: (email: string, username: string, token: string) => void;
  logout: () => void;
}

const defaultValue: AuthContextType = {
  isLoggedIn: false,
  userEmail: '',
  username: '',
  login: () => {},
  logout: () => {},
};

const AuthContext = createContext<AuthContextType>(defaultValue);

export const AuthProvider = ({ children }: { children: ReactNode }) => {
  // Read the stored session right away: pages redirect if the first render is logged out
  const [isLoggedIn, setIsLoggedIn] = useState(
    () => !!localStorage.getItem('token') && !!localStorage.getItem('userEmail')
  );
  const [userEmail, setUserEmail] = useState(() => localStorage.getItem('userEmail') || '');
  const [username, setUsername] = useState(() => localStorage.getItem('username') || '');

  const login = (email: string, username: string, token: string) => {
    api.setToken(token);
    localStorage.setItem('userEmail', email);
    localStorage.setItem('username', username);
    setIsLoggedIn(true);
    setUserEmail(email);
    setUsername(username);
  };

  const logout = () => {
    api.clearToken();
    localStorage.removeItem('userEmail');
    localStorage.removeItem('username');
    setIsLoggedIn(false);
    setUserEmail('');
    setUsername('');
  };

  useEffect(() => {
    api.onSessionExpired = logout;
    api.wake();
  }, []);

  const value: AuthContextType = {
    isLoggedIn,
    userEmail,
    username,
    login,
    logout,
  };

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
};

export const useAuth = () => useContext(AuthContext);
