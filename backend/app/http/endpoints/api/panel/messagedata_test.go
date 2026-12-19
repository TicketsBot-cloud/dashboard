package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/TicketsBot-cloud/database"
	"github.com/TicketsBot-cloud/gdl/objects/channel/embed"
	"github.com/TicketsBot-cloud/gdl/objects/channel/message"
	"github.com/TicketsBot-cloud/gdl/objects/guild/emoji"
	"github.com/TicketsBot-cloud/gdl/objects/interaction/component"
	"github.com/TicketsBot-cloud/gdl/rest"
	"github.com/TicketsBot-cloud/gdl/rest/request"
	"github.com/stretchr/testify/require"
	"github.com/ticketsbot-cloud/dashboard/backend/botcontext"
	"github.com/ticketsbot-cloud/dashboard/backend/config"
	"github.com/ticketsbot-cloud/dashboard/backend/log"
	"go.uber.org/zap"
)

func testPanel(panelId int, label, customId string) database.PanelWithCustomization {
	return database.PanelWithCustomization{
		Panel: database.Panel{
			PanelId:     panelId,
			ButtonLabel: label,
			CustomId:    customId,
			ButtonStyle: int(component.ButtonStylePrimary),
		},
	}
}

func marshalToMap(t *testing.T, v any) map[string]any {
	t.Helper()

	raw, err := json.Marshal(v)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	return decoded
}

func TestV2EditData(t *testing.T) {
	data := v2EditData([]component.Component{text("hello")})
	decoded := marshalToMap(t, data)

	require.EqualValues(t, message.FlagComponentsV2, decoded["flags"])
	require.Equal(t, []any{}, decoded["embeds"], "a V2 edit must send an explicit empty embeds array")
	require.Empty(t, decoded["content"])
	require.Equal(t, map[string]any{"replied_user": false}, decoded["allowed_mentions"], "an empty allowed_mentions object allows no mentions")
	require.Len(t, decoded["components"], 1)
}

func TestPanelMessageData_BuildEditData(t *testing.T) {
	t.Run("v2 appends the open ticket row", func(t *testing.T) {
		p := &panelMessageData{
			UsesComponentsV2: true,
			Components:       []component.Component{text("hello")},
			ButtonLabel:      "Open a ticket",
			CustomId:         "open_ticket",
		}

		data := p.buildEditData()

		require.Equal(t, message.SumFlags(message.FlagComponentsV2), data.Flags)
		require.NotNil(t, data.AllowedMentions)
		require.NotNil(t, data.Embeds)
		require.Empty(t, data.Embeds)
		require.Len(t, data.Components, 2)
		require.Equal(t, component.ComponentTextDisplay, data.Components[0].Type)
		require.Equal(t, component.ComponentActionRow, data.Components[1].Type)
	})

	t.Run("v2 resolves a placed panel button in place", func(t *testing.T) {
		tree := []component.Component{container(section(ownPanelBtn(), text("hello")))}
		p := &panelMessageData{
			UsesComponentsV2: true,
			Components:       tree,
			ButtonLabel:      "Open a ticket",
			CustomId:         "open_ticket",
			ButtonStyle:      component.ButtonStyleSuccess,
			ButtonDisabled:   true,
		}

		data := p.buildEditData()

		require.Len(t, data.Components, 1)
		sent := data.Components[0].ComponentData.(component.Container).Components[0].ComponentData.(component.Section)
		require.Equal(t, p.button(), sent.Accessory.ComponentData)

		stored := tree[0].ComponentData.(component.Container).Components[0].ComponentData.(component.Section)
		require.Equal(t, ownPanelCustomId, stored.Accessory.ComponentData.(component.Button).CustomId)
	})

	t.Run("v2 resolves the own panel button inside a collapsible item", func(t *testing.T) {
		tree := []component.Component{collapsible(collapsibleItem("FAQ", text("hello"), row(ownPanelBtn())))}
		p := &panelMessageData{
			UsesComponentsV2: true,
			Components:       tree,
			ButtonLabel:      "Open a ticket",
			CustomId:         "open_ticket",
		}

		data := p.buildEditData()

		require.Len(t, data.Components, 1, "a placed button needs no open ticket row")
		item := data.Components[0].ComponentData.(component.Collapsible).Items[0]
		require.Equal(t, "FAQ", item.Label)
		require.Equal(t, []component.Button{p.button()}, rowButtons(t, item.Components[1]))

		stored := tree[0].ComponentData.(component.Collapsible).Items[0].Components[1]
		require.Equal(t, ownPanelCustomId, rowButtons(t, stored)[0].CustomId)
	})

	t.Run("v2 resolves the own panel item in place", func(t *testing.T) {
		tests := []struct {
			name, label string
			panelName   *string
			wantLabel   string
		}{
			{name: "button label", label: "Open a ticket", panelName: strPtr("Billing"), wantLabel: "Open a ticket"},
			{name: "name when the label is empty", panelName: strPtr("Billing"), wantLabel: "Billing"},
			{name: "title when the label and name are empty", panelName: strPtr(""), wantLabel: "Support"},
			{name: "long name cut to the label limit", panelName: strPtr(strings.Repeat("é", 100)), wantLabel: strings.Repeat("é", 80)},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				p := &panelMessageData{
					UsesComponentsV2: true,
					Components:       []component.Component{row(menu(menuLink("Docs", "https://example.com"), menuOwnPanel()))},
					Name:             tt.panelName,
					Title:            "Support",
					ButtonLabel:      tt.label,
					CustomId:         "open_ticket",
					ButtonStyle:      component.ButtonStyleDanger,
					ButtonDisabled:   true,
					Emoji:            &emoji.Emoji{Name: "🎫"},
				}

				data := p.buildEditData()
				require.Len(t, data.Components, 1, "a placed item needs no open ticket row")

				items := menuItems(t, data.Components[0].ComponentData.(component.ActionRow).Components[0])
				require.Equal(t, []component.MenuActionItem{
					menuLink("Docs", "https://example.com"),
					{Label: tt.wantLabel, CustomId: "open_ticket", Style: component.MenuActionItemStyleDanger, Emoji: &emoji.Emoji{Name: "🎫"}, Disabled: true},
				}, items)
			})
		}
	})

	t.Run("v2 drops items it cannot resolve", func(t *testing.T) {
		p := &panelMessageData{
			UsesComponentsV2: true,
			Components:       []component.Component{text("hi"), row(menu(menuPanel(3), component.MenuActionItem{Label: "x", Style: component.MenuActionItemStyleDefault, Url: strPtr("https://example.com")}))},
			ButtonLabel:      "Open a ticket",
			CustomId:         "open_ticket",
		}

		data := p.buildEditData()
		require.Len(t, data.Components, 2)
		require.Equal(t, component.ComponentTextDisplay, data.Components[0].Type)
		require.Equal(t, "open_ticket", rowButtons(t, data.Components[1])[0].CustomId)
	})

	t.Run("classic is unchanged", func(t *testing.T) {
		p := &panelMessageData{Title: "Support", ButtonLabel: "Open a ticket", CustomId: "open_ticket"}

		data := p.buildEditData()
		decoded := marshalToMap(t, data)

		require.Zero(t, data.Flags)
		require.Nil(t, data.AllowedMentions)
		require.NotContains(t, decoded, "allowed_mentions")
		require.Len(t, data.Embeds, 1)
		require.Len(t, data.Components, 1)
	})
}

