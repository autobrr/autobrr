package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIRCParserGazelleGames_Parse(t *testing.T) {
	t.Parallel()
	type args struct {
		rls  *Release
		vars map[string]string
	}
	type want struct {
		title   string
		release string
	}
	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Trouble.in.Paradise-GROUP in Trouble in Paradise",
				},
			},
			want: want{
				title:   "Trouble in Paradise",
				release: "Trouble.in.Paradise-GROUP",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "F.I.L.F. Game Walkthrough v.0.18 in F.I.L.F.",
				},
			},
			want: want{
				title:   "F.I.L.F.",
				release: "F.I.L.F. Game Walkthrough v.0.18",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Ni no Kuni: Dominion of the Dark Djinn in Ni no Kuni: Dominion of the Dark Djinn",
				},
			},
			want: want{
				title:   "Ni no Kuni: Dominion of the Dark Djinn",
				release: "Ni no Kuni: Dominion of the Dark Djinn",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Year 2 Remastered by Insaneintherainmusic",
					"category":    "OST",
				},
			},
			want: want{
				title:   "Year 2 Remastered by Insaneintherainmusic",
				release: "Year 2 Remastered by Insaneintherainmusic",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Lanota - Version 2.23.1 in Lanota",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "Lanota",
				release: "Lanota",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "After Inc. - Version 1.7.1",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "After Inc",
				release: "After Inc.",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Through the Ages - Version 2.19.1128",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "Through the Ages",
				release: "Through the Ages",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Through the Ages - Version 2.19.1128 in Through the Ages",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "Through the Ages",
				release: "Through the Ages",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Asphalt 8: Airborne+ - Version 2.6.0b in Asphalt 8: Airborne",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "Asphalt 8: Airborne",
				release: "Asphalt 8: Airborne+",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Through the Ages - Version 2025-10-12 in Group",
					"category":    "iOS",
				},
			},
			want: want{
				title:   "Group",
				release: "Through the Ages",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Korean_Drone_Flying_Tour_Han_River_NSW-SUXXORS in Korean Drone Flying Tour Han River",
					"category":    "Switch",
				},
			},
			want: want{
				title:   "Korean Drone Flying Tour Han River",
				release: "Korean_Drone_Flying_Tour_Han_River_NSW-SUXXORS",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Carmen_Sandiego_Update_v1.4.0_NSW-VENOM - Update - Version 1.4.0 in Carmen Sandiego",
					"category":    "Switch",
				},
			},
			want: want{
				title:   "Carmen Sandiego",
				release: "Carmen_Sandiego_Update_v1.4.0_NSW-VENOM",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Colin McRae Rally 3 - Version 1.1 in Colin McRae Rally 3",
					"category":    "Windows",
				},
			},
			want: want{
				title:   "Colin McRae Rally 3",
				release: "Colin McRae Rally 3",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Soulstone Survivors - Version 1.1.5 (83772) in Soulstone Survivors",
					"category":    "Windows",
				},
			},
			want: want{
				title:   "Soulstone Survivors",
				release: "Soulstone Survivors",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Digger: Galactic Treasures - Version 1.07",
					"category":    "Windows",
				},
			},
			want: want{
				title:   "Digger: Galactic Treasures",
				release: "Digger: Galactic Treasures",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "GazelleGames", "ggn", "GazelleGames"}),
				vars: map[string]string{
					"releaseName": "Bee.Simulator.The.Hive-RUNE - Version Unknown in Bee Simulator: The Hive",
					"category":    "Windows",
				},
			},
			want: want{
				title:   "Bee Simulator: The Hive",
				release: "Bee.Simulator.The.Hive-RUNE",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := IRCParserGazelleGames{}
			p.Parse(tt.args.rls, tt.args.vars)
			assert.Equal(t, tt.want.release, tt.args.rls.TorrentName)
			assert.Equal(t, tt.want.title, tt.args.rls.Title)
		})
	}
}

