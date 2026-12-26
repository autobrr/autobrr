package domain

import (
	"fmt"
	"html"
	"maps"
	"regexp"
	"strconv"
	"strings"

	"github.com/autobrr/rls"
)

type IRCParser interface {
	Parse(rls *Release, vars map[string]string) error
}

var DefaultIRCParser IRCParser = IRCParserDefault{}

type IRCParserDefault struct{}

func (p IRCParserDefault) Parse(rls *Release, _ map[string]string) error {
	// parse fields
	// run before ParseMatch to not potentially use a reconstructed TorrentName
	rls.ParseString(rls.TorrentName)

	return nil
}

type IRCParserGazelleGames struct{}

var ggnIOSRegex = regexp.MustCompile(`^(?P<releaseName>.+?)\s*-\s*Version\s+(?P<version>[a-z0-9.-]+)(?:\s+in\s+(?P<title>.+))?$`)
var ggnSwitchWindowsRegex = regexp.MustCompile(`^(?P<releaseName>.+?)(?:\s*-\s*(?P<update>Update))?(?:\s*-\s*(?P<version>Version\s.+))?\s+in\s+(?P<title>.+)$`)
var ggnWindowsFallback = regexp.MustCompile(`^(?P<releaseName>.+?)(?:\s*-\s*(?P<version>Version\s.+))?$`)

func (p IRCParserGazelleGames) Parse(rls *Release, vars map[string]string) error {
	torrentName, ok := vars["releaseName"]
	if !ok {
		return fmt.Errorf("ggn irc parser: releaseName is missing from vars")
	}

	category := vars["category"]

	releaseName := ""
	title := ""

	switch category {
	case "OST":
		// OST does not have the Title in Group naming convention
		releaseName = torrentName
		break
	case "Switch", "Windows":
		groups := GetNamedGroups(ggnSwitchWindowsRegex, torrentName)
		if len(groups) > 0 {
			releaseName = groups["releaseName"]
			title = groups["title"]
			break
		}

		fallbackGroups := GetNamedGroups(ggnWindowsFallback, torrentName)
		if fallbackGroups == nil {
			return fmt.Errorf("failed to parse Switch/Windows torrentName: %s", torrentName)
		}
		releaseName = fallbackGroups["releaseName"]
		if releaseName != "" {
			title = releaseName
		}
		break
	case "iOS":
		groups := GetNamedGroups(ggnIOSRegex, torrentName)
		if groups == nil {
			return fmt.Errorf("failed to parse iOS torrentName: %s", torrentName)
		}
		releaseName = groups["releaseName"]
		title = groups["title"]
		break

	default:
		releaseName, title = splitInMiddle(torrentName, " in ")

		if releaseName == "" && title != "" {
			releaseName = torrentName
		}
	}

	rls.ParseString(releaseName)

	if title != "" {
		rls.Title = title
	}

	return nil
}

type IRCParserOrpheus struct{}

func (p IRCParserOrpheus) replaceSeparator(s string) string {
	return strings.ReplaceAll(s, "–", "-")
}

var logScoreTag = regexp.MustCompile(`^\d{1,2}$|^100$`)

