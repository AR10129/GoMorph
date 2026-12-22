const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || 'http://localhost:8000/api';

export interface User {
  id: string;
  username: string;
  email: string;
}

export interface LoginResponse {
  token: string;
  user: User;
}

export interface Job {
  id: string;
  user_id: string;
  status: 'queued' | 'processing' | 'completed' | 'failed';
  input_format: string;
  output_format: string;
  original_filename: string;
  original_s3_key: string;
  converted_s3_key?: string;
  file_size_bytes: number;
  error_message?: string;
  created_at: string;
  updated_at: string;
  completed_at?: string;
}

export interface ConversionHistory {
  id: string;
  original_filename: string;
  /** False once the converted file has been deleted. */
  downloadable: boolean;
  error_message?: string;
  user_id: string;
  job_id: string;
  input_format: string;
  output_format: string;
  original_s3_key: string;
  converted_s3_key: string;
  file_size_bytes: number;
  conversion_time_seconds: number;
  status: string;
  converted_at: string;
  created_at: string;
}

export interface HistoryStats {
  total_conversions: number;
  total_data_size_mb: number;
  format_breakdown: Record<string, number>;
  recent_activity: {
    id: string;
    input_format: string;
    output_format: string;
    converted_at: string;
    status: string;
  }[];
}

export class ApiError extends Error {
  /** HTTP status, or 0 if the server could not be reached. */
  status: number;

  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

class ApiService {
  private token: string | null = localStorage.getItem('token');
  private guestStarting: Promise<void> | null = null;

  /** A guest converts without an account; its token is kept like a user's. */
  get isGuest() {
    return !!this.token && localStorage.getItem('guest') === '1';
  }

  get hasSession() {
    return !!this.token;
  }

  /** Called when the server rejects a stored session. */
  onSessionExpired: () => void = () => {};

  setToken(token: string) {
    this.token = token;
    localStorage.setItem('token', token);
    localStorage.removeItem('guest');
  }

  clearToken() {
    this.token = null;
    localStorage.removeItem('token');
    localStorage.removeItem('guest');
  }

  /** Starts a guest session if there is no session yet. */
  async ensureSession() {
    if (this.token) return;
    this.guestStarting ??= this.request<{ token: string }>('/auth/guest', 'Could not start a session', {
      method: 'POST',
    })
      .then(({ token }) => {
        this.setToken(token);
        localStorage.setItem('guest', '1');
      })
      .finally(() => {
        this.guestStarting = null;
      });
    return this.guestStarting;
  }

  private async request<T>(path: string, fallbackError: string, options: RequestInit = {}): Promise<T> {
    const headers = new Headers(options.headers);
    // For FormData the browser has to set the content type itself
    if (typeof options.body === 'string') headers.set('Content-Type', 'application/json');
    const token = this.token;
    if (token) headers.set('Authorization', `Bearer ${token}`);

    let response: Response;
    try {
      response = await fetch(`${API_BASE_URL}${path}`, { ...options, headers });
    } catch {
      throw new ApiError("Can't reach the server. It may be starting up, please try again in a minute.", 0);
    }

    // Proxies and hosts answer with HTML when the backend is down
    const data = await response.json().catch(() => null);

    if (response.ok && data) return data as T;

    if (response.status === 401 && token && !path.startsWith('/auth/login')) {
      const wasGuest = this.isGuest;
      this.onSessionExpired();
      throw new ApiError(
        wasGuest ? 'Your session ended. Please try again.' : 'Your session has expired, please sign in again.',
        401
      );
    }
    throw new ApiError(data?.error || fallbackError, response.status);
  }

  /** Wakes a sleeping server early, so it's ready by the time it's needed. */
  wake() {
    fetch(`${API_BASE_URL.replace(/\/api\/?$/, '')}/health`).catch(() => {});
  }

  // Auth
  register(username: string, email: string, password: string) {
    return this.request<{ message: string }>('/auth/register', 'Registration failed', {
      method: 'POST',
      body: JSON.stringify({ username, email, password }),
    });
  }

  /** Signs in. A guest's conversions move to the account. */
  login(email: string, password: string) {
    const guest_token = this.isGuest ? this.token : undefined;
    return this.request<LoginResponse>('/auth/login', 'Login failed', {
      method: 'POST',
      body: JSON.stringify({ email, password, guest_token }),
    });
  }

  // Conversion
  async uploadFile(file: File, outputFormat: string): Promise<Job> {
    await this.ensureSession();
    const formData = new FormData();
    formData.append('file', file);
    formData.append('output_format', outputFormat);

    const data = await this.request<{ job: Job }>('/upload', 'Upload failed', {
      method: 'POST',
      body: formData,
    });
    return data.job;
  }

  getJob(jobId: string) {
    return this.request<Job>(`/jobs/${jobId}`, 'Failed to fetch job status');
  }

  getDownloadUrl(jobId: string) {
    return this.request<{ download_url: string; expires_in: number }>(
      `/download/${jobId}`,
      'Failed to get download URL'
    );
  }

  // History
  getHistory({ limit, offset, status }: { limit: number; offset: number; status?: string }) {
    const params = new URLSearchParams({ limit: String(limit), offset: String(offset) });
    if (status) params.set('status', status);
    return this.request<{ history: ConversionHistory[]; total_count: number }>(
      `/history?${params}`,
      'Failed to fetch history'
    );
  }

  deleteHistory(id: string) {
    return this.request<{ message: string }>(`/history/${id}`, 'Failed to delete history', { method: 'DELETE' });
  }

  getHistoryStats() {
    return this.request<HistoryStats>('/history/stats', 'Failed to fetch history stats');
  }
}

export const api = new ApiService();
