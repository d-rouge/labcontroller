// Package journal holds the notes that users keep about their trading.
package journal

import (
	"errors"
	"slices"
	"strings"
	"time"
)

// ErrInvalidDay reports a day outside the years the journal accepts, usually a mistyped year.
var ErrInvalidDay = errors.New("journal day out of range")

const minYear, maxYear = 2000, 2099

// Entry is a saved note. Day is a calendar date and carries no time zone.
type Entry struct {
	ID, OwnerID          string
	Revision             int64
	Content              Content
	BotName              string
	CreatedAt, UpdatedAt time.Time
}

// Content holds the fields the owner can change. BotID is empty for a general note.
type Content struct {
	Day         time.Time
	Title, Text string
	Tags        []string
	BotID       string
}

// Summary is a note in a list. It carries the first characters of the text.
type Summary struct {
	ID             string
	Day            time.Time
	Title, Excerpt string
	Tags           []string
	BotID, BotName string
}

// Filter narrows a list. Zero values do not filter.
type Filter struct {
	Text, Tag, BotID string
	From, To         *time.Time
}

// Normalize checks the day and returns a copy whose tags are lowercase and unique, in their original order.
func (c Content) Normalize() (Content, error) {
	if c.Day.Year() < minYear || c.Day.Year() > maxYear {
		return Content{}, ErrInvalidDay
	}
	tags := make([]string, 0, len(c.Tags))
	for _, tag := range c.Tags {
		if tag = NormalizeTag(tag); !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	c.Tags = tags
	return c, nil
}

// NormalizeTag returns the stored form of a tag.
func NormalizeTag(tag string) string { return strings.ToLower(tag) }
