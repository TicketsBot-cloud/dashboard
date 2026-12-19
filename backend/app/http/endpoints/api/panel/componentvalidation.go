package api

import (
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/TicketsBot-cloud/gdl/objects/guild/emoji"
	"github.com/TicketsBot-cloud/gdl/objects/interaction/component"
	"github.com/ticketsbot-cloud/dashboard/backend/app/http/validation"
	"github.com/ticketsbot-cloud/dashboard/backend/utils/types"
)

const (
	maxAccentColour = 0xFFFFFF

	maxMessageComponents = 40

	// Not in Discord's docs: observed to count only text display content (section text included).
	maxTreeTextLength            = 4000
	maxComponentUrlLength        = 512
	maxMediaDescriptionLength    = 1024
	maxButtonLabelLength         = 80
	maxMenuItemDescriptionLength = 100
	maxCollapsibleTextLength     = 100
	maxActionRowChildren         = 5
	maxMenuItems                 = 8
	maxSectionTextDisplays       = 3
	maxGalleryItems              = 10
	maxCollapsibleItems          = 10

	// Marks a panel placed in a multi-panel tree; replaced by the real panel button before sending.
	panelPlacementPrefix = "panel:"

	// A new panel has no id yet.
	ownPanelCustomId = panelPlacementPrefix + "0"

	panelDropdownCustomId = "multipanel"

	panelMessageReserved       = 2
	welcomeFormAnswersReserved = 6
	dropdownReserved           = 2
)

type treeRules struct {
	validPanelIds          map[int]bool
	dropdownMode           bool
	ownPanel               bool
	reserved               int
	allowAvatarPlaceholder bool
}

type treeValidator struct {
	rules        treeRules
	count        int
	textLength   int
	placed       map[int]bool
	selectPlaced bool
	ownPlaced    bool
}

type treeResult struct {
	placed       map[int]bool
	dropdownUsed bool
	ownPlaced    bool
	count        int
}

func validateComponentTree(tree []component.Component, rules treeRules) (treeResult, error) {
	v := &treeValidator{rules: rules, placed: make(map[int]bool)}

	for _, c := range tree {
		if err := v.node(c, false); err != nil {
			return treeResult{}, err
		}
	}

	if v.textLength > maxTreeTextLength {
		return treeResult{}, validation.NewInvalidInputErrorf("Text displays contain %d characters in total (maximum %d)", v.textLength, maxTreeTextLength)
	}

	return treeResult{placed: v.placed, dropdownUsed: v.selectPlaced, ownPlaced: v.ownPlaced, count: v.count}, nil
}

func checkComponentBudget(count, reserved int) error {
	limit := maxMessageComponents - reserved
	if count <= limit {
		return nil
	}

	if reserved > 0 {
		return validation.NewInvalidInputErrorf("Too many components: %d (maximum %d, with %d reserved for components added automatically)", count, limit, reserved)
	}

	return validation.NewInvalidInputErrorf("Too many components: %d (maximum %d)", count, limit)
}

func (v *treeValidator) add(n int) error {
	v.count += n
	return checkComponentBudget(v.count, v.rules.reserved)
}

func (v *treeValidator) node(c component.Component, inContainer bool) error {
	if err := v.add(1); err != nil {
		return err
	}

	switch d := c.ComponentData.(type) {
	case component.Container:
		if inContainer {
			return validation.NewInvalidInputError("Container: cannot be placed inside another container")
		}

		if len(d.Components) == 0 {
			return validation.NewInvalidInputError("Container: cannot be empty")
		}

		if d.AccentColor != nil && (*d.AccentColor < 0 || *d.AccentColor > maxAccentColour) {
			return validation.NewInvalidInputErrorf("Container: the accent colour must be between 0 and %d", maxAccentColour)
		}

		for _, child := range d.Components {
			if err := v.node(child, true); err != nil {
				return err
			}
		}

		return nil
	case component.Collapsible:
		return v.collapsible(d)
	case component.Section:
		return v.section(d)
	case component.TextDisplay:
		return v.textDisplay(d)
	case component.MediaGallery:
		return v.mediaGallery(d)
	case component.Separator:
		if d.Spacing != nil && *d.Spacing != 1 && *d.Spacing != 2 {
			return validation.NewInvalidInputError("Separator: the spacing must be small (1) or large (2)")
		}

		return nil
	case component.ActionRow:
		return v.actionRow(d)
	case component.Thumbnail:
		return validation.NewInvalidInputError("Thumbnail: can only be used as a section's accessory")
	case component.File:
		return validation.NewInvalidInputError("File: not supported")
	case component.Button, component.SelectMenu:
		return validation.NewInvalidInputError("Buttons and dropdowns must be placed inside an action row")
	case component.OverflowMenu:
		return validation.NewInvalidInputError("Overflow menu: can only be placed in an action row or as a section's accessory")
	default:
		return validation.NewInvalidInputError("This message contains a component type that is not allowed")
	}
}

