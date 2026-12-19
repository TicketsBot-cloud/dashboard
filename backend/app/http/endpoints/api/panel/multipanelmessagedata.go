package api

import (
	"cmp"
	"context"
	"errors"
	"fmt"

	"github.com/TicketsBot-cloud/database"
	"github.com/TicketsBot-cloud/gdl/objects/channel/embed"
	"github.com/TicketsBot-cloud/gdl/objects/channel/message"
	"github.com/TicketsBot-cloud/gdl/objects/interaction/component"
	"github.com/TicketsBot-cloud/gdl/rest"
	"github.com/TicketsBot-cloud/gdl/utils"
	"github.com/ticketsbot-cloud/dashboard/backend/botcontext"
	"github.com/ticketsbot-cloud/dashboard/backend/config"
	"github.com/ticketsbot-cloud/dashboard/backend/log"
	"github.com/ticketsbot-cloud/dashboard/backend/utils/types"
	"go.uber.org/zap"
)

var errEmptyMultiPanel = errors.New("multi-panel message has nothing left to show")

type multiPanelMessageData struct {
	Footer footerPolicy

	ChannelId uint64

	SelectMenu            bool
	SelectMenuPlaceholder *string

	Embed *embed.Embed

	UsesComponentsV2 bool
	Components       []component.Component
}

func (d *multiPanelMessageData) applyFooter() {
	if d.Footer.ShowBranding {
		d.Embed.SetFooter(fmt.Sprintf("Powered by %s", config.Conf.Bot.PoweredBy), config.Conf.Bot.IconUrl)
	} else if !d.Footer.AllowCustom {
		d.Embed.Footer = nil
	}
}

func multiPanelDiscordSubPanelError(action, detail string) string {
	return fmt.Sprintf(
		"Failed to %s multi-panel message. One of the included panels may be misconfigured: %s",
		action,
		detail,
	)
}

func multiPanelIntoMessageData(panel database.MultiPanel, footer footerPolicy) multiPanelMessageData {
	data := multiPanelMessageData{
		Footer: footer,

		ChannelId: panel.ChannelId,

		SelectMenu:            panel.SelectMenu,
		SelectMenuPlaceholder: panel.SelectMenuPlaceholder,
	}

	if panel.UsesComponentsV2 {
		// Classic would edit a V2 message without its flag, which Discord refuses.
		data.UsesComponentsV2 = true

		components, err := unmarshalComponents(panel.Components)
		if err != nil {
			log.Logger.Error("Failed to unmarshal multi-panel components", zap.Int("multi_panel_id", panel.Id), zap.Error(err))
		} else {
			data.Components = components
		}
	}

	if !data.UsesComponentsV2 {
		blurple := types.Colour(0x5865f2)
		custom := &types.CustomEmbed{Colour: &blurple}
		if panel.Embed != nil && panel.Embed.CustomEmbed != nil {
			custom = types.NewCustomEmbed(panel.Embed.CustomEmbed, panel.Embed.Fields)
		}
		data.Embed = custom.IntoDiscordEmbed()
	}

	return data
}

func getEffectiveLabel(panel database.Panel, customLabel *string) string {
	if customLabel != nil && *customLabel != "" {
		return *customLabel
	}
	return panel.ButtonLabel
}

func panelDisplayName(name *string, title string) string {
	if name != nil && *name != "" {
		return *name
	}

	return title
}

func getEffectiveEmoji(panel database.Panel, customEmojiName *string, customEmojiId *uint64) *string {
	if customEmojiId != nil && *customEmojiId != 0 {
		if customEmojiName != nil && *customEmojiName != "" {
			return customEmojiName
		}
		return nil
	}
	if customEmojiName != nil && *customEmojiName != "" {
		return customEmojiName
	}
	return panel.EmojiName
}

func getEffectiveEmojiId(panel database.Panel, customEmojiName *string, customEmojiId *uint64) *uint64 {
	if customEmojiId != nil && *customEmojiId != 0 {
		return customEmojiId
	}
	if customEmojiName != nil && *customEmojiName != "" {
		return nil
	}
	return panel.EmojiId
}

func getEffectiveEmojiAnimated(panel database.Panel, customEmojiName *string, customEmojiId *uint64) bool {
	// Custom emoji overrides don't store the animated flag; only panel-native emoji does
	if customEmojiName != nil && *customEmojiName != "" {
		return false
	}
	return panel.EmojiAnimated
}

func effectiveDescription(description *string) *string {
	if description != nil && *description == "" {
		return nil
	}
	return description
}

