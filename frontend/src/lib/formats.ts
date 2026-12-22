// Keep in sync with backend/internal/services/formats.go.
// SVG and RAR are input-only: raster images can't become real vectors, and RAR
// archives can only be created by proprietary tools.
export const CATEGORIES = {
  image: {
    inputs: ['png', 'jpg', 'webp', 'gif', 'svg'],
    outputs: ['png', 'jpg', 'webp', 'gif', 'pdf'],
  },
  video: {
    inputs: ['mp4', 'avi', 'mov', 'mkv', 'webm'],
    outputs: ['mp4', 'avi', 'mov', 'mkv', 'webm'],
  },
  audio: {
    inputs: ['mp3', 'wav', 'flac', 'aac', 'ogg'],
    outputs: ['mp3', 'wav', 'flac', 'aac', 'ogg'],
  },
  document: {
    inputs: ['pdf', 'docx', 'txt', 'rtf', 'odt'],
    outputs: ['pdf', 'docx', 'txt', 'rtf', 'odt'],
  },
  archive: {
    inputs: ['zip', 'rar', '7z', 'tar', 'tar.gz', 'gz'],
    outputs: ['zip', '7z', 'tar', 'tar.gz'],
  },
};

const aliases: Record<string, string> = {
  jpeg: 'jpg',
  tgz: 'tar.gz',
  gzip: 'gz',
};

export const MAX_FILE_SIZE_MB = 30;

/** Keep in sync with MAX_VIDEO_SECONDS on the backend. */
export const MAX_VIDEO_SECONDS = 60;

export function detectFormat(filename: string): string {
  const name = filename.toLowerCase();
  if (name.endsWith('.tar.gz') || name.endsWith('.tar.gzip')) return 'tar.gz';
  const dot = name.lastIndexOf('.');
  const ext = dot === -1 ? '' : name.slice(dot + 1);
  return aliases[ext] ?? ext;
}

export function isVideo(filename: string): boolean {
  return CATEGORIES.video.inputs.includes(detectFormat(filename));
}

/** A video's length in seconds, or null if the browser can't read it. */
export function videoDuration(file: File): Promise<number | null> {
  return new Promise((resolve) => {
    const video = document.createElement('video');
    const url = URL.createObjectURL(file);
    const done = (seconds: number | null) => {
      URL.revokeObjectURL(url);
      resolve(seconds !== null && Number.isFinite(seconds) ? seconds : null);
    };
    video.preload = 'metadata';
    video.onloadedmetadata = () => done(video.duration);
    video.onerror = () => done(null);
    video.src = url;
  });
}

/** Formats a file can be converted to. Empty if the file isn't supported. */
export function getOutputFormats(filename: string): string[] {
  const input = detectFormat(filename);
  const category = Object.values(CATEGORIES).find(({ inputs }) => inputs.includes(input));
  return category ? category.outputs.filter((format) => format !== input) : [];
}

/** The name the converted file is saved under. */
export function convertedName(name: string, format: string) {
  const base = name.replace(/\.(tar\.gz|tar\.gzip|[^.]+)$/i, '');
  return `${base || 'file'}.${format}`;
}