func (v *treeValidator) section(s component.Section) error {
	if len(s.Components) < 1 || len(s.Components) > maxSectionTextDisplays {
		return validation.NewInvalidInputErrorf("Section: needs between 1 and %d text displays", maxSectionTextDisplays)
	}

	for _, child := range s.Components {
		td, ok := child.ComponentData.(component.TextDisplay)
		if !ok {
			return validation.NewInvalidInputError("Section: can only contain text displays")
		}

		if err := v.add(1); err != nil {
			return err
		}

		if err := v.textDisplay(td); err != nil {
			return err
		}
	}

	if err := v.add(1); err != nil {
		return err
	}

	switch accessory := s.Accessory.ComponentData.(type) {
	case component.Thumbnail:
		return v.thumbnail(accessory)
	case component.Button:
		return v.button(accessory)
	case component.OverflowMenu:
		return v.overflowMenu(accessory)
	case nil:
		return validation.NewInvalidInputError("Section: needs a thumbnail, button or overflow menu accessory")
	default:
		return validation.NewInvalidInputError("Section: the accessory must be a thumbnail, a button or an overflow menu")
	}
}

func (v *treeValidator) textDisplay(t component.TextDisplay) error {
	if strings.TrimSpace(t.Content) == "" {
		return validation.NewInvalidInputError("Text display: cannot be blank")
	}

	if strings.ContainsRune(t.Content, 0) {
		return validation.NewInvalidInputError("Text display: cannot contain null characters")
	}

	v.textLength += utf8.RuneCountInString(t.Content)
	return nil
}

func (v *treeValidator) thumbnail(t component.Thumbnail) error {
	if err := v.checkMediaUrl("Thumbnail", t.Media.Url); err != nil {
		return err
	}

	if t.Size != nil && *t.Size > component.ThumbnailSizeSmall {
		return validation.NewInvalidInputError("Thumbnail: the size must be between 0 and 4")
	}

	return checkMediaDescription("Thumbnail", t.Description)
}

func (v *treeValidator) mediaGallery(g component.MediaGallery) error {
	if len(g.Items) < 1 || len(g.Items) > maxGalleryItems {
		return validation.NewInvalidInputErrorf("Media gallery: needs between 1 and %d items", maxGalleryItems)
	}

	for _, item := range g.Items {
		if err := v.checkMediaUrl("Media gallery", item.Media.Url); err != nil {
			return err
		}

		if err := checkMediaDescription("Media gallery", item.Description); err != nil {
			return err
		}
	}

	return nil
}

func (v *treeValidator) actionRow(row component.ActionRow) error {
	if len(row.Components) == 0 {
		return validation.NewInvalidInputError("Action row: cannot be empty")
	}

	if len(row.Components) > maxActionRowChildren {
		return validation.NewInvalidInputErrorf("Action row: cannot contain more than %d buttons", maxActionRowChildren)
	}

	if err := v.add(len(row.Components)); err != nil {
		return err
	}

	for _, child := range row.Components {
		switch d := child.ComponentData.(type) {
		case component.Button:
			if err := v.button(d); err != nil {
				return err
			}
		case component.SelectMenu:
			if len(row.Components) != 1 {
				return validation.NewInvalidInputError("Action row: the panel dropdown must be alone in its row")
			}

			if err := v.dropdown(d); err != nil {
				return err
			}
		case component.OverflowMenu:
			if err := v.overflowMenu(d); err != nil {
				return err
			}
		default:
			return validation.NewInvalidInputError("Action row: can only contain link buttons, panel buttons, overflow menus or the panel dropdown")
		}
	}

	return nil
}

func (v *treeValidator) button(b component.Button) error {
	if b.Url != nil && b.CustomId != "" {
		return validation.NewInvalidInputError("Button: cannot be both a link button and a panel button")
	}

	if b.Url != nil || b.Style == component.ButtonStyleLink {
		return v.linkButton(b)
	}

	if !v.isPanelMarker(b.CustomId) {
		return validation.NewInvalidInputError("Button: must be a link button or a panel button")
	}

	return v.placePanel("Panel button", b.CustomId)
}

