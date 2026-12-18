import { useEffect, useRef, useState, type FC } from "react";
import { flushSync } from "react-dom";
import { useQueryClient } from "@tanstack/react-query";
import { apiClient, SKIP_ERROR_TOAST } from "@/lib/api";
import { collectEmbedUrlErrors, embedUrlError } from "@/lib/embed-url";
import {
  guildKeys,
  useGuildEmojis,
  useGuildPanels,
  useGuildPremium,
} from "@/hooks/queries/useGuild";
import { useParams, useNavigate } from "react-router";

import { getGuildById } from "@/stores/auth";
import { toast } from "sonner";
import { MainLayout } from "@/pages/layout/Main";
import { useGuildStore } from "@/stores/guild";
import type { MultiPanel, MultiPanelPanelEntry } from "@/types";
import Collapsible from "@/components/Collapsible";
import { prepareMultiPanelForApi } from "@/lib/panel-payload";
import { scrollToFirstMissingField } from "@/lib/scroll-to-missing";
import MultiSelect from "@/components/MultiSelect";
import Select from "@/components/Select";
import TextInput from "@/components/TextInput";
import ColourSelect from "@/components/ColourSelect";
import { embedColourHex } from "@/lib/colour";
import Textarea from "@/components/Textarea";
import PanelPreview from "@/components/PanelPreview";
import DateTimePicker from "@/components/DateTimePicker";
import Button from "@/components/Button";
import FeatureLockBanner from "@/components/FeatureLockBanner";
import PremiumGate from "@/components/PremiumGate";
import ConfirmModal from "@/components/modals/ConfirmModal";
import { useMutationGuard } from "@/hooks/useMutationGuard";
import { useFeatureLock } from "@/hooks/useFeatureLock";
import { FEATURE_PANELS } from "@/lib/feature-flags";
import { BRANDING_FOOTER_TEXT } from "@/lib/constants";
import { parseEmbedTimestamp, serializeEmbedTimestamp } from "@/lib/embed-timestamp";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faSave, faExclamationTriangle } from "@fortawesome/free-solid-svg-icons";
import Slider from "@/components/Slider";
import EmojiPicker from "@/components/EmojiPicker";
import { sortGuildChannels } from "@/lib/guild-channels";
import { PANEL_MESSAGE_INFO } from "@/constants/panelChannelInfo";
import MultiPanelInfoModal from "@/components/modals/MultiPanelInfoModal";
import { EMBED_LIMITS } from "@/constants/embedLimits";
import EmbedCharacterTotal from "@/components/EmbedCharacterTotal";
import EmbedFieldsEditor from "@/components/EmbedFieldsEditor";
import { useApiErrorHandler } from "@/hooks/useApiErrorHandler";
import ComponentsV2Section from "@/components/component-builder/ComponentsV2Section";
import {
  MAX_BUTTON_LABEL_LENGTH,
  MAX_MENU_DESCRIPTION_LENGTH,
  fromApiComponents,
  getPlacedPanelIds,
  hasPanelSelectBlock,
  multiPanelReserved,
  prunePlacedPanels,
  removePanelSelectBlock,
  toApiComponents,
  validateComponentTree,
  type ClassicConversionSource,
  type V2Component,
} from "@/lib/component-tree";

const defaultEmbed = {
  author: {},
  colour: "#5865f2",
  fields: [],
  footer: {},
};