func (p IRCParserOrpheus) Parse(rls *Release, vars map[string]string) error {
	// OPS uses en-dashes as separators, which causes autobrr/rls to not parse the torrentName properly,
	// we replace the en-dashes with hyphens here
	//torrentName := p.replaceSeparator(vars["releaseName"])
	title := p.replaceSeparator(vars["title"])

	year := vars["year"]
	releaseTagsString := vars["releaseTags"]

	splittedTags := strings.Split(releaseTagsString, "/")

	// The log score is announced as a bare number after "Log" (Log/100), and
	// trailing tags such as Freeleech can follow it. LogScore only matches with a percent sign.
	for i := 1; i < len(splittedTags); i++ {
		if strings.EqualFold(splittedTags[i-1], "Log") && logScoreTag.MatchString(splittedTags[i]) {
			splittedTags[i] += "%"
		}
	}

	// Join tags back into a string
	releaseTagsString = strings.Join(splittedTags, " ")

	//cleanTags := strings.ReplaceAll(releaseTagsString, "/", " ")
	cleanTags := CleanReleaseTags(releaseTagsString)

	tags := ParseReleaseTagString(cleanTags)
	rls.ReleaseTags = cleanTags

	audio := []string{}
	if tags.Source != "" {
		audio = append(audio, tags.Source)
	}
	if tags.AudioFormat != "" {
		audio = append(audio, tags.AudioFormat)
	}
	if tags.AudioBitrate != "" {
		audio = append(audio, tags.AudioBitrate)
	}
	rls.Bitrate = tags.AudioBitrate
	rls.AudioFormat = tags.AudioFormat

	// set log score even if it's not announced today
	rls.HasLog = tags.HasLog
	rls.LogScore = tags.LogScore
	rls.HasCue = tags.HasCue

	// Construct new release name so we have full control. We remove category such as EP/Single/Album because EP is being mis-parsed.
	releaseName := fmt.Sprintf("%s [%s] (%s)", title, year, strings.Join(audio, " "))

	rls.ParseString(releaseName)

	// use parsed values from raw rls.Release struct
	raw := rls.Raw(releaseName)
	rls.Artists = raw.Artist
	rls.Title = raw.Title

	return nil
}

// IRCParserCrumbs handles the Video category while retaining Orpheus music parsing.
type IRCParserCrumbs struct{}

func (p IRCParserCrumbs) Parse(release *Release, vars map[string]string) error {
	category := vars["category"]
	if category != "Video" && !strings.HasPrefix(category, "Video: ") {
		return (IRCParserOrpheus{}).Parse(release, vars)
	}

	// Video announces have explicit source/resolution/codec/container fields.
	// Don't infer technical tags from a concert or documentary's display title.
	release.Type = rls.Movie
	release.Category = category
	release.Title = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(html.UnescapeString(vars["title"])), "– "))
	release.TorrentName = html.UnescapeString(vars["releaseName"])
	release.Year, _ = strconv.Atoi(vars["year"])
	release.ReleaseTags = CleanReleaseTags(vars["releaseTags"])

	// Older announces included display aliases with slashes inside the fields.
	metadata := strings.NewReplacer("2160p / 4K", "2160p", "H.264 / AVC", "H.264", "H.265 / HEVC", "H.265", "Video8 / Hi8", "Video8-Hi8").Replace(vars["releaseTags"])
	tags := strings.Split(metadata, "/")
	if len(tags) >= 4 {
		switch source := tags[0]; source {
		case "Blu-ray", "BluRay":
			release.Source = "BluRay"
		case "VHS", "S-VHS", "DVD", "WEB", "TV", "LaserDisc", "Video8-Hi8", "MiniDV", "Camera recording":
			release.Source = source
		}
		// Match the existing Autobrr resolution filter buckets for interlaced video.
		switch resolution := tags[1]; resolution {
		case "1080i", "576i", "480i":
			release.Resolution = strings.TrimSuffix(resolution, "i") + "p"
		case "2160p", "1440p", "1080p", "720p", "576p", "480p":
			release.Resolution = resolution
		}
		switch codec := tags[2]; codec {
		case "DV", "DV-Video":
			release.Codec = []string{"DV-Video"}
		case "H.264", "H.265", "AV1", "VP9", "MPEG-2", "MPEG-4 Part 2", "FFV1":
			release.Codec = []string{codec}
		}
		// Autobrr exposes a single container field; leave mixed containers in the raw tags.
		if container := tags[3]; container != "Unknown" && !strings.Contains(container, ",") {
			release.Container = strings.ToLower(container)
		}
		tags = tags[4:]
	}
	for _, tag := range tags {
		switch tag {
		case "TrueHD", "DD", "DDP", "DTS-HD.MA", "DTS", "DTS-X", "LPCM", "AAC", "FLAC", "MP3", "Opus", "Atmos":
			if tag == "Opus" {
				tag = "OPUS"
			}
			release.Audio = append(release.Audio, tag)
		case "HDR10", "HDR10+", "DV":
			release.HDR = append(release.HDR, tag)
		case "Remux":
			release.Other = append(release.Other, "REMUX")
			release.MediaProcessing = "REMUX"
		case "Scene":
			release.Origin = "Scene"
		case "Freeleech":
			release.Freeleech = true
			if release.FreeleechPercent == 0 {
				release.FreeleechPercent = 100
			}
			release.Bonus = append(release.Bonus, "Freeleech")
		}
	}
	if len(release.Audio) > 0 {
		release.AudioFormat = release.Audio[0]
	}
	release.NormalizedHash = release.Hash()
	return nil
}