func (v *treeValidator) isPanelMarker(customId string) bool {
	_, ok := parsePanelPlacement(customId)
	return ok || (v.rules.ownPanel && customId == ownPanelCustomId)
}

func (v *treeValidator) placePanel(kind, customId string) error {
	if customId == ownPanelCustomId {
		if v.ownPlaced {
			return validation.NewInvalidInputErrorf("%s: can only be placed once", kind)
		}

		v.ownPlaced = true
		return nil
	}

	panelId, _ := parsePanelPlacement(customId)

	if v.rules.validPanelIds == nil {
		return validation.NewInvalidInputErrorf("%s: can only be placed in a multi-panel", kind)
	}

	if !v.rules.validPanelIds[panelId] {
		return validation.NewInvalidInputErrorf("%s: panel %d is not part of this multi-panel", kind, panelId)
	}

	if v.placed[panelId] {
		return validation.NewInvalidInputErrorf("%s: panel %d is placed more than once", kind, panelId)
	}

	v.placed[panelId] = true
	return nil
}

func (v *treeValidator) linkButton(b component.Button) error {
	if b.Style != component.ButtonStyleLink || b.Url == nil {
		return validation.NewInvalidInputError("Link button: needs the link style and a URL")
	}

	if b.SkuId != nil {
		return validation.NewInvalidInputError("Link button: cannot have a SKU")
	}

	return checkLink("Link button", b.Emoji, *b.Url, b.Label)
}

func checkLink(kind string, e *emoji.Emoji, rawUrl, label string) error {
	if e != nil {
		return validation.NewInvalidInputErrorf("%s: cannot have an emoji", kind)
	}

	if err := checkUrl(kind, rawUrl); err != nil {
		return err
	}

	if strings.TrimSpace(label) == "" {
		return validation.NewInvalidInputErrorf("%s: the label cannot be blank", kind)
	}

	if utf8.RuneCountInString(label) > maxButtonLabelLength {
		return validation.NewInvalidInputErrorf("%s: the label must be %d characters or fewer", kind, maxButtonLabelLength)
	}

	if strings.ContainsRune(label, 0) {
		return validation.NewInvalidInputErrorf("%s: the label cannot contain null characters", kind)
	}

	return nil
}

func (v *treeValidator) overflowMenu(m component.OverflowMenu) error {
	if len(m.Groups) == 0 {
		return validation.NewInvalidInputError("Overflow menu: needs at least one group")
	}

	items := 0
	for _, group := range m.Groups {
		if len(group.Components) == 0 {
			return validation.NewInvalidInputError("Overflow menu: every group needs at least one item")
		}

		items += len(group.Components)
		if items > maxMenuItems {
			return validation.NewInvalidInputErrorf("Overflow menu: cannot contain more than %d items", maxMenuItems)
		}

		if group.Label != nil {
			if utf8.RuneCountInString(*group.Label) > maxButtonLabelLength {
				return validation.NewInvalidInputErrorf("Overflow menu: group labels must be %d characters or fewer", maxButtonLabelLength)
			}

			if strings.ContainsRune(*group.Label, 0) {
				return validation.NewInvalidInputError("Overflow menu: group labels cannot contain null characters")
			}
		}

		if err := v.add(len(group.Components)); err != nil {
			return err
		}

		for _, item := range group.Components {
			if err := v.menuItem(item); err != nil {
				return err
			}
		}
	}

	return nil
}

func (v *treeValidator) menuItem(item component.MenuActionItem) error {
	if item.Url != nil && item.CustomId != "" {
		return validation.NewInvalidInputError("Menu item: cannot be both a link item and a panel item")
	}

	if item.Url != nil || item.Style == component.MenuActionItemStyleLink {
		return linkItem(item)
	}

	if !v.isPanelMarker(item.CustomId) {
		return validation.NewInvalidInputError("Menu item: must be a link item or a panel item")
	}

	return v.placePanel("Panel item", item.CustomId)
}

