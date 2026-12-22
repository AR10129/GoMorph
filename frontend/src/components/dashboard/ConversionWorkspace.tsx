import { useState, useCallback, useEffect } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import { FileRejection, useDropzone } from 'react-dropzone';
import { Upload, File, X, ArrowRight, Check, Loader2, Download, AlertCircle } from 'lucide-react';
import { Button } from '../ui/button';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { api, Job } from '../../lib/api';
import { getOutputFormats, isVideo, MAX_FILE_SIZE_MB, MAX_VIDEO_SECONDS, videoDuration } from '../../lib/formats';
import { formatSize } from '../../lib/utils';

const POLL_INTERVAL_MS = 2000;
const MAX_POLL_FAILURES = 5;

interface UploadedFile {
  file: File;
  id: string;
}

type ConversionState = 'idle' | 'uploading' | 'converting' | 'complete' | 'error';

export function ConversionWorkspace() {
  const [uploadedFiles, setUploadedFiles] = useState<UploadedFile[]>([]);
  const [selectedFormat, setSelectedFormat] = useState<string>('');
  const [conversionState, setConversionState] = useState<ConversionState>('idle');
  const [error, setError] = useState('');
  const [currentJob, setCurrentJob] = useState<Job | null>(null);

  const isBusy = conversionState === 'uploading' || conversionState === 'converting';
  const availableFormats = uploadedFiles.length > 0 ? getOutputFormats(uploadedFiles[0].file.name) : [];

  const resetWorkspace = () => {
    setUploadedFiles([]);
    setSelectedFormat('');
    setConversionState('idle');
    setError('');
    setCurrentJob(null);
  };

  const onDrop = useCallback(async (acceptedFiles: File[], rejections: FileRejection[]) => {
    if (rejections.length > 0) {
      const code = rejections[0].errors[0]?.code;
      setError(
        code === 'file-too-large'
          ? `That file is larger than ${MAX_FILE_SIZE_MB} MB.`
          : code === 'too-many-files'
            ? 'Please convert one file at a time.'
            : 'That file could not be added.'
      );
      return;
    }

    const file = acceptedFiles[0];
    if (!file) return;
    if (getOutputFormats(file.name).length === 0) {
      setError(`"${file.name}" is not a supported file type.`);
      return;
    }
    // The server checks this too, for formats the browser can't play
    if (isVideo(file.name)) {
      const seconds = await videoDuration(file);
      if (seconds !== null && seconds > MAX_VIDEO_SECONDS) {
        setError(`Videos can be at most ${MAX_VIDEO_SECONDS} seconds long. This one is ${Math.round(seconds)} seconds.`);
        return;
      }
    }

    setUploadedFiles([{ file, id: crypto.randomUUID() }]);
    setSelectedFormat('');
    setConversionState('idle');
    setError('');
    setCurrentJob(null);
  }, []);

  const { getRootProps, getInputProps, isDragActive } = useDropzone({
    onDrop,
    multiple: false,
    disabled: isBusy,
    maxSize: MAX_FILE_SIZE_MB * 1024 * 1024,
  });

  const handleConvert = async () => {
    if (!selectedFormat || uploadedFiles.length === 0) return;

    setConversionState('uploading');
    setError('');
    setCurrentJob(null);

    try {
      const job = await api.uploadFile(uploadedFiles[0].file, selectedFormat);
      setCurrentJob(job);
      setConversionState('converting');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Upload failed');
      setConversionState('error');
    }
  };

  // Poll the job while it is converting
  const jobId = currentJob?.id;
  useEffect(() => {
    if (conversionState !== 'converting' || !jobId) return;

    let isActive = true;
    let timer: ReturnType<typeof setTimeout>;
    let failures = 0;

    const poll = async () => {
      try {
        const job = await api.getJob(jobId);
        if (!isActive) return;
        failures = 0;
        setCurrentJob(job);

        if (job.status === 'completed') {
          setConversionState('complete');
          return;
        }
        if (job.status === 'failed') {
          setError(job.error_message || 'Conversion failed');
          setConversionState('error');
          return;
        }
      } catch (err) {
        if (!isActive) return;
        // The job keeps running on the server, so ride out short network problems
        failures += 1;
        if (failures >= MAX_POLL_FAILURES) {
          setError(err instanceof Error ? err.message : 'Failed to fetch job status');
          setConversionState('error');
          return;
        }
      }
      timer = setTimeout(poll, POLL_INTERVAL_MS);
    };

    timer = setTimeout(poll, POLL_INTERVAL_MS);
    return () => {
      isActive = false;
      clearTimeout(timer);
    };
  }, [conversionState, jobId]);

  const handleDownload = async () => {
    if (!currentJob) return;

    setError('');
    try {
      const { download_url } = await api.getDownloadUrl(currentJob.id);
      // The URL is served as an attachment, so this downloads without leaving the page
      window.location.assign(download_url);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Download failed');
    }
  };

  return (
    <motion.div
      initial={{ opacity: 0, y: 20 }}
      animate={{ opacity: 1, y: 0 }}
      transition={{ duration: 0.6, delay: 0.3 }}
      className="premium-card-elevated p-8 rounded-2xl flex-1"
    >
      <h2 className="text-xl font-semibold mb-6">Convert Your File</h2>

      {/* Error Message */}
      {error && (
        <motion.div
          initial={{ opacity: 0, y: -10 }}
          animate={{ opacity: 1, y: 0 }}
          className="mb-4 p-3 rounded-lg bg-destructive/10 border border-destructive/20 flex items-center gap-2 text-sm text-destructive"
        >
          <AlertCircle className="w-4 h-4 flex-shrink-0" />
          <span>{error}</span>
        </motion.div>
      )}

      {/* Upload Zone */}
      <div
        {...getRootProps()}
        className={`upload-zone p-10 rounded-xl cursor-pointer transition-all duration-300 ${
          isDragActive ? 'dragging border-primary/50 bg-primary/5' : ''
        }`}
      >
        <input {...getInputProps()} />
        <div className="text-center">
          <div className="inline-flex p-5 rounded-2xl bg-secondary/80 mb-5">
            <Upload className="w-8 h-8 text-primary" />
          </div>
          <p className="text-foreground font-medium text-lg mb-2">
            {isDragActive ? 'Drop your file here' : 'Drag & drop a file here'}
          </p>
          <p className="text-sm text-muted-foreground">
            or <span className="text-primary font-medium">browse</span> to select a file (up to {MAX_FILE_SIZE_MB} MB)
          </p>
          <p className="text-xs text-muted-foreground mt-2">
            Videos up to {MAX_VIDEO_SECONDS} seconds. Files are deleted after 24 hours.
          </p>
        </div>
      </div>

      {/* Uploaded Files List */}
      <AnimatePresence>
        {uploadedFiles.length > 0 && (
          <motion.div
            initial={{ opacity: 0, height: 0 }}
            animate={{ opacity: 1, height: 'auto' }}
            exit={{ opacity: 0, height: 0 }}
            className="mt-6 space-y-3"
          >
            {uploadedFiles.map((item) => (
              <motion.div
                key={item.id}
                initial={{ opacity: 0, x: -20 }}
                animate={{ opacity: 1, x: 0 }}
                exit={{ opacity: 0, x: 20 }}
                className="flex items-center justify-between p-4 rounded-xl bg-secondary/50 border border-border"
              >
                <div className="flex items-center gap-3">
                  <div className="p-2 rounded-lg bg-primary/10">
                    <File className="w-4 h-4 text-primary" />
                  </div>
                  <div>
                    <span className="text-sm font-medium truncate max-w-[200px] block">
                      {item.file.name}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {formatSize(item.file.size)}
                    </span>
                  </div>
                </div>
                {!isBusy && (
                  <button
                    onClick={resetWorkspace}
                    aria-label="Remove file"
                    className="p-2 hover:bg-secondary rounded-lg transition-colors"
                  >
                    <X className="w-4 h-4 text-muted-foreground" />
                  </button>
                )}
              </motion.div>
            ))}
          </motion.div>
        )}
      </AnimatePresence>

      {/* Format Selection */}
      {uploadedFiles.length > 0 && (conversionState === 'idle' || conversionState === 'error') && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          className="mt-6 space-y-4"
        >
          <div className="flex-1">
            <label className="text-sm text-muted-foreground mb-2 block font-medium">
              Convert to:
            </label>
            <Select value={selectedFormat} onValueChange={setSelectedFormat}>
              <SelectTrigger className="bg-secondary/50 border-border h-12">
                <SelectValue placeholder="Select format" />
              </SelectTrigger>
              <SelectContent className="bg-popover border-border">
                {availableFormats.map((format) => (
                  <SelectItem key={format} value={format}>
                    {format.toUpperCase()}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          
          <Button
            onClick={handleConvert}
            disabled={!selectedFormat}
            className="w-full h-12 px-8 btn-premium glow-primary"
          >
            {conversionState === 'error' ? 'Try Again' : 'Convert Now'}
            <ArrowRight className="ml-2 w-4 h-4" />
          </Button>
        </motion.div>
      )}

      {/* Uploading/Converting State */}
      {isBusy && (
        <motion.div
          initial={{ opacity: 0 }}
          animate={{ opacity: 1 }}
          className="mt-8"
        >
          <div className="flex items-center justify-between mb-4">
            <div className="flex items-center gap-3">
              <Loader2 className="w-5 h-5 text-primary animate-spin" />
              <span className="text-sm font-medium">
                {conversionState === 'uploading' ? 'Uploading...' : 'Converting...'}
              </span>
            </div>
            {currentJob?.status === 'queued' && (
              <span className="text-sm font-semibold text-primary">Waiting in queue</span>
            )}
          </div>
          <div className="progress-bar h-2 rounded-full overflow-hidden">
            <motion.div
              className="progress-bar-fill"
              initial={{ width: 0 }}
              animate={{ width: conversionState === 'uploading' ? '35%' : '75%' }}
              transition={{ duration: 0.5 }}
            />
          </div>
        </motion.div>
      )}

      {/* Complete State */}
      {conversionState === 'complete' && currentJob && (
        <motion.div
          initial={{ opacity: 0, scale: 0.95 }}
          animate={{ opacity: 1, scale: 1 }}
          className="mt-8 text-center py-6"
        >
          <div className="inline-flex p-4 rounded-full bg-glow-success/20 mb-4">
            <Check className="w-8 h-8 text-glow-success" />
          </div>
          <p className="text-xl font-semibold mb-2">Conversion Complete!</p>
          <p className="text-sm text-muted-foreground mb-8">
            Your file has been converted to {selectedFormat.toUpperCase()}
          </p>
          <div className="flex gap-4 justify-center">
            <Button onClick={handleDownload} className="btn-premium glow-primary h-11 px-6">
              <Download className="mr-2 w-4 h-4" />
              Download File
            </Button>
            <Button variant="outline" onClick={resetWorkspace} className="h-11 px-6 border-border">
              Convert More
            </Button>
          </div>
        </motion.div>
      )}
    </motion.div>
  );
}
