package app

import (
	"html"
	"html/template"
	"net/url"
	"regexp"
	"strings"
)

var bodyLinkPattern = regexp.MustCompile(`\[([^\]\n]+)\]\((https?://[^\s<>)]*)\)|https?://[^\s<>"]+`)

func bodyLinks(text string) template.HTML {
	var output strings.Builder
	end := 0
	for _, match := range bodyLinkPattern.FindAllStringSubmatchIndex(text, -1) {
		output.WriteString(html.EscapeString(text[end:match[0]]))
		raw := text[match[0]:match[1]]
		label, address, suffix := raw, raw, ""
		if match[2] >= 0 {
			label, address = text[match[2]:match[3]], text[match[4]:match[5]]
		} else {
			address = strings.TrimRight(raw, ".,;!?)]")
			label, suffix = address, raw[len(address):]
		}
		target, err := url.Parse(address)
		if err != nil || target.Hostname() == "" || target.User != nil || (target.Scheme != "https" && target.Scheme != "http") {
			output.WriteString(html.EscapeString(raw))
		} else {
			output.WriteString(`<a class="body-link" href="` + html.EscapeString(address) + `">` +
				html.EscapeString(label) + "</a>" + html.EscapeString(suffix))
		}
		end = match[1]
	}
	output.WriteString(html.EscapeString(text[end:]))
	return template.HTML(output.String())
}