func linkItem(item component.MenuActionItem) error {
	if item.Style != component.MenuActionItemStyleLink || item.Url == nil {
		return validation.NewInvalidInputError("Link item: needs the link style and a URL")
	}

	if err := checkLink("Link item", item.Emoji, *item.Url, item.Label); err != nil {
		return err
	}

	if item.Description != nil {
		if utf8.RuneCountInString(*item.Description) > maxMenuItemDescriptionLength {
			return validation.NewInvalidInputErrorf("Link item: the description must be %d characters or fewer", maxMenuItemDescriptionLength)
		}

		if strings.ContainsRune(*item.Description, 0) {
			return validation.NewInvalidInputError("Link item: the description cannot contain null characters")
		}
	}

	return nil
}

func (v *treeValidator) collapsible(c component.Collapsible) error {
	if len(c.Items) < 1 || len(c.Items) > maxCollapsibleItems {
		return validation.NewInvalidInputErrorf("Collapsible: needs between 1 and %d items", maxCollapsibleItems)
	}

	for _, item := range c.Items {
		if strings.TrimSpace(item.Label) == "" {
			return validation.NewInvalidInputError("Collapsible: item labels cannot be blank")
		}

		if err := checkCollapsibleText("labels", item.Label); err != nil {
			return err
		}

		if item.Description != nil {
			if err := checkCollapsibleText("descriptions", *item.Description); err != nil {
				return err
			}
		}

		if len(item.Components) == 0 {
			return validation.NewInvalidInputError("Collapsible: items cannot be empty")
		}

		for _, child := range item.Components {
			switch child.ComponentData.(type) {
			case component.Container:
				return validation.NewInvalidInputError("Container: cannot be placed inside a collapsible")
			case component.Collapsible:
				return validation.NewInvalidInputError("Collapsible: cannot be placed inside another collapsible")
			}

			if err := v.node(child, true); err != nil {
				return err
			}
		}
	}

	return nil
}

func checkCollapsibleText(field, s string) error {
	if utf8.RuneCountInString(s) > maxCollapsibleTextLength {
		return validation.NewInvalidInputErrorf("Collapsible: item %s must be %d characters or fewer", field, maxCollapsibleTextLength)
	}

	if strings.ContainsRune(s, 0) {
		return validation.NewInvalidInputErrorf("Collapsible: item %s cannot contain null characters", field)
	}

	return nil
}

func (v *treeValidator) dropdown(s component.SelectMenu) error {
	if s.CustomId != panelDropdownCustomId {
		return validation.NewInvalidInputError("Dropdown: only the panel dropdown can be placed in a message")
	}

	if v.rules.validPanelIds == nil || !v.rules.dropdownMode {
		return validation.NewInvalidInputError("Dropdown: can only be placed in a multi-panel that uses a dropdown")
	}

	if v.selectPlaced {
		return validation.NewInvalidInputError("Dropdown: can only be placed once")
	}

	v.selectPlaced = true
	return nil
}

func (v *treeValidator) checkMediaUrl(kind, raw string) error {
	if raw == "" {
		return validation.NewInvalidInputErrorf("%s: an image URL is required", kind)
	}

	if raw == types.AvatarUrlPlaceholder && v.rules.allowAvatarPlaceholder {
		return nil
	}

	return checkUrl(kind, raw)
}

func checkMediaDescription(kind string, description *string) error {
	if description == nil {
		return nil
	}

	if utf8.RuneCountInString(*description) > maxMediaDescriptionLength {
		return validation.NewInvalidInputErrorf("%s: the alt text must be %d characters or fewer", kind, maxMediaDescriptionLength)
	}

	if strings.ContainsRune(*description, 0) {
		return validation.NewInvalidInputErrorf("%s: the alt text cannot contain null characters", kind)
	}

	return nil
}

func checkUrl(kind, raw string) error {
	if utf8.RuneCountInString(raw) > maxComponentUrlLength {
		return validation.NewInvalidInputErrorf("%s: the URL must be %d characters or fewer", kind, maxComponentUrlLength)
	}

	for _, r := range raw {
		if unicode.IsSpace(r) || unicode.IsControl(r) || isBidiControl(r) {
			return validation.NewInvalidInputErrorf("%s: the URL cannot contain spaces or control characters", kind)
		}
	}

	parsed, err := url.Parse(raw)
	if err != nil || !parsed.IsAbs() || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return validation.NewInvalidInputErrorf("%s: the URL must be a full http:// or https:// address", kind)
	}

	if parsed.User != nil {
		return validation.NewInvalidInputErrorf("%s: the URL cannot contain a username or password", kind)
	}

	if !hasDottedHostname(parsed.Hostname()) {
		return validation.NewInvalidInputErrorf("%s: the URL needs a valid domain name", kind)
	}

	return nil
}