const MultiPanelsPage: FC = () => {
  const navigate = useNavigate();
  let { guildId, panelId } = useParams();
  guildId = guildId!;
  panelId = panelId!;

  const { selectGuild, selectedGuild } = useGuildStore();
  const queryClient = useQueryClient();

  const { locked: polledLock } = useFeatureLock(FEATURE_PANELS, guildId);
  const [forcedLock, setForcedLock] = useState(false);
  const handleApiError = useApiErrorHandler(
    "Panel management is temporarily unavailable. Please try again shortly.",
    setForcedLock,
  );
  const isLocked = forcedLock || polledLock === true;

  // Announce the lock lifting mid-session (e.g. a flag re-enabled while this page
  // is open). The banner's own aria-live region only reliably announces the
  // unlocked-to-locked transition (see FeatureLockBanner), so the reverse gets a
  // toast instead. Guarded so it never fires on mount, only on a genuine flip.
  const previousLockRef = useRef(isLocked);
  useEffect(() => {
    if (previousLockRef.current && !isLocked) {
      toast.success("Panel changes are available again.");
    }
    previousLockRef.current = isLocked;
  }, [isLocked]);

  useEffect(() => {
    // Load guild from storage to get the name and check permissions
    const guild = getGuildById(guildId);
    if (guild) {
      // Only select guild if it's not already selected or if it's a different guild
      // This prevents overwriting channels/roles/teams data that parent component fetched
      if (!selectedGuild || selectedGuild.id !== guild.id) {
        selectGuild(guild);
      }

      if (guild.permission_level < 2) {
        toast.warning(
          "You do not have permission to manage this server's panels. Please contact an administrator.",
        );
      }
    }
  }, [guildId, selectGuild, selectedGuild]);

  const sortedChannels = sortGuildChannels(selectedGuild?.channels || []);
  const existingChannelIds = new Set((selectedGuild?.channels ?? []).map((c) => c.id));
  const channelsLoaded = (selectedGuild?.channels?.length ?? 0) > 0;

  const [multiPanelInfoOpen, setMultiPanelInfoOpen] = useState(false);
  const [saveAttempted, setSaveAttempted] = useState(false);
  const [multiPanel, setMultiPanel] = useState<MultiPanel | null>(null);
  const [componentTree, setComponentTree] = useState<V2Component[]>([]);
  const [downgradeConfirmOpen, setDowngradeConfirmOpen] = useState(false);
  const { isSubmitting, guard } = useMutationGuard();
  const originalV2Ref = useRef(false);
  const { data: panels = [] } = useGuildPanels(guildId);
  const { data: guildEmojis = [] } = useGuildEmojis(guildId, true);
  const { data: premiumState = null } = useGuildPremium(guildId, false);
  const { data: brandingPremium = null } = useGuildPremium(guildId, true);
  const showBrandingFooter = !brandingPremium?.premium;

  const getPanelById = (id: number) => panels.find((p) => p.panel_id === id);

  const getPreviewButtons = () =>
    (multiPanel?.panels ?? []).flatMap((entry) => {
      const p = getPanelById(entry.panel_id);
      if (!p) return [];
      const customEmojiName = entry.custom_emoji_name || undefined;
      const customEmojiId =
        entry.custom_emoji_id && entry.custom_emoji_id !== "null"
          ? entry.custom_emoji_id
          : undefined;
      const hasCustomEmoji = !!(customEmojiName || customEmojiId);
      const customGuildEmoji = customEmojiId
        ? guildEmojis.find((e) => e.id === customEmojiId)
        : undefined;
      return [
        {
          ...p,
          button_label: entry.custom_label || p.button_label,
          emote: hasCustomEmoji ? (customEmojiName ?? "") : p.emote,
          emoji_id: hasCustomEmoji ? customEmojiId : p.emoji_id,
          emoji_animated: customGuildEmoji
            ? (customGuildEmoji.animated ?? false)
            : p.emoji_animated,
          use_custom_emoji: hasCustomEmoji ? !!customEmojiId : p.use_custom_emoji,
          description: entry.description,
        },
      ];
    });

  const updatePanelCustomization = (
    panelId: number,
    field: keyof Omit<MultiPanelPanelEntry, "panel_id">,
    value: string | undefined,
  ) => {
    setMultiPanel((prev) => {
      if (!prev) return prev;
      return {
        ...prev,
        panels: prev.panels.map((p) =>
          p.panel_id === panelId ? { ...p, [field]: value || undefined } : p,
        ),
      };
    });
  };

  const panelNeedsLabel = (panelId: number) => {
    if (!multiPanel?.select_menu) return false;
    const panel = getPanelById(panelId);
    const entry = multiPanel?.panels.find((p) => p.panel_id === panelId);
    return !entry?.custom_label?.trim() && !panel?.button_label;
  };

  const labellessPanelCount = (multiPanel?.panels ?? []).filter((entry) =>
    panelNeedsLabel(entry.panel_id),
  ).length;
  const tooFewPanels = (multiPanel?.panels?.length ?? 0) < 2;
  const staleChannel =
    channelsLoaded && !!multiPanel?.channel_id && !existingChannelIds.has(multiPanel.channel_id);

  const embed = multiPanel?.embed;
  const isV2 = !!multiPanel?.uses_components_v2;
  const embedEmpty =
    !isV2 &&
    !!embed &&
    !embed.title?.trim() &&
    !embed.description?.trim() &&
    !embed.image_url?.trim() &&
    !embed.thumbnail_url?.trim();

  // Returns the message so the Save button can reuse the rules.
  const saveBlocker = () => {
    if (!multiPanel?.channel_id) return "Select a panel channel before saving the multi-panel.";
    if (staleChannel)
      return "The selected panel channel no longer exists or the bot can't view it.";
    if (tooFewPanels) return "Select at least two panels before saving the multi-panel.";
    if (multiPanel.panels.length > 15) return "Multi-panels cannot contain more than 15 panels.";
    if (labellessPanelCount > 0) return "Every dropdown panel needs a label.";
    if (embedEmpty) return "The embed cannot be empty.";

    const invalidUrls = isV2 ? [] : collectEmbedUrlErrors(multiPanel?.embed);
    if (invalidUrls.length > 0) {
      return `Fix these embed URLs before saving: ${invalidUrls.join(", ")}.`;
    }

    if (
      isV2 &&
      validateComponentTree(componentTree, {
        reserved,
        unplacedPanelCount,
      }).length > 0
    ) {
      return "Fix the problems in the message builder first.";
    }

    return null;
  };

  useEffect(() => {
    const fetchMultiPanel = async () => {
      try {
        const res = await apiClient.multiPanels.getById(guildId, panelId);
        const data = res.data.data;

        setMultiPanel({ ...data, embed: data.embed ?? defaultEmbed });
        originalV2Ref.current = data.uses_components_v2;
        const loaded = prunePlacedPanels(
          fromApiComponents(data.components),
          new Set(data.panels.map((p) => p.panel_id)),
        );
        setComponentTree(data.select_menu ? loaded : removePanelSelectBlock(loaded));
      } catch (error) {
        console.error("Failed to fetch multi panel:", error);
      }
    };

    fetchMultiPanel();
  }, [guildId, panelId, navigate]);

  const saveMultiPanel = async () => {
    if (!multiPanel) return;

    try {
      await apiClient.multiPanels.update(
        guildId,
        panelId,
        prepareMultiPanelForApi({
          ...multiPanel,
          components: multiPanel.uses_components_v2 ? toApiComponents(componentTree) : null,
        }),
        SKIP_ERROR_TOAST,
      );
      await queryClient.invalidateQueries({ queryKey: guildKeys.multiPanels(guildId) });
      toast.success("Multi Panel Edited");
      navigate(`/manage/${guildId}/panels`);
    } catch (error) {
      handleApiError(error, "Failed to save multi panel. Please try again.");
      console.error("Failed to edit multi panel:", error);
    }
  };

  const resolvedPanels = getPreviewButtons();
  const placedPanelIds = getPlacedPanelIds(componentTree);
  const menuItemPanelIds = getPlacedPanelIds(componentTree, true);
  const hasPlacedSelect = hasPanelSelectBlock(componentTree);
  const defaultRowPanels = hasPlacedSelect
    ? []
    : resolvedPanels.filter((p) => !placedPanelIds.has(p.panel_id));

  const toPickerPanel = (p: (typeof resolvedPanels)[number]) => ({
    panel_id: p.panel_id,
    label: p.name || p.title || `Panel ${p.panel_id}`,
  });
  const unplacedPickerPanels = resolvedPanels
    .filter((p) => !placedPanelIds.has(p.panel_id))
    .map(toPickerPanel);
  const unplacedPanelCount = (multiPanel?.panels ?? []).filter(
    (p) => !placedPanelIds.has(p.panel_id),
  ).length;

  const reserved = multiPanelReserved({
    selectMenu: !!multiPanel?.select_menu,
    hasPlacedSelect,
    panelCount: multiPanel?.panels.length ?? 0,
    placedCount: placedPanelIds.size,
  });
  const conversionReserved = multiPanelReserved({
    selectMenu: !!multiPanel?.select_menu,
    hasPlacedSelect: false,
    panelCount: multiPanel?.panels.length ?? 0,
    placedCount: 0,
  });

  const classicSource: ClassicConversionSource = {
    title: multiPanel?.embed.title,
    body: multiPanel?.embed.description,
    colourHex: embedColourHex(multiPanel?.embed.colour),
    imageUrl: multiPanel?.embed.image_url,
    thumbnailUrl: multiPanel?.embed.thumbnail_url,
    fields: multiPanel?.embed.fields,
    authorName: multiPanel?.embed.author?.name,
    authorUrl: multiPanel?.embed.author?.url,
    footerText: multiPanel?.embed.footer?.text,
  };
  const conversionNotes = [
    ...(classicSource.fields?.length ? ["Field layout is dropped; fields become plain text."] : []),
    ...(classicSource.authorName && multiPanel?.embed.author?.icon_url
      ? ["The author icon is dropped."]
      : []),
    ...(classicSource.footerText && multiPanel?.embed.footer?.icon_url
      ? ["The footer icon is dropped."]
      : []),
    ...(classicSource.title && multiPanel?.embed.url ? ["The title link is dropped."] : []),
    ...(multiPanel?.embed.timestamp ? ["The timestamp is dropped."] : []),
  ];

  return (
    <MainLayout
      title="Edit Multi-Panel"
      subtitle="Update this multi-panel's ticket settings and display options."
    >
      <FeatureLockBanner
        id="multipanel-lock-banner"
        locked={isLocked}
        featureLabel="Panel changes"
        existingLabel="panels"
      />
      <div className="mb-4 bg-gray-800 rounded-xl p-4">
        <div className="px-4">
          <TextInput
            label="Multi-Panel Name"
            descriptionId="multi-panel-name-help"
            placeholder="e.g. Support Categories"
            value={multiPanel?.name || ""}
            onChange={(e) => setMultiPanel((prev) => (prev ? { ...prev, name: e } : prev))}
            maxLength={100}
            showCount
          />
          <p id="multi-panel-name-help" className="text-xs text-gray-400 mt-1">
            Only shown in the dashboard.
          </p>
        </div>
      </div>
      <Collapsible
        title="Ticket Settings"
        subtitle="Configure the channel and display options"
        defaultOpen={true}
      >
        <div className="p-4 grid gap-4 grid-cols-1 sm:grid-cols-1 md:grid-cols-2 lg:grid-cols-3">
          <Select
            label="Panel Channel"
            info={PANEL_MESSAGE_INFO}
            required
            error={staleChannel}
            value={multiPanel?.channel_id || ""}
            options={sortedChannels}
            onChange={(e) =>
              setMultiPanel((prev) => (prev ? { ...prev, channel_id: e ?? prev.channel_id } : prev))
            }
          />
          <MultiSelect
            label="Panels"
            required
            missing={tooFewPanels}
            value={multiPanel?.panels?.map((p) => p.panel_id.toString()) || []}
            options={panels?.map((panel) => ({
              label: panel.name || panel.title,
              key: panel.panel_id.toString(),
              color: embedColourHex(panel.colour) ?? undefined,
            }))}
            onChange={(e) => {
              const newIds = e.map(Number);
              setComponentTree((tree) => prunePlacedPanels(tree, new Set(newIds)));
              setMultiPanel((prev) => {
                if (!prev) return prev;
                const existingById = Object.fromEntries(prev.panels.map((p) => [p.panel_id, p]));
                return {
                  ...prev,
                  panels: newIds.map((id) => existingById[id] ?? { panel_id: id }),
                };
              });
            }}
          />
        </div>
        <div className="p-4 grid gap-4 grid-cols-1 sm:grid-cols-1 md:grid-cols-2 lg:grid-cols-3">
          <Slider
            label="Use Dropdown Menu"
            value={multiPanel?.select_menu ?? false}
            onChange={(e) => {
              setMultiPanel((prev) => (prev ? { ...prev, select_menu: e } : prev));
              if (!e && hasPanelSelectBlock(componentTree)) {
                setComponentTree((prev) => removePanelSelectBlock(prev));
                toast.success("Removed the placed dropdown - dropdown mode is now off.");
              }
            }}
            onInfoClick={() => setMultiPanelInfoOpen(true)}
          />
          <TextInput
            label="Dropdown Placeholder Text"
            placeholder="e.g. Select a category"
            value={multiPanel?.select_menu_placeholder || ""}
            onChange={(e) =>
              setMultiPanel((prev) => (prev ? { ...prev, select_menu_placeholder: e } : prev))
            }
            disabled={!multiPanel?.select_menu}
          />
        </div>
      </Collapsible>
      <Collapsible
        title="Panel Customization (Optional)"
        subtitle="Override appearance for individual panels"
        defaultOpen={false}
      >
        <div className="p-4 flex flex-col gap-4">
          {multiPanel && multiPanel.panels && multiPanel.panels.length > 0 ? (
            multiPanel.panels.map((entry) => {
              const panel = getPanelById(entry.panel_id);
              const needsLabel = panelNeedsLabel(entry.panel_id);
              return (
                <div
                  key={entry.panel_id}
                  className="flex flex-col gap-3 p-3 border border-neutral-600 rounded"
                >
                  <span className="font-semibold text-sm">
                    {panel?.name || panel?.title || `Panel ${entry.panel_id}`}
                  </span>
                  <EmojiPicker
                    label="Custom Emoji"
                    value={entry.custom_emoji_id ? "" : entry.custom_emoji_name || ""}
                    guildEmojiId={entry.custom_emoji_id}
                    guildEmojis={guildEmojis}
                    onChange={(v, guildEmoji) => {
                      updatePanelCustomization(
                        entry.panel_id,
                        "custom_emoji_name",
                        guildEmoji ? guildEmoji.name : v,
                      );
                      updatePanelCustomization(entry.panel_id, "custom_emoji_id", guildEmoji?.id);
                    }}
                    placeholder={
                      panel && !panel.emoji_id && panel.emoji_name
                        ? panel.emoji_name
                        : "Leave empty to use default emoji"
                    }
                  />
                  <TextInput
                    label="Custom Label"
                    required={multiPanel.select_menu}
                    missing={needsLabel}
                    placeholder={panel?.button_label || "Leave empty to use default"}
                    value={entry.custom_label || ""}
                    maxLength={MAX_BUTTON_LABEL_LENGTH}
                    onChange={(v) => updatePanelCustomization(entry.panel_id, "custom_label", v)}
                  />
                  {(multiPanel.select_menu || (isV2 && menuItemPanelIds.has(entry.panel_id))) && (
                    <TextInput
                      label="Description"
                      placeholder="Optional description"
                      value={entry.description || ""}
                      maxLength={MAX_MENU_DESCRIPTION_LENGTH}
                      onChange={(v) => updatePanelCustomization(entry.panel_id, "description", v)}
                    />
                  )}
                </div>
              );
            })
          ) : (
            <p className="text-gray-400 text-sm italic">No panels selected for customization.</p>
          )}
        </div>
      </Collapsible>
      <Collapsible
        title="Panel Settings"
        subtitle="Configure the embed's appearance"
        defaultOpen={true}
      >
        {embedEmpty && (
          <div
            data-missing="true"
            className="mx-4 mb-4 flex items-center gap-2 px-3 py-2 bg-red-900/30 border border-red-500/40 rounded text-red-400 text-sm"
          >
            <FontAwesomeIcon icon={faExclamationTriangle} />
            <span>
              The embed needs a title, description, image or thumbnail. Discord rejects an empty
              embed.
            </span>
          </div>
        )}
        <div className="px-4 grid gap-4 grid-cols-1 sm:grid-cols-1 md:grid-cols-2">
          <ComponentsV2Section
            saveAttempted={saveAttempted}
            guildId={guildId}
            isV2={isV2}
            storedIsV2={originalV2Ref.current}
            onV2Change={(next) =>
              setMultiPanel((prev) => (prev ? { ...prev, uses_components_v2: next } : prev))
            }
            tree={componentTree}
            onTreeChange={setComponentTree}
            classicSource={classicSource}
            conversionNotes={conversionNotes}
            title="Panel Properties"
            previewTitle="Panel Preview"
            reserved={reserved}
            reservedNote={
              reserved === 0 ? undefined : "Some space is kept for the panel buttons or dropdown."
            }
            placement={{
              availablePanels: unplacedPickerPanels,
              unplacedPanelCount,
              conversionReserved,
              allPanels: resolvedPanels.map(toPickerPanel),
              selectMenuModeOn: !!multiPanel?.select_menu,
            }}
            preview={
              multiPanel && (
                <PanelPreview
                  type="welcome"
                  data={{ panel: multiPanel, buttons: defaultRowPanels }}
                  brandingFooter={showBrandingFooter}
                  messageMode="components_v2"
                  componentTree={componentTree}
                  panelsForPreview={resolvedPanels}
                />
              )
            }
          />

          {!isV2 && (
            <>
              <div className="pb-2 mb-5">
                <span className="text-xl font-semibold">Panel Properties</span>
                <div className="pt-2 grid gap-2 grid-cols-1 md:grid-cols-2">
                  <TextInput
                    label="Title"
                    placeholder="e.g. Open a ticket"
                    value={multiPanel?.embed.title || ""}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev ? { ...prev, embed: { ...prev.embed, title: e } } : prev,
                      )
                    }
                    maxLength={EMBED_LIMITS.TITLE}
                    showCount
                  />
                  <ColourSelect
                    nullable
                    clearable
                    label="Colour"
                    value={multiPanel?.embed ? embedColourHex(multiPanel.embed.colour) : "#5865f2"}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev
                          ? {
                              ...prev,
                              embed: { ...prev.embed, colour: e },
                            }
                          : prev,
                      )
                    }
                  />
                </div>
                <div className="py-2">
                  <TextInput
                    label="Title URL"
                    placeholder="e.g. https://example.com"
                    value={multiPanel?.embed?.url || ""}
                    error={embedUrlError(multiPanel?.embed?.url)}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev ? { ...prev, embed: { ...prev.embed, url: e } } : prev,
                      )
                    }
                    maxLength={EMBED_LIMITS.URL}
                  />
                </div>
                <div className="py-2">
                  <Textarea
                    label="Description"
                    value={multiPanel?.embed?.description || ""}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev ? { ...prev, embed: { ...prev.embed, description: e } } : prev,
                      )
                    }
                    max={EMBED_LIMITS.DESCRIPTION}
                  />
                </div>

                <Collapsible title="" subtitle="Author Settings" defaultOpen={false}>
                  <TextInput
                    label="Author Name"
                    placeholder="e.g. Support Team"
                    value={multiPanel?.embed?.author?.name || ""}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev
                          ? {
                              ...prev,
                              embed: {
                                ...prev.embed,
                                author: { ...prev.embed?.author, name: e },
                              },
                            }
                          : prev,
                      )
                    }
                    maxLength={EMBED_LIMITS.AUTHOR_NAME}
                    showCount
                  />
                  <div className="pt-2 grid gap-2 grid-cols-1 md:grid-cols-2">
                    <TextInput
                      label="Author Icon URL"
                      placeholder="e.g. https://example.com/icon.png"
                      value={multiPanel?.embed?.author?.icon_url || ""}
                      error={embedUrlError(multiPanel?.embed?.author?.icon_url)}
                      onChange={(e) =>
                        setMultiPanel((prev) =>
                          prev
                            ? {
                                ...prev,
                                embed: {
                                  ...prev.embed,
                                  author: { ...prev.embed?.author, icon_url: e },
                                },
                              }
                            : prev,
                        )
                      }
                      maxLength={EMBED_LIMITS.URL}
                    />
                    <TextInput
                      label="Author URL"
                      placeholder="e.g. https://example.com"
                      value={multiPanel?.embed?.author?.url || ""}
                      error={embedUrlError(multiPanel?.embed?.author?.url)}
                      onChange={(e) =>
                        setMultiPanel((prev) =>
                          prev
                            ? {
                                ...prev,
                                embed: {
                                  ...prev.embed,
                                  author: { ...prev.embed?.author, url: e },
                                },
                              }
                            : prev,
                        )
                      }
                      maxLength={EMBED_LIMITS.URL}
                    />
                  </div>
                </Collapsible>
                <Collapsible title="" subtitle="Images" defaultOpen={false}>
                  <TextInput
                    label="Thumbnail URL"
                    placeholder="e.g. https://example.com/thumbnail.png"
                    value={multiPanel?.embed?.thumbnail_url || ""}
                    error={embedUrlError(multiPanel?.embed?.thumbnail_url)}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev
                          ? {
                              ...prev,
                              embed: { ...prev.embed, thumbnail_url: e },
                            }
                          : prev,
                      )
                    }
                    maxLength={EMBED_LIMITS.URL}
                  />
                  <TextInput
                    label="Image URL"
                    placeholder="e.g. https://example.com/image.png"
                    value={multiPanel?.embed?.image_url || ""}
                    error={embedUrlError(multiPanel?.embed?.image_url)}
                    onChange={(e) =>
                      setMultiPanel((prev) =>
                        prev ? { ...prev, embed: { ...prev.embed, image_url: e } } : prev,
                      )
                    }
                    maxLength={EMBED_LIMITS.URL}
                  />
                </Collapsible>
                <Collapsible title="" subtitle="Footer Settings" defaultOpen={false}>
                  <PremiumGate
                    isPremium={!!premiumState?.premium}
                    feature="custom-footer"
                    description={`Without premium this footer is replaced with “${BRANDING_FOOTER_TEXT}”.`}
                    variant="overlay"
                  >
                    <Textarea
                      label="Footer Text"
                      placeholder="e.g. Support hours: 9am-5pm UTC"
                      value={multiPanel?.embed?.footer?.text || ""}
                      onChange={(e) =>
                        setMultiPanel((prev) =>
                          prev
                            ? {
                                ...prev,
                                embed: {
                                  ...prev.embed,
                                  footer: { ...prev.embed?.footer, text: e },
                                },
                              }
                            : prev,
                        )
                      }
                      max={EMBED_LIMITS.FOOTER_TEXT}
                    />
                    <TextInput
                      label="Footer Icon URL"
                      placeholder="e.g. https://example.com/footer-icon.png"
                      value={multiPanel?.embed?.footer?.icon_url || ""}
                      error={embedUrlError(multiPanel?.embed?.footer?.icon_url)}
                      onChange={(e) =>
                        setMultiPanel((prev) =>
                          prev
                            ? {
                                ...prev,
                                embed: {
                                  ...prev.embed,
                                  footer: { ...prev.embed?.footer, icon_url: e },
                                },
                              }
                            : prev,
                        )
                      }
                      maxLength={EMBED_LIMITS.URL}
                    />
                  </PremiumGate>
                  <DateTimePicker
                    label="Footer Timestamp"
                    value={parseEmbedTimestamp(multiPanel?.embed?.timestamp)}
                    onChange={(date) =>
                      setMultiPanel((prev) =>
                        prev
                          ? {
                              ...prev,
                              embed: { ...prev.embed, timestamp: serializeEmbedTimestamp(date) },
                            }
                          : prev,
                      )
                    }
                  />
                </Collapsible>
                <Collapsible title="" subtitle="Embed Fields" defaultOpen={false}>
                  <EmbedFieldsEditor
                    fields={multiPanel?.embed?.fields || []}
                    onChange={(fields) =>
                      setMultiPanel((prev) =>
                        prev ? { ...prev, embed: { ...prev.embed, fields } } : prev,
                      )
                    }
                  />
                </Collapsible>
                <EmbedCharacterTotal embed={multiPanel?.embed} />
              </div>

              <div>
                <span className="text-xl font-semibold">Panel Preview</span>
                {multiPanel && (
                  <PanelPreview
                    type="welcome"
                    data={{ panel: multiPanel, buttons: getPreviewButtons() }}
                    brandingFooter={showBrandingFooter}
                  />
                )}
              </div>
            </>
          )}
        </div>
      </Collapsible>
      {labellessPanelCount > 0 && (
        <div className="mt-4 flex items-center gap-2 px-3 py-2 bg-red-900/30 border border-red-500/40 rounded text-red-400 text-sm">
          <FontAwesomeIcon icon={faExclamationTriangle} />
          <span>
            {labellessPanelCount} panel{labellessPanelCount > 1 ? "s" : ""} still need
            {labellessPanelCount > 1 ? "" : "s"} a label for dropdown mode. Add one under Panel
            Customization.
          </span>
        </div>
      )}
      <Button
        variant="success"
        className="mt-4 text-sm font-medium"
        // Not natively disabled: the button is focused when this flips, and a disabled control drops focus.
        visuallyDisabled={isLocked || (saveAttempted && saveBlocker() !== null)}
        aria-describedby={isLocked ? "multipanel-lock-banner" : undefined}
        onClick={() => {
          // The guard drops a second save, but the repost dialog would still reopen.
          if (!multiPanel || isSubmitting) return;

          const blocker = saveBlocker();
          if (blocker) {
            // Flushed so the field errors it reveals exist when the first problem is located.
            flushSync(() => setSaveAttempted(true));
            scrollToFirstMissingField();
            toast.error(blocker);
            return;
          }

          const downgradingFromV2 = originalV2Ref.current && !multiPanel.uses_components_v2;
          if (downgradingFromV2) {
            setDowngradeConfirmOpen(true);
            return;
          }
          guard(saveMultiPanel);
        }}
      >
        <FontAwesomeIcon icon={faSave} className="mr-2" /> Save Changes
      </Button>
      <MultiPanelInfoModal
        isOpen={multiPanelInfoOpen}
        onClose={() => setMultiPanelInfoOpen(false)}
      />
      <ConfirmModal
        isOpen={downgradeConfirmOpen}
        onConfirm={() => {
          setDowngradeConfirmOpen(false);
          guard(saveMultiPanel);
        }}
        onCancel={() => setDowngradeConfirmOpen(false)}
        title="Switch back to classic?"
        message="This deletes the current message and posts a new one, which loses its place in the channel and its reactions."
        confirmText="Switch and repost"
        cancelText="Keep as is"
        confirmVariant="danger"
      />
    </MainLayout>
  );
};

export default MultiPanelsPage;
