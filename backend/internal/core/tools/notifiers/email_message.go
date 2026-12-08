package notifiers

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"strings"
	"time"
	"unicode/utf8"
)

// emailMaxBody is the largest message Send accepts. A digest is far smaller; a larger one is a runaway.
const emailMaxBody = 256 << 10

// emailMaxSubject bounds the subject, in characters.
const emailMaxSubject = 100

// emailSubject is the subject line of a message: a fixed prefix and the first line of the text. Every control
// character is dropped, so a line break in the text cannot start a new header.
func emailSubject(message string) string {
	line := ""
	for _, l := range strings.Split(message, "\n") {
		if l = cleanHeaderValue(l); l != "" {
			line = l
			break
		}
	}
	line = strings.TrimLeft(line, "#*-> ")
	if utf8.RuneCountInString(line) > emailMaxSubject {
		line = string([]rune(line)[:emailMaxSubject]) + "…"
	}
	if line == "" {
		return "Notification"
	}
	return "Notification: " + line
}

// cleanHeaderValue removes control characters (CR and LF included) and trims the result. It is the only way a value
// reaches a header.
func cleanHeaderValue(s string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return -1
		}
		return r
	}, s))
}

// buildEmail is the whole message, ready for the SMTP DATA command. The addresses come from the owner's settings; the
// subject is built by emailSubject; the body is plain text, quoted-printable so no line passes SMTP's 998-character
// limit. There is no Cc, Bcc or Reply-To.
func buildEmail(from, to, message string, now time.Time) []byte {
	var b bytes.Buffer
	h := func(k, v string) { fmt.Fprintf(&b, "%s: %s\r\n", k, v) }
	h("Date", now.Format(time.RFC1123Z))
	h("From", cleanHeaderValue(from))
	h("To", cleanHeaderValue(to))
	h("Subject", mime.QEncoding.Encode("utf-8", emailSubject(message)))
	h("Message-ID", "<"+randomID()+"@"+domainOf(from)+">")
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	b.WriteString("\r\n")
	w := quotedprintable.NewWriter(&b)
	_, _ = w.Write([]byte(strings.ReplaceAll(message, "\r\n", "\n")))
	_ = w.Close()
	return b.Bytes()
}

func domainOf(addr string) string {
	if i := strings.LastIndex(addr, "@"); i >= 0 {
		return cleanHeaderValue(addr[i+1:])
	}
	return "localhost"
}

func randomID() string {
	var buf [12]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}