func hasDottedHostname(host string) bool {
	labels := strings.Split(strings.TrimSuffix(host, "."), ".")
	if len(labels) < 2 {
		return false
	}

	for _, label := range labels {
		if label == "" {
			return false
		}
	}

	return true
}

func isBidiControl(r rune) bool {
	return unicode.Is(unicode.Bidi_Control, r)
}

func parsePanelPlacement(customId string) (int, bool) {
	raw, ok := strings.CutPrefix(customId, panelPlacementPrefix)
	if !ok || raw == "" || len(raw) > 9 {
		return 0, false
	}

	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 || strconv.Itoa(id) != raw {
		return 0, false
	}

	return id, true
}

func normaliseComponentTree(tree []component.Component) []component.Component {
	if tree == nil {
		return nil
	}

	out := make([]component.Component, len(tree))
	for i, c := range tree {
		out[i] = normaliseComponent(c)
	}

	return out
}

func normaliseComponent(c component.Component) component.Component {
	switch d := c.ComponentData.(type) {
	case component.Container:
		d.Components = normaliseComponentTree(d.Components)
		c.ComponentData = d
	case component.Section:
		d.Components = normaliseComponentTree(d.Components)
		d.Accessory = normaliseComponent(d.Accessory)
		c.ComponentData = d
	case component.ActionRow:
		d.Components = normaliseComponentTree(d.Components)
		c.ComponentData = d
	case component.Thumbnail:
		d.Media = component.UnfurledMediaItem{Url: d.Media.Url}
		c.ComponentData = d
	case component.MediaGallery:
		items := make([]component.MediaGalleryItem, len(d.Items))
		for i, item := range d.Items {
			item.Media = component.UnfurledMediaItem{Url: item.Media.Url}
			items[i] = item
		}

		d.Items = items
		c.ComponentData = d
	case component.SelectMenu:
		c.ComponentData = component.SelectMenu{CustomId: panelDropdownCustomId}
	case component.Button:
		c.ComponentData = normaliseButton(d)
	case component.OverflowMenu:
		c.ComponentData = normaliseOverflowMenu(d)
	case component.Collapsible:
		c.ComponentData = normaliseCollapsible(d)
	}

	return c
}

func normaliseButton(b component.Button) component.Button {
	if b.Url != nil {
		return component.Button{Label: b.Label, Style: component.ButtonStyleLink, Url: b.Url, Disabled: b.Disabled}
	}

	return component.Button{Style: panelButtonStyleOrDefault(b.Style), CustomId: b.CustomId}
}

func normaliseOverflowMenu(m component.OverflowMenu) component.OverflowMenu {
	groups := make([]component.OverflowMenuGroup, len(m.Groups))
	for i, group := range m.Groups {
		items := make([]component.MenuActionItem, len(group.Components))
		for j, item := range group.Components {
			items[j] = normaliseMenuItem(item)
		}

		groups[i] = component.OverflowMenuGroup{Label: nilIfBlank(group.Label), Components: items}
	}

	return component.OverflowMenu{Groups: groups}
}

func normaliseCollapsible(c component.Collapsible) component.Collapsible {
	items := make([]component.CollapsibleItem, len(c.Items))
	for i, item := range c.Items {
		items[i] = component.CollapsibleItem{Label: item.Label, Description: nilIfBlank(item.Description), Components: normaliseComponentTree(item.Components)}
		if item.Expanded != nil && *item.Expanded {
			items[i].Expanded = item.Expanded
		}
	}

	return component.Collapsible{Items: items}
}

func normaliseMenuItem(item component.MenuActionItem) component.MenuActionItem {
	if item.Url != nil {
		return component.MenuActionItem{Label: item.Label, Style: component.MenuActionItemStyleLink, Url: item.Url, Description: nilIfBlank(item.Description)}
	}

	return component.MenuActionItem{Style: component.MenuActionItemStyleDefault, CustomId: item.CustomId}
}

func nilIfBlank(s *string) *string {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}

	return s
}

func panelButtonStyleOrDefault(style component.ButtonStyle) component.ButtonStyle {
	if isPanelButtonStyle(style) {
		return style
	}

	return component.ButtonStylePrimary
}

func isPanelButtonStyle(style component.ButtonStyle) bool {
	switch style {
	case component.ButtonStylePrimary, component.ButtonStyleSecondary, component.ButtonStyleSuccess, component.ButtonStyleDanger:
		return true
	default:
		return false
	}
}
