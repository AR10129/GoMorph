package services

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/phpdave11/gofpdf"
)

// maxOutputBytes caps the size of converted files, so that a small archive
// bomb or an endless stream can't fill the server's disk.
const maxOutputBytes = 500 * 1024 * 1024

// Only these demuxers may open user uploads. Without this, an HLS or concat
// playlist renamed to .mp4 could make ffmpeg read local files or internal URLs.
const ffmpegInputFormats = "mov,matroska,webm,avi,mp3,wav,flac,aac,ogg,gif," +
	"png_pipe,jpeg_pipe,webp_pipe,svg_pipe,image2"

type ConversionService struct {
	// maxVideoSeconds is the longest video that can be converted, or 0 for no limit.
	// Video conversions are slow, so long ones would run into the job timeout.
	maxVideoSeconds int
}

func NewConversionService(maxVideoSeconds int) *ConversionService {
	return &ConversionService{maxVideoSeconds: maxVideoSeconds}
}

// Convert converts inputPath to outputPath. Both must live in a scratch
// directory owned by this job, which is also used for intermediate files.
func (s *ConversionService) Convert(ctx context.Context, inputPath, outputPath, inputFormat, outputFormat string) error {
	if !CanConvert(inputFormat, outputFormat) {
		return fmt.Errorf("cannot convert %s to %s", inputFormat, outputFormat)
	}

	var err error
	switch GetFileCategory(inputFormat) {
	case "image":
		err = s.convertImage(ctx, inputPath, outputPath, inputFormat, outputFormat)
	case "video":
		err = s.convertVideo(ctx, inputPath, outputPath, outputFormat)
	case "audio":
		err = s.convertAudio(ctx, inputPath, outputPath, outputFormat)
	case "document":
		err = s.convertDocument(ctx, inputPath, outputPath, inputFormat, outputFormat)
	case "archive":
		err = s.convertArchive(ctx, inputPath, outputPath, inputFormat)
	}
	if err != nil {
		return err
	}

	// Tools can exit successfully without producing anything useful.
	info, err := os.Stat(outputPath)
	if err != nil || info.Size() == 0 {
		return errors.New("conversion produced no output")
	}
	if info.Size() >= maxOutputBytes {
		return errors.New("converted file is too large")
	}
	return nil
}

func (s *ConversionService) convertImage(ctx context.Context, inputPath, outputPath, inputFormat, outputFormat string) error {
	// Lay transparent images over white for formats without an alpha channel,
	// otherwise transparent areas turn black. Premultiplying blends with black,
	// so doing that to the negative blends the original with white.
	const flatten = "format=gbrap,negate,premultiply=inplace=1,negate,format=yuvj444p"

	switch outputFormat {
	case "gif":
		// A generated palette avoids the banding of ffmpeg's default one.
		return ffmpeg(ctx, inputPath, outputPath,
			"-filter_complex", "split[a][b];[a]palettegen[p];[b][p]paletteuse")
	case "webp":
		// Only GIFs can be animated. Stills use the plain encoder, because ffmpeg
		// can't read animated WebP files back.
		if inputFormat == "gif" {
			return ffmpeg(ctx, inputPath, outputPath, "-c:v", "libwebp_anim", "-loop", "0", "-quality", "85")
		}
		return ffmpeg(ctx, inputPath, outputPath, "-c:v", "libwebp", "-quality", "85")
	case "png":
		return ffmpeg(ctx, inputPath, outputPath, "-frames:v", "1")
	case "jpg":
		return ffmpeg(ctx, inputPath, outputPath, "-vf", flatten, "-frames:v", "1", "-q:v", "2")
	case "pdf":
		jpgPath := filepath.Join(filepath.Dir(outputPath), "page.jpg")
		if err := ffmpeg(ctx, inputPath, jpgPath, "-vf", flatten, "-frames:v", "1", "-q:v", "2"); err != nil {
			return err
		}
		return imageToPDF(jpgPath, outputPath)
	}
	return fmt.Errorf("unsupported image format: %s", outputFormat)
}

