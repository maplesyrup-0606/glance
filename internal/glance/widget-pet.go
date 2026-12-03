package glance

import (
	"html/template"
)

var petWidgetTemplate = mustParseTemplate("pet.html", "widget-base.html")

// A Pikachu that wanders around its box and reacts to the rest of the dashboard.
// All of the behaviour lives in static/js/pet.js.
type petWidget struct {
	widgetBase `yaml:",inline"`
	cachedHTML template.HTML `yaml:"-"`
	Name       string        `yaml:"name"`
}

func (widget *petWidget) initialize() error {
	if widget.Name == "" {
		widget.Name = "Pikachu"
	}

	widget.withTitle(widget.Name).withError(nil)
	widget.cachedHTML = widget.renderTemplate(widget, petWidgetTemplate)

	return nil
}

func (widget *petWidget) Render() template.HTML {
	return widget.cachedHTML
}