func TestIRCParserOrpheus_Parse(t *testing.T) {
	t.Parallel()
	type args struct {
		rls  *Release
		vars map[string]string
	}
	type want struct {
		title   string
		release string
	}
	tests := []struct {
		name string
		args args
		want want
	}{
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "Orpheus", "ops", "Orpheus"}),
				vars: map[string]string{
					"releaseName": "Busta Rhymes – BEACH BALL (feat. BIA) – [2023] [Single] WEB/FLAC/24bit Lossless",
					"title":       "Busta Rhymes – BEACH BALL (feat. BIA)",
					"year":        "2023",
					"releaseTags": "WEB/FLAC/24bit Lossless",
				},
			},
			want: want{
				title:   "BEACH BALL",
				release: "Busta Rhymes - BEACH BALL (feat. BIA) [2023] (WEB FLAC 24BIT Lossless)",
			},
		},
		{
			name: "",
			args: args{
				rls: NewRelease(IndexerMinimal{0, "Orpheus", "ops", "Orpheus"}),
				vars: map[string]string{
					"releaseName": "Busta Rhymes – BEACH BALL (feat. BIA) – [2023] [Single] CD/FLAC/Lossless",
					"title":       "Busta Rhymes – BEACH BALL (feat. BIA)",
					"year":        "2023",
					"releaseTags": "CD/FLAC/Lossless",
				},
			},
			want: want{
				title:   "BEACH BALL",
				release: "Busta Rhymes - BEACH BALL (feat. BIA) [2023] (CD FLAC Lossless)",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := IRCParserOrpheus{}
			p.Parse(tt.args.rls, tt.args.vars)
			assert.Equal(t, tt.want.release, tt.args.rls.TorrentName)
			assert.Equal(t, tt.want.title, tt.args.rls.Title)
		})
	}
}

func TestAnnounceParserFor_Crumbs(t *testing.T) {
	t.Parallel()

	rls := NewRelease(IndexerMinimal{0, "Crumbs", "crumbs", "Crumbs"})
	rls.TorrentName = "B'avarija – Mylėk Mane – [2000] [Album] CD/FLAC/Lossless/Cue/Log/100"

	err := announceParserFor("crumbs").Parse(rls, map[string]string{
		"releaseName": "B'avarija – Mylėk Mane – [2000] [Album] CD/FLAC/Lossless/Cue/Log/100",
		"title":       "B'avarija – Mylėk Mane",
		"year":        "2000",
		"releaseTags": "CD/FLAC/Lossless/Cue/Log/100",
	})
	assert.NoError(t, err)

	assert.True(t, rls.HasLog)
	assert.Equal(t, 100, rls.LogScore)
	assert.True(t, rls.HasCue)
	assert.Equal(t, "Mylėk Mane", rls.Title)
	assert.Equal(t, "B'avarija", rls.Artists)
}

func TestAnnounceParserFor_Crumbs_TrailingTagAfterLogScore(t *testing.T) {
	t.Parallel()

	rls := NewRelease(IndexerMinimal{0, "Crumbs", "crumbs", "Crumbs"})
	rls.TorrentName = "Various Artists – Half Girlfriend – [2017] [Soundtrack] CD/FLAC/Lossless/Cue/Log/100/Freeleech"

	err := announceParserFor("crumbs").Parse(rls, map[string]string{
		"releaseName": "Various Artists – Half Girlfriend – [2017] [Soundtrack] CD/FLAC/Lossless/Cue/Log/100/Freeleech",
		"title":       "Various Artists – Half Girlfriend",
		"year":        "2017",
		"releaseTags": "CD/FLAC/Lossless/Cue/Log/100/Freeleech",
	})
	assert.NoError(t, err)

	assert.True(t, rls.HasLog)
	assert.Equal(t, 100, rls.LogScore)
	assert.True(t, rls.HasCue)
}

