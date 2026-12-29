package discord

import "testing"

func TestNotificationSummarizesEmbedAndFields(t *testing.T) {
	p := Payload{
		Username: "bot",
		Embeds: []Embed{{
			Author:      &EmbedAuthor{Name: "ops"},
			Title:       "Alert",
			Description: "disk full",
			Fields:      []EmbedField{{Name: "host", Value: "srv1"}},
		}},
	}
	title, body := p.Notification("fallback")
	if title != "bot" {
		t.Fatalf("title = %q", title)
	}
	if body != "ops\nAlert\ndisk full" {
		t.Fatalf("body = %q", body)
	}

	p.Embeds[0].Author = nil
	p.Embeds[0].Title = ""
	p.Embeds[0].Description = ""
	_, body = p.Notification("fallback")
	if body != "host: srv1" {
		t.Fatalf("fields body = %q", body)
	}

	_, body = (Payload{Attachments: []Attachment{{Filename: "pixel.png"}}}).Notification("fallback")
	if body != "Image attachment: pixel.png" {
		t.Fatalf("attachment body = %q", body)
	}
}

func TestNotificationFallsBackWhenEmpty(t *testing.T) {
	title, body := (Payload{}).Notification("noticord")
	if title != "noticord" || body != EmptyNotificationBody {
		t.Fatalf("title/body = %q/%q", title, body)
	}
}