func TestMultiPanelMessageData_BuildEditData(t *testing.T) {
	t.Run("v2", func(t *testing.T) {
		d := &multiPanelMessageData{UsesComponentsV2: true}
		data := d.buildEditData([]component.Component{text("hello")})

		require.Equal(t, message.SumFlags(message.FlagComponentsV2), data.Flags)
		require.NotNil(t, data.AllowedMentions)
		require.Empty(t, data.Embeds)
		require.Len(t, data.Components, 1)
	})

	t.Run("classic is unchanged", func(t *testing.T) {
		branding := fmt.Sprintf("Powered by %s", config.Conf.Bot.PoweredBy)

		tests := []struct {
			name       string
			footer     footerPolicy
			wantFooter *string
		}{
			{"branding", footerPolicy{ShowBranding: true}, &branding},
			{"no custom footer", footerPolicy{}, nil},
			{"custom footer", footerPolicy{AllowCustom: true}, strPtr("custom")},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				d := &multiPanelMessageData{Footer: tt.footer, Embed: embed.NewEmbed().SetFooter("custom", "")}
				data := d.buildEditData([]component.Component{row(linkBtn("Go", "https://example.com"))})

				require.Zero(t, data.Flags)
				require.Nil(t, data.AllowedMentions)
				require.Len(t, data.Embeds, 1)
				require.Len(t, data.Components, 1)

				if tt.wantFooter == nil {
					require.Nil(t, data.Embeds[0].Footer)
					return
				}

				require.NotNil(t, data.Embeds[0].Footer)
				require.Equal(t, *tt.wantFooter, data.Embeds[0].Footer.Text)
			})
		}
	})
}

type sentRequest struct {
	method, path string
	body         []byte
}

type fakeTransport func(*http.Request) (*http.Response, error)

