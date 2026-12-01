package mailer

import (
	"html"
	"strings"
)

// messageBody adds a common, email-client-friendly frame around the message
// fragment. Callers escape dynamic content when building HTML fragments.
func messageBody(subject, fragment, plain string) string {
	if fragment == "" || fragment == plain {
		fragment = "<p>" + strings.ReplaceAll(html.EscapeString(plain), "\n", "<br>") + "</p>"
	}
	return `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>` + html.EscapeString(subject) + `</title></head>
<body style="margin:0;background:#f4f6fa;color:#182338;font-family:Arial,Helvetica,sans-serif">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0"><tr><td align="center" style="padding:24px 12px">
<table role="presentation" cellpadding="0" cellspacing="0" width="100%" style="max-width:580px;background:white;border:1px solid #dde4ee;border-radius:12px;text-align:left">
<tr><td style="border-top:4px solid #0C68F6;padding:22px 24px;border-bottom:1px solid #dde4ee"><img src="https://cdn.snapyshops.com/logs/snapy.png" width="150" alt="Snapyshops" style="display:block;width:150px;height:auto"></td></tr>
<tr><td style="padding:20px 24px;font-size:15px;line-height:1.6">` + fragment + `</td></tr>
<tr><td style="padding:16px 24px;border-top:1px solid #dde4ee;font-size:13px;color:#515e73">Snapyshops &middot; <a href="https://snapyshops.com/help" style="color:#0C68F6">Help center</a><br>For help with this message, include the subject. Keep passwords and verification codes private.</td></tr>
</table></td></tr></table></body></html>`
}

// CodeBody presents single-use codes as selectable text, including with images disabled.
func CodeBody(title, instruction, code, lifetime string) string {
	return "<h1 style=\"font-size:22px;margin:0 0 12px\">" + html.EscapeString(title) + "</h1><p>" + html.EscapeString(instruction) +
		"</p><p style=\"font:700 30px monospace;letter-spacing:5px;padding:16px;background:#edf4ff;color:#12355a;border-radius:8px\">" + html.EscapeString(code) +
		"</p><p>This code expires in " + html.EscapeString(lifetime) + ". Enter it only on the screen where you started this request.</p><p>If you did not request this code, leave it unused. Never send it to anyone, including support.</p>"
}
