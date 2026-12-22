package services

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// These tests convert real files, so they need the tools from the Dockerfile.
// See "Running the tests" in the README.
func requireTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"prlimit", "ffmpeg", "soffice", "pdftotext", "pdf2docx", "bsdtar"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
}

// signatures are the leading bytes that identify each format, by offset.
var signatures = map[string]struct {
	offset int
	magic  string
}{
	"png": {0, "\x89PNG"}, "jpg": {0, "\xff\xd8\xff"}, "webp": {8, "WEBP"}, "gif": {0, "GIF8"},
	"pdf": {0, "%PDF"}, "docx": {0, "PK\x03\x04"}, "odt": {0, "PK\x03\x04"}, "rtf": {0, "{\\rtf"},
	"mp4": {4, "ftyp"}, "mov": {4, "ftyp"}, "avi": {0, "RIFF"}, "mkv": {0, "\x1aE\xdf\xa3"}, "webm": {0, "\x1aE\xdf\xa3"},
	"wav": {0, "RIFF"}, "flac": {0, "fLaC"}, "ogg": {0, "OggS"}, "aac": {0, "\xff\xf1"}, "mp3": {0, "ID3"},
	"zip": {0, "PK\x03\x04"}, "7z": {0, "7z\xbc\xaf"}, "tar": {257, "ustar"}, "tar.gz": {0, "\x1f\x8b"},
	"txt": {0, ""},
}

func checkSignature(t *testing.T, path, format string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sig := signatures[format]
	if len(data) < sig.offset || !bytes.HasPrefix(data[sig.offset:], []byte(sig.magic)) {
		t.Errorf("output is not a valid %s file, starts with %q", format, data[:min(len(data), 16)])
	}
}

func command(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return string(out)
}

func convert(t *testing.T, input, inputFormat, outputFormat string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	dir := t.TempDir()
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "input."+inputFormat)
	if err := os.WriteFile(in, data, 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "output."+outputFormat)
	return out, NewConversionService(0).Convert(ctx, in, out, inputFormat, outputFormat)
}

