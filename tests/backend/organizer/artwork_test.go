package organizer

import (
	"testing"

	"joycurator/internal/model"
)

func TestSelectArtworkLanguageBeforeRating(t *testing.T) {
	candidates := []model.Artwork{
		{Kind: "poster", Path: "/english.jpg", Language: "en", Score: 10, Votes: 1000},
		{Kind: "poster", Path: "/neutral.jpg", Score: 9, Votes: 100},
		{Kind: "poster", Path: "/primary.png", Language: "zh", Score: 7, Votes: 5},
		{Kind: "poster", Path: "/localized.jpg", Language: "zh-CN", Score: 8, Votes: 1},
		{Kind: "fanart", Path: "/english-fanart.jpg", Language: "en", Score: 10},
		{Kind: "fanart", Path: "/neutral-fanart.png", Score: 1},
		{Kind: "clearlogo", Path: "/english-logo.jpg", Language: "en", Score: 4},
		{Kind: "clearlogo", Path: "/french.png", Language: "fr", Score: 10},
	}
	selected := selectArtwork(candidates, "zh-CN")
	for kind, path := range map[string]string{
		"poster": "/localized.jpg", "fanart": "/neutral-fanart.png", "clearlogo": "/english-logo.jpg",
	} {
		if selected[kind].Path != path {
			t.Errorf("%s: got %q, want %q", kind, selected[kind].Path, path)
		}
	}
}

func TestSelectArtworkStableWithinLanguage(t *testing.T) {
	candidates := []model.Artwork{
		{Kind: "poster", Path: "/z.jpg", Language: "zh", Score: 8, Votes: 10},
		{Kind: "poster", Path: "/a.jpg", Language: "zh", Score: 8, Votes: 10},
		{Kind: "poster", Path: "/votes.png", Language: "zh", Score: 8, Votes: 11},
		{Kind: "poster", Path: "/score.png", Language: "zh", Score: 9, Votes: 0},
		{Kind: "fanart", Path: "/z.png", Language: "zh", Score: 8, Votes: 10},
		{Kind: "fanart", Path: "/a.jpg", Language: "zh", Score: 8, Votes: 10},
		{Kind: "clearlogo", Path: "/bad.svg", Language: "zh", Score: 10},
		{Kind: "clearlogo", Path: "/unrelated.jpg", Language: "fr", Score: 9},
	}
	for _, order := range [][]model.Artwork{candidates, reverseArtwork(candidates)} {
		selected := selectArtwork(order, "zh-CN")
		if selected["poster"].Path != "/score.png" || selected["fanart"].Path != "/a.jpg" {
			t.Fatal("rating or path tie-break is unstable", selected)
		}
		if _, exists := selected["clearlogo"]; exists {
			t.Fatal("unsupported artwork selected", selected)
		}
	}
	candidates = candidates[:3]
	if selected := selectArtwork(candidates, "zh-CN"); selected["poster"].Path != "/votes.png" {
		t.Fatal("vote count did not break score tie", selected)
	}
}

func reverseArtwork(input []model.Artwork) []model.Artwork {
	output := append([]model.Artwork(nil), input...)
	for i, j := 0, len(output)-1; i < j; i, j = i+1, j-1 {
		output[i], output[j] = output[j], output[i]
	}
	return output
}

func TestPosterSelectionsApplyOnlyToPlannedTargets(t *testing.T) {
	choices := []PosterChoice{
		{ID: "show", Targets: []string{"/show/poster.jpg", "/existing/poster.jpg"}, Candidates: []model.Artwork{{Path: "/fr.png"}}},
		{ID: "season", Targets: []string{"/show/Season 01/poster.jpg"}, Candidates: []model.Artwork{{Path: "/season.jpeg"}}},
	}
	ops := []Work{
		{Operation: Operation{Target: "/show/poster.jpg", URL: "/default.jpg"}},
		{Operation: Operation{Target: "/show/Season 01/poster.jpg", URL: "/default.png", ConvertJPEG: true}},
		{Operation: Operation{Target: "/show/episode.jpg", URL: "/still.jpg"}},
	}
	err := applyPosterSelections(ops, choices, []PosterSelection{{ID: "show", Path: "/fr.png"}, {ID: "season", Path: "/season.jpeg"}})
	if err != nil || ops[0].URL != "/fr.png" || !ops[0].ConvertJPEG || ops[1].URL != "/season.jpeg" || ops[1].ConvertJPEG || ops[2].URL != "/still.jpg" {
		t.Fatal(ops, err)
	}
}

func TestPosterSelectionsRejectInvalidChoicesWithoutMutatingOps(t *testing.T) {
	choices := []PosterChoice{
		{ID: "show", Targets: []string{"poster.jpg"}, Candidates: []model.Artwork{{Path: "/valid.png"}}},
		{ID: "skipped", Skipped: true, Candidates: []model.Artwork{{Path: "/valid.png"}}},
	}
	for _, selections := range [][]PosterSelection{
		{{ID: "unknown", Path: "/valid.png"}},
		{{ID: "show", Path: "/unlisted.jpg"}},
		{{ID: "skipped", Path: "/valid.png"}},
		{{ID: "show", Path: "/valid.png"}, {ID: "show", Path: "/valid.png"}},
		{{ID: "show", Path: "/valid.png"}, {ID: "unknown", Path: "/valid.png"}},
	} {
		ops := []Work{{Operation: Operation{Target: "poster.jpg", URL: "/default.jpg"}}}
		if err := applyPosterSelections(ops, choices, selections); err == nil || ops[0].URL != "/default.jpg" {
			t.Fatal("invalid selection changed operations", selections, ops, err)
		}
	}
}