func buildPanelSelectOptions(panels []database.PanelWithCustomization) []component.SelectOption {
	options := make([]component.SelectOption, len(panels))
	for i, pwc := range panels {
		effectiveEmojiName := getEffectiveEmoji(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
		effectiveEmojiId := getEffectiveEmojiId(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
		effectiveEmojiAnimated := getEffectiveEmojiAnimated(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
		emoji := types.NewEmoji(effectiveEmojiName, effectiveEmojiId, effectiveEmojiAnimated).IntoGdl()

		options[i] = component.SelectOption{
			Label:       getEffectiveLabel(pwc.Panel, pwc.CustomLabel),
			Value:       pwc.CustomId,
			Description: effectiveDescription(pwc.Description),
			Emoji:       emoji,
		}
	}

	return options
}

func (d *multiPanelMessageData) buildPanelDropdown(panels []database.PanelWithCustomization) component.Component {
	placeholder := "Select a topic..."
	if d.SelectMenuPlaceholder != nil {
		placeholder = *d.SelectMenuPlaceholder
	}

	return component.BuildSelectMenu(component.SelectMenu{
		CustomId:    panelDropdownCustomId,
		Options:     buildPanelSelectOptions(panels),
		Placeholder: placeholder,
		MinValues:   utils.IntPtr(1),
		MaxValues:   utils.IntPtr(1),
	})
}

func (d *multiPanelMessageData) buildSystemRows(panels []database.PanelWithCustomization) []component.Component {
	if len(panels) == 0 {
		return nil
	}

	if d.SelectMenu {
		return []component.Component{component.BuildActionRow(d.buildPanelDropdown(panels))}
	}

	var rows []component.Component
	for start := 0; start < len(panels); start += maxActionRowChildren {
		end := min(start+maxActionRowChildren, len(panels))

		buttons := make([]component.Component, 0, end-start)
		for _, pwc := range panels[start:end] {
			buttons = append(buttons, component.BuildButton(buildResolvedPanelButton(pwc)))
		}

		rows = append(rows, component.BuildActionRow(buttons...))
	}

	return rows
}

func (d *multiPanelMessageData) buildComponents(panels []database.PanelWithCustomization) (tree, system []component.Component) {
	if !d.UsesComponentsV2 {
		return nil, d.buildSystemRows(panels)
	}

	byId := make(map[int]database.PanelWithCustomization, len(panels))
	for _, pwc := range panels {
		byId[pwc.PanelId] = pwc
	}

	placed := make(map[int]bool)
	place := func(customId string, url *string) (database.PanelWithCustomization, bool) {
		panelId, ok := parsePanelPlacement(customId)
		pwc, found := byId[panelId]
		if !ok || !found || url != nil || placed[panelId] {
			return pwc, false
		}

		placed[panelId] = true
		return pwc, true
	}

	tree = mapComponentTree(d.Components, func(c component.Component) (component.Component, bool) {
		switch data := c.ComponentData.(type) {
		case component.Button:
			if data.CustomId == "" {
				return c, isResolvableLinkButton(data)
			}

			pwc, ok := place(data.CustomId, data.Url)
			if !ok {
				return component.Component{}, false
			}

			return component.BuildButton(buildResolvedPanelButton(pwc)), true
		case component.OverflowMenu:
			return mapOverflowMenu(data, func(item component.MenuActionItem) (component.MenuActionItem, bool) {
				if item.CustomId == "" {
					return item, isResolvableLinkItem(item)
				}

				pwc, ok := place(item.CustomId, item.Url)
				if !ok {
					return component.MenuActionItem{}, false
				}

				return panelMenuItem(buildResolvedPanelButton(pwc), panelDisplayName(pwc.Name, pwc.Title), effectiveDescription(pwc.Description)), true
			})
		case component.SelectMenu:
			return c, d.SelectMenu && data.CustomId == panelDropdownCustomId
		case component.TextDisplay, component.MediaGallery, component.Separator, component.Thumbnail:
			return c, true
		default:
			return component.Component{}, false
		}
	})

	unplaced := make([]database.PanelWithCustomization, 0, len(panels))
	for _, pwc := range panels {
		if !placed[pwc.PanelId] {
			unplaced = append(unplaced, pwc)
		}
	}

	dropdownPlaced := false
	tree = mapComponentTree(tree, func(c component.Component) (component.Component, bool) {
		if _, ok := c.ComponentData.(component.SelectMenu); !ok {
			return c, true
		}

		if dropdownPlaced || len(unplaced) == 0 {
			return component.Component{}, false
		}

		dropdownPlaced = true
		return d.buildPanelDropdown(unplaced), true
	})

	if dropdownPlaced {
		return tree, nil
	}

	return tree, d.buildSystemRows(unplaced)
}

func isResolvableLinkButton(b component.Button) bool {
	return b.Style == component.ButtonStyleLink && b.Url != nil && *b.Url != ""
}

func isResolvableLinkItem(item component.MenuActionItem) bool {
	return item.Style == component.MenuActionItemStyleLink && item.Url != nil && *item.Url != ""
}

func mapOverflowMenu(m component.OverflowMenu, fn func(component.MenuActionItem) (component.MenuActionItem, bool)) (component.Component, bool) {
	groups := make([]component.OverflowMenuGroup, 0, len(m.Groups))
	for _, group := range m.Groups {
		items := make([]component.MenuActionItem, 0, len(group.Components))
		for _, item := range group.Components {
			if resolved, ok := fn(item); ok {
				items = append(items, resolved)
			}
		}

		if len(items) > 0 {
			group.Components = items
			groups = append(groups, group)
		}
	}

	m.Groups = groups
	return component.BuildOverflowMenu(m), len(groups) > 0
}

func panelMenuItem(b component.Button, fallbackLabel string, description *string) component.MenuActionItem {
	style := component.MenuActionItemStyleDefault
	if b.Style == component.ButtonStyleDanger {
		style = component.MenuActionItemStyleDanger
	}

	label := []rune(cmp.Or(b.Label, fallbackLabel))

	return component.MenuActionItem{
		Label:       string(label[:min(len(label), maxButtonLabelLength)]),
		CustomId:    b.CustomId,
		Style:       style,
		Description: description,
		Emoji:       b.Emoji,
		Disabled:    b.Disabled,
	}
}

func mapComponentTree(nodes []component.Component, fn func(component.Component) (component.Component, bool)) []component.Component {
	out := make([]component.Component, 0, len(nodes))

	for _, c := range nodes {
		switch data := c.ComponentData.(type) {
		case component.Container:
			data.Components = mapComponentTree(data.Components, fn)
			if len(data.Components) == 0 {
				continue
			}

			c.ComponentData = data
		case component.Section:
			accessory, ok := fn(data.Accessory)
			if !ok {
				continue
			}

			data.Components = mapComponentTree(data.Components, fn)
			if len(data.Components) == 0 {
				continue
			}

			data.Accessory = accessory
			c.ComponentData = data
		case component.ActionRow:
			data.Components = mapComponentTree(data.Components, fn)
			if len(data.Components) == 0 {
				continue
			}

			c.ComponentData = data
		case component.Collapsible:
			items := make([]component.CollapsibleItem, 0, len(data.Items))
			for _, item := range data.Items {
				item.Components = mapComponentTree(item.Components, fn)
				if len(item.Components) > 0 {
					items = append(items, item)
				}
			}

			if len(items) == 0 {
				continue
			}

			data.Items = items
			c.ComponentData = data
		default:
			resolved, ok := fn(c)
			if !ok {
				continue
			}

			c = resolved
		}

		out = append(out, c)
	}

	return out
}

func (d *multiPanelMessageData) rendersEmpty(panels []database.PanelWithCustomization) bool {
	tree, system := d.buildComponents(panels)
	return d.UsesComponentsV2 && len(tree)+len(system) == 0
}

func (d *multiPanelMessageData) send(ctx *botcontext.BotContext, panels []database.PanelWithCustomization) (uint64, error) {
	tree, system := d.buildComponents(panels)

	var data rest.CreateMessageData
	if d.UsesComponentsV2 {
		if len(tree)+len(system) == 0 {
			return 0, errEmptyMultiPanel
		}

		data = rest.CreateMessageData{
			Flags:      message.SumFlags(message.FlagComponentsV2),
			Components: append(tree, system...),
		}
	} else {
		d.applyFooter()
		data = rest.CreateMessageData{
			Embeds:     []*embed.Embed{d.Embed},
			Components: system,
		}
	}

	// TODO: Use proper context
	msg, err := rest.CreateMessage(context.Background(), ctx.Token, ctx.RateLimiter, d.ChannelId, data)
	if err != nil {
		return 0, err
	}

	return msg.Id, nil
}

func (d *multiPanelMessageData) buildEditData(components []component.Component) rest.EditMessageData {
	if d.UsesComponentsV2 {
		return v2EditData(components)
	}

	d.applyFooter()
	return rest.EditMessageData{
		Embeds:     []*embed.Embed{d.Embed},
		Components: components,
	}
}

func v2EditData(components []component.Component) rest.EditMessageData {
	return rest.EditMessageData{
		Embeds:          []*embed.Embed{},
		Flags:           message.SumFlags(message.FlagComponentsV2),
		Components:      components,
		AllowedMentions: &message.AllowedMention{},
	}
}

func (d *multiPanelMessageData) edit(ctx *botcontext.BotContext, messageId uint64, panels []database.PanelWithCustomization) error {
	tree, system := d.buildComponents(panels)
	data := d.buildEditData(append(tree, system...))

	_, err := rest.EditMessage(context.Background(), ctx.Token, ctx.RateLimiter, d.ChannelId, messageId, data)
	return err
}

func buildResolvedPanelButton(pwc database.PanelWithCustomization) component.Button {
	effectiveEmojiName := getEffectiveEmoji(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
	effectiveEmojiId := getEffectiveEmojiId(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
	effectiveEmojiAnimated := getEffectiveEmojiAnimated(pwc.Panel, pwc.CustomEmojiName, pwc.CustomEmojiId)
	emoji := types.NewEmoji(effectiveEmojiName, effectiveEmojiId, effectiveEmojiAnimated).IntoGdl()

	return component.Button{
		Label:    getEffectiveLabel(pwc.Panel, pwc.CustomLabel),
		CustomId: pwc.CustomId,
		Style:    component.ButtonStyle(pwc.ButtonStyle),
		Emoji:    emoji,
		Disabled: pwc.Disabled,
	}
}
