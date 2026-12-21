package services

import (
	"path/filepath"
	"strings"
)

// category describes a family of files that can be converted into one another.
// Some formats are input-only: SVG is a vector format that raster images can't
// be turned into, and RAR archives can only be created by proprietary tools.
type category struct {
	inputs  []string
	outputs []string
}

// Keep in sync with frontend/src/lib/formats.ts.
var categories = map[string]category{
	"image": {
		inputs:  []string{"png", "jpg", "webp", "gif", "svg"},
		outputs: []string{"png", "jpg", "webp", "gif", "pdf"},
	},
	"video": {
		inputs:  []string{"mp4", "avi", "mov", "mkv", "webm"},
		outputs: []string{"mp4", "avi", "mov", "mkv", "webm"},
	},
	"audio": {
		inputs:  []string{"mp3", "wav", "flac", "aac", "ogg"},
		outputs: []string{"mp3", "wav", "flac", "aac", "ogg"},
	},
	"document": {
		inputs:  []string{"pdf", "docx", "txt", "rtf", "odt"},
		outputs: []string{"pdf", "docx", "txt", "rtf", "odt"},
	},
	"archive": {
		inputs:  []string{"zip", "rar", "7z", "tar", "tar.gz", "gz"},
		outputs: []string{"zip", "7z", "tar", "tar.gz"},
	},
}

var formatAliases = map[string]string{
	"jpeg": "jpg",
	"tgz":  "tar.gz",
	"gzip": "gz",
}

// DetectFormat returns the normalized format of a filename, or "" if it has no extension.
func DetectFormat(filename string) string {
	name := strings.ToLower(filename)
	if strings.HasSuffix(name, ".tar.gz") || strings.HasSuffix(name, ".tar.gzip") {
		return "tar.gz"
	}
	return NormalizeFormat(filepath.Ext(name))
}

// NormalizeFormat lowercases a format, strips a leading dot and resolves aliases.
func NormalizeFormat(format string) string {
	format = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(format), "."))
	if canonical, ok := formatAliases[format]; ok {
		return canonical
	}
	return format
}

// GetFileCategory returns the category an input format belongs to, or "" if unsupported.
func GetFileCategory(format string) string {
	for name, cat := range categories {
		if contains(cat.inputs, format) {
			return name
		}
	}
	return ""
}

// CanConvert reports whether input can be converted to output.
func CanConvert(input, output string) bool {
	cat, ok := categories[GetFileCategory(input)]
	return ok && input != output && contains(cat.outputs, output)
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
