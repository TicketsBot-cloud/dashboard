import { useId, useLayoutEffect, useRef, type FC } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import {
  faEllipsis,
  faPlus,
  faTrash,
  faImage,
  faLink,
  faTicket,
} from "@fortawesome/free-solid-svg-icons";
import Button from "@/components/Button";
import Select from "@/components/Select";
import TextInput from "@/components/TextInput";
import Textarea from "@/components/Textarea";
import Slider from "@/components/Slider";
import { useFocusAfterRemove } from "@/hooks/useFocusAfterRemove";
import { useTouchedFields } from "@/hooks/useTouchedFields";
import {
  MAX_ALT_TEXT_LENGTH,
  MAX_BUTTON_LABEL_LENGTH,
  MAX_SECTION_TEXTS,
  MAX_TEXT_CHARACTERS,
  MAX_URL_LENGTH,
  blankTextError,
  createOverflowMenu,
  linkLabelError,
  linkUrlError,
  mediaUrlError,
  type V2Accessory,
  type V2Section,
  type V2TextChild,
} from "@/lib/component-tree";
import OverflowMenuEditor from "./OverflowMenuEditor";
import PanelButtonTag from "./PanelButtonTag";
import { THIS_PANEL_PICKER, type PickerPanel } from "./picker-panels";

interface SectionEditorProps {
  value: V2Section;
  onChange: (updated: V2Section) => void;
  allowAvatarPlaceholder?: boolean;
  availablePanels?: PickerPanel[];
  allPanels?: PickerPanel[];
  saveAttempted?: boolean;
}

