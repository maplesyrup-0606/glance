package glance

import (
	"errors"
	"html/template"
	"strings"
)

var copyLinksWidgetTemplate = mustParseTemplate("copy-links.html", "widget-base.html")

type copyLinksWidget struct {
	widgetBase `yaml:",inline"`
	cachedHTML template.HTML `yaml:"-"`
	Links      []struct {
		Title string          `yaml:"title"`
		URL   string          `yaml:"url"`
		Icon  customIconField `yaml:"icon"`
		// URL without the scheme, shown under the title
		DisplayURL string `yaml:"-"`
	} `yaml:"links"`
}

func (widget *copyLinksWidget) initialize() error {
	widget.withTitle("Copy Links").withError(nil)

	for i := range widget.Links {
		link := &widget.Links[i]
		if link.URL == "" {
			return errors.New("each link must have a url")
		}

		if link.Title == "" {
			link.Title = link.URL
		}

		display := strings.TrimPrefix(strings.TrimPrefix(link.URL, "https://"), "http://")
		link.DisplayURL = strings.TrimSuffix(display, "/")
	}

	widget.cachedHTML = widget.renderTemplate(widget, copyLinksWidgetTemplate)

	return nil
}

func (widget *copyLinksWidget) Render() template.HTML {
	return widget.cachedHTML
}