// IRCParserRedacted parser for Redacted announces
type IRCParserRedacted struct{}

func (p IRCParserRedacted) Parse(rls *Release, vars map[string]string) error {
	title := vars["title"]
	year := vars["year"]
	releaseTagsString := vars["releaseTags"]

	cleanTags := CleanReleaseTags(releaseTagsString)

	tags := ParseReleaseTagString(cleanTags)

	audio := []string{}
	if tags.Source != "" {
		audio = append(audio, tags.Source)
	}
	if tags.AudioFormat != "" {
		audio = append(audio, tags.AudioFormat)
	}
	if tags.AudioBitrate != "" {
		audio = append(audio, tags.AudioBitrate)
	}
	rls.Bitrate = tags.AudioBitrate
	rls.AudioFormat = tags.AudioFormat

	// set log score
	rls.HasLog = tags.HasLog
	rls.LogScore = tags.LogScore
	rls.HasCue = tags.HasCue

	// Construct new release name so we have full control. We remove category such as EP/Single/Album because EP is being mis-parsed.
	name := fmt.Sprintf("%s [%s] (%s)", title, year, strings.Join(audio, " "))

	rls.ParseString(name)

	// use parsed values from raw rls.Release struct
	raw := rls.Raw(name)
	rls.Artists = raw.Artist
	rls.Title = raw.Title

	return nil
}

// mergeVars merge maps
func mergeVars(data ...map[string]string) map[string]string {
	tmpVars := map[string]string{}

	for _, vars := range data {
		// copy vars to new tmp map
		maps.Copy(tmpVars, vars)
	}
	return tmpVars
}

// splitInMiddle utility for GGn that tries to split the announced release name
// torrent name consists of "This.Game-GRP in This Game Group" but titles can include "in"
// this function tries to split in the correct place
func splitInMiddle(s, sep string) (string, string) {
	if s == "" {
		return "", ""
	}
	parts := strings.Split(s, sep)
	if len(parts) == 1 {
		return s, ""
	}
	l := len(parts)
	midPoint := l / 2
	return strings.Join(parts[:midPoint], sep), strings.Join(parts[midPoint:], sep)
}

func GetAllNamedGroups(re *regexp.Regexp, text string) []map[string]string {
	allMatches := re.FindAllStringSubmatch(text, -1)
	if allMatches == nil {
		return nil
	}

	names := re.SubexpNames()
	var results []map[string]string

	for _, matches := range allMatches {
		result := make(map[string]string)
		for i, match := range matches {
			if i > 0 && names[i] != "" {
				result[names[i]] = match
			}
		}
		results = append(results, result)
	}

	return results
}

// GetNamedGroups extracts named capture groups into a map
func GetNamedGroups(re *regexp.Regexp, text string) map[string]string {
	matches := re.FindStringSubmatch(text)
	if matches == nil {
		return nil
	}

	result := make(map[string]string)
	names := re.SubexpNames()

	for i, match := range matches {
		if i > 0 && names[i] != "" {
			result[names[i]] = match
		}
	}

	return result
}