const SectionEditor: FC<SectionEditorProps> = ({
  value,
  onChange,
  allowAvatarPlaceholder,
  availablePanels,
  allPanels,
  saveAttempted = false,
}) => {
  const hintId = useId();
  const countId = useId();
  const { shows, touch } = useTouchedFields(saveAttempted);
  const { targetRef: addTextRef, request: focusAddText } = useFocusAfterRemove<HTMLButtonElement>();
  const { targetRef: firstAccessoryRef, request: focusAccessoryChoices } =
    useFocusAfterRemove<HTMLButtonElement>();
  const accessoryRef = useRef<HTMLDivElement>(null);
  const focusNewAccessory = useRef(false);

  // TextInput and Select take no ref, so the new accessory's first control is looked up.
  useLayoutEffect(() => {
    if (!focusNewAccessory.current) return;
    focusNewAccessory.current = false;
    accessoryRef.current?.querySelector<HTMLElement>("input, button")?.focus();
  });

  const chooseAccessory = (accessory: V2Accessory) => {
    focusNewAccessory.current = true;
    onChange({ ...value, accessory });
  };

  const updateText = (index: number, content: string) => {
    const components = value.components.map((c, i) => (i === index ? { ...c, content } : c));
    onChange({ ...value, components });
  };

  const removeText = (index: number) => {
    focusAddText();
    onChange({ ...value, components: value.components.filter((_, i) => i !== index) });
  };

  const addText = () => {
    if (value.components.length >= MAX_SECTION_TEXTS) return;
    const newChild: V2TextChild = { id: crypto.randomUUID(), content: "" };
    onChange({ ...value, components: [...value.components, newChild] });
  };

  const thumbnailAccessory = value.accessory?.kind === "thumbnail" ? value.accessory : undefined;
  const linkButtonAccessory = value.accessory?.kind === "link_button" ? value.accessory : undefined;
  const panelButtonAccessory =
    value.accessory?.kind === "panel_button" ? value.accessory : undefined;
  const overflowMenuAccessory =
    value.accessory?.kind === "overflow_menu" ? value.accessory : undefined;

  return (
    <div className="flex flex-col gap-3">
      {value.components.map((child, i) => (
        <div key={child.id} className="flex items-start gap-2">
          <Textarea
            label={`Text #${i + 1}`}
            value={child.content}
            max={MAX_TEXT_CHARACTERS}
            onChange={(content) => updateText(i, content)}
            onBlur={() => touch(`${child.id}:text`)}
            error={shows(`${child.id}:text`) ? blankTextError(child.content) : undefined}
            className="flex-1"
          />
          <Button
            variant="ghost"
            size="icon"
            title={`Remove text ${i + 1}`}
            aria-label={`Remove text ${i + 1}`}
            onClick={() => removeText(i)}
            className="mt-6 text-red-300 hover:text-red-200"
          >
            <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
          </Button>
        </div>
      ))}
      <div className="flex items-center gap-3">
        <Button
          ref={addTextRef}
          variant="dashed"
          onClick={addText}
          visuallyDisabled={value.components.length >= MAX_SECTION_TEXTS}
          aria-describedby={countId}
          className="text-sm font-medium w-fit"
        >
          <FontAwesomeIcon icon={faPlus} /> Add text
        </Button>
        <span id={countId} className="text-xs">
          {value.components.length}/{MAX_SECTION_TEXTS} texts
        </span>
      </div>

      {!value.accessory && (
        <div className="flex flex-wrap items-center gap-3">
          <Button
            ref={firstAccessoryRef}
            variant="dashed"
            className="w-fit text-sm font-medium"
            onClick={() => chooseAccessory({ kind: "thumbnail", url: "" })}
          >
            <FontAwesomeIcon icon={faImage} /> Image
          </Button>
          <Button
            variant="dashed"
            className="w-fit text-sm font-medium"
            onClick={() => chooseAccessory({ kind: "link_button", label: "", url: "" })}
          >
            <FontAwesomeIcon icon={faLink} /> Link button
          </Button>
          {availablePanels !== undefined && (
            <Button
              variant="dashed"
              className="w-fit text-sm font-medium"
              visuallyDisabled={availablePanels.length === 0}
              aria-describedby={availablePanels.length === 0 ? hintId : undefined}
              title={availablePanels.length === 0 ? "Every panel is already placed" : undefined}
              onClick={() => {
                const panelId = availablePanels[0]?.panel_id;
                if (panelId === undefined) return;
                chooseAccessory({ kind: "panel_button", panel_id: panelId });
              }}
            >
              <FontAwesomeIcon icon={faTicket} /> Panel button
            </Button>
          )}
          <Button
            variant="dashed"
            className="w-fit text-sm font-medium"
            onClick={() => chooseAccessory(createOverflowMenu())}
          >
            <FontAwesomeIcon icon={faEllipsis} /> Overflow menu
          </Button>
          {availablePanels !== undefined && availablePanels.length === 0 && (
            <span id={hintId} hidden>
              Every panel is already placed
            </span>
          )}
        </div>
      )}

      {thumbnailAccessory && (
        <div ref={accessoryRef} className="p-3 rounded bg-gray-900/40 flex flex-col gap-2">
          <div className="flex items-start justify-between gap-2">
            <div className="flex-1 grid gap-2 grid-cols-1 md:grid-cols-2">
              <TextInput
                label="Image URL"
                value={thumbnailAccessory.url}
                onChange={(url) =>
                  onChange({ ...value, accessory: { ...thumbnailAccessory, url } })
                }
                onBlur={() => touch("accessory:url")}
                maxLength={MAX_URL_LENGTH}
                error={
                  shows("accessory:url")
                    ? mediaUrlError(thumbnailAccessory.url, allowAvatarPlaceholder)
                    : undefined
                }
              />
              <TextInput
                label="Alt text"
                maxLength={MAX_ALT_TEXT_LENGTH}
                value={thumbnailAccessory.description || ""}
                onChange={(description) =>
                  onChange({
                    ...value,
                    accessory: { ...thumbnailAccessory, description: description || undefined },
                  })
                }
              />
              <Slider
                label="Spoiler"
                value={thumbnailAccessory.spoiler ?? false}
                onChange={(spoiler) =>
                  onChange({ ...value, accessory: { ...thumbnailAccessory, spoiler } })
                }
              />
              <Select
                label="Size"
                hideSearch
                options={[
                  { label: "Large Responsive", key: "0" },
                  { label: "Large", key: "1" },
                  { label: "Medium Responsive", key: "2" },
                  { label: "Medium", key: "3" },
                  { label: "Small", key: "4" },
                ]}
                value={String(thumbnailAccessory.size ?? 0)}
                onChange={(size) => {
                  if (size === null) return;
                  onChange({ ...value, accessory: { ...thumbnailAccessory, size: Number(size) } });
                }}
              />
            </div>
            <Button
              variant="ghost"
              size="icon"
              title="Remove side image"
              aria-label="Remove side image"
              onClick={() => {
                focusAccessoryChoices();
                onChange({ ...value, accessory: undefined });
              }}
              className="mt-6 text-red-300 hover:text-red-200"
            >
              <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
            </Button>
          </div>
        </div>
      )}

      {linkButtonAccessory && (
        <div ref={accessoryRef} className="p-3 rounded bg-gray-900/40 flex flex-col gap-2">
          <div className="flex items-start justify-between gap-2">
            <div className="flex-1 grid gap-2 grid-cols-1 md:grid-cols-2">
              <TextInput
                label="Button label"
                value={linkButtonAccessory.label}
                onChange={(label) =>
                  onChange({ ...value, accessory: { ...linkButtonAccessory, label } })
                }
                onBlur={() => touch("accessory:label")}
                maxLength={MAX_BUTTON_LABEL_LENGTH}
                error={
                  shows("accessory:label") ? linkLabelError(linkButtonAccessory.label) : undefined
                }
              />
              <TextInput
                label="URL"
                value={linkButtonAccessory.url}
                onChange={(url) =>
                  onChange({ ...value, accessory: { ...linkButtonAccessory, url } })
                }
                onBlur={() => touch("accessory:linkurl")}
                maxLength={MAX_URL_LENGTH}
                error={
                  shows("accessory:linkurl") ? linkUrlError(linkButtonAccessory.url) : undefined
                }
              />
            </div>
            <Button
              variant="ghost"
              size="icon"
              title="Remove link button"
              aria-label="Remove link button"
              onClick={() => {
                focusAccessoryChoices();
                onChange({ ...value, accessory: undefined });
              }}
              className="mt-6 text-red-300 hover:text-red-200"
            >
              <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
            </Button>
          </div>
        </div>
      )}

      {panelButtonAccessory && (
        <div ref={accessoryRef} className="p-3 rounded bg-gray-900/40 flex flex-col gap-2">
          <div className="flex items-start justify-between gap-2">
            <div className="flex-1 flex flex-wrap items-center gap-2">
              {panelButtonAccessory.panel_id === THIS_PANEL_PICKER.panel_id ? (
                <span className="flex-1 text-sm text-gray-200">{THIS_PANEL_PICKER.label}</span>
              ) : (
                <Select
                  className="flex-1"
                  label="Ticket panel"
                  hideLabel
                  placeholder="Select a panel..."
                  value={String(panelButtonAccessory.panel_id)}
                  options={(availablePanels ?? []).map((p) => ({
                    key: String(p.panel_id),
                    label: p.label,
                  }))}
                  onChange={(key) => {
                    if (key === null) return;
                    onChange({
                      ...value,
                      accessory: { ...panelButtonAccessory, panel_id: Number(key) },
                    });
                  }}
                />
              )}
              <PanelButtonTag
                thisPanel={panelButtonAccessory.panel_id === THIS_PANEL_PICKER.panel_id}
              />
            </div>
            <Button
              variant="ghost"
              size="icon"
              title="Remove panel button"
              aria-label="Remove panel button"
              onClick={() => {
                focusAccessoryChoices();
                onChange({ ...value, accessory: undefined });
              }}
              className="text-red-300 hover:text-red-200"
            >
              <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
            </Button>
          </div>
        </div>
      )}

      {overflowMenuAccessory && (
        <div ref={accessoryRef}>
          <OverflowMenuEditor
            name="Overflow menu"
            groups={overflowMenuAccessory.groups}
            onChange={(groups) =>
              onChange({ ...value, accessory: { ...overflowMenuAccessory, groups } })
            }
            onRemove={() => {
              focusAccessoryChoices();
              onChange({ ...value, accessory: undefined });
            }}
            unplacedPanels={availablePanels}
            allPanels={allPanels}
            saveAttempted={saveAttempted}
          />
        </div>
      )}
    </div>
  );
};

export default SectionEditor;
