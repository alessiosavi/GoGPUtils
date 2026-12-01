package structdata

import (
	"bytes"
	"iter"

	"golang.org/x/net/html"
)

const (
	mimeMarker = "ld+json"
	mimeType   = "application/" + mimeMarker
)

// hasMIMEMarker skips HTML tokenization on pages without the literal MIME
// marker. Searching for the plus first avoids lowercasing or copying the page.
func hasMIMEMarker(body []byte) bool {
	for len(body) >= len(mimeMarker) {
		plus := bytes.IndexByte(body, '+')
		if plus < 0 {
			break
		}
		if plus >= 2 && len(body)-plus >= 5 && bytes.EqualFold(body[plus-2:plus+5], []byte(mimeMarker)) {
			return true
		}
		body = body[plus+1:]
	}
	return false
}

// scriptBlocks yields matching scripts in document order. The boolean
// indicates whether there was a complete closing tag.
func scriptBlocks(body []byte) iter.Seq2[[]byte, bool] {
	return func(yield func([]byte, bool) bool) {
		tokenizer := html.NewTokenizer(bytes.NewReader(body))
		offset, scriptStart, foreignDepth := 0, -1, 0
		for {
			token := tokenizer.Next()
			tokenStart := offset
			offset += len(tokenizer.Raw())
			switch token {
			case html.ErrorToken:
				if scriptStart >= 0 {
					yield(nil, false)
				}
				return
			case html.StartTagToken, html.SelfClosingTagToken:
				name, hasAttrs := tokenizer.TagName()
				if foreignDepth > 0 {
					if breaksOutOfForeignContent(string(name), tokenizer, hasAttrs) {
						foreignDepth = 0
						tokenizer.AllowCDATA(false)
					} else {
						// Foreign scripts and styles can contain CDATA with literal end tags.
						tokenizer.NextIsNotRawText()
					}
				}
				switch string(name) {
				case "svg", "math":
					if token == html.StartTagToken {
						foreignDepth++
						tokenizer.AllowCDATA(true)
					}
				case "script":
					// A tag inside a foreign payload must leave its starting offset intact.
					if scriptStart >= 0 || (token == html.SelfClosingTagToken && foreignDepth > 0) {
						continue
					}
					if hasJSONLDType(tokenizer, hasAttrs) {
						scriptStart = offset
					}
				}
			case html.EndTagToken:
				name, _ := tokenizer.TagName()
				switch string(name) {
				case "svg", "math":
					if foreignDepth > 0 {
						foreignDepth--
						tokenizer.AllowCDATA(foreignDepth > 0)
					}
				case "script":
					if scriptStart >= 0 {
						// Tokenizer.Text can normalize CRLF and replace NUL.
						// Use offsets into the original input instead.
						if !yield(body[scriptStart:tokenStart], true) {
							return
						}
						scriptStart = -1
					}
				}
			}
		}
	}
}

// breaksOutOfForeignContent follows the HTML spec's start-tag list.
// https://html.spec.whatwg.org/multipage/parsing.html#parsing-main-inforeign
func breaksOutOfForeignContent(name string, tokenizer *html.Tokenizer, more bool) bool {
	switch name {
	case "b", "big", "blockquote", "body", "br", "center", "code", "dd", "div", "dl", "dt",
		"em", "embed", "h1", "h2", "h3", "h4", "h5", "h6", "head", "hr", "i", "img", "li",
		"listing", "menu", "meta", "nobr", "ol", "p", "pre", "ruby", "s", "small", "span",
		"strong", "strike", "sub", "sup", "table", "tt", "u", "ul", "var":
		return true
	case "font":
		for more {
			var attr []byte
			attr, _, more = tokenizer.TagAttr()
			switch string(attr) {
			case "color", "face", "size":
				return true
			}
		}
	}
	return false
}

func hasJSONLDType(tokenizer *html.Tokenizer, more bool) bool {
	for more {
		var name, value []byte
		name, value, more = tokenizer.TagAttr()
		if string(name) == "type" {
			mediaType, _, _ := bytes.Cut(value, []byte(";"))
			mediaType = bytes.Trim(mediaType, " \t\r\n\f")
			// MIME type names use ASCII folding. The byte-length check
			// excludes multibyte runes that EqualFold equates to ASCII.
			return len(mediaType) == len(mimeType) && bytes.EqualFold(mediaType, []byte(mimeType))
		}
	}
	return false
}

func unwrapScript(payload []byte) []byte {
	payload = trimBOM(payload)
	for _, wrapper := range [...]struct{ open, close string }{
		{"<!--", "-->"},
		{"<![CDATA[", "]]>"},
	} {
		if inner, ok := bytes.CutPrefix(payload, []byte(wrapper.open)); ok {
			if inner, ok = bytes.CutSuffix(inner, []byte(wrapper.close)); ok {
				return trimBOM(inner)
			}
		}
	}
	return payload
}

func trimBOM(payload []byte) []byte {
	return trimJSONSpace(bytes.TrimPrefix(trimJSONSpace(payload), []byte("\uFEFF")))
}

func trimJSONSpace(payload []byte) []byte {
	return bytes.Trim(payload, " \t\r\n")
}
