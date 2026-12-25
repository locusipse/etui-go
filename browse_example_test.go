package etui_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	etui "github.com/locusipse/etui-go"
)

// fruit is one view with a branch. A real source reads what it shows.
type fruit struct{}

func (fruit) Index(context.Context) (etui.Index, error) {
	return etui.Index{Views: []etui.View{{ID: "fruit", Title: "Fruit"}}}, nil
}

func (fruit) Items(_ context.Context, _, parent string) ([]etui.Item, error) {
	if parent == "citrus" {
		return []etui.Item{{ID: "lemon", Title: "lemon"}}, nil
	}
	return []etui.Item{
		{ID: "apple", Title: "apple", Status: "ripe", Tone: etui.Good, Actions: []etui.Action{{
			Key: "e", Label: "eat", Confirm: "Eat the apple. There is no other.",
			Run: func(context.Context) (string, error) { return "eaten", nil },
		}}},
		{ID: "citrus", Title: "citrus", Branch: true},
	}, nil
}

func (fruit) Detail(_ context.Context, _, id string) (string, error) {
	return "All about " + id + ".", nil
}

// Show a source on the browser screen, and print plain lines where there is no
// terminal. In a terminal, with In and Out left unset, the same call draws the
// screen.
func ExampleBrowse() {
	ctx := context.Background()
	var src fruit
	err := etui.Browse(ctx, src, etui.BrowseOptions{
		Title: "Larder",
		In:    strings.NewReader(""), // not a terminal
		Out:   os.Stdout,
	})
	if errors.Is(err, etui.ErrNoTerminal) {
		items, _ := src.Items(ctx, "fruit", "")
		for _, item := range items {
			fmt.Println(item.Title, item.Status)
		}
		return
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	// Output:
	// apple ripe
	// citrus
}
