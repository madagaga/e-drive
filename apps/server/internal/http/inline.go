package http

import (
	"path"
	"strings"

	"e-drive/internal/domain"
)

// inlineTypes are the only files that may be shown inside the browser when "inline=1" is asked for, with
// the Content-Type they are served as (never guessed from the content). Everything else is sent as an
// attachment: HTML, SVG, XML-based images and scripts from the application's own origin would run or
// render with the origin's privileges.
//
// Text formats, markup included (html, xml), are deliberately served as text/plain: the browser shows
// the source and never interprets it.
var inlineTypes = map[string]string{
	".pdf": "application/pdf",
	// Pictures the browsers decode themselves (SVG is not among them).
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif",
	".webp": "image/webp", ".avif": "image/avif", ".bmp": "image/bmp",
	// Audio, played by the native player of the browser.
	".mp3": "audio/mpeg", ".flac": "audio/flac", ".wav": "audio/wav", ".ogg": "audio/ogg", ".oga": "audio/ogg",
	".opus": "audio/ogg", ".m4a": "audio/mp4", ".aac": "audio/aac",
	// Video.
	".mp4": "video/mp4", ".m4v": "video/mp4", ".webm": "video/webm", ".mov": "video/quicktime",
	".mkv": "video/x-matroska", ".avi": "video/x-msvideo", ".3gp": "video/3gpp",
}

const textPlain = "text/plain; charset=utf-8"

func init() {
	for _, e := range domain.TextExtensions() {
		if domain.IsPlainTextExt(e) {
			inlineTypes[e] = textPlain
		}
	}
}

// inlineContentType returns the Content-Type to serve a file inline with, and false when the file must
// be downloaded instead.
func inlineContentType(name string) (string, bool) {
	t, ok := inlineTypes[strings.ToLower(path.Ext(name))]
	return t, ok
}

// pdfCSP replaces the application's policy on an inline PDF: the response is the document itself, not
// an HTML page, so only framing is restricted (a strict default-src/object-src policy can stop the PDF
// viewer of some browsers from loading).
const pdfCSP = "frame-ancestors 'none'; base-uri 'none'"
