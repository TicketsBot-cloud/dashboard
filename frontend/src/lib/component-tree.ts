import type { Panel } from "@/types";
import type { APIMessageTopLevelComponent } from "discord-api-types/v10";
import { HEADING_RE } from "@/lib/discord-markdown/rules";
import { intToColour } from "@/lib/colour";
import { isSafeUrl } from "@/lib/url";
import { AVATAR_PLACEHOLDER, previewAvatarUrl } from "@/lib/embed-avatar";
import { panelEmoteName } from "@/lib/panel-payload";

const DiscordComponentType = {
  ActionRow: 1,
  Button: 2,
  StringSelect: 3,
  Section: 9,
  TextDisplay: 10,
  Thumbnail: 11,
  MediaGallery: 12,
  Separator: 14,
  Container: 17,
  Collapsible: 24,
  OverflowMenu: 25,
  MenuActionItem: 26,
} as const;

const ButtonStyle = {
  Primary: 1,
  Danger: 4,
  Link: 5,
} as const;

const MenuItemStyle = {
  Default: 1,
  Danger: 2,
  Link: 3,
} as const;

// The backend resolves these placeholder custom IDs into the real panel buttons and dropdown.
const PANEL_CUSTOM_ID_PREFIX = "panel:";
const PANEL_SELECT_CUSTOM_ID = "multipanel";
// A new panel has no id yet.
export const THIS_PANEL_ID = 0;

export const MAX_COMPONENTS = 40;
export const MAX_TEXT_CHARACTERS = 4000;
export const MAX_URL_LENGTH = 512;
export const MAX_ALT_TEXT_LENGTH = 1024;
export const MAX_BUTTON_LABEL_LENGTH = 80;
export const MAX_SECTION_TEXTS = 3;
export const MAX_GALLERY_ITEMS = 10;
export const MAX_ROW_BUTTONS = 5;
export const MAX_MENU_ITEMS = 8;
export const MAX_MENU_DESCRIPTION_LENGTH = 100;
export const MAX_COLLAPSIBLE_ITEMS = 10;
export const MAX_COLLAPSIBLE_TEXT_LENGTH = 100;

export const PANEL_MESSAGE_RESERVED = 2;

const WELCOME_FORM_RESERVED = 6;

export type V2ComponentType =
  | "container"
  | "collapsible"
  | "section"
  | "text_display"
  | "media_gallery"
  | "separator"
  | "button_row"
  | "panel_select";

interface V2Base {
  id: string;
}

export interface V2TextChild {
  id: string;
  content: string;
}

export type V2MenuItem =
  | { id: string; kind?: "link"; label: string; url: string; description?: string }
  | { id: string; kind: "panel"; panel_id: number };

export interface V2MenuGroup {
  id: string;
  label?: string;
  items: V2MenuItem[];
}

export interface V2OverflowMenu {
  kind: "overflow_menu";
  groups: V2MenuGroup[];
}

export type V2Accessory =
  | { kind: "thumbnail"; url: string; description?: string; spoiler?: boolean; size?: number }
  | { kind: "link_button"; label: string; url: string }
  | { kind: "panel_button"; panel_id: number }
  | V2OverflowMenu;

export interface V2Container extends V2Base {
  type: "container";
  accentColor?: string;
  spoiler?: boolean;
  components: V2Component[];
}

export interface V2CollapsibleItem {
  id: string;
  label: string;
  description?: string;
  expanded?: boolean;
  components: V2Component[];
}

export interface V2Collapsible extends V2Base {
  type: "collapsible";
  items: V2CollapsibleItem[];
}

export interface V2Section extends V2Base {
  type: "section";
  components: V2TextChild[];
  accessory?: V2Accessory;
}

export interface V2TextDisplay extends V2Base {
  type: "text_display";
  content: string;
}

export interface V2MediaGalleryItem {
  id: string;
  url: string;
  description?: string;
  spoiler?: boolean;
}

export interface V2MediaGallery extends V2Base {
  type: "media_gallery";
  items: V2MediaGalleryItem[];
}

export interface V2Separator extends V2Base {
  type: "separator";
  divider: boolean;
  spacing: 1 | 2;
}

export type V2ButtonRowButton =
  | { id: string; kind?: "link"; label: string; url: string }
  | { id: string; kind: "panel"; panel_id: number }
  | ({ id: string } & V2OverflowMenu);

export interface V2ButtonRow extends V2Base {
  type: "button_row";
  buttons: V2ButtonRowButton[];
}

export interface V2PanelSelect extends V2Base {
  type: "panel_select";
}

export type V2Component =
  | V2Container
  | V2Collapsible
  | V2Section
  | V2TextDisplay
  | V2MediaGallery
  | V2Separator
  | V2ButtonRow
  | V2PanelSelect;

function newId(): string {
  return crypto.randomUUID();
}

export function createEmptyBlock(type: V2ComponentType): V2Component {
  switch (type) {
    case "container":
      return { id: newId(), type: "container", components: [] };
    case "collapsible":
      return { id: newId(), type: "collapsible", items: [createCollapsibleItem()] };
    case "section":
      return { id: newId(), type: "section", components: [{ id: newId(), content: "" }] };
    case "text_display":
      return { id: newId(), type: "text_display", content: "" };
    case "media_gallery":
      return { id: newId(), type: "media_gallery", items: [] };
    case "separator":
      return { id: newId(), type: "separator", divider: true, spacing: 1 };
    case "button_row":
      return { id: newId(), type: "button_row", buttons: [{ id: newId(), label: "", url: "" }] };
    case "panel_select":
      return { id: newId(), type: "panel_select" };
  }
}

export function createCollapsibleItem(): V2CollapsibleItem {
  return { id: newId(), label: "", components: [] };
}

export function createMenuGroup(): V2MenuGroup {
  return { id: newId(), items: [{ id: newId(), label: "", url: "" }] };
}

export function createOverflowMenu(): V2OverflowMenu {
  return { kind: "overflow_menu", groups: [createMenuGroup()] };
}

export function blockLabel(type: V2ComponentType): string {
  switch (type) {
    case "container":
      return "Container";
    case "collapsible":
      return "Collapsible";
    case "section":
      return "Section";
    case "text_display":
      return "Text Display";
    case "media_gallery":
      return "Media Gallery";
    case "separator":
      return "Separator";
    case "button_row":
      return "Button Row";
    case "panel_select":
      return "Panel Select";
  }
}