// imageToPDF centers a JPEG on a single A4 page, rotated to suit the image.
func imageToPDF(jpgPath, outputPath string) error {
	options := gofpdf.ImageOptions{ImageType: "JPG"}

	pdf := gofpdf.New("P", "mm", "A4", "")
	info := pdf.RegisterImageOptions(jpgPath, options)
	if pdf.Err() {
		return fmt.Errorf("failed to read image: %w", pdf.Error())
	}

	imgW, imgH := info.Extent()
	if imgW == 0 || imgH == 0 {
		return errors.New("invalid image dimensions")
	}

	orientation := "P"
	if imgW > imgH {
		orientation = "L"
	}
	pdf.AddPageFormat(orientation, pdf.GetPageSizeStr("A4"))

	pageW, pageH := pdf.GetPageSize()
	scale := math.Min(pageW/imgW, pageH/imgH)
	width, height := imgW*scale, imgH*scale
	pdf.ImageOptions(jpgPath, (pageW-width)/2, (pageH-height)/2, width, height, false, options, 0, "")

	if err := pdf.OutputFileAndClose(outputPath); err != nil {
		return fmt.Errorf("failed to write pdf: %w", err)
	}
	return nil
}

func (s *ConversionService) convertVideo(ctx context.Context, inputPath, outputPath, outputFormat string) error {
	if s.maxVideoSeconds > 0 {
		seconds, err := duration(ctx, inputPath)
		if err != nil {
			return err
		}
		if seconds > float64(s.maxVideoSeconds) {
			return fmt.Errorf("videos can be at most %d seconds long", s.maxVideoSeconds)
		}
	}

	args := []string{
		"-map", "0:v:0", "-map", "0:a:0?",
		// yuv420p needs even dimensions, and is what most players support.
		"-vf", "scale=trunc(iw/2)*2:trunc(ih/2)*2", "-pix_fmt", "yuv420p",
	}

	switch outputFormat {
	case "webm": // WebM only allows VP8/VP9/AV1 video with Vorbis/Opus audio
		args = append(args,
			"-c:v", "libvpx", "-deadline", "realtime", "-cpu-used", "5", "-crf", "20", "-b:v", "2M",
			"-c:a", "libopus", "-b:a", "128k")
	case "avi": // AAC in AVI is poorly supported by players
		args = append(args,
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
			"-c:a", "libmp3lame", "-b:a", "192k")
	default:
		args = append(args,
			"-c:v", "libx264", "-preset", "veryfast", "-crf", "23",
			"-c:a", "aac", "-b:a", "160k")
		if outputFormat == "mp4" || outputFormat == "mov" {
			args = append(args, "-movflags", "+faststart")
		}
	}

	return ffmpeg(ctx, inputPath, outputPath, args...)
}

func (s *ConversionService) convertAudio(ctx context.Context, inputPath, outputPath, outputFormat string) error {
	// Cover art is exposed as a video stream, so select the audio explicitly.
	args := []string{"-map", "0:a:0"}

	switch outputFormat {
	case "mp3":
		args = append(args, "-c:a", "libmp3lame", "-b:a", "192k")
	case "aac":
		args = append(args, "-c:a", "aac", "-b:a", "192k")
	case "ogg":
		args = append(args, "-c:a", "libvorbis", "-q:a", "6")
	}

	return ffmpeg(ctx, inputPath, outputPath, args...)
}

func (s *ConversionService) convertDocument(ctx context.Context, inputPath, outputPath, inputFormat, outputFormat string) error {
	if inputFormat == "pdf" && outputFormat == "txt" {
		return run(ctx, "pdftotext", "-layout", "-enc", "UTF-8", inputPath, outputPath)
	}

	dir := filepath.Dir(outputPath)

	// LibreOffice opens a PDF as a drawing, with each line of text in its own box.
	// Word draws the page background over those boxes, so the text is hidden.
	// pdf2docx rebuilds real paragraphs, and LibreOffice takes it from there.
	if inputFormat == "pdf" {
		docx := outputPath
		if outputFormat != "docx" {
			docx = filepath.Join(dir, "from-pdf.docx")
		}
		if err := run(ctx, "pdf2docx", "convert", inputPath, docx); err != nil {
			return err
		}
		if outputFormat == "docx" {
			return nil
		}
		inputPath, inputFormat = docx, "docx"
	}

	outDir := filepath.Join(dir, "libreoffice")

	target := outputFormat
	if outputFormat == "txt" {
		target = "txt:Text (encoded):UTF8"
	}

	args := []string{
		// Each run needs its own profile, or concurrent conversions fail.
		"-env:UserInstallation=file://" + filepath.ToSlash(filepath.Join(dir, "profile")),
		"--headless", "--norestore",
	}
	if inputFormat == "txt" {
		args = append(args, "--infilter=Text (encoded):UTF8")
	}
	args = append(args, "--convert-to", target, "--outdir", outDir, inputPath)

	if err := run(ctx, "soffice", args...); err != nil {
		return err
	}

	name := strings.TrimSuffix(filepath.Base(inputPath), filepath.Ext(inputPath)) + "." + outputFormat
	if err := os.Rename(filepath.Join(outDir, name), outputPath); err != nil {
		return errors.New("the document could not be read")
	}
	return nil
}