func Test_splitInMiddle(t *testing.T) {
	type args struct {
		s   string
		sep string
	}
	tests := []struct {
		name  string
		args  args
		want  string
		want1 string
	}{
		{name: "", args: args{s: "Trouble.in.Paradise-GROUP in Trouble in Paradise", sep: " in "}, want: "Trouble.in.Paradise-GROUP", want1: "Trouble in Paradise"},
		{name: "", args: args{s: "Trouble.in.Paradise-GROUP", sep: " in "}, want: "Trouble.in.Paradise-GROUP", want1: ""},
		{name: "", args: args{s: "Best.Game.Ever-GROUP in Best Game Ever", sep: " in "}, want: "Best.Game.Ever-GROUP", want1: "Best Game Ever"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, got1 := splitInMiddle(tt.args.s, tt.args.sep)
			assert.Equalf(t, tt.want, got, "splitInMiddle(%v, %v)", tt.args.s, tt.args.sep)
			assert.Equalf(t, tt.want1, got1, "splitInMiddle(%v, %v)", tt.args.s, tt.args.sep)
		})
	}
}

func TestAnnounceParserFor_CrumbsVideo(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name, category, tags, source, resolution, codec, container string
		audio, hdr                                                 []string
		freeleech                                                  bool
	}{
		{"live", "Video: Live Performance", "BluRay/2160p/H.265/MKV/TrueHD/DD/HDR10/Atmos/Freeleech", "BluRay", "2160p", "H.265", "mkv", []string{"TrueHD", "DD", "Atmos"}, []string{"HDR10"}, true},
		{"documentary", "Video: Documentary", "WEB/1080p/H.264/MKV/DDP/Atmos", "WEB", "1080p", "H.264", "mkv", []string{"DDP", "Atmos"}, nil, false},
		{"legacy aliases", "Video: Live Performance", "Blu-ray/2160p / 4K/H.265 / HEVC/MKV/Freeleech", "BluRay", "2160p", "H.265", "mkv", nil, nil, true},
		{"interlaced DV codec", "Video: Live Performance", "Video8-Hi8/576i/DV-Video/AVI/DV/HDR10+", "Video8-Hi8", "576p", "DV-Video", "avi", nil, []string{"DV", "HDR10+"}, false},
		{"AV1 mixed containers", "Video: Documentary", "WEB/1440p/AV1/MKV, MP4", "WEB", "1440p", "AV1", "", nil, nil, false},
		{"unknown", "Video", "Unknown/Other/Other/Unknown/Freeleech", "", "", "", "", nil, nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			release := NewRelease(IndexerMinimal{0, "Crumbs", "crumbs", "Crumbs"})
			vars := map[string]string{"title": "Synthetic Documentary 4K", "releaseName": "Synthetic Documentary 4K – [2020] [" + tt.category + "] " + tt.tags, "year": "2020", "category": tt.category, "releaseTags": tt.tags}
			assert.NoError(t, announceParserFor("crumbs").Parse(release, vars))
			assert.True(t, release.IsTypeVideo())
			assert.Equal(t, vars["title"], release.Title)
			assert.Equal(t, vars["releaseName"], release.TorrentName)
			assert.Equal(t, 2020, release.Year)
			assert.Equal(t, tt.category, release.Category)
			assert.Equal(t, tt.source, release.Source)
			assert.Equal(t, tt.resolution, release.Resolution)
			if tt.codec == "" {
				assert.Empty(t, release.Codec)
			} else {
				assert.Equal(t, []string{tt.codec}, release.Codec)
			}
			assert.Equal(t, tt.container, release.Container)
			assert.Equal(t, tt.audio, release.Audio)
			assert.Equal(t, tt.hdr, release.HDR)
			assert.Equal(t, tt.freeleech, release.Freeleech)
			if tt.freeleech {
				assert.Equal(t, 100, release.FreeleechPercent)
			} else {
				assert.Zero(t, release.FreeleechPercent)
			}
			assert.False(t, release.HasLog)
			assert.False(t, release.HasCue)
		})
	}
}