function hexToColourInt(hex: string): number | undefined {
  const cleaned = hex.replace("#", "").trim();
  if (!/^[0-9a-fA-F]{6}$/.test(cleaned)) return undefined;
  return parseInt(cleaned, 16);
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type ApiComponent = Record<string, any>;

type PreviewPanel = Panel & { description?: string };

interface PreviewResolver {
  lookup: PreviewPanel[];
  selectOptions: Panel[];
  selectPlaceholder?: string;
}

function buildEmoji(p: Panel): { name: string; id?: string; animated?: boolean } | undefined {
  const emoteName = panelEmoteName(p.emote);
  if (p.use_custom_emoji) {
    return p.emoji_id ? { name: emoteName, id: p.emoji_id, animated: p.emoji_animated } : undefined;
  }
  return emoteName ? { name: emoteName } : undefined;
}

function resolvePanelButton(panelId: number, panels: Panel[]): ApiComponent | null {
  const p = panels.find((panel) => panel.panel_id === panelId);
  if (!p) return null;

  const emoji = buildEmoji(p);
  return {
    type: DiscordComponentType.Button,
    style: parseInt(p.button_style) || ButtonStyle.Primary,
    label: p.button_label || (emoji ? "" : "Open Ticket"),
    custom_id: "preview",
    ...(emoji ? { emoji } : {}),
    ...(p.disabled ? { disabled: true } : {}),
  };
}

function resolvePanelMenuItem(panelId: number, panels: PreviewPanel[]): ApiComponent | null {
  const p = panels.find((panel) => panel.panel_id === panelId);
  if (!p) return null;

  const emoji = buildEmoji(p);
  return {
    type: DiscordComponentType.MenuActionItem,
    style:
      parseInt(p.button_style) === ButtonStyle.Danger
        ? MenuItemStyle.Danger
        : MenuItemStyle.Default,
    label: [...(p.button_label || p.name || p.title)].slice(0, MAX_BUTTON_LABEL_LENGTH).join(""),
    custom_id: "preview",
    ...(emoji ? { emoji } : {}),
    ...(p.description ? { description: p.description } : {}),
    ...(p.disabled ? { disabled: true } : {}),
  };
}

function buildSelectOption(p: Panel) {
  const emoji = buildEmoji(p);
  return {
    value: String(p.panel_id),
    label: p.button_label || "Open Ticket",
    ...(emoji ? { emoji } : {}),
  };
}

function panelButtonWire(panelId: number): ApiComponent {
  return {
    type: DiscordComponentType.Button,
    style: ButtonStyle.Primary,
    custom_id: `${PANEL_CUSTOM_ID_PREFIX}${panelId}`,
  };
}

function linkButtonWire(label: string, url: string): ApiComponent {
  return { type: DiscordComponentType.Button, style: ButtonStyle.Link, label, url };
}

function menuItemWire(item: V2MenuItem, resolve?: PreviewResolver): ApiComponent | null {
  if (item.kind !== "panel") {
    return {
      type: DiscordComponentType.MenuActionItem,
      style: MenuItemStyle.Link,
      label: item.label,
      url: item.url,
      ...(notBlank(item.description) ? { description: item.description } : {}),
    };
  }
  if (resolve) return resolvePanelMenuItem(item.panel_id, resolve.lookup);
  return {
    type: DiscordComponentType.MenuActionItem,
    style: MenuItemStyle.Default,
    label: "",
    custom_id: `${PANEL_CUSTOM_ID_PREFIX}${item.panel_id}`,
  };
}

function overflowMenuWire(menu: V2OverflowMenu, resolve?: PreviewResolver): ApiComponent | null {
  const groups = menu.groups.flatMap((group) => {
    const components = group.items
      .map((item) => menuItemWire(item, resolve))
      .filter((c): c is ApiComponent => c !== null);
    if (components.length === 0) return [];
    return [{ ...(notBlank(group.label) ? { label: group.label } : {}), components }];
  });
  return groups.length > 0 ? { type: DiscordComponentType.OverflowMenu, groups } : null;
}

function parsePanelCustomId(
  c: ApiComponent,
  type: number = DiscordComponentType.Button,
): number | null {
  if (c?.type !== type || c.url !== undefined) return null;
  if (typeof c.custom_id !== "string") return null;
  const match = /^panel:(\d+)$/.exec(c.custom_id);
  return match ? Number(match[1]) : null;
}

function parseMenuItem(c: ApiComponent): V2MenuItem | null {
  const panelId = parsePanelCustomId(c, DiscordComponentType.MenuActionItem);
  if (panelId !== null) return { id: newId(), kind: "panel", panel_id: panelId };
  if (
    c?.type !== DiscordComponentType.MenuActionItem ||
    c.style !== MenuItemStyle.Link ||
    typeof c.url !== "string"
  ) {
    return null;
  }
  return {
    id: newId(),
    label: typeof c.label === "string" ? c.label : "",
    url: c.url,
    ...(typeof c.description === "string" ? { description: c.description } : {}),
  };
}

function parseOverflowMenu(c: ApiComponent): V2OverflowMenu | null {
  if (c?.type !== DiscordComponentType.OverflowMenu || !Array.isArray(c.groups)) return null;
  const groups: V2MenuGroup[] = [];
  for (const group of c.groups) {
    const items = (Array.isArray(group?.components) ? group.components : []).map(parseMenuItem);
    if (items.includes(null)) return null;
    groups.push({
      id: newId(),
      label: typeof group?.label === "string" ? group.label : undefined,
      items: items as V2MenuItem[],
    });
  }
  return { kind: "overflow_menu", groups };
}

function buildComponent(block: V2Component, resolve?: PreviewResolver): ApiComponent | null {
  const mediaUrl = (url: string) => (resolve ? previewAvatarUrl(url) : url);
  switch (block.type) {
    case "container": {
      const accentColor = block.accentColor ? hexToColourInt(block.accentColor) : undefined;
      return {
        type: DiscordComponentType.Container,
        components: block.components
          .map((child) => buildComponent(child, resolve))
          .filter((c): c is ApiComponent => c !== null),
        ...(accentColor !== undefined ? { accent_color: accentColor } : {}),
        ...(block.spoiler ? { spoiler: true } : {}),
      };
    }
    case "collapsible":
      return {
        type: DiscordComponentType.Collapsible,
        items: block.items.map((item) => ({
          ...(resolve ? { preview_key: item.id } : {}),
          label: item.label,
          ...(notBlank(item.description) ? { description: item.description } : {}),
          ...(item.expanded ? { expanded: true } : {}),
          components: item.components
            .map((child) => buildComponent(child, resolve))
            .filter((c): c is ApiComponent => c !== null),
        })),
      };
    case "section": {
      const section: ApiComponent = {
        type: DiscordComponentType.Section,
        components: block.components.map((child) => ({
          type: DiscordComponentType.TextDisplay,
          content: child.content,
        })),
      };
      // The backend's Section.Accessory cannot unmarshal a literal null, so the key is omitted.
      const accessory = block.accessory;
      if (accessory?.kind === "thumbnail") {
        section.accessory = {
          type: DiscordComponentType.Thumbnail,
          media: { url: mediaUrl(accessory.url) },
          ...(accessory.description ? { description: accessory.description } : {}),
          ...(accessory.spoiler ? { spoiler: true } : {}),
          ...(accessory.size ? { size: accessory.size } : {}),
        };
      } else if (accessory?.kind === "link_button") {
        section.accessory = linkButtonWire(accessory.label, accessory.url);
      } else if (accessory?.kind === "panel_button") {
        if (!resolve) {
          section.accessory = panelButtonWire(accessory.panel_id);
        } else {
          const resolved = resolvePanelButton(accessory.panel_id, resolve.lookup);
          if (resolved) section.accessory = resolved;
        }
      } else if (accessory?.kind === "overflow_menu") {
        const menu = overflowMenuWire(accessory, resolve);
        if (menu) section.accessory = menu;
      }
      return section;
    }
    case "text_display":
      return { type: DiscordComponentType.TextDisplay, content: block.content };
    case "media_gallery":
      return {
        type: DiscordComponentType.MediaGallery,
        items: block.items.map((item) => ({
          media: { url: mediaUrl(item.url) },
          ...(item.description ? { description: item.description } : {}),
          ...(item.spoiler ? { spoiler: true } : {}),
        })),
      };
    case "separator":
      return {
        type: DiscordComponentType.Separator,
        divider: block.divider,
        spacing: block.spacing,
      };
    case "button_row": {
      const buttons = block.buttons.flatMap((b): ApiComponent[] => {
        if (b.kind === "overflow_menu") {
          const menu = overflowMenuWire(b, resolve);
          return menu ? [menu] : [];
        }
        if (b.kind !== "panel") return [linkButtonWire(b.label, b.url)];
        if (!resolve) return [panelButtonWire(b.panel_id)];
        const resolved = resolvePanelButton(b.panel_id, resolve.lookup);
        return resolved ? [resolved] : [];
      });
      return { type: DiscordComponentType.ActionRow, components: buttons };
    }
    case "panel_select": {
      if (!resolve) {
        return {
          type: DiscordComponentType.ActionRow,
          components: [
            {
              type: DiscordComponentType.StringSelect,
              custom_id: PANEL_SELECT_CUSTOM_ID,
              options: [],
            },
          ],
        };
      }
      if (resolve.selectOptions.length === 0) return null;
      return {
        type: DiscordComponentType.ActionRow,
        components: [
          {
            type: DiscordComponentType.StringSelect,
            custom_id: "preview",
            placeholder: resolve.selectPlaceholder || "Select a topic...",
            options: resolve.selectOptions.map(buildSelectOption),
          },
        ],
      };
    }
  }
}

// Cast because discord-api-types' per-type literal interfaces can't be satisfied by a plain record.
export function toApiComponents(tree: V2Component[]): APIMessageTopLevelComponent[] {
  return tree.map((block) => buildComponent(block)) as unknown as APIMessageTopLevelComponent[];
}

export function toPreviewComponents(
  tree: V2Component[],
  panels: PreviewPanel[],
  selectPlaceholder?: string,
): APIMessageTopLevelComponent[] {
  const placedIds = getPlacedPanelIds(tree);
  const resolve: PreviewResolver = {
    lookup: panels,
    selectOptions: panels.filter((p) => !placedIds.has(p.panel_id)),
    selectPlaceholder,
  };
  return tree
    .map((block) => buildComponent(block, resolve))
    .filter((c): c is ApiComponent => c !== null) as unknown as APIMessageTopLevelComponent[];
}

export function fromApiComponents(raw: unknown): V2Component[] {
  let value: unknown = raw;

  if (typeof value === "string") {
    if (!value.trim()) return [];
    try {
      value = JSON.parse(value);
    } catch {
      return [];
    }
  }

  if (!Array.isArray(value)) return [];

  const result: V2Component[] = [];
  for (const node of value) {
    const parsed = fromApiComponent(node);
    if (parsed) result.push(parsed);
  }
  return result;
}

function fromApiComponent(node: unknown): V2Component | null {
  if (!node || typeof node !== "object") return null;
  const obj = node as ApiComponent;

  switch (obj.type) {
    case DiscordComponentType.Container: {
      const rawAccent = obj.accent_color;
      return {
        id: newId(),
        type: "container",
        accentColor: typeof rawAccent === "number" ? intToColour(rawAccent) : undefined,
        spoiler: !!obj.spoiler,
        components: fromApiComponents(obj.components),
      };
    }
    case DiscordComponentType.Collapsible:
      return {
        id: newId(),
        type: "collapsible",
        items: (Array.isArray(obj.items) ? obj.items : []).map((item: ApiComponent) => ({
          id: newId(),
          label: typeof item?.label === "string" ? item.label : "",
          description: typeof item?.description === "string" ? item.description : undefined,
          expanded: !!item?.expanded,
          components: fromApiComponents(item?.components),
        })),
      };
    case DiscordComponentType.Section: {
      const textChildren: V2TextChild[] = Array.isArray(obj.components)
        ? obj.components
            .filter((c: ApiComponent) => c && c.type === DiscordComponentType.TextDisplay)
            .map((c: ApiComponent) => ({
              id: newId(),
              content: typeof c.content === "string" ? c.content : "",
            }))
        : [];

      const accessoryRaw = obj.accessory;
      let accessory: V2Accessory | undefined;
      if (accessoryRaw && typeof accessoryRaw === "object") {
        const panelId = parsePanelCustomId(accessoryRaw);
        if (accessoryRaw.type === DiscordComponentType.Thumbnail && accessoryRaw.media?.url) {
          accessory = {
            kind: "thumbnail",
            url: accessoryRaw.media.url,
            description: accessoryRaw.description ?? undefined,
            spoiler: !!accessoryRaw.spoiler,
            size: [1, 2, 3, 4].includes(accessoryRaw.size) ? accessoryRaw.size : undefined,
          };
        } else if (
          accessoryRaw.type === DiscordComponentType.Button &&
          accessoryRaw.style === ButtonStyle.Link &&
          typeof accessoryRaw.url === "string"
        ) {
          accessory = {
            kind: "link_button",
            label: typeof accessoryRaw.label === "string" ? accessoryRaw.label : "",
            url: accessoryRaw.url,
          };
        } else if (panelId !== null) {
          accessory = { kind: "panel_button", panel_id: panelId };
        } else {
          accessory = parseOverflowMenu(accessoryRaw) ?? undefined;
        }
      }

      return { id: newId(), type: "section", components: textChildren, accessory };
    }
    case DiscordComponentType.TextDisplay:
      return {
        id: newId(),
        type: "text_display",
        content: typeof obj.content === "string" ? obj.content : "",
      };
    case DiscordComponentType.MediaGallery: {
      const items: V2MediaGalleryItem[] = Array.isArray(obj.items)
        ? obj.items
            .filter((i: ApiComponent) => i?.media?.url)
            .map((i: ApiComponent) => ({
              id: newId(),
              url: i.media.url,
              description: i.description ?? undefined,
              spoiler: !!i.spoiler,
            }))
        : [];
      return { id: newId(), type: "media_gallery", items };
    }
    case DiscordComponentType.Separator:
      return {
        id: newId(),
        type: "separator",
        divider: obj.divider ?? true,
        spacing: obj.spacing === 2 ? 2 : 1,
      };
    case DiscordComponentType.ActionRow: {
      const children = Array.isArray(obj.components) ? obj.components : [];

      if (
        children.length === 1 &&
        children[0]?.type === DiscordComponentType.StringSelect &&
        children[0]?.custom_id === PANEL_SELECT_CUSTOM_ID
      ) {
        return { id: newId(), type: "panel_select" };
      }

      const isLinkButton = (c: ApiComponent) =>
        c?.type === DiscordComponentType.Button &&
        c?.style === ButtonStyle.Link &&
        typeof c?.url === "string";

      const buttons = children.map((c: ApiComponent): V2ButtonRowButton | null => {
        const panelId = parsePanelCustomId(c);
        if (panelId !== null) return { id: newId(), kind: "panel", panel_id: panelId };
        if (isLinkButton(c)) {
          return { id: newId(), label: typeof c.label === "string" ? c.label : "", url: c.url };
        }
        const menu = parseOverflowMenu(c);
        return menu && { id: newId(), ...menu };
      });
      if (buttons.length === 0 || buttons.includes(null)) return null;

      return { id: newId(), type: "button_row", buttons: buttons as V2ButtonRowButton[] };
    }
    default:
      return null;
  }
}

const RE_FENCE = /```(?:([A-Za-z0-9+#._-]*)\n)?([\s\S]*?)```\n?/g;

export function splitOnHeadings(body: string): string[] {
  if (!body) return [];

  const fenceRanges: Array<{ start: number; end: number }> = [];
  for (const fence of body.matchAll(RE_FENCE)) {
    fenceRanges.push({ start: fence.index, end: fence.index + fence[0].length });
  }
  const isInsideFence = (offset: number) =>
    fenceRanges.some((range) => offset >= range.start && offset < range.end);

  const segments: string[] = [];
  let segmentStart = 0;
  let cursor = 0;

  for (const line of body.split("\n")) {
    const lineStart = cursor;
    cursor += line.length + 1;

    // Splitting at an indented # would turn it into a heading.
    if (!isInsideFence(lineStart) && line.startsWith("#") && HEADING_RE.test(line)) {
      const segment = body.slice(segmentStart, lineStart).replace(/\n$/, "");
      if (segment.trim()) segments.push(segment);
      segmentStart = lineStart;
    }
  }

  const last = body.slice(segmentStart).replace(/\n$/, "");
  if (last.trim()) segments.push(last);

  return segments;
}

export interface ClassicConversionSource {
  title?: string;
  body?: string;
  colourHex: string | null;
  imageUrl?: string;
  thumbnailUrl?: string;
  fields?: Array<{ name: string; value: string; inline?: boolean }>;
  authorName?: string;
  authorUrl?: string;
  footerText?: string;
  allowAvatarPlaceholder?: boolean;
}

function convertibleImageUrl(url: string | undefined, allowAvatarPlaceholder?: boolean): boolean {
  if (!url) return false;
  return isSafeUrl(url) || (!!allowAvatarPlaceholder && url === AVATAR_PLACEHOLDER);
}

// Discord's heading rule drops a trailing # and a leading # marker; escaping and bold keep them.
function classicTitleHeading(title: string): string {
  const escaped = title.replace(/^(\s*)(#{1,3})(?=\s|$)/, "$1\\$2");
  const heading = `### ${escaped}`;
  if (HEADING_RE.exec(heading)?.[2]?.trim() === escaped.trim() || escaped.includes("**")) {
    return heading;
  }

  return `### **${escaped.trim()}**`;
}

export function convertClassicToComponentsV2(
  source: ClassicConversionSource,
  maxBlocks: number,
): { tree: V2Component[]; folded: boolean } {
  const segments: string[] = [];

  if (source.title && source.title.trim().length > 0) {
    segments.push(classicTitleHeading(source.title));
  }

  for (const segment of splitOnHeadings(source.body ?? "")) {
    segments.push(segment);
  }

  if (source.fields && source.fields.length > 0) {
    segments.push(source.fields.map((f) => `**${f.name}**\n${f.value}`).join("\n\n"));
  }

  if (source.authorName && source.authorName.trim().length > 0) {
    const authorLine =
      source.authorUrl && isSafeUrl(source.authorUrl)
        ? `-# [${source.authorName}](${source.authorUrl})`
        : `-# ${source.authorName}`;
    if (segments.length === 0) {
      segments.push(authorLine);
    } else {
      segments[0] = `${authorLine}\n${segments[0]}`;
    }
  }

  if (source.footerText && source.footerText.trim().length > 0) {
    const footerLine = `-# ${source.footerText}`;
    if (segments.length === 0) {
      segments.push(footerLine);
    } else {
      segments[segments.length - 1] = `${segments[segments.length - 1]}\n${footerLine}`;
    }
  }

  const mediaItems: V2MediaGalleryItem[] = [];
  for (const url of [source.imageUrl, source.thumbnailUrl]) {
    if (url && convertibleImageUrl(url, source.allowAvatarPlaceholder))
      mediaItems.push({ id: newId(), url });
  }

  if (segments.length === 0 && mediaItems.length === 0) {
    return { tree: [], folded: false };
  }

  let textBlocks: V2TextDisplay[] = segments.map((content) => ({
    id: newId(),
    type: "text_display" as const,
    content,
  }));
  const mediaBlock: V2MediaGallery | null =
    mediaItems.length > 0 ? { id: newId(), type: "media_gallery", items: mediaItems } : null;

  const buildContainer = (): V2Container => ({
    id: newId(),
    type: "container",
    accentColor: source.colourHex ?? undefined,
    components: mediaBlock ? [...textBlocks, mediaBlock] : [...textBlocks],
  });

  let folded = false;
  let container = buildContainer();

  while (countBlocks([container]) > maxBlocks && textBlocks.length > 1) {
    const mergedContent = `${textBlocks[textBlocks.length - 2].content}\n\n${textBlocks[textBlocks.length - 1].content}`;
    textBlocks = [
      ...textBlocks.slice(0, -2),
      { id: newId(), type: "text_display", content: mergedContent },
    ];
    folded = true;
    container = buildContainer();
  }

  return { tree: [container], folded };
}

export function hasConvertibleClassicContent(source: ClassicConversionSource): boolean {
  return !!(
    source.title?.trim() ||
    source.body?.trim() ||
    source.fields?.length ||
    source.authorName?.trim() ||
    source.footerText?.trim() ||
    convertibleImageUrl(source.imageUrl, source.allowAvatarPlaceholder) ||
    convertibleImageUrl(source.thumbnailUrl, source.allowAvatarPlaceholder)
  );
}

export function applyClassicConversion(
  source: ClassicConversionSource,
  maxBlocks: number,
  setTree: (tree: V2Component[]) => void,
): { converted: boolean; folded: boolean } {
  const result = convertClassicToComponentsV2(source, maxBlocks);
  if (result.tree.length === 0) {
    return { converted: false, folded: false };
  }
  setTree(result.tree);
  return { converted: true, folded: result.folded };
}

export const countMenuItems = (groups: V2MenuGroup[]): number =>
  groups.reduce((sum, group) => sum + group.items.length, 0);

const countChild = (child: V2ButtonRowButton | V2Accessory): number =>
  child.kind === "overflow_menu" ? 1 + countMenuItems(child.groups) : 1;

export function countBlocks(tree: V2Component[]): number {
  let count = 0;
  for (const block of tree) {
    count++;
    if (block.type === "container") {
      count += countBlocks(block.components);
    } else if (block.type === "collapsible") {
      for (const item of block.items) count += countBlocks(item.components);
    } else if (block.type === "section") {
      count += block.components.length;
      if (block.accessory) count += countChild(block.accessory);
    } else if (block.type === "button_row") {
      for (const button of block.buttons) count += countChild(button);
    } else if (block.type === "panel_select") {
      count += 1;
    }
  }
  return count;
}

interface WelcomeButtonSettings {
  hide_close_button?: boolean;
  hide_close_with_reason_button?: boolean;
  hide_claim_button?: boolean;
  use_threads?: boolean;
}

export function visibleWelcomeButtons(panel: WelcomeButtonSettings) {
  return {
    close: !panel.hide_close_button,
    closeWithReason: !panel.hide_close_with_reason_button,
    claim: !panel.hide_claim_button && !panel.use_threads,
  };
}

export function welcomeReserved(panel: WelcomeButtonSettings): number {
  const { close, closeWithReason, claim } = visibleWelcomeButtons(panel);
  const buttons = Number(close) + Number(closeWithReason) + Number(claim);
  return WELCOME_FORM_RESERVED + (buttons > 0 ? buttons + 1 : 0);
}

export function multiPanelReserved(opts: {
  selectMenu: boolean;
  hasPlacedSelect: boolean;
  panelCount: number;
  placedCount: number;
}): number {
  const unplaced = Math.max(0, opts.panelCount - opts.placedCount);
  if (opts.hasPlacedSelect || unplaced === 0) return 0;
  if (opts.selectMenu) return 2;
  return Math.ceil(unplaced / MAX_ROW_BUTTONS) + unplaced;
}

export function getPlacedPanelIds(tree: V2Component[], menuItemsOnly = false): Set<number> {
  const ids = new Set<number>();

  const addChild = (child: V2ButtonRowButton | V2Accessory | V2MenuItem) => {
    if (child.kind === "panel" || child.kind === "panel_button") ids.add(child.panel_id);
    else if (child.kind === "overflow_menu") {
      for (const group of child.groups) group.items.forEach(addChild);
    }
  };
  const addPlaced = (child: V2ButtonRowButton | V2Accessory) => {
    if (!menuItemsOnly || child.kind === "overflow_menu") addChild(child);
  };

  const visit = (nodes: V2Component[]) => {
    for (const block of nodes) {
      if (block.type === "container") {
        visit(block.components);
      } else if (block.type === "collapsible") {
        for (const item of block.items) visit(item.components);
      } else if (block.type === "section") {
        if (block.accessory) addPlaced(block.accessory);
      } else if (block.type === "button_row") {
        block.buttons.forEach(addPlaced);
      }
    }
  };

  visit(tree);
  return ids;
}

export function hasPanelSelectBlock(tree: V2Component[]): boolean {
  return tree.some(
    (block) =>
      block.type === "panel_select" ||
      (block.type === "container" && hasPanelSelectBlock(block.components)) ||
      (block.type === "collapsible" &&
        block.items.some((item) => hasPanelSelectBlock(item.components))),
  );
}

export function removePanelSelectBlock(tree: V2Component[]): V2Component[] {
  return tree
    .filter((block) => block.type !== "panel_select")
    .map((block) => {
      if (block.type === "container") {
        return { ...block, components: removePanelSelectBlock(block.components) };
      }
      if (block.type === "collapsible") {
        return {
          ...block,
          items: block.items.map((item) => ({
            ...item,
            components: removePanelSelectBlock(item.components),
          })),
        };
      }
      return block;
    });
}

function pruneMenu<T extends V2OverflowMenu>(menu: T, validIds: Set<number>): T | null {
  let pruned = false;
  const groups = menu.groups.flatMap((group) => {
    const items = group.items.filter(
      (item) => item.kind !== "panel" || validIds.has(item.panel_id),
    );
    if (items.length === group.items.length) return [group];
    pruned = true;
    return items.length > 0 ? [{ ...group, items }] : [];
  });
  return pruned && groups.length === 0 ? null : { ...menu, groups };
}

export function prunePlacedPanels(tree: V2Component[], validIds: Set<number>): V2Component[] {
  const result: V2Component[] = [];
  for (const block of tree) {
    if (block.type === "container") {
      result.push({ ...block, components: prunePlacedPanels(block.components, validIds) });
    } else if (block.type === "collapsible") {
      result.push({
        ...block,
        items: block.items.map((item) => ({
          ...item,
          components: prunePlacedPanels(item.components, validIds),
        })),
      });
    } else if (block.type === "section") {
      const accessory = block.accessory;
      if (accessory?.kind === "overflow_menu") {
        result.push({ ...block, accessory: pruneMenu(accessory, validIds) ?? undefined });
      } else {
        const stale = accessory?.kind === "panel_button" && !validIds.has(accessory.panel_id);
        result.push(stale ? { ...block, accessory: undefined } : block);
      }
    } else if (block.type === "button_row") {
      const buttons = block.buttons.flatMap((b): V2ButtonRowButton[] => {
        if (b.kind === "overflow_menu") {
          const menu = pruneMenu(b, validIds);
          return menu ? [menu] : [];
        }
        return b.kind !== "panel" || validIds.has(b.panel_id) ? [b] : [];
      });
      if (buttons.length > 0) result.push({ ...block, buttons });
    } else {
      result.push(block);
    }
  }
  return result;
}

// Go's unicode.IsSpace and unicode.IsControl.
const RE_URL_SPACE_OR_CONTROL =
  // eslint-disable-next-line no-control-regex
  /[\u0000-\u0020\u007F-\u00A0\u1680\u2000-\u200A\u2028\u2029\u202F\u205F\u3000]/;
const RE_URL_BIDI_CONTROL = /\p{Bidi_Control}/u;
// ASCII that Go's url.Parse refuses in a host.
const RE_URL_BAD_HOST_CHAR = /[^A-Za-z0-9\-._~!$&'()*+,;=:[\]<>"\u0080-\uFFFF]/;
const RE_URL_BAD_ESCAPE = /%(?![0-9A-Fa-f]{2})/;
const RE_IPV4 = /^(?:(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)\.){3}(?:25[0-5]|2[0-4]\d|1\d\d|[1-9]?\d)$/;

function isIpv6(address: string): boolean {
  const lastColon = address.lastIndexOf(":");
  if (lastColon === -1) return false;
  let hex = address;
  const tail = address.slice(lastColon + 1);
  if (tail.includes(".")) {
    if (!RE_IPV4.test(tail)) return false;
    hex = `${address.slice(0, lastColon + 1)}0:0`;
  }
  const halves = hex.split("::");
  if (halves.length > 2) return false;
  const groups = halves.flatMap((half) => (half ? half.split(":") : []));
  if (!groups.every((group) => /^[0-9A-Fa-f]{1,4}$/.test(group))) return false;
  return halves.length === 2 ? groups.length < 8 : groups.length === 8;
}

/** Not `new URL()`, which normalises inputs Go rejects (`https:/host`, `https://@host`, numeric hosts). */
export function validUrl(raw: string): boolean {
  if ([...raw].length > MAX_URL_LENGTH) return false;
  if (RE_URL_SPACE_OR_CONTROL.test(raw) || RE_URL_BIDI_CONTROL.test(raw)) return false;

  const match = /^https?:\/\/([^/?#]*)(.*)$/i.exec(raw);
  if (!match) return false;
  const [, authority, rest] = match;
  if (authority.includes("@")) return false;

  const hashIndex = rest.indexOf("#");
  const beforeFragment = hashIndex === -1 ? rest : rest.slice(0, hashIndex);
  const fragment = hashIndex === -1 ? "" : rest.slice(hashIndex + 1);
  const path = beforeFragment.split("?")[0];
  if (RE_URL_BAD_ESCAPE.test(path) || RE_URL_BAD_ESCAPE.test(fragment)) return false;

  let host: string;
  let port: string;
  const bracket = authority.lastIndexOf("[");
  if (bracket > 0) return false;
  if (bracket === 0) {
    const end = authority.lastIndexOf("]");
    if (end === -1) return false;
    host = authority.slice(1, end);
    port = authority.slice(end + 1);
    if (!isIpv6(host)) return false;
  } else {
    // Go reads the port from the first colon, so a second colon fails the port check.
    const colon = authority.indexOf(":");
    host = colon === -1 ? authority : authority.slice(0, colon);
    port = colon === -1 ? "" : authority.slice(colon);
  }
  if (port && !/^:\d*$/.test(port)) return false;
  if (RE_URL_BAD_HOST_CHAR.test(host)) return false;

  const labels = host.replace(/\.$/, "").split(".");
  return labels.length >= 2 && labels.every((label) => label !== "");
}

/** Code points, as the backend counts them. */
export function countCharacters(text: string): number {
  return [...text].length;
}

export function countTreeText(tree: V2Component[]): number {
  let count = 0;
  for (const block of tree) {
    if (block.type === "container") {
      count += countTreeText(block.components);
    } else if (block.type === "collapsible") {
      for (const item of block.items) count += countTreeText(item.components);
    } else if (block.type === "section") {
      for (const child of block.components) count += countCharacters(child.content);
    } else if (block.type === "text_display") {
      count += countCharacters(block.content);
    }
  }
  return count;
}

export const BLANK_TEXT_MESSAGE = "Text cannot be blank.";
export const LINK_LABEL_MESSAGE = "Every link needs a label.";
export const LINK_URL_MESSAGE = `Link URLs must be full http:// or https:// addresses with a domain name, up to ${MAX_URL_LENGTH} characters.`;
export const MEDIA_URL_MESSAGE = `Image URLs must be full http:// or https:// addresses with a domain name, up to ${MAX_URL_LENGTH} characters.`;
const WELCOME_MEDIA_URL_MESSAGE = `${MEDIA_URL_MESSAGE} You can also use ${AVATAR_PLACEHOLDER}.`;
export const EMPTY_PANEL_SELECT_MESSAGE =
  "The Panel Select block has no panels left. Remove a placed panel or delete this block.";

export const EMPTY_TREE_MESSAGE = "Add at least one block.";

// Go's strings.TrimSpace, which unlike trim() strips U+0085 and keeps U+FEFF.
const RE_NOT_GO_SPACE =
  /[^\t\n\v\f\r \u0085\u00A0\u1680\u2000-\u200A\u2028\u2029\u202F\u205F\u3000]/;

const notBlank = (text?: string): boolean => !!text && RE_NOT_GO_SPACE.test(text);

export const blankTextError = (content: string): string | undefined =>
  RE_NOT_GO_SPACE.test(content) ? undefined : BLANK_TEXT_MESSAGE;
export const linkLabelError = (label: string): string | undefined =>
  RE_NOT_GO_SPACE.test(label) ? undefined : LINK_LABEL_MESSAGE;
export const collapsibleLabelError = (label: string): string | undefined =>
  RE_NOT_GO_SPACE.test(label) ? undefined : "Every collapsible item needs a label.";
export const linkUrlError = (url: string): string | undefined =>
  validUrl(url) ? undefined : LINK_URL_MESSAGE;
export const mediaUrlError = (
  url: string,
  allowAvatarPlaceholder?: boolean,
): string | undefined => {
  if (allowAvatarPlaceholder) {
    return url === AVATAR_PLACEHOLDER || validUrl(url) ? undefined : WELCOME_MEDIA_URL_MESSAGE;
  }
  return validUrl(url) ? undefined : MEDIA_URL_MESSAGE;
};

export interface ComponentTreeIssue {
  message: string;
  blockId?: string;
  atField?: boolean;
}

export interface TreeValidationOptions {
  requireContent?: boolean;
  reserved?: number;
  allowAvatarPlaceholder?: boolean;
  unplacedPanelCount?: number;
}

export function validateComponentTree(
  tree: V2Component[],
  opts: TreeValidationOptions = {},
): ComponentTreeIssue[] {
  const issues = new Map<string, ComponentTreeIssue>();

  const add = (message: string, blockId?: string, atField?: boolean) => {
    const key = `${blockId ?? ""}|${message}`;
    if (!issues.has(key)) issues.set(key, { message, blockId, atField });
  };

  const checkLinkButton = (blockId: string, label: string, url: string) => {
    const labelError = linkLabelError(label);
    if (labelError) add(labelError, blockId, true);
    const urlError = linkUrlError(url);
    if (urlError) add(urlError, blockId, true);
  };

  const checkMenu = (blockId: string, menu: V2OverflowMenu) => {
    if (menu.groups.length < 1) add("An overflow menu needs at least one group.", blockId);
    if (countMenuItems(menu.groups) > MAX_MENU_ITEMS) {
      add(`An overflow menu can have at most ${MAX_MENU_ITEMS} items.`, blockId);
    }
    for (const group of menu.groups) {
      if (group.items.length < 1) {
        add("Every overflow menu group needs at least one item.", blockId);
      }
      for (const item of group.items) {
        if (item.kind !== "panel") checkLinkButton(blockId, item.label, item.url);
      }
    }
  };

  const checkMediaUrl = (blockId: string, url: string) => {
    const error = mediaUrlError(url, opts.allowAvatarPlaceholder);
    if (error) add(error, blockId, true);
  };

  const checkAlt = (blockId: string, alt: string | undefined) => {
    if (alt && countCharacters(alt) > MAX_ALT_TEXT_LENGTH) {
      add(`Alt text can be at most ${MAX_ALT_TEXT_LENGTH} characters.`, blockId);
    }
  };

  const visit = (nodes: V2Component[], parent?: "container" | "collapsible") => {
    for (const block of nodes) {
      switch (block.type) {
        case "container":
          if (parent === "container") {
            add("A container cannot be placed inside another container.", block.id);
          } else if (parent === "collapsible") {
            add("A container cannot be placed inside a collapsible.", block.id);
          }
          if (block.components.length === 0) add("A container cannot be empty.", block.id);
          visit(block.components, "container");
          break;
        case "collapsible":
          if (parent === "collapsible") {
            add("A collapsible cannot be placed inside another collapsible.", block.id);
          }
          if (block.items.length < 1 || block.items.length > MAX_COLLAPSIBLE_ITEMS) {
            add(`A collapsible needs 1 to ${MAX_COLLAPSIBLE_ITEMS} items.`, block.id);
          }
          for (const item of block.items) {
            const labelError = collapsibleLabelError(item.label);
            if (labelError) add(labelError, item.id, true);
            if (item.components.length === 0) add("A collapsible item cannot be empty.", item.id);
            visit(item.components, "collapsible");
          }
          break;
        case "section":
          if (block.components.length < 1 || block.components.length > MAX_SECTION_TEXTS) {
            add(`A section needs 1 to ${MAX_SECTION_TEXTS} text blocks.`, block.id);
          }
          for (const child of block.components) {
            const error = blankTextError(child.content);
            if (error) add(error, block.id, true);
          }
          if (!block.accessory) {
            add("A section needs an image, button or overflow menu on its side.", block.id);
          } else if (block.accessory.kind === "thumbnail") {
            checkMediaUrl(block.id, block.accessory.url);
            checkAlt(block.id, block.accessory.description);
          } else if (block.accessory.kind === "link_button") {
            checkLinkButton(block.id, block.accessory.label, block.accessory.url);
          } else if (block.accessory.kind === "overflow_menu") {
            checkMenu(block.id, block.accessory);
          }
          break;
        case "text_display": {
          const error = blankTextError(block.content);
          if (error) add(error, block.id, true);
          break;
        }
        case "media_gallery":
          if (block.items.length < 1 || block.items.length > MAX_GALLERY_ITEMS) {
            add(`A media gallery needs 1 to ${MAX_GALLERY_ITEMS} images.`, block.id);
          }
          for (const item of block.items) {
            checkMediaUrl(block.id, item.url);
            checkAlt(block.id, item.description);
          }
          break;
        case "button_row":
          if (block.buttons.length < 1) add("A button row needs at least one button.", block.id);
          for (const button of block.buttons) {
            if (button.kind === "overflow_menu") checkMenu(block.id, button);
            else if (button.kind !== "panel") checkLinkButton(block.id, button.label, button.url);
          }
          break;
        case "panel_select":
          if (opts.unplacedPanelCount === 0) add(EMPTY_PANEL_SELECT_MESSAGE, block.id, true);
          break;
        default:
          break;
      }
    }
  };

  visit(tree);

  if (opts.requireContent && tree.length === 0) {
    add(EMPTY_TREE_MESSAGE);
  }
  const used = countBlocks(tree);
  const available = MAX_COMPONENTS - (opts.reserved ?? 0);
  if (used > available) {
    add(`Your blocks use ${used} of ${available} components. Remove some blocks.`);
  }
  const textUsed = countTreeText(tree);
  if (textUsed > MAX_TEXT_CHARACTERS) {
    add(`Text can total at most ${MAX_TEXT_CHARACTERS} characters (currently ${textUsed}).`);
  }

  return [...issues.values()];
}

interface BlockLocation {
  list: V2Component[];
  index: number;
  containerId?: string;
}

function locateBlock(tree: V2Component[], id: string, containerId?: string): BlockLocation | null {
  const index = tree.findIndex((b) => b.id === id);
  if (index !== -1) return { list: tree, index, containerId };

  for (const block of tree) {
    const found =
      block.type === "container"
        ? locateBlock(block.components, id, block.id)
        : block.type === "collapsible"
          ? block.items.reduce<BlockLocation | null>(
              (hit, item) => hit ?? locateBlock(item.components, id, item.id),
              null,
            )
          : null;
    if (found) return found;
  }

  return null;
}

export function getTopLevelContainers(tree: V2Component[]): { id: string; label: string }[] {
  return tree
    .map((block, index) => ({ block, index }))
    .filter(({ block }) => block.type === "container")
    .map(({ index }) => ({ id: tree[index].id, label: `Container ${index + 1}` }));
}

export function blockPositionLabels(tree: V2Component[]): Map<string, string> {
  const labels = new Map<string, string>();
  const containerLabels = new Map(getTopLevelContainers(tree).map((c) => [c.id, c.label]));

  const visit = (blocks: V2Component[], containerLabel?: string) => {
    blocks.forEach((block, index) => {
      const label = blockLabel(block.type);
      const shellLabel = blocks.length > 1 ? `${label} (${index + 1} of ${blocks.length})` : label;
      const fullLabel = containerLabel ? `${containerLabel}, ${shellLabel}` : shellLabel;
      labels.set(block.id, fullLabel);
      if (block.type === "container") {
        visit(block.components, containerLabels.get(block.id) ?? "Container");
      } else if (block.type === "collapsible") {
        block.items.forEach((item, i) => {
          const itemLabel = `${fullLabel}, Item ${i + 1}`;
          labels.set(item.id, itemLabel);
          visit(item.components, itemLabel);
        });
      }
    });
  };

  visit(tree);
  return labels;
}

export function moveBlock(
  tree: V2Component[],
  id: string,
  direction: "up" | "down",
): V2Component[] {
  const location = locateBlock(tree, id);
  if (!location) return tree;

  const { list, index } = location;
  const swapWith = direction === "up" ? index - 1 : index + 1;
  if (swapWith < 0 || swapWith >= list.length) return tree;

  const nextList = [...list];
  [nextList[index], nextList[swapWith]] = [nextList[swapWith], nextList[index]];

  return replaceList(tree, location, nextList);
}

export function removeBlock(tree: V2Component[], id: string): V2Component[] {
  const location = locateBlock(tree, id);
  if (!location) return tree;

  const nextList = location.list.filter((b) => b.id !== id);
  return replaceList(tree, location, nextList);
}

export function updateBlock(
  tree: V2Component[],
  id: string,
  updater: (block: V2Component) => V2Component,
): V2Component[] {
  const location = locateBlock(tree, id);
  if (!location) return tree;

  const nextList = location.list.map((b) => (b.id === id ? updater(b) : b));
  return replaceList(tree, location, nextList);
}

function replaceList(
  tree: V2Component[],
  location: BlockLocation,
  nextList: V2Component[],
): V2Component[] {
  if (!location.containerId) return nextList;
  return updateOwnedList(tree, location.containerId, () => nextList);
}

function updateOwnedList(
  tree: V2Component[],
  ownerId: string,
  update: (list: V2Component[]) => V2Component[],
): V2Component[] {
  const next = (id: string, list: V2Component[]) =>
    id === ownerId ? update(list) : updateOwnedList(list, ownerId, update);
  return tree.map((block) => {
    if (block.type === "container") {
      return { ...block, components: next(block.id, block.components) };
    }
    if (block.type === "collapsible") {
      return {
        ...block,
        items: block.items.map((item) => ({ ...item, components: next(item.id, item.components) })),
      };
    }
    return block;
  });
}

export function addBlockAtTop(tree: V2Component[], block: V2Component): V2Component[] {
  return [...tree, block];
}

export function addBlockToContainer(
  tree: V2Component[],
  containerId: string,
  block: V2Component,
): V2Component[] {
  return updateOwnedList(tree, containerId, (list) => [...list, block]);
}

export function moveBlockIntoContainer(
  tree: V2Component[],
  blockId: string,
  containerId: string,
): V2Component[] {
  const topIndex = tree.findIndex((b) => b.id === blockId);
  if (topIndex === -1) return tree;

  const block = tree[topIndex];
  const withoutBlock = tree.filter((b) => b.id !== blockId);
  return addBlockToContainer(withoutBlock, containerId, block);
}

export function moveBlockOutOfContainer(tree: V2Component[], blockId: string): V2Component[] {
  const containerIndex = tree.findIndex(
    (b) => b.type === "container" && b.components.some((child) => child.id === blockId),
  );
  if (containerIndex === -1) return tree;

  const container = tree[containerIndex] as V2Container;
  const block = container.components.find((child) => child.id === blockId)!;
  const updatedContainer: V2Container = {
    ...container,
    components: container.components.filter((child) => child.id !== blockId),
  };

  const next = [...tree];
  next[containerIndex] = updatedContainer;
  next.splice(containerIndex + 1, 0, block);
  return next;
}