func (f fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func useTransport(t *testing.T, transport fakeTransport) {
	prev := request.Client.Transport
	request.Client.Transport = transport
	t.Cleanup(func() { request.Client.Transport = prev })
}

func captureSends(t *testing.T) *[]sentRequest {
	var sent []sentRequest
	useTransport(t, func(r *http.Request) (*http.Response, error) {
		var body []byte
		if r.Body != nil {
			body, _ = io.ReadAll(r.Body)
		}

		sent = append(sent, sentRequest{method: r.Method, path: r.URL.Path, body: body})
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"id":"42"}`)), Request: r}, nil
	})

	return &sent
}

func createdMessage(t *testing.T, sent []sentRequest) (rest.CreateMessageData, string) {
	t.Helper()

	require.Len(t, sent, 1)
	require.Equal(t, http.MethodPost, sent[0].method)
	require.Equal(t, "/api/v10/channels/7/messages", sent[0].path)

	var data rest.CreateMessageData
	require.NoError(t, json.Unmarshal(sent[0].body, &data))
	return data, string(sent[0].body)
}

func TestPanelMessageData_Send(t *testing.T) {
	t.Run("v2", func(t *testing.T) {
		sent := captureSends(t)

		p := &panelMessageData{ChannelId: 7, UsesComponentsV2: true, Components: []component.Component{text("hello")}, ButtonLabel: "Open a ticket", CustomId: "open_ticket", ButtonStyle: component.ButtonStylePrimary}
		id, err := p.send(&botcontext.BotContext{})
		require.NoError(t, err)
		require.EqualValues(t, 42, id)

		data, _ := createdMessage(t, *sent)
		require.Equal(t, message.SumFlags(message.FlagComponentsV2), data.Flags)
		require.Empty(t, data.Embeds)
		require.Len(t, data.Components, 2)
		require.Equal(t, component.ComponentTextDisplay, data.Components[0].Type)

		buttons := rowButtons(t, data.Components[1])
		require.Len(t, buttons, 1)
		require.Equal(t, "open_ticket", buttons[0].CustomId)
	})

	t.Run("v2 with the panel button placed", func(t *testing.T) {
		sent := captureSends(t)

		p := &panelMessageData{ChannelId: 7, UsesComponentsV2: true, Components: []component.Component{text("hello"), row(linkBtn("Docs", "https://example.com"), ownPanelBtn())}, ButtonLabel: "Open a ticket", CustomId: "open_ticket", ButtonStyle: component.ButtonStylePrimary}
		_, err := p.send(&botcontext.BotContext{})
		require.NoError(t, err)

		data, body := createdMessage(t, *sent)
		require.Len(t, data.Components, 2)
		require.NotContains(t, body, ownPanelCustomId)

		buttons := rowButtons(t, data.Components[1])
		require.Len(t, buttons, 2)
		require.Equal(t, "Docs", buttons[0].Label)
		require.Equal(t, "open_ticket", buttons[1].CustomId)
		require.Equal(t, "Open a ticket", buttons[1].Label)
	})

	t.Run("classic", func(t *testing.T) {
		sent := captureSends(t)

		p := &panelMessageData{ChannelId: 7, Title: "Support", ButtonLabel: "Open a ticket", CustomId: "open_ticket", ButtonStyle: component.ButtonStylePrimary}
		_, err := p.send(&botcontext.BotContext{})
		require.NoError(t, err)

		data, _ := createdMessage(t, *sent)
		require.Zero(t, data.Flags)
		require.Len(t, data.Embeds, 1)
		require.Len(t, data.Components, 1)
	})
}

func TestMultiPanelMessageData_Send(t *testing.T) {
	panels := []database.PanelWithCustomization{testPanel(1, "One", "c1"), testPanel(2, "Two", "c2"), testPanel(3, "Three", "c3")}

	t.Run("v2", func(t *testing.T) {
		sent := captureSends(t)

		d := &multiPanelMessageData{ChannelId: 7, UsesComponentsV2: true, Components: []component.Component{text("intro"), row(panelBtn(2))}}
		id, err := d.send(&botcontext.BotContext{}, panels)
		require.NoError(t, err)
		require.EqualValues(t, 42, id)

		data, raw := createdMessage(t, *sent)
		require.NotContains(t, raw, "panel:")
		require.Equal(t, message.SumFlags(message.FlagComponentsV2), data.Flags)
		require.Empty(t, data.Embeds)
		require.Len(t, data.Components, 3)
		require.Equal(t, component.ComponentTextDisplay, data.Components[0].Type)

		placed := rowButtons(t, data.Components[1])
		require.Len(t, placed, 1)
		require.Equal(t, "c2", placed[0].CustomId)

		appended := rowButtons(t, data.Components[2])
		require.Len(t, appended, 2)
		require.Equal(t, "c1", appended[0].CustomId)
		require.Equal(t, "c3", appended[1].CustomId)
	})

	t.Run("classic", func(t *testing.T) {
		sent := captureSends(t)

		d := &multiPanelMessageData{ChannelId: 7, Embed: embed.NewEmbed().SetTitle("Pick a topic")}
		_, err := d.send(&botcontext.BotContext{}, panels)
		require.NoError(t, err)

		data, _ := createdMessage(t, *sent)
		require.Zero(t, data.Flags)
		require.Len(t, data.Embeds, 1)
		require.Len(t, data.Components, 1)
		require.Len(t, rowButtons(t, data.Components[0]), 3)
	})

	t.Run("v2 with only appended panels", func(t *testing.T) {
		sent := captureSends(t)

		d := &multiPanelMessageData{ChannelId: 7, UsesComponentsV2: true}
		_, err := d.send(&botcontext.BotContext{}, panels)
		require.NoError(t, err)

		data, _ := createdMessage(t, *sent)
		require.Len(t, data.Components, 1)
		require.Len(t, rowButtons(t, data.Components[0]), 3)
	})

	t.Run("v2 with nothing left to show", func(t *testing.T) {
		useTransport(t, func(r *http.Request) (*http.Response, error) {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			return nil, errors.New("unexpected request")
		})

		d := &multiPanelMessageData{ChannelId: 7, UsesComponentsV2: true, Components: []component.Component{row(panelBtn(1), panelBtn(2))}}
		_, err := d.send(&botcontext.BotContext{}, nil)
		require.ErrorIs(t, err, errEmptyMultiPanel)
	})
}

func TestMultiPanelMessageData_RendersEmpty(t *testing.T) {
	tests := []struct {
		name   string
		data   multiPanelMessageData
		panels []database.PanelWithCustomization
		want   bool
	}{
		{name: "row of placements", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(panelBtn(1), panelBtn(2))}}, want: true},
		{name: "sections with panel accessories", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{container(section(panelBtn(1), text("a")))}}, want: true},
		{name: "menus of panel items", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(menu(menuPanel(1))), section(menu(menuPanel(2)), text("a"))}}, want: true},
		{name: "collapsible of placements", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{collapsible(collapsibleItem("A", row(panelBtn(1))), collapsibleItem("B", section(menu(menuPanel(2)), text("a"))))}}, want: true},
		{name: "empty tree", data: multiPanelMessageData{UsesComponentsV2: true}, want: true},
		{name: "placed dropdown", data: multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, Components: []component.Component{row(dropdownNode())}}, want: true},
		{name: "text and placements", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{text("a"), row(panelBtn(1))}}},
		{name: "a placed panel left", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(panelBtn(1))}}, panels: []database.PanelWithCustomization{testPanel(1, "One", "c1")}},
		{name: "panels left to append", data: multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(panelBtn(2))}}, panels: []database.PanelWithCustomization{testPanel(1, "One", "c1")}},
		{name: "classic", data: multiPanelMessageData{Embed: embed.NewEmbed()}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, tt.data.rendersEmpty(tt.panels))
		})
	}
}

func rowButtons(t *testing.T, c component.Component) []component.Button {
	t.Helper()

	r, ok := c.ComponentData.(component.ActionRow)
	require.True(t, ok)

	buttons := make([]component.Button, len(r.Components))
	for i, child := range r.Components {
		buttons[i], ok = child.ComponentData.(component.Button)
		require.True(t, ok)
	}
	return buttons
}

func menuItems(t *testing.T, c component.Component) []component.MenuActionItem {
	t.Helper()

	m, ok := c.ComponentData.(component.OverflowMenu)
	require.True(t, ok)

	var items []component.MenuActionItem
	for _, group := range m.Groups {
		items = append(items, group.Components...)
	}
	return items
}

func TestBuildComponents_Classic(t *testing.T) {
	panels := []database.PanelWithCustomization{testPanel(1, "One", "c1"), testPanel(2, "Two", "c2")}

	t.Run("ignores any tree", func(t *testing.T) {
		d := multiPanelMessageData{Components: []component.Component{row(panelBtn(1))}}

		tree, system := d.buildComponents(panels)
		require.Nil(t, tree)
		require.Len(t, system, 1)
		require.Len(t, rowButtons(t, system[0]), 2)
	})

	t.Run("splits button rows at 5", func(t *testing.T) {
		many := make([]database.PanelWithCustomization, 11)
		for i := range many {
			many[i] = testPanel(i+1, "P", "c")
		}

		_, system := (&multiPanelMessageData{}).buildComponents(many)
		require.Len(t, system, 3)
		require.Len(t, rowButtons(t, system[0]), 5)
		require.Len(t, rowButtons(t, system[1]), 5)
		require.Len(t, rowButtons(t, system[2]), 1)
	})

	t.Run("exactly 5 panels is one row", func(t *testing.T) {
		five := []database.PanelWithCustomization{testPanel(1, "P", "a"), testPanel(2, "P", "b"), testPanel(3, "P", "c"), testPanel(4, "P", "d"), testPanel(5, "P", "e")}

		_, system := (&multiPanelMessageData{}).buildComponents(five)
		require.Len(t, system, 1)
	})

	t.Run("dropdown uses the configured placeholder", func(t *testing.T) {
		d := multiPanelMessageData{SelectMenu: true, SelectMenuPlaceholder: strPtr("Pick one")}

		_, system := d.buildComponents(panels)
		require.Len(t, system, 1)

		sm := system[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu)
		require.Equal(t, "multipanel", sm.CustomId)
		require.Equal(t, "Pick one", sm.Placeholder)
		require.Len(t, sm.Options, 2)
	})

	t.Run("dropdown falls back to the default placeholder", func(t *testing.T) {
		d := multiPanelMessageData{SelectMenu: true}

		_, system := d.buildComponents(panels)
		sm := system[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu)
		require.Equal(t, "Select a topic...", sm.Placeholder)
	})

	t.Run("no panels appends nothing", func(t *testing.T) {
		tree, system := (&multiPanelMessageData{}).buildComponents(nil)
		require.Nil(t, tree)
		require.Nil(t, system)
	})
}

func TestBuildPanelSelectOptions(t *testing.T) {
	blank := testPanel(1, "One", "c1")
	blank.Description = strPtr("")
	described := testPanel(2, "Two", "c2")
	described.Description = strPtr("About two")

	options := buildPanelSelectOptions([]database.PanelWithCustomization{blank, described, testPanel(3, "Three", "c3")})
	require.Len(t, options, 3)
	require.Nil(t, options[0].Description)
	require.Equal(t, strPtr("About two"), options[1].Description)
	require.Nil(t, options[2].Description)
}

func TestBuildComponents_V2(t *testing.T) {
	panels := []database.PanelWithCustomization{testPanel(1, "One", "c1"), testPanel(2, "Two", "c2"), testPanel(3, "Three", "c3")}

	t.Run("placed panels resolved, rest appended", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{text("intro"), row(panelBtn(2))}}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 2)

		placed := rowButtons(t, tree[1])
		require.Len(t, placed, 1)
		require.Equal(t, "c2", placed[0].CustomId)
		require.Equal(t, "Two", placed[0].Label)

		require.Len(t, system, 1)
		appended := rowButtons(t, system[0])
		require.Len(t, appended, 2)
		require.Equal(t, "c1", appended[0].CustomId)
		require.Equal(t, "c3", appended[1].CustomId)
	})

	t.Run("panel buttons in sections are resolved", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			section(panelBtn(2), text("side")),
			container(section(panelBtn(3), text("nested"))),
		}}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 2)

		accessory := tree[0].ComponentData.(component.Section).Accessory.ComponentData.(component.Button)
		require.Equal(t, "c2", accessory.CustomId)
		require.Equal(t, "Two", accessory.Label)

		nested := tree[1].ComponentData.(component.Container).Components[0].ComponentData.(component.Section).Accessory.ComponentData.(component.Button)
		require.Equal(t, "c3", nested.CustomId)
		require.Equal(t, "Three", nested.Label)

		require.Len(t, system, 1)
		appended := rowButtons(t, system[0])
		require.Len(t, appended, 1)
		require.Equal(t, "c1", appended[0].CustomId)

		raw, err := json.Marshal(append(tree, system...))
		require.NoError(t, err)
		require.NotContains(t, string(raw), "panel:")
	})

	t.Run("everything placed appends nothing", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(panelBtn(1), panelBtn(2), panelBtn(3))}}

		_, system := d.buildComponents(panels)
		require.Nil(t, system)
	})

	t.Run("placed dropdown lists only unplaced panels", func(t *testing.T) {
		d := multiPanelMessageData{
			UsesComponentsV2: true,
			SelectMenu:       true,
			Components:       []component.Component{row(dropdownNode()), container(row(panelBtn(1)))},
		}

		tree, system := d.buildComponents(panels)
		require.Nil(t, system, "a placed dropdown replaces the appended one")
		require.Len(t, tree, 2)

		sm := tree[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu)
		require.Equal(t, "multipanel", sm.CustomId)
		require.Len(t, sm.Options, 2)
		require.Equal(t, "c2", sm.Options[0].Value)
		require.Equal(t, "c3", sm.Options[1].Value)
	})

	t.Run("dropdowns share the configured placeholder", func(t *testing.T) {
		placeholder := strPtr("Choose")

		placed := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, SelectMenuPlaceholder: placeholder, Components: []component.Component{row(dropdownNode())}}
		tree, _ := placed.buildComponents(panels)
		require.Equal(t, "Choose", tree[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu).Placeholder)

		appended := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, SelectMenuPlaceholder: placeholder}
		_, system := appended.buildComponents(panels)
		require.Equal(t, "Choose", system[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu).Placeholder)
	})

	t.Run("dropdown mode without a placed dropdown appends one", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, Components: []component.Component{text("hi"), row(panelBtn(1))}}

		_, system := d.buildComponents(panels)
		require.Len(t, system, 1)

		sm := system[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu)
		require.Len(t, sm.Options, 2)
	})

	t.Run("empty dropdown dropped with its row", func(t *testing.T) {
		d := multiPanelMessageData{
			UsesComponentsV2: true,
			SelectMenu:       true,
			Components:       []component.Component{text("hi"), row(dropdownNode()), row(panelBtn(1), panelBtn(2), panelBtn(3))},
		}

		tree, system := d.buildComponents(panels)
		require.Nil(t, system)
		require.Len(t, tree, 2)
		require.Equal(t, component.ComponentTextDisplay, tree[0].Type)
		require.Equal(t, component.ComponentActionRow, tree[1].Type)
	})

	t.Run("a placed dropdown is dropped in button mode", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{text("hi"), row(dropdownNode())}}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 1)
		require.Len(t, system, 1)
		require.Len(t, rowButtons(t, system[0]), 3)
	})

	t.Run("a second dropdown is dropped", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, Components: []component.Component{row(dropdownNode()), row(dropdownNode())}}

		tree, _ := d.buildComponents(panels)
		require.Len(t, tree, 1)
	})

	t.Run("stale placement dropped with what it empties", func(t *testing.T) {
		d := multiPanelMessageData{
			UsesComponentsV2: true,
			Components: []component.Component{
				text("hi"),
				row(panelBtn(99)),
				container(row(panelBtn(98))),
				section(panelBtn(97), text("side")),
				row(panelBtn(98), panelBtn(1)),
			},
		}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 2)
		require.Equal(t, component.ComponentTextDisplay, tree[0].Type)
		require.Len(t, rowButtons(t, tree[1]), 1)
		require.Len(t, rowButtons(t, system[0]), 2)
	})

	t.Run("a panel placed twice is only resolved once", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{row(panelBtn(1)), row(panelBtn(1))}}

		tree, _ := d.buildComponents(panels)
		require.Len(t, tree, 1)
	})

	t.Run("panel items resolved in place", func(t *testing.T) {
		described := testPanel(2, "", "c2")
		described.Title = "Two title"
		described.ButtonStyle = int(component.ButtonStyleDanger)
		described.Disabled = true
		described.EmojiName = strPtr("🎫")
		described.Description = strPtr("About two")

		named := testPanel(3, "", "c3")
		named.Name = strPtr("Three name")

		custom := testPanel(1, "One", "c1")
		custom.ButtonStyle = int(component.ButtonStyleSuccess)
		custom.CustomLabel = strPtr("Custom one")
		custom.Description = strPtr("")

		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			section(menu(menuPanel(2), menuLink("Docs", "https://example.com")), text("side")),
			row(menuGroups(
				component.OverflowMenuGroup{Label: strPtr("More"), Components: []component.MenuActionItem{menuPanel(3)}},
				component.OverflowMenuGroup{Components: []component.MenuActionItem{menuPanel(1)}},
			)),
		}}

		tree, system := d.buildComponents([]database.PanelWithCustomization{custom, described, named})
		require.Nil(t, system)
		require.Len(t, tree, 2)

		require.Equal(t, []component.MenuActionItem{
			{Label: "Two title", CustomId: "c2", Style: component.MenuActionItemStyleDanger, Description: strPtr("About two"), Emoji: &emoji.Emoji{Name: "🎫"}, Disabled: true},
			menuLink("Docs", "https://example.com"),
		}, menuItems(t, tree[0].ComponentData.(component.Section).Accessory))

		rowMenu := tree[1].ComponentData.(component.ActionRow).Components[0]
		require.Equal(t, strPtr("More"), rowMenu.ComponentData.(component.OverflowMenu).Groups[0].Label)
		require.Equal(t, []component.MenuActionItem{
			{Label: "Three name", CustomId: "c3", Style: component.MenuActionItemStyleDefault},
			{Label: "Custom one", CustomId: "c1", Style: component.MenuActionItemStyleDefault},
		}, menuItems(t, rowMenu))
	})

	t.Run("stale and repeated items dropped with what they empty", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			row(panelBtn(1), menuGroups(
				component.OverflowMenuGroup{Label: strPtr("Gone"), Components: []component.MenuActionItem{menuPanel(99), menuPanel(1)}},
				component.OverflowMenuGroup{Components: []component.MenuActionItem{menuPanel(2), menuPanel(2)}},
			)),
			section(menu(menuPanel(98)), text("side")),
			row(menu(menuPanel(97))),
			container(row(menu(menuPanel(96))), text("kept")),
		}}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 2)

		first := tree[0].ComponentData.(component.ActionRow).Components
		require.Len(t, first, 2)
		require.Equal(t, "c1", first[0].ComponentData.(component.Button).CustomId)

		groups := first[1].ComponentData.(component.OverflowMenu).Groups
		require.Len(t, groups, 1)
		require.Len(t, groups[0].Components, 1)
		require.Equal(t, "c2", groups[0].Components[0].CustomId)

		require.Len(t, tree[1].ComponentData.(component.Container).Components, 1)

		require.Len(t, system, 1)
		require.Equal(t, "c3", rowButtons(t, system[0])[0].CustomId)
	})

	t.Run("link button and link accessory kept", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			row(linkBtn("Docs", "https://example.com")),
			section(linkBtn("More", "https://example.com/more"), text("side")),
			section(thumb("https://example.com/a.png"), text("pic")),
			gallery("https://example.com/1.png"),
			component.BuildSeparator(component.Separator{}),
		}}

		tree, _ := d.buildComponents(panels)
		require.Len(t, tree, 5)
	})

	t.Run("panels placed inside collapsible items resolved, rest appended", func(t *testing.T) {
		expanded := true
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			collapsible(
				component.CollapsibleItem{Label: "FAQ", Description: strPtr("About"), Expanded: &expanded, Components: []component.Component{text("a"), row(panelBtn(2))}},
				collapsibleItem("More", section(menu(menuPanel(3)), text("b"))),
			),
		}}

		tree, system := d.buildComponents(panels)
		require.Len(t, tree, 1)

		items := tree[0].ComponentData.(component.Collapsible).Items
		require.Len(t, items, 2)
		require.Equal(t, "FAQ", items[0].Label)
		require.Equal(t, strPtr("About"), items[0].Description)
		require.Equal(t, &expanded, items[0].Expanded)
		require.Equal(t, "c2", rowButtons(t, items[0].Components[1])[0].CustomId)
		require.Equal(t, "c3", menuItems(t, items[1].Components[0].ComponentData.(component.Section).Accessory)[0].CustomId)

		require.Len(t, system, 1)
		appended := rowButtons(t, system[0])
		require.Len(t, appended, 1)
		require.Equal(t, "c1", appended[0].CustomId)
	})

	t.Run("dropdown inside a collapsible item lists only unplaced panels", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: true, Components: []component.Component{
			container(collapsible(collapsibleItem("Pick", row(dropdownNode())), collapsibleItem("Direct", row(panelBtn(1))))),
		}}

		tree, system := d.buildComponents(panels)
		require.Nil(t, system)
		require.Len(t, tree, 1)

		items := tree[0].ComponentData.(component.Container).Components[0].ComponentData.(component.Collapsible).Items
		sm := items[0].Components[0].ComponentData.(component.ActionRow).Components[0].ComponentData.(component.SelectMenu)
		require.Len(t, sm.Options, 2)
		require.Equal(t, "c2", sm.Options[0].Value)
		require.Equal(t, "c3", sm.Options[1].Value)
	})

	t.Run("stale placements drop emptied items and collapsibles", func(t *testing.T) {
		d := multiPanelMessageData{UsesComponentsV2: true, Components: []component.Component{
			collapsible(collapsibleItem("Gone", row(panelBtn(99))), collapsibleItem("Kept", text("a"), row(panelBtn(98)))),
			collapsible(collapsibleItem("Gone", row(panelBtn(97)))),
			container(collapsible(collapsibleItem("Gone", section(panelBtn(96), text("b"))))),
		}}

		tree, system := d.buildComponents(panels)
		require.Equal(t, []component.Component{collapsible(collapsibleItem("Kept", text("a")))}, tree)
		require.Len(t, rowButtons(t, system[0]), 3)
	})
}

func TestBuildComponents_NoMarkerReachesDiscord(t *testing.T) {
	panels := []database.PanelWithCustomization{testPanel(1, "One", "c1"), testPanel(2, "Two", "c2")}

	hostile := []component.Component{
		row(panelBtn(1), panelBtn(99)),
		row(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStylePrimary, CustomId: "panel:abc"})),
		row(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStylePrimary, CustomId: "panel:01"})),
		row(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStylePrimary, CustomId: "close"})),
		row(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStyleLink, CustomId: "panel:2", Url: strPtr("https://example.com")})),
		container(row(panelBtn(98)), section(panelBtn(97), text("a")), row(panelBtn(2))),
		section(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStylePrimary, CustomId: "panel:5"}), text("a")),
		row(component.BuildSelectMenu(component.SelectMenu{CustomId: "something-else"})),
		row(menu(
			menuPanel(99),
			component.MenuActionItem{Label: "x", CustomId: "panel:abc"},
			component.MenuActionItem{Label: "x", CustomId: "close"},
			component.MenuActionItem{Label: "x", Style: component.MenuActionItemStyleLink, CustomId: "panel:2", Url: strPtr("https://example.com")},
			component.MenuActionItem{Label: "x", Style: component.MenuActionItemStyleDefault, Url: strPtr("https://example.com/close")},
			menuOwnPanel(),
		)),
		section(menu(menuPanel(5)), text("a")),
		collapsible(
			collapsibleItem("x", row(panelBtn(99)), section(panelBtn(97), text("a"))),
			collapsibleItem("y", row(menu(menuPanel(5), component.MenuActionItem{Label: "x", CustomId: "close"})), component.BuildFile(component.File{})),
		),
		container(collapsible(collapsibleItem("z", row(panelBtn(98)), row(component.BuildButton(component.Button{Label: "x", Style: component.ButtonStylePrimary, CustomId: "close"}))))),
		component.BuildLabel(component.Label{Label: "x"}),
		component.Component{Type: component.ComponentInputText, ComponentData: component.InputText{}},
		component.BuildFile(component.File{}),
	}

	for _, dropdownMode := range []bool{false, true} {
		d := multiPanelMessageData{UsesComponentsV2: true, SelectMenu: dropdownMode, Components: hostile}

		tree, system := d.buildComponents(panels)

		raw, err := json.Marshal(append(tree, system...))
		require.NoError(t, err)

		require.False(t, strings.Contains(string(raw), "panel:"), "marker leaked into the outgoing payload: %s", raw)
		require.NotContains(t, string(raw), `"custom_id":"close"`)
		require.NotContains(t, string(raw), "something-else")
		require.NotContains(t, string(raw), "example.com/close")
		require.NotContains(t, string(raw), `"type":25`)
		require.NotContains(t, string(raw), `"type":19`)
		require.NotContains(t, string(raw), `"type":13`)
		require.NotContains(t, string(raw), `"type":24`)
	}
}

func TestMapComponentTree_DropsParentsThatCannotRender(t *testing.T) {
	dropAll := func(component.Component) (component.Component, bool) { return component.Component{}, false }
	keepAll := func(c component.Component) (component.Component, bool) { return c, true }

	dropText := func(c component.Component) (component.Component, bool) {
		_, isText := c.ComponentData.(component.TextDisplay)
		return c, !isText
	}

	separator := component.BuildSeparator(component.Separator{})
	tree := []component.Component{
		container(row(linkBtn("Go", "https://example.com"))),
		section(thumb("https://example.com/a.png"), text("a")),
		collapsible(collapsibleItem("A", text("a")), collapsibleItem("B", separator)),
	}

	require.Empty(t, mapComponentTree(tree, dropAll))
	require.Len(t, mapComponentTree(tree, keepAll), 3)
	require.Empty(t, mapComponentTree(nil, keepAll))

	require.Equal(t, []component.Component{collapsible(collapsibleItem("B", separator))}, mapComponentTree(tree[2:], dropText))
	require.Equal(t, collapsible(collapsibleItem("A", text("a")), collapsibleItem("B", separator)), tree[2], "the input is not mutated")
}

func TestCorruptStoredTreeStaysComponentsV2(t *testing.T) {
	log.Logger = zap.NewNop()

	corrupt := strPtr("{not json")
	valid := strPtr(`[{"type":10,"content":"hi"}]`)

	t.Run("panel", func(t *testing.T) {
		tests := []struct {
			name           string
			components     *string
			wantComponents int
		}{
			{"corrupt tree renders empty", corrupt, 0},
			{"wrong json shape renders empty", strPtr(`{"a":1}`), 0},
			{"null column is an empty tree", nil, 0},
			{"valid tree is kept", valid, 1},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				data := panelIntoMessageData(database.Panel{MessageUsesComponentsV2: true, MessageComponents: tt.components, CustomId: "open"}, false)
				require.True(t, data.UsesComponentsV2)
				require.Len(t, data.Components, tt.wantComponents)

				edit := data.buildEditData()
				require.NotZero(t, edit.Flags)
				require.Empty(t, edit.Embeds)
				require.Len(t, edit.Components, tt.wantComponents+1, "the open ticket row is still rendered")
			})
		}
	})

	t.Run("multi-panel", func(t *testing.T) {
		tests := []struct {
			name           string
			components     *string
			wantComponents int
		}{
			{"corrupt tree renders empty", corrupt, 0},
			{"valid tree is kept", valid, 1},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				data := multiPanelIntoMessageData(database.MultiPanel{UsesComponentsV2: true, Components: tt.components}, footerPolicy{})
				require.True(t, data.UsesComponentsV2)
				require.Nil(t, data.Embed)
				require.Len(t, data.Components, tt.wantComponents)

				tree, system := data.buildComponents([]database.PanelWithCustomization{testPanel(1, "One", "c1")})
				require.Len(t, tree, tt.wantComponents)
				require.Len(t, system, 1, "the system rows still render")
			})
		}
	})

	t.Run("a classic panel is unaffected", func(t *testing.T) {
		data := panelIntoMessageData(database.Panel{MessageComponents: corrupt}, false)
		require.False(t, data.UsesComponentsV2)
	})
}

func TestComponentsToStore(t *testing.T) {
	stored := `[{"type":10,"content":"stored"}]`

	tests := []struct {
		name   string
		usesV2 bool
		tree   []component.Component
		stored *string
		want   *string
	}{
		{name: "classic keeps the stored tree", tree: texts(1), stored: &stored, want: &stored},
		{name: "classic ignores a submitted tree", tree: []component.Component{text("submitted")}, stored: &stored, want: &stored},
		{name: "classic with nothing stored stays null", tree: texts(1), stored: nil, want: nil},
		{name: "classic keeps the stored tree", tree: nil, stored: &stored, want: &stored},
		{name: "v2 replaces the stored tree", usesV2: true, tree: []component.Component{text("submitted")}, stored: &stored, want: strPtr(`[{"type":10,"content":"submitted"}]`)},
		{name: "v2 with no tree stores an empty array", usesV2: true, tree: nil, stored: &stored, want: strPtr("[]")},
		{name: "v2 with nothing stored", usesV2: true, tree: []component.Component{text("submitted")}, want: strPtr(`[{"type":10,"content":"submitted"}]`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := componentsToStore(tt.usesV2, tt.tree, tt.stored)
			require.NoError(t, err)

			if tt.want == nil {
				require.Nil(t, got)
				return
			}

			require.NotNil(t, got)
			require.JSONEq(t, *tt.want, *got)
		})
	}
}