func TestEveryConversion(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()
	path := func(name string) string { return filepath.Join(dir, name) }

	write := func(name, content string) {
		if err := os.WriteFile(path(name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// One sample per category; every other format is made from it by the converter itself.
	// The odd dimensions and transparency are deliberate.
	command(t, "ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=s=321x241:d=1",
		"-f", "lavfi", "-i", "sine=d=1", "-c:v", "ffv1", "-c:a", "flac", path("video.mkv"))
	command(t, "ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "sine=d=1", path("audio.wav"))
	command(t, "ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi",
		"-i", "color=red@0.0:s=321x241,format=rgba", "-frames:v", "1", path("image.png"))
	write("doc.txt", "Hello GoMorph, café ☕\n")
	write("hello.txt", "archived content\n")
	command(t, "bsdtar", "-a", "-cf", path("archive.zip"), "-C", dir, "hello.txt")
	write("drawing.svg", `<svg xmlns="http://www.w3.org/2000/svg" width="50" height="50"><rect width="50" height="50" fill="red"/></svg>`)

	seeds := map[string][2]string{
		"image": {"png", path("image.png")}, "video": {"mkv", path("video.mkv")},
		"audio": {"wav", path("audio.wav")}, "document": {"txt", path("doc.txt")},
		"archive": {"zip", path("archive.zip")},
	}

	for name, cat := range categories {
		seedFormat, seed := seeds[name][0], seeds[name][1]
		for _, input := range cat.inputs {
			source := seed
			switch input {
			case seedFormat:
			case "svg":
				source = path("drawing.svg")
			case "gz":
				continue // covered by TestGzip
			case "rar":
				continue // no free tool can create a sample
			default:
				out, err := convert(t, seed, seedFormat, input)
				if err != nil {
					t.Errorf("%s -> %s: %v", seedFormat, input, err)
					continue
				}
				source = out
			}

			for _, output := range cat.outputs {
				if input == output {
					continue
				}
				t.Run(fmt.Sprintf("%s to %s", input, output), func(t *testing.T) {
					out, err := convert(t, source, input, output)
					if err != nil {
						t.Fatal(err)
					}
					checkSignature(t, out, output)

					if output == "txt" {
						text, _ := os.ReadFile(out)
						if !bytes.Contains(text, []byte("Hello GoMorph, café ☕")) {
							t.Errorf("text was lost: %q", text)
						}
					}
					if name == "archive" {
						if got := command(t, "bsdtar", "-xOf", out); got != "archived content\n" {
							t.Errorf("archive content = %q", got)
						}
					}
				})
			}
		}
	}
}

func TestTransparencyBecomesWhite(t *testing.T) {
	requireTools(t)
	png := filepath.Join(t.TempDir(), "clear.png")
	command(t, "ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi",
		"-i", "color=black@0.0:s=16x16,format=rgba", "-frames:v", "1", png)

	out, err := convert(t, png, "png", "jpg")
	if err != nil {
		t.Fatal(err)
	}
	pixel := command(t, "ffmpeg", "-loglevel", "error", "-i", out, "-frames:v", "1", "-f", "rawvideo", "-pix_fmt", "gray", "-")
	if pixel[0] < 250 {
		t.Errorf("transparent pixel became %d, want white", pixel[0])
	}
}

func TestNonEnglishFileNamesInArchives(t *testing.T) {
	requireTools(t)
	names := []string{"résumé café.txt", "日本/メモ.txt", "हिंदी.txt"}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, name := range names {
		w, _ := zw.Create(name)
		w.Write([]byte("content of " + name))
	}
	zw.Close()

	path := filepath.Join(t.TempDir(), "names.zip")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"tar", "tar.gz", "7z"} {
		out, err := convert(t, path, "zip", format)
		if err != nil {
			t.Fatalf("zip to %s: %v", format, err)
		}
		list := command(t, "bsdtar", "-tf", out)
		for _, name := range names {
			if !strings.Contains(list, name) {
				t.Errorf("zip to %s: %q missing from %q", format, name, list)
			}
		}
	}
}

func TestGzip(t *testing.T) {
	requireTools(t)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	gz.Name = "../../notes.txt"
	gz.Write([]byte("plain gzip\n"))
	gz.Close()

	path := filepath.Join(t.TempDir(), "notes.gz")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := convert(t, path, "gz", "zip")
	if err != nil {
		t.Fatal(err)
	}
	if got := command(t, "bsdtar", "-tf", out); got != "./notes.txt\n" {
		t.Errorf("entries = %q", got)
	}
}

func TestRejectsBadFiles(t *testing.T) {
	requireTools(t)
	dir := t.TempDir()

	secret := filepath.Join(dir, "secret.txt")
	os.WriteFile(secret, []byte("secret"), 0o600)

	tests := []struct{ name, content, input, output string }{
		{"garbage image", "not an image", "png", "jpg"},
		{"garbage video", "not a video", "mp4", "webm"},
		{"garbage archive", "not an archive", "zip", "tar"},
		{"garbage pdf", "not a pdf", "pdf", "txt"},
		{"garbage pdf to docx", "not a pdf", "pdf", "docx"},
		{"playlist disguised as video", "#EXTM3U\n#EXTINF:1,\nfile://" + secret + "\n#EXT-X-ENDLIST\n", "mp4", "avi"},
		{"concat script disguised as video", "ffconcat version 1.0\nfile " + secret + "\n", "mp4", "avi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, "bad")
			os.WriteFile(path, []byte(tt.content), 0o600)
			if _, err := convert(t, path, tt.input, tt.output); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

func TestVideoLengthLimit(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skipf("%s is not installed", tool)
		}
	}
	dir := t.TempDir()
	video := filepath.Join(dir, "input.mp4")
	command(t, "ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=duration=3:size=64x64:rate=10", "-pix_fmt", "yuv420p", video)
	ctx := context.Background()

	out := filepath.Join(dir, "short.mkv")
	err := NewConversionService(2).Convert(ctx, video, out, "mp4", "mkv")
	if err == nil || err.Error() != "videos can be at most 2 seconds long" {
		t.Errorf("3 second video with a 2 second limit: got %v", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Error("a rejected video was converted anyway")
	}

	if err := NewConversionService(4).Convert(ctx, video, filepath.Join(dir, "ok.mkv"), "mp4", "mkv"); err != nil {
		t.Errorf("3 second video with a 4 second limit: %v", err)
	}
}
