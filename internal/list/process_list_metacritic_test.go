package list

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/autobrr/autobrr/internal/domain"
	"github.com/autobrr/autobrr/internal/list/provider/metacritic"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMetacriticProcessor_process(t *testing.T) {
	type fields struct {
		client *metacritic.Client
		list   *domain.List
	}
	type args struct {
		data *metacritic.ListResponse
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		want    *domain.FilterUpdate
		wantErr assert.ErrorAssertionFunc
	}{
		{
			name: "",
			fields: fields{
				list: &domain.List{
					MatchRelease: true,
				},
			},
			args: args{
				data: &metacritic.ListResponse{
					Title: "",
					Albums: []metacritic.Album{
						{
							Artist: "Dinosaur Jr.",
							Title:  "There Near",
						},

						{
							Artist: "Little Big Town",
							Title:  "It's A Dying Art",
						},
						{
							Artist: "Mike D 5D",
							Title:  "Thank You",
						},
						{
							Artist: "Pulp",
							Title:  "Live!",
						},
						{
							Artist: "Angus & Julia Stone",
							Title:  "Karaoke Bar",
						},
						{
							Artist: "Arab Strap",
							Title:  "Half-Told Tales",
						},
					},
				},
			},
			want: &domain.FilterUpdate{
				Artists:       new(""),
				Albums:        new(""),
				MatchReleases: new("*Angus?Julia?Stone*Karaoke?Bar*,*Arab?Strap*Half?Told?Tales*,*Dinosaur?Jr*There?Near*,*Little?Big?Town*It?s?A?Dying?Art*,*Little?Big?Town*Its?A?Dying?Art*,*Mike?D?5D*Thank?You*,*Pulp*Live*"),
			},
			wantErr: assert.NoError,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &MetacriticProcessor{
				client: tt.fields.client,
				list:   tt.fields.list,
			}
			got, err := p.process(tt.args.data)
			if !tt.wantErr(t, err, fmt.Sprintf("process(%v)", tt.args.data)) {
				return
			}
			assert.Equalf(t, tt.want, got, "process(%v)", tt.args.data)
		})
	}
}

func TestMetacriticShortAlbumNames(t *testing.T) {
	tests := []struct {
		name   string
		albums []metacritic.Album
		want   string
	}{
		{name: "short_title", albums: []metacritic.Album{{Artist: "Ed Sheeran", Title: "x"}}, want: "*Ed?Sheeran*x*"},
		{name: "short_artist", albums: []metacritic.Album{{Artist: "U", Title: "Album"}}, want: "*U*Album*"},
		{name: "short_title_among_others", albums: []metacritic.Album{{Artist: "Ed Sheeran", Title: "x"}, {Artist: "Foo", Title: "Bar"}}, want: "*Ed?Sheeran*x*,*Foo*Bar*"},
		{name: "symbol_only_title_skipped", albums: []metacritic.Album{{Artist: "Ed Sheeran", Title: "+"}, {Artist: "Foo", Title: "Bar"}}, want: "*Foo*Bar*"},
		{name: "wildcard_only_title_skipped", albums: []metacritic.Album{{Artist: "Artist", Title: "???"}, {Artist: "Foo", Title: "Bar"}}, want: "*Foo*Bar*"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := &MetacriticProcessor{}
			got, err := p.process(&metacritic.ListResponse{Albums: tt.albums})
			require.NoError(t, err)
			require.NotNil(t, got)
			require.NotNil(t, got.MatchReleases)
			assert.Equal(t, tt.want, *got.MatchReleases)
		})
	}
}

func TestMetacriticNoUsableAlbums(t *testing.T) {
	p := &MetacriticProcessor{}
	for _, album := range []metacritic.Album{
		{},
		{Artist: "Artist", Title: "\t"},
		{Artist: "Artist", Title: "???"},
		{Artist: ",", Title: "Album"},
		{Artist: "Ed Sheeran", Title: "+"},
		{Artist: "Ed Sheeran", Title: "+-="},
		{Artist: "!!!", Title: "Wallop"},
	} {
		got, err := p.process(&metacritic.ListResponse{Albums: []metacritic.Album{album}})
		require.NoError(t, err)
		assert.Nil(t, got)
	}
}

func TestMetacriticGameList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"games":[{"title":"King's Quest","releaseDate":"2026-01-02"},{"title":"Portal 2"},{"title":"Portal 2"}]}`)
	}))
	defer server.Close()

	p := NewMetacriticProcessor(zerolog.Nop(), &domain.List{URL: server.URL})
	got, err := p.Process(t.Context())
	require.NoError(t, err)
	assert.Equal(t, &domain.FilterUpdate{
		MatchReleases: new("*King?s?Quest*,*Kings?Quest*,*Portal?2*"),
	}, got)
}

func TestMetacriticEmptyGameList(t *testing.T) {
	p := &MetacriticProcessor{}
	for _, games := range [][]metacritic.Game{nil, {}, {{Title: " "}}, {{Title: "???"}}, {{Title: ","}}, {{Title: "(A)!"}}} {
		got, err := p.process(&metacritic.ListResponse{Games: games})
		require.NoError(t, err)
		assert.Nil(t, got)
	}
}

func TestMetacriticReleasePatterns(t *testing.T) {
	p := &MetacriticProcessor{}
	got, err := p.process(&metacritic.ListResponse{Games: []metacritic.Game{{Title: "(AB)!"}}})
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NotNil(t, got.MatchReleases)
	assert.Equal(t, "*AB*", *got.MatchReleases)

	filter := domain.Filter{MatchReleases: *got.MatchReleases}
	_, matched := filter.CheckFilter(&domain.Release{TorrentName: "Other.Title"})
	assert.False(t, matched)
}