// convertArchive repacks an archive with bsdtar, which streams entries from one
// archive to the other. Nothing is extracted to disk, so malicious paths
// inside the archive are harmless.
func (s *ConversionService) convertArchive(ctx context.Context, inputPath, outputPath, inputFormat string) error {
	if inputFormat == "gz" {
		return s.convertGzip(ctx, inputPath, outputPath)
	}
	return run(ctx, "bsdtar", "-a", "-cf", outputPath, "@"+inputPath)
}

// convertGzip handles .gz files, which hold either a tarball or one plain file.
func (s *ConversionService) convertGzip(ctx context.Context, inputPath, outputPath string) error {
	if err := run(ctx, "bsdtar", "-tf", inputPath); err == nil {
		return run(ctx, "bsdtar", "-a", "-cf", outputPath, "@"+inputPath)
	}

	in, err := os.Open(inputPath)
	if err != nil {
		return fmt.Errorf("failed to read archive: %w", err)
	}
	defer in.Close()

	gz, err := gzip.NewReader(in)
	if err != nil {
		return errors.New("the archive could not be read")
	}

	name := filepath.Base(filepath.Clean("/" + strings.ReplaceAll(gz.Name, "\\", "/")))
	if gz.Name == "" || name == "." || name == "/" || name == string(filepath.Separator) {
		name = "file"
	}

	dir := filepath.Join(filepath.Dir(outputPath), "gz")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	out, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	written, err := io.Copy(out, io.LimitReader(gz, maxOutputBytes))
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return errors.New("the archive could not be read")
	}
	if written >= maxOutputBytes {
		return errors.New("the uncompressed file is too large")
	}

	return run(ctx, "bsdtar", "-a", "-cf", outputPath, "-C", dir, "./"+name)
}

func ffmpeg(ctx context.Context, inputPath, outputPath string, options ...string) error {
	args := []string{
		"-hide_banner", "-nostdin", "-loglevel", "error", "-y",
		"-protocol_whitelist", "file", "-format_whitelist", ffmpegInputFormats,
		// The server shows ffmpeg every core of the host, but has only a fraction of
		// one CPU and 512 MB. A thread per core makes encoding slower, and at 1080p
		// it used about 1 GB of memory, so the server was restarted.
		"-threads", "1",
		"-i", inputPath,
		"-threads", "1",
	}
	args = append(args, options...)
	args = append(args, outputPath)
	return run(ctx, "ffmpeg", args...)
}

// duration returns the length of a media file in seconds, or 0 if it's unknown.
func duration(ctx context.Context, path string) (float64, error) {
	cmd := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-protocol_whitelist", "file", "-format_whitelist", ffmpegInputFormats,
		"-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", path)
	output, err := cmd.Output()
	if err != nil {
		log.Printf("ffprobe failed: %v", err)
		return 0, errors.New("the file could not be converted, it may be damaged or not match its extension")
	}
	seconds, err := strconv.ParseFloat(strings.TrimSpace(string(output)), 64)
	if err != nil {
		return 0, nil // e.g. "N/A": the job timeout still applies
	}
	return seconds, nil
}

// run executes a tool. Its output goes to the server log, while the returned
// error is safe to show to users.
func run(ctx context.Context, name string, args ...string) error {
	command := name
	if runtime.GOOS == "linux" {
		// Have the kernel stop any tool that writes more than maxOutputBytes.
		args = append([]string{fmt.Sprintf("--fsize=%d", maxOutputBytes), name}, args...)
		command = "prlimit"
	}

	cmd := exec.CommandContext(ctx, command, args...)
	cmd.WaitDelay = 5 * time.Second

	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("conversion took too long")
	}
	if errors.Is(err, exec.ErrNotFound) {
		log.Printf("%s is not installed", name)
		return errors.New("this conversion is not available on the server")
	}

	if len(output) > 2000 {
		output = output[len(output)-2000:]
	}
	log.Printf("%s failed: %v: %s", name, err, output)
	return errors.New("the file could not be converted, it may be damaged or not match its extension")
}
