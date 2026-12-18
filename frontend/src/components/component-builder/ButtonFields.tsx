import { useId, type FC } from "react";
import { FontAwesomeIcon } from "@fortawesome/react-fontawesome";
import { faCheck, faTrash } from "@fortawesome/free-solid-svg-icons";
import Button from "@/components/Button";
import Select from "@/components/Select";
import TextInput from "@/components/TextInput";
import { useTouchedFields } from "@/hooks/useTouchedFields";
import {
  MAX_BUTTON_LABEL_LENGTH,
  MAX_MENU_DESCRIPTION_LENGTH,
  MAX_URL_LENGTH,
  linkLabelError,
  linkUrlError,
  type V2MenuItem,
} from "@/lib/component-tree";
import PanelButtonTag from "./PanelButtonTag";
import { THIS_PANEL_PICKER, withOwnPanel, type PickerPanel } from "./picker-panels";

interface ButtonFieldsProps {
  value: V2MenuItem;
  onChange: (updated: V2MenuItem) => void;
  onRemove: () => void;
  name: string;
  unplacedPanels?: PickerPanel[];
  allPanels: PickerPanel[];
  saveAttempted: boolean;
  menuItem?: boolean;
}

const ButtonFields: FC<ButtonFieldsProps> = ({
  value: b,
  onChange,
  onRemove,
  name,
  unplacedPanels,
  allPanels,
  saveAttempted,
  menuItem,
}) => {
  const hintId = useId();
  const { shows, touch } = useTouchedFields(saveAttempted);
  const lowerName = name.toLowerCase();
  const isPanelMode = b.kind === "panel";
  const noneUnplaced = unplacedPanels?.length === 0;
  const panelOptions =
    b.kind === "panel" && unplacedPanels
      ? withOwnPanel(unplacedPanels, allPanels, b.panel_id)
      : (unplacedPanels ?? []);

  const setMode = (kind: "link" | "panel") => {
    if (kind === "link") {
      if (isPanelMode) onChange({ id: b.id, kind: "link", label: "", url: "" });
      return;
    }
    const panelId = unplacedPanels?.[0]?.panel_id;
    if (!isPanelMode && panelId !== undefined)
      onChange({ id: b.id, kind: "panel", panel_id: panelId });
  };

  return (
    <div
      role="group"
      aria-label={name}
      className="p-3 rounded bg-gray-900/40 flex items-start gap-2"
    >
      <div className="flex-1 flex flex-col gap-2">
        {unplacedPanels !== undefined && (
          <div role="group" aria-label={`${name} type`} className="flex items-center gap-2">
            <Button
              variant={isPanelMode ? "outline" : "primary"}
              size="sm"
              aria-pressed={!isPanelMode}
              onClick={() => setMode("link")}
            >
              {!isPanelMode && <FontAwesomeIcon icon={faCheck} aria-hidden="true" />}
              Link
            </Button>
            <Button
              variant={isPanelMode ? "primary" : "outline"}
              size="sm"
              aria-pressed={isPanelMode}
              visuallyDisabled={!isPanelMode && noneUnplaced}
              aria-describedby={!isPanelMode && noneUnplaced ? hintId : undefined}
              title={!isPanelMode && noneUnplaced ? "Every panel is already placed" : undefined}
              onClick={() => setMode("panel")}
            >
              {isPanelMode && <FontAwesomeIcon icon={faCheck} aria-hidden="true" />}
              Ticket panel
            </Button>
            {!isPanelMode && noneUnplaced && (
              <span id={hintId} hidden>
                Every panel is already placed
              </span>
            )}
          </div>
        )}

        {b.kind === "panel" ? (
          <div className="flex flex-wrap items-center gap-2">
            {b.panel_id === THIS_PANEL_PICKER.panel_id ? (
              <span className="flex-1 text-sm text-gray-200">{THIS_PANEL_PICKER.label}</span>
            ) : (
              <Select
                className="flex-1"
                label={`Ticket panel for ${lowerName}`}
                hideLabel
                placeholder="Select a panel..."
                value={String(b.panel_id)}
                options={panelOptions.map((p) => ({
                  key: String(p.panel_id),
                  label: p.label,
                }))}
                onChange={(key) => {
                  if (key !== null) onChange({ ...b, panel_id: Number(key) });
                }}
              />
            )}
            <PanelButtonTag thisPanel={b.panel_id === THIS_PANEL_PICKER.panel_id} />
          </div>
        ) : (
          <div className="grid gap-2 grid-cols-1 md:grid-cols-2">
            <TextInput
              label={menuItem ? "Label" : "Button label"}
              value={b.label}
              onChange={(label) => onChange({ ...b, label })}
              onBlur={() => touch("label")}
              maxLength={MAX_BUTTON_LABEL_LENGTH}
              error={shows("label") ? linkLabelError(b.label) : undefined}
            />
            <TextInput
              label="URL"
              value={b.url}
              onChange={(url) => onChange({ ...b, url })}
              maxLength={MAX_URL_LENGTH}
              onBlur={() => touch("url")}
              error={shows("url") ? linkUrlError(b.url) : undefined}
            />
            {menuItem && (
              <TextInput
                className="md:col-span-2"
                label="Description"
                value={b.description ?? ""}
                maxLength={MAX_MENU_DESCRIPTION_LENGTH}
                onChange={(description) => onChange({ ...b, description })}
              />
            )}
          </div>
        )}
      </div>
      <Button
        variant="ghost"
        size="icon"
        title={`Remove ${lowerName}`}
        aria-label={`Remove ${lowerName}`}
        onClick={onRemove}
        className={`${unplacedPanels === undefined ? "mt-6" : "mt-1"} text-red-300 hover:text-red-200`}
      >
        <FontAwesomeIcon icon={faTrash} aria-hidden="true" />
      </Button>
    </div>
  );
};

export default ButtonFields;
